package main

import (
	"fmt"
	"runtime"
	"strings"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wsExLayered      = 0x00080000
	wsExTransparent  = 0x00000020
	wsExTopmost      = 0x00000008
	wsExToolwindow   = 0x00000080
	wsExNoactivate   = 0x08000000
	wsPopup          = 0x80000000
	swShowNoactivate = 4
	swHide           = 0
	wmPaint          = 0x000F
	wmTimer          = 0x0113
	wmNCHitTest      = 0x0084
	wmEraseBkgnd     = 0x0014
	wmDestroy        = 0x0002
	lwaColorkey      = 0x00000001
	smCxscreen       = 0
	smCyscreen       = 1
	fwBold           = 700
	taCenter         = 6
	bkTransparent    = 1
	gwlExStyle       = ^uintptr(19)
	htTransparent    = ^uintptr(0)
	overlayTimerID   = 1
	overlayPollMS    = 32
)

var (
	modKernel32     = windows.NewLazySystemDLL("kernel32.dll")
	modGdi32        = windows.NewLazySystemDLL("gdi32.dll")
	modDwmapi       = windows.NewLazySystemDLL("dwmapi.dll")
	procRegisterCls = modUser32.NewProc("RegisterClassExW")
	procCreateWin   = modUser32.NewProc("CreateWindowExW")
	procGetModule   = modKernel32.NewProc("GetModuleHandleW")
	procShowWin     = modUser32.NewProc("ShowWindow")
	procSetLayered  = modUser32.NewProc("SetLayeredWindowAttributes")
	procSetPos      = modUser32.NewProc("SetWindowPos")
	procGetRect     = modUser32.NewProc("GetWindowRect")
	procGetClient   = modUser32.NewProc("GetClientRect")
	procBeginPaint  = modUser32.NewProc("BeginPaint")
	procEndPaint    = modUser32.NewProc("EndPaint")
	procInvalidate  = modUser32.NewProc("InvalidateRect")
	procUpdateWin   = modUser32.NewProc("UpdateWindow")
	procDefProc     = modUser32.NewProc("DefWindowProcW")
	procPostQuit    = modUser32.NewProc("PostQuitMessage")
	procGetMetric   = modUser32.NewProc("GetSystemMetrics")
	procEnumWins    = modUser32.NewProc("EnumWindows")
	procGetWinText  = modUser32.NewProc("GetWindowTextW")
	procGetFgWin    = modUser32.NewProc("GetForegroundWindow")
	procIsWindow    = modUser32.NewProc("IsWindow")
	procIsIconic    = modUser32.NewProc("IsIconic")
	procIsVisible   = modUser32.NewProc("IsWindowVisible")
	procSetTimer    = modUser32.NewProc("SetTimer")
	procKillTimer   = modUser32.NewProc("KillTimer")
	procGetLongPtr  = modUser32.NewProc("GetWindowLongPtrW")
	procDwmAttr     = modDwmapi.NewProc("DwmGetWindowAttribute")
	procCreatePen   = modGdi32.NewProc("CreatePen")
	procCreateBrush = modGdi32.NewProc("CreateSolidBrush")
	procSelectObj   = modGdi32.NewProc("SelectObject")
	procDeleteObj   = modGdi32.NewProc("DeleteObject")
	procMoveTo      = modGdi32.NewProc("MoveToEx")
	procLineTo      = modGdi32.NewProc("LineTo")
	procFillRect    = modUser32.NewProc("FillRect")
	procCreateFont  = modGdi32.NewProc("CreateFontW")
	procSetTxtColor = modGdi32.NewProc("SetTextColor")
	procSetBkMode   = modGdi32.NewProc("SetBkMode")
	procSetAlign    = modGdi32.NewProc("SetTextAlign")
	procTextOut     = modGdi32.NewProc("TextOutW")
)

