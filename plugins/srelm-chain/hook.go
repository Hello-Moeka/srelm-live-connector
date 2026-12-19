package main

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	whKeyboardLL = 13
	whMouseLL    = 14
	wmKeydown    = 0x0100
	wmKeyup      = 0x0101
	wmSyskeydown = 0x0104
	wmSyskeyup   = 0x0105

	wmLButtonDown = 0x0201
	wmLButtonUp   = 0x0202
	wmRButtonDown = 0x0204
	wmRButtonUp   = 0x0205
	wmMButtonDown = 0x0207
	wmMButtonUp   = 0x0208
	wmXButtonDown = 0x020B
	wmXButtonUp   = 0x020C
	wmQuit        = 0x0012

	gaRoot = 2
)

var (
	modUser32       = windows.NewLazySystemDLL("user32.dll")
	procSetHook     = modUser32.NewProc("SetWindowsHookExW")
	procUnhook      = modUser32.NewProc("UnhookWindowsHookEx")
	procCallNext    = modUser32.NewProc("CallNextHookEx")
	procGetMsg      = modUser32.NewProc("GetMessageW")
	procTranslate   = modUser32.NewProc("TranslateMessage")
	procDispatch    = modUser32.NewProc("DispatchMessageW")
	procPostThread  = modUser32.NewProc("PostThreadMessageW")
	procIsChild     = modUser32.NewProc("IsChild")
	procGetAncestor = modUser32.NewProc("GetAncestor")
	procGetCurTid   = modKernel32.NewProc("GetCurrentThreadId")
)

// hookReady carries the hook thread's initialization result to main so a
// failed install can block the ready signal instead of faking it.
var hookReady = make(chan error, 1)

// hookCallbacks keeps the NewCallback stubs alive for the process lifetime.
// Dropping the reference would let the GC reclaim the hook trampoline.
var hookCallbacks []uintptr

// hookTargetHwnd is published by the overlay thread: the resolved target
// window in window mode. The hook thread only consults it, never resolves
// titles itself, to keep low-level callbacks fast and fail-closed.
var hookTargetHwnd atomic.Uintptr

func signalHookReady(err error) {
	select {
	case hookReady <- err:
	default:
	}
}

// hooksOn gates round-specific key handling. Hooks stay installed but pass
// every event through while there is no active, visible round.
var hooksOn atomic.Bool

var (
	hookUnlock func()
	hookPanic  func()
)

type kbdLL struct {
	VkCode   uint32
	ScanCode uint32
	Flags    uint32
	Time     uint32
	Extra    uintptr
}

func callNextHook(code int32, w, l uintptr) uintptr {
	r, _, _ := procCallNext.Call(0, uintptr(code), w, l)
	return r
}

// hookFullscreen is true only in fullscreen mode. Window and browser modes
// never take over input globally; bound keys are captured only while the
// configured target window is in the foreground (window mode), and never in
// browser mode, which has no native target.
var hookFullscreen atomic.Bool

// hookWindowCaptureAllowed mirrors (mode == "window" && targetTitle != "")
// so low-level hook callbacks never acquire cfgMu.
var hookWindowCaptureAllowed atomic.Bool

// hookEmergencyPending stays true from the instant a hook callback fires emergency
// unlock until hookPanic() finishes updating controller state, preventing 250ms
// syncHooks polling from briefly flipping hooksOn back to true in between.
var hookEmergencyPending atomic.Bool

// hookEpoch increments whenever key bindings change so the hook thread resets
// held-key tracking before testing new bindings.
var hookEpoch atomic.Uint64

const (
	hookActionUnlock    uint8 = 1
	hookActionEmergency uint8 = 2
)

var (
	hookEmergencyCh = make(chan struct{}, 1)
	hookUnlockCh    = make(chan struct{}, 64)
	hookWorkerOnce  sync.Once
	hookThreadMu    sync.Mutex
	hookThreadID    uint32
	keyboardHookH   uintptr
	mouseHookH      uintptr
	hookDone        chan struct{}
)

func runHookEmergency() {
	defer hookEmergencyPending.Store(false)
	if hookPanic != nil {
		hookPanic()
	}
}

func startHookWorker() {
	hookWorkerOnce.Do(func() {
		go func() {
			for {
				// Priority drain: emergency always preempts queued unlock decrements.
				select {
				case <-hookEmergencyCh:
					runHookEmergency()
					continue
				default:
				}
				select {
				case <-hookEmergencyCh:
					runHookEmergency()
				case <-hookUnlockCh:
					if hookUnlock != nil {
						hookUnlock()
					}
				}
			}
		}()
	})
}

func dispatchHookAction(action uint8) {
	switch action {
	case hookActionEmergency:
		// Buffered size-1 edge trigger coalesces repeats and can never be starved by unlocks.
		select {
		case hookEmergencyCh <- struct{}{}:
		default:
		}
	case hookActionUnlock:
		select {
		case hookUnlockCh <- struct{}{}:
		default:
		}
	}
}

