package main

import (
	"runtime"
	"sync/atomic"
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
)

var (
	modUser32     = windows.NewLazySystemDLL("user32.dll")
	procSetHook   = modUser32.NewProc("SetWindowsHookExW")
	procUnhook    = modUser32.NewProc("UnhookWindowsHookEx")
	procCallNext  = modUser32.NewProc("CallNextHookEx")
	procGetMsg    = modUser32.NewProc("GetMessageW")
	procTranslate = modUser32.NewProc("TranslateMessage")
	procDispatch  = modUser32.NewProc("DispatchMessageW")
)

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

// Only fullscreen mode owns the mouse and keyboard. Window and browser modes
// keep observing the emergency key but otherwise pass input through.
var hookFullscreen atomic.Bool

// Low-level hooks run on one message-loop goroutine, so these repeat guards
// do not need a separate lock.
var (
	unlockHeld    bool
	emergencyHeld bool
	inputDiag     atomic.Value
)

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
		return keySwallow
	}
	if vk == unlock {
		if isDown && !*unlockHeld {
			*unlockHeld = true
			return keyUnlock
		}
		return keySwallow
	}
	if keyboardBlocked(vk, unlock, emergency, fullscreen) {
		return keySwallow
	}
	return keyPass
}

func kbProc(nCode int32, wParam uintptr, lParam unsafe.Pointer) uintptr {
	defer func() { _ = recover() }()
	if nCode < 0 || lParam == nil {
		return callNextHook(nCode, wParam, uintptr(lParam))
	}

	vk := (*kbdLL)(lParam).VkCode
	isKeyDown := wParam == wmKeydown || wParam == wmSyskeydown
	isKeyUp := wParam == wmKeyup || wParam == wmSyskeyup
	action := classifyKeyEvent(
		vk,
		isKeyDown,
		isKeyUp,
		hooksOn.Load(),
		hookFullscreen.Load(),
		vkUnlock.Load(),
		vkEmergency.Load(),
		&unlockHeld,
		&emergencyHeld,
	)
	switch action {
	case keyUnlock:
		if hookUnlock != nil {
			hookUnlock()
		}
		return 1
	case keyEmergency:
		if hookPanic != nil {
			hookPanic()
		}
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

func mouseProc(nCode int32, wParam, lParam uintptr) uintptr {
	defer func() { _ = recover() }()
	if nCode < 0 || !hooksOn.Load() || !hookFullscreen.Load() {
		return callNextHook(nCode, wParam, lParam)
	}
	return 1
}

// hookThread installs both LL hooks once and pumps messages forever.
// Never call SetWindowsHookEx repeatedly; toggle hooksOn instead.
func hookThread() {
	runtime.LockOSThread()
	kbCb := windows.NewCallback(kbProc)
	mCb := windows.NewCallback(mouseProc)
	keyboardHook, _, keyboardErr := procSetHook.Call(uintptr(whKeyboardLL), kbCb, 0, 0)
	mouseHook, _, mouseErr := procSetHook.Call(uintptr(whMouseLL), mCb, 0, 0)
	switch {
	case keyboardHook != 0 && mouseHook != 0:
		setInputDiag("keyboard and mouse hooks installed")
	case keyboardHook == 0:
		setInputDiag("keyboard hook install failed: " + keyboardErr.Error())
	case mouseHook == 0:
		setInputDiag("mouse hook install failed: " + mouseErr.Error())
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