type wndClassEx struct {
	Size       uint32
	Style      uint32
	Proc       uintptr
	ClsExtra   int32
	WinExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type paintStruct struct {
	DC        uintptr
	Erase     int32
	Paint     [4]int32
	Restore   int32
	Introduce int32
	Reserved  [32]byte
}

type rect struct {
	Left, Top, Right, Bottom int32
}

func rgb(r, g, b uint32) uint32 { return r | (g << 8) | (b << 16) }

func overlayExStyle() uintptr {
	return uintptr(wsExLayered | wsExTransparent | wsExToolwindow | wsExNoactivate | wsExTopmost)
}

func hasTopmostStyle(exStyle uintptr) bool {
	return exStyle&wsExTopmost != 0
}

func readOverlayExStyle(hwnd uintptr) uintptr {
	exStyle, _, _ := procGetLongPtr.Call(hwnd, uintptr(gwlExStyle))
	return exStyle
}

func overlayPlacementFlags(geometryChanged bool) uintptr {
	if geometryChanged {
		return uintptr(swpNoactivate | swpShowwindow | swpNoCopyBits)
	}
	return uintptr(swpNoactivate | swpNoMove | swpNoSize | swpNoRedraw)
}

func placeOverlay(hwnd uintptr, rc rect, geometryChanged bool) (bool, error) {
	if rc.Right <= rc.Left || rc.Bottom <= rc.Top {
		return false, fmt.Errorf("invalid overlay rectangle")
	}
	x, y, width, height := uintptr(rc.Left), uintptr(rc.Top), uintptr(rc.Right-rc.Left), uintptr(rc.Bottom-rc.Top)
	if !geometryChanged {
		x, y, width, height = 0, 0, 0, 0
	}
	placed, _, err := procSetPos.Call(
		hwnd,
		topmostHwnd(),
		x,
		y,
		width,
		height,
		overlayPlacementFlags(geometryChanged),
	)
	if placed == 0 {
		_, _, _ = procShowWin.Call(hwnd, uintptr(swHide))
		return false, err
	}
	if !hasTopmostStyle(readOverlayExStyle(hwnd)) {
		_, _, _ = procShowWin.Call(hwnd, uintptr(swHide))
		return false, fmt.Errorf("topmost style missing after SetWindowPos")
	}
	return true, nil
}

var (
	overlayHwnd       atomic.Uintptr
	overlayDiagnostic atomic.Value
)

type overlayRuntimeState struct {
	mode        string
	targetHwnd  uintptr
	targetTitle string
	lastRect    rect
	lastCount   int
	visible     bool
}

// overlayRuntime is only read and written by the overlay window thread.
var overlayRuntime overlayRuntimeState

func init() {
	overlayDiagnostic.Store("overlay not started")
}

func overlayDiag() string {
	if value := overlayDiagnostic.Load(); value != nil {
		if text, ok := value.(string); ok {
			return text
		}
	}
	return ""
}

func overlayProc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	defer func() { _ = recover() }()
	if msg == wmPaint {
		var ps paintStruct
		r, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		hdc := r
		var rc rect
		_, _, _ = procGetClient.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
		w := rc.Right - rc.Left
		h := rc.Bottom - rc.Top
		bg, _, _ := procCreateBrush.Call(uintptr(rgb(0, 0, 0)))
		_, _, _ = procFillRect.Call(hdc, uintptr(unsafe.Pointer(&rc)), bg)
		_, _, _ = procDeleteObj.Call(bg)
		pen, _, _ := procCreatePen.Call(0, 26, uintptr(rgb(107, 79, 161)))
		oldPen, _, _ := procSelectObj.Call(hdc, pen)
		_, _, _ = procMoveTo.Call(hdc, 0, 0, 0)
		_, _, _ = procLineTo.Call(hdc, uintptr(w), uintptr(h))
		_, _, _ = procMoveTo.Call(hdc, uintptr(w), 0, 0)
		_, _, _ = procLineTo.Call(hdc, 0, uintptr(h))
		_, _, _ = procSelectObj.Call(hdc, oldPen)
		_, _, _ = procDeleteObj.Call(pen)
		count, _, _ := st.Snapshot()
		bw, bh := int32(340), int32(150)
		box := rect{Left: (w - bw) / 2, Top: (h - bh) / 2, Right: (w + bw) / 2, Bottom: (h + bh) / 2}
		dark, _, _ := procCreateBrush.Call(uintptr(rgb(17, 17, 17)))
		_, _, _ = procFillRect.Call(hdc, uintptr(unsafe.Pointer(&box)), dark)
		_, _, _ = procDeleteObj.Call(dark)
		fnt, _, _ := procCreateFont.Call(uintptr(0xFFFFFFB8), 0, 0, 0, uintptr(fwBold), 0, 0, 0, 0, 0, 0, 0, 0, 0)
		oldFont, _, _ := procSelectObj.Call(hdc, fnt)
		_, _, _ = procSetTxtColor.Call(hdc, uintptr(rgb(255, 255, 255)))
		_, _, _ = procSetBkMode.Call(hdc, uintptr(bkTransparent))
		_, _, _ = procSetAlign.Call(hdc, uintptr(taCenter))
		s := fmt.Sprint(count)
		p, _ := windows.UTF16PtrFromString(s)
		_, _, _ = procTextOut.Call(hdc, uintptr(w/2), uintptr((h-72)/2), uintptr(unsafe.Pointer(p)), uintptr(len(s)))
		_, _, _ = procSelectObj.Call(hdc, oldFont)
		_, _, _ = procDeleteObj.Call(fnt)
		_, _, _ = procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	}
	if msg == wmTimer && wp == overlayTimerID {
		refreshOverlay(hwnd)
		return 0
	}
	if msg == wmEraseBkgnd {
		return 1
	}
	if msg == wmNCHitTest {
		return htTransparent
	}
	if msg == wmDestroy {
		_, _, _ = procKillTimer.Call(hwnd, overlayTimerID)
		_, _, _ = procPostQuit.Call(0)
		return 0
	}
	r, _, _ := procDefProc.Call(hwnd, uintptr(msg), wp, lp)
	return r
}