// Low-level hooks run on one message-loop goroutine, so these repeat guards
// do not need a separate lock.
var (
	seenHookEpoch      uint64
	unlockHeld         bool
	emergencyHeld      bool
	mouseUnlockHeld    bool
	mouseEmergencyHeld bool
	inputDiag          atomic.Value
)

func syncHookEpochHeldState() {
	epoch := hookEpoch.Load()
	if epoch != seenHookEpoch {
		seenHookEpoch = epoch
		unlockHeld = false
		emergencyHeld = false
		mouseUnlockHeld = false
		mouseEmergencyHeld = false
	}
}

type keyAction uint8

const (
	keyPass keyAction = iota
	keySwallow
	keyUnlock
	keyEmergency
)

func init() {
	inputDiag.Store("input hooks not started")
}

func inputDiagText() string {
	if value := inputDiag.Load(); value != nil {
		if text, ok := value.(string); ok {
			return text
		}
	}
	return ""
}

func setInputDiag(text string) {
	if inputDiagText() == text {
		return
	}
	inputDiag.Store(text)
	protocolLog("debug", "input: "+text)
}

// hookKeysCaptureAllowed reports whether bound keys may be captured right now.
// Lock-free on the LL hook stack: mode/target presence is mirrored via atomics.
func hookKeysCaptureAllowed() bool {
	if hookFullscreen.Load() {
		return true
	}
	if !hookWindowCaptureAllowed.Load() {
		return false
	}
	return isHookTargetForeground()
}

func isHookTargetForeground() bool {
	defer func() { _ = recover() }()
	fg, _, _ := procGetFgWin.Call()
	if fg == 0 {
		return false
	}
	target := hookTargetHwnd.Load()
	if target == 0 {
		return false
	}
	if fg == target {
		return true
	}
	if isChild, _, _ := procIsChild.Call(target, fg); isChild != 0 {
		return true
	}
	rootFg, _, _ := procGetAncestor.Call(fg, uintptr(gaRoot))
	rootTarget, _, _ := procGetAncestor.Call(target, uintptr(gaRoot))
	return rootFg != 0 && rootFg == rootTarget
}

func classifyKeyEvent(
	vk uint32,
	isDown, isUp bool,
	active, fullscreen bool,
	unlock, emergency uint32,
	unlockHeld, emergencyHeld *bool,
) keyAction {
	// A press claimed while a round was active must also claim its release.
	// syncHooks may turn the round off after a decrement or emergency action,
	// but leaking the release into the game makes the overlay key unusable.
	if isUp && vk == unlock && *unlockHeld {
		*unlockHeld = false
		return keySwallow
	}
	if isUp && vk == emergency && *emergencyHeld {
		*emergencyHeld = false
		return keySwallow
	}
	if !active {
		return keyPass
	}
	if vk == emergency {
		if isDown && !*emergencyHeld {
			*emergencyHeld = true
			return keyEmergency
		}
		if isUp && !*emergencyHeld {
			return keyPass
		}
		return keySwallow
	}
	if vk == unlock {
		if isDown && !*unlockHeld {
			*unlockHeld = true
			return keyUnlock
		}
		if isUp && !*unlockHeld {
			return keyPass
		}
		return keySwallow
	}
	if keyboardBlocked(vk, unlock, emergency, fullscreen) {
		// Never swallow release events of ordinary keys held down when lock activated,
		// preventing stuck movement/modifier keys in games.
		if isUp {
			return keyPass
		}
		return keySwallow
	}
	return keyPass
}

func kbProc(nCode int32, wParam uintptr, lParam unsafe.Pointer) uintptr {
	defer func() { _ = recover() }()
	if nCode < 0 || lParam == nil {
		return callNextHook(nCode, wParam, uintptr(lParam))
	}

	syncHookEpochHeldState()
	vk := normalizeHookVK((*kbdLL)(lParam).VkCode)
	isKeyDown := wParam == wmKeydown || wParam == wmSyskeydown
	isKeyUp := wParam == wmKeyup || wParam == wmSyskeyup
	action := classifyKeyEvent(
		vk,
		isKeyDown,
		isKeyUp,
		hooksOn.Load() && hookKeysCaptureAllowed(),
		hookFullscreen.Load(),
		vkUnlock.Load(),
		vkEmergency.Load(),
		&unlockHeld,
		&emergencyHeld,
	)
	switch action {
	case keyUnlock:
		dispatchHookAction(hookActionUnlock)
		return 1
	case keyEmergency:
		hookEmergencyPending.Store(true)
		hooksOn.Store(false)
		dispatchHookAction(hookActionEmergency)
		return 1
	case keySwallow:
		return 1
	default:
		return callNextHook(nCode, wParam, uintptr(lParam))
	}
}

func keyboardBlocked(vk, unlock, emergency uint32, fullscreen bool) bool {
	return fullscreen || vk == unlock || vk == emergency
}