func findTargetRect(want string) (rect, uintptr, bool) {
	if rc, h, ok := scanTarget(want, true); ok {
		return rc, h, true
	}
	return scanTarget(want, false)
}

func usableTargetRect(hwnd uintptr) (rect, bool) {
	if hwnd == 0 {
		return rect{}, false
	}
	exists, _, _ := procIsWindow.Call(hwnd)
	if exists == 0 {
		return rect{}, false
	}
	visible, _, _ := procIsVisible.Call(hwnd)
	minimized, _, _ := procIsIconic.Call(hwnd)
	if visible == 0 || minimized != 0 {
		return rect{}, false
	}
	rc := frameRect(hwnd)
	if rc.Right <= rc.Left || rc.Bottom <= rc.Top {
		return rect{}, false
	}
	return rc, true
}

func scanTarget(want string, exact bool) (rect, uintptr, bool) {
	var found rect
	var foundHwnd uintptr
	ok := false
	cb := windows.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		defer func() { _ = recover() }()
		buf := make([]uint16, 256)
		n, _, _ := procGetWinText.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), 256)
		if int(n) <= 0 {
			return 1
		}
		title := windows.UTF16ToString(buf[:n])
		if !windowTitleMatches(title, want, exact) {
			return 1
		}
		vis, _, _ := procIsVisible.Call(hwnd)
		if vis == 0 {
			return 1
		}
		ic, _, _ := procIsIconic.Call(hwnd)
		if ic != 0 {
			return 1
		}
		found = frameRect(hwnd)
		foundHwnd = hwnd
		ok = true
		return 0
	})
	_, _, _ = procEnumWins.Call(cb, 0)
	return found, foundHwnd, ok
}

func windowTitleMatches(title, want string, exact bool) bool {
	title = strings.TrimSpace(title)
	want = strings.TrimSpace(want)
	if want == "" {
		return false
	}
	if exact {
		return strings.EqualFold(title, want)
	}
	return strings.Contains(strings.ToLower(title), strings.ToLower(want))
}

func screenSize() (int32, int32) {
	w, _, _ := procGetMetric.Call(uintptr(smCxscreen))
	h, _, _ := procGetMetric.Call(uintptr(smCyscreen))
	return int32(w), int32(h)
}

func hideOverlay(hwnd uintptr) {
	if !overlayRuntime.visible {
		return
	}
	_, _, _ = procShowWin.Call(hwnd, uintptr(swHide))
	overlayRuntime.visible = false
}

func invalidateOverlay(hwnd uintptr) {
	_, _, _ = procInvalidate.Call(hwnd, 0, 1)
	_, _, _ = procUpdateWin.Call(hwnd)
}

func setOverlayDiag(message string) {
	if overlayDiag() == message {
		return
	}
	overlayDiagnostic.Store(message)
	protocolLog("debug", "overlay: "+message)
}

func refreshOverlay(hwnd uintptr) {
	count, locked, hidden := st.Snapshot()
	c := configSnapshot()
	if c.Mode != overlayRuntime.mode {
		overlayRuntime.mode = c.Mode
		overlayRuntime.targetHwnd = 0
		overlayRuntime.targetTitle = ""
		overlayRuntime.lastRect = rect{}
	}
	if !locked || hidden || c.Mode == "browser" {
		hideOverlay(hwnd)
		if hidden {
			setOverlayDiag("hidden by emergency")
		} else if locked {
			setOverlayDiag("browser mode")
		} else {
			setOverlayDiag("idle")
		}
		return
	}
	if c.Mode == "window" {
		if c.TargetTitle == "" {
			hideOverlay(hwnd)
			overlayRuntime.targetHwnd = 0
			overlayRuntime.targetTitle = ""
			setOverlayDiag("window mode missing target")
			return
		}
		if overlayRuntime.targetTitle != c.TargetTitle {
			overlayRuntime.targetHwnd = 0
			overlayRuntime.targetTitle = c.TargetTitle
			overlayRuntime.lastRect = rect{}
		}
		rc, ok := usableTargetRect(overlayRuntime.targetHwnd)
		if !ok {
			rc, overlayRuntime.targetHwnd, ok = findTargetRect(c.TargetTitle)
		}
		if !ok {
			hideOverlay(hwnd)
			setOverlayDiag("window target not found: " + c.TargetTitle)
			return
		}
		foreground, _, _ := procGetFgWin.Call()
		if foreground != overlayRuntime.targetHwnd {
			hideOverlay(hwnd)
			setOverlayDiag("window waiting for target foreground: " + c.TargetTitle)
			return
		}
		geometryChanged := !overlayRuntime.visible || rc != overlayRuntime.lastRect
		placed, err := placeOverlay(hwnd, rc, geometryChanged)
		if !placed {
			hideOverlay(hwnd)
			setOverlayDiag("window topmost failed: " + err.Error())
			return
		}
		if geometryChanged || count != overlayRuntime.lastCount {
			invalidateOverlay(hwnd)
		}
		overlayRuntime.visible = true
		overlayRuntime.lastRect = rc
		overlayRuntime.lastCount = count
		setOverlayDiag("window following foreground target on window thread: " + c.TargetTitle)
		return
	}
	if c.Mode != "fullscreen" {
		hideOverlay(hwnd)
		setOverlayDiag("unsupported overlay mode: " + c.Mode)
		return
	}
	overlayRuntime.targetHwnd = 0
	overlayRuntime.targetTitle = ""
	sw, sh := screenSize()
	rc := rect{Right: sw, Bottom: sh}
	geometryChanged := !overlayRuntime.visible || rc != overlayRuntime.lastRect
	placed, err := placeOverlay(hwnd, rc, geometryChanged)
	if !placed {
		hideOverlay(hwnd)
		setOverlayDiag("fullscreen topmost failed: " + err.Error())
		return
	}
	if geometryChanged || count != overlayRuntime.lastCount {
		invalidateOverlay(hwnd)
	}
	overlayRuntime.visible = true
	overlayRuntime.lastCount = count
	overlayRuntime.lastRect = rc
	setOverlayDiag("fullscreen topmost shown on window thread")
}