// mouseButtonEdge maps a low-level mouse message to press/release edges for
// one bound mouse button. Non-mouse bindings never match.
func mouseButtonEdge(bound uint32, msg uint32) (down, up bool) {
	switch bound {
	case VKMouseLeft:
		return msg == wmLButtonDown, msg == wmLButtonUp
	case VKMouseRight:
		return msg == wmRButtonDown, msg == wmRButtonUp
	case VKMouseMiddle:
		return msg == wmMButtonDown, msg == wmMButtonUp
	}
	return false, false
}

func mouseProc(nCode int32, wParam, lParam uintptr) uintptr {
	defer func() { _ = recover() }()
	if nCode < 0 {
		return callNextHook(nCode, wParam, lParam)
	}
	syncHookEpochHeldState()
	msg := uint32(wParam)
	unlock, emergency := vkUnlock.Load(), vkEmergency.Load()
	unlockDown, unlockUp := mouseButtonEdge(unlock, msg)
	emergencyDown, emergencyUp := mouseButtonEdge(emergency, msg)

	// Releases of presses we previously claimed are always swallowed, even if
	// the round or the target foreground went away in between.
	if unlockUp && mouseUnlockHeld {
		mouseUnlockHeld = false
		return 1
	}
	if emergencyUp && mouseEmergencyHeld {
		mouseEmergencyHeld = false
		return 1
	}
	if !hooksOn.Load() {
		return callNextHook(nCode, wParam, lParam)
	}
	if !unlockDown && !emergencyDown {
		// No bound button involved: pass button-up messages so already held buttons
		// do not get stuck down when fullscreen lock activates.
		if msg == wmLButtonUp || msg == wmRButtonUp || msg == wmMButtonUp || msg == wmXButtonUp {
			return callNextHook(nCode, wParam, lParam)
		}
		if hookFullscreen.Load() {
			return 1
		}
		return callNextHook(nCode, wParam, lParam)
	}
	if !hookKeysCaptureAllowed() {
		return callNextHook(nCode, wParam, lParam)
	}
	if emergencyDown && !mouseEmergencyHeld {
		mouseEmergencyHeld = true
		hookEmergencyPending.Store(true)
		hooksOn.Store(false)
		dispatchHookAction(hookActionEmergency)
		return 1
	}
	if unlockDown && !mouseUnlockHeld {
		mouseUnlockHeld = true
		dispatchHookAction(hookActionUnlock)
		return 1
	}
	return 1
}

// hookThread installs both LL hooks once and pumps messages until WM_QUIT.
// Never call SetWindowsHookEx repeatedly; toggle hooksOn instead.
func hookThread() {
	runtime.LockOSThread()
	startHookWorker()
	tidRaw, _, _ := procGetCurTid.Call()
	done := make(chan struct{})
	defer close(done)

	kbCb := windows.NewCallback(kbProc)
	mCb := windows.NewCallback(mouseProc)
	hookCallbacks = append(hookCallbacks, kbCb, mCb)
	keyboardHook, _, keyboardErr := procSetHook.Call(uintptr(whKeyboardLL), kbCb, 0, 0)
	mouseHook, _, mouseErr := procSetHook.Call(uintptr(whMouseLL), mCb, 0, 0)

	hookThreadMu.Lock()
	hookThreadID = uint32(tidRaw)
	keyboardHookH = keyboardHook
	mouseHookH = mouseHook
	hookDone = done
	hookThreadMu.Unlock()

	defer func() {
		hooksOn.Store(false)
		if keyboardHook != 0 {
			_, _, _ = procUnhook.Call(keyboardHook)
		}
		if mouseHook != 0 {
			_, _, _ = procUnhook.Call(mouseHook)
		}
		hookThreadMu.Lock()
		hookThreadID = 0
		keyboardHookH = 0
		mouseHookH = 0
		hookThreadMu.Unlock()
	}()

	switch {
	case keyboardHook != 0 && mouseHook != 0:
		setInputDiag("把你电脑锁起来键鼠钩子已安装")
		signalHookReady(nil)
	case keyboardHook == 0:
		setInputDiag("把你电脑锁起来键盘钩子安装失败：" + keyboardErr.Error())
		signalHookReady(fmt.Errorf("keyboard hook: %w", keyboardErr))
		return
	default:
		setInputDiag("把你电脑锁起来鼠标钩子安装失败：" + mouseErr.Error())
		signalHookReady(fmt.Errorf("mouse hook: %w", mouseErr))
		return
	}
	var msg [48]byte
	for {
		r, _, _ := procGetMsg.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		_, _, _ = procTranslate.Call(uintptr(unsafe.Pointer(&msg[0])))
		_, _, _ = procDispatch.Call(uintptr(unsafe.Pointer(&msg[0])))
	}
}

func stopHookThread(timeout time.Duration) bool {
	hooksOn.Store(false)
	hookThreadMu.Lock()
	tid := hookThreadID
	done := hookDone
	hookThreadMu.Unlock()
	if tid == 0 || done == nil {
		return true
	}
	_, _, _ = procPostThread.Call(uintptr(tid), wmQuit, 0, 0)
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-done:
		return true
	case <-timer.C:
		return false
	}
}