func overlayThread() {
	runtime.LockOSThread()
	setOverlayDiag("starting")
	instance, _, _ := procGetModule.Call(0)
	clsName, _ := windows.UTF16PtrFromString("LockChainOverlay")
	cls := wndClassEx{Proc: windows.NewCallback(overlayProc), Instance: instance, ClassName: clsName}
	cls.Size = uint32(unsafe.Sizeof(cls))
	if atom, _, err := procRegisterCls.Call(uintptr(unsafe.Pointer(&cls))); atom == 0 {
		setOverlayDiag("register class failed: " + err.Error())
		return
	}
	sw, sh := screenSize()
	hwnd, _, err := procCreateWin.Call(
		overlayExStyle(),
		uintptr(unsafe.Pointer(clsName)), 0, uintptr(wsPopup),
		0, 0, uintptr(sw), uintptr(sh), 0, 0, instance, 0)
	if hwnd == 0 {
		setOverlayDiag("create window failed: " + err.Error())
		return
	}
	overlayHwnd.Store(hwnd)
	if ok, _, err := procSetLayered.Call(hwnd, uintptr(rgb(0, 0, 0)), 255, uintptr(lwaColorkey)); ok == 0 {
		setOverlayDiag("layered attributes failed: " + err.Error())
		return
	}
	if timer, _, timerErr := procSetTimer.Call(hwnd, overlayTimerID, overlayPollMS, 0); timer == 0 {
		setOverlayDiag("overlay timer failed: " + timerErr.Error())
		return
	}
	setOverlayDiag("created hidden with topmost style")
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

type winItem struct {
	Title string `json:"title"`
	W     int32  `json:"w"`
	H     int32  `json:"h"`
}

func listWindows() []winItem {
	var out []winItem
	cb := windows.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		defer func() { _ = recover() }()
		vis, _, _ := procIsVisible.Call(hwnd)
		if vis == 0 {
			return 1
		}
		buf := make([]uint16, 256)
		n, _, _ := procGetWinText.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), 256)
		if int(n) <= 0 {
			return 1
		}
		title := windows.UTF16ToString(buf[:n])
		rc := frameRect(hwnd)
		if rc.Right-rc.Left <= 0 || rc.Bottom-rc.Top <= 0 {
			return 1
		}
		out = append(out, winItem{Title: title, W: rc.Right - rc.Left, H: rc.Bottom - rc.Top})
		if len(out) >= 200 {
			return 0
		}
		return 1
	})
	_, _, _ = procEnumWins.Call(cb, 0)
	return out
}

const dwmFrameBounds = 9
const swpNoactivate = 0x10
const swpShowwindow = 0x40
const swpNoMove = 0x0002
const swpNoSize = 0x0001
const swpNoRedraw = 0x0008
const swpNoCopyBits = 0x0100

func topmostHwnd() uintptr    { return ^uintptr(0) }
func hwndNotTopmost() uintptr { return ^uintptr(1) }

func frameRect(hwnd uintptr) rect {
	var rc rect
	r, _, _ := procDwmAttr.Call(hwnd, uintptr(dwmFrameBounds), uintptr(unsafe.Pointer(&rc)), 16)
	if int32(r) == 0 {
		return rc
	}
	_, _, _ = procGetRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	return rc
}
