package main

import (
	"fmt"
	"math"
	"runtime"
	"sort"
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
	smXVirtual       = 76
	smYVirtual       = 77
	smCXVirtual      = 78
	smCYVirtual      = 79
	fwBold           = 700
	taCenter         = 6
	bkTransparent    = 1
	gwlExStyle       = ^uintptr(19)
	htTransparent    = ^uintptr(0)
	overlayTimerID   = 1
	overlayPollMS    = 32
	srcCopy          = 0x00CC0020
	// winTextBufSize covers long browser/document titles that the old
	// 256-character buffer truncated, which broke target matching.
	winTextBufSize = 1024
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
	procEnumMonitor = modUser32.NewProc("EnumDisplayMonitors")
	procMonitorInfo = modUser32.NewProc("GetMonitorInfoW")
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
	procCreateMemDC = modGdi32.NewProc("CreateCompatibleDC")
	procCreateBmp   = modGdi32.NewProc("CreateCompatibleBitmap")
	procDeleteDC    = modGdi32.NewProc("DeleteDC")
	procSelectObj   = modGdi32.NewProc("SelectObject")
	procDeleteObj   = modGdi32.NewProc("DeleteObject")
	procBitBlt      = modGdi32.NewProc("BitBlt")
	procMoveTo      = modGdi32.NewProc("MoveToEx")
	procLineTo      = modGdi32.NewProc("LineTo")
	procFillRect    = modUser32.NewProc("FillRect")
	procDestroyWin  = modUser32.NewProc("DestroyWindow")
	procCreateFont  = modGdi32.NewProc("CreateFontW")
	procSetTxtColor = modGdi32.NewProc("SetTextColor")
	procSetBkMode   = modGdi32.NewProc("SetBkMode")
	procSetAlign    = modGdi32.NewProc("SetTextAlign")
	procTextOut     = modGdi32.NewProc("TextOutW")
	procPolygon     = modGdi32.NewProc("Polygon")
	procEllipse     = modGdi32.NewProc("Ellipse")
)

// overlayReady carries the overlay thread's initialization result to main so
// a failed window/layered/timer setup blocks the ready signal.
var overlayReady = make(chan error, 1)

// overlayProcCallback keeps the window procedure stub alive for the process
// lifetime. Dropping the NewCallback reference would let the GC reclaim it.
var overlayProcCallback uintptr

// monitorEnumCallback is allocated once. Creating a new Win32 callback on
// every overlay refresh would leak callback stubs while monitors are polled.
var (
	monitorEnumCallback = windows.NewCallback(enumMonitorProc)
	monitorScanRects    []rect
)

func signalOverlayReady(err error) {
	select {
	case overlayReady <- err:
	default:
	}
}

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

type winPoint struct {
	X, Y int32
}

type monitorInfo struct {
	Size    uint32
	Monitor rect
	Work    rect
	Flags   uint32
}

func rgb(r, g, b uint32) uint32 { return r | (g << 8) | (b << 16) }

// overlayTransparentKey is the chroma color punched through by
// SetLayeredWindowAttributes. It is magenta rather than black so that real
// black pixels (chain shading, text shadows, counter details) stay opaque
// and only the intentionally cleared background becomes transparent.
func overlayTransparentKey() uint32 { return rgb(255, 0, 255) }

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
	lastCount   int
}

// overlayRuntime is only read and written by the overlay window thread.
var overlayRuntime overlayRuntimeState

type overlayWindow struct {
	hwnd    uintptr
	rect    rect
	visible bool
}

// overlayWindows and the class/instance handles are touched only by the
// overlay message thread.
var (
	overlayWindows   []overlayWindow
	overlayInstance  uintptr
	overlayClassName *uint16
)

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

		paintDC := hdc
		var memDC, bitmap, oldBitmap uintptr
		if w > 0 && h > 0 {
			memDC, _, _ = procCreateMemDC.Call(hdc)
			if memDC != 0 {
				bitmap, _, _ = procCreateBmp.Call(hdc, uintptr(w), uintptr(h))
				if bitmap != 0 {
					oldBitmap, _, _ = procSelectObj.Call(memDC, bitmap)
					if oldBitmap != 0 {
						paintDC = memDC
					}
				}
			}
		}

		bg, _, _ := procCreateBrush.Call(uintptr(overlayTransparentKey()))
		_, _, _ = procFillRect.Call(paintDC, uintptr(unsafe.Pointer(&rc)), bg)
		_, _, _ = procDeleteObj.Call(bg)
		count, _, _ := st.Snapshot()
		drawOverlayScene(paintDC, w, h, int32(count))
		if paintDC != hdc {
			_, _, _ = procBitBlt.Call(hdc, 0, 0, uintptr(w), uintptr(h), paintDC, 0, 0, srcCopy)
			_, _, _ = procSelectObj.Call(memDC, oldBitmap)
		}
		if bitmap != 0 {
			_, _, _ = procDeleteObj.Call(bitmap)
		}
		if memDC != 0 {
			_, _, _ = procDeleteDC.Call(memDC)
		}
		_, _, _ = procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	}
	if msg == wmTimer && wp == overlayTimerID {
		refreshOverlay()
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
		if hwnd == overlayHwnd.Load() {
			_, _, _ = procPostQuit.Call(0)
		}
		return 0
	}
	r, _, _ := procDefProc.Call(hwnd, uintptr(msg), wp, lp)
	return r
}

func drawOverlayScene(hdc uintptr, width, height, count int32) {
	if !drawRasterOverlay(hdc, width, height) {
		drawMetalChains(hdc, width, height)
	}
	drawCounterPlate(hdc, width, height, count)
}

func drawMetalChains(hdc uintptr, width, height int32) {
	base := minInt32(width, height)
	thickness := clampInt32(base/13, 42, 76)
	overscan := maxInt32(84, thickness*2)
	drawMetalChain(hdc, -overscan, -overscan, width+overscan, height+overscan, thickness, 0)
	drawMetalChain(hdc, width+overscan, -overscan, -overscan, height+overscan, thickness, 1)
}

func drawMetalChain(hdc uintptr, x1, y1, x2, y2, thickness int32, phase int) {
	dx := float64(x2 - x1)
	dy := float64(y2 - y1)
	length := math.Hypot(dx, dy)
	if length == 0 {
		return
	}
	ux := dx / length
	uy := dy / length
	angle := math.Atan2(dy, dx)
	step := float64(maxInt32(66, thickness*3/2))
	for distance, index := step*0.4, phase; distance < length-step*0.2; distance, index = distance+step, index+1 {
		cx := float64(x1) + ux*distance
		cy := float64(y1) + uy*distance
		linkLength := int32(step * 1.18)
		linkWidth := thickness
		if index%2 == 1 {
			linkLength = int32(step * 0.66)
			linkWidth = thickness * 5 / 4
		}
		drawMetalLink(hdc, int32(cx), int32(cy), linkLength, linkWidth, angle, index)
	}
}

func drawMetalLink(hdc uintptr, cx, cy, length, width int32, angle float64, index int) {
	shadow := capsulePoints(cx+4, cy+5, length+4, width+4, angle)
	fillPolygon(hdc, shadow, rgb(2, 3, 6))
	outer := capsulePoints(cx, cy, length, width, angle)
	fillPolygon(hdc, outer, rgb(81, 89, 104))

	ring := maxInt32(7, width/6)
	inner := capsulePoints(cx, cy, maxInt32(12, length-ring*2), maxInt32(10, width-ring*2), angle)
	fillPolygon(hdc, inner, overlayTransparentKey())

	highlight := rgb(177, 185, 199)
	if index%3 == 1 {
		highlight = rgb(103, 151, 171)
	}
	offset := float64(width) * 0.27
	half := float64(maxInt32(14, length/3))
	ux, uy := math.Cos(angle), math.Sin(angle)
	px, py := -uy, ux
	drawOverlayLine(
		hdc,
		int32(float64(cx)-ux*half-px*offset),
		int32(float64(cy)-uy*half-py*offset),
		int32(float64(cx)+ux*half-px*offset),
		int32(float64(cy)+uy*half-py*offset),
		2,
		highlight,
	)
}

func capsulePoints(cx, cy, length, width int32, angle float64) []winPoint {
	radius := float64(width) / 2
	straight := math.Max(0, float64(length)-radius*2)
	half := straight / 2
	ux, uy := math.Cos(angle), math.Sin(angle)
	points := make([]winPoint, 0, 24)
	for i := 0; i <= 11; i++ {
		a := -math.Pi/2 + math.Pi*float64(i)/11
		x := float64(cx) + ux*half + math.Cos(a)*radius*ux - math.Sin(a)*radius*uy
		y := float64(cy) + uy*half + math.Cos(a)*radius*uy + math.Sin(a)*radius*ux
		points = append(points, winPoint{X: int32(x), Y: int32(y)})
	}
	for i := 0; i <= 11; i++ {
		a := math.Pi/2 + math.Pi*float64(i)/11
		x := float64(cx) - ux*half + math.Cos(a)*radius*ux - math.Sin(a)*radius*uy
		y := float64(cy) - uy*half + math.Cos(a)*radius*uy + math.Sin(a)*radius*ux
		points = append(points, winPoint{X: int32(x), Y: int32(y)})
	}
	return points
}

func fillPolygon(hdc uintptr, points []winPoint, color uint32) {
	if len(points) < 3 {
		return
	}
	brush, _, _ := procCreateBrush.Call(uintptr(color))
	pen, _, _ := procCreatePen.Call(0, 1, uintptr(color))
	oldBrush, _, _ := procSelectObj.Call(hdc, brush)
	oldPen, _, _ := procSelectObj.Call(hdc, pen)
	_, _, _ = procPolygon.Call(hdc, uintptr(unsafe.Pointer(&points[0])), uintptr(len(points)))
	_, _, _ = procSelectObj.Call(hdc, oldBrush)
	_, _, _ = procSelectObj.Call(hdc, oldPen)
	_, _, _ = procDeleteObj.Call(brush)
	_, _, _ = procDeleteObj.Call(pen)
}

func drawOverlayLine(hdc uintptr, x1, y1, x2, y2, width int32, color uint32) {
	if width < 1 {
		width = 1
	}
	pen, _, _ := procCreatePen.Call(0, uintptr(width), uintptr(color))
	if pen == 0 {
		return
	}
	oldPen, _, _ := procSelectObj.Call(hdc, pen)
	_, _, _ = procMoveTo.Call(hdc, uintptr(x1), uintptr(y1), 0)
	_, _, _ = procLineTo.Call(hdc, uintptr(x2), uintptr(y2))
	_, _, _ = procSelectObj.Call(hdc, oldPen)
	_, _, _ = procDeleteObj.Call(pen)
}

func drawCounterPlate(hdc uintptr, width, height, count int32) {
	panel := counterPlateRect(width, height)
	inner := insetRect(panel, 9)
	if !drawRasterCounterPlate(hdc, panel) {
		shadow := offsetRect(panel, 9, 11)
		fillChamfer(hdc, shadow, rgb(2, 3, 5))
		fillChamfer(hdc, panel, rgb(5, 7, 11))
		fillChamfer(hdc, insetRect(panel, 2), rgb(91, 98, 112))
		fillChamfer(hdc, insetRect(panel, 4), rgb(25, 29, 37))
		fillChamfer(hdc, inner, rgb(12, 16, 23))
		deep := insetRect(inner, 4)
		fillChamfer(hdc, deep, rgb(15, 20, 29))

		for y := deep.Top + 10; y < deep.Bottom-10; y += 7 {
			drawOverlayLine(hdc, deep.Left+14, y, deep.Right-14, y, 1, rgb(20, 27, 37))
		}

		drawOverlayLine(hdc, inner.Left+30, inner.Top+32, inner.Right-30, inner.Top+32, 1, rgb(71, 91, 107))
		drawOverlayLine(hdc, inner.Left+30, inner.Bottom-30, inner.Right-30, inner.Bottom-30, 1, rgb(45, 56, 68))

		barWidth := maxInt32(34, (panel.Right-panel.Left)/8)
		fillOverlayRect(hdc, rect{Left: inner.Left + 18, Top: inner.Top + 10, Right: inner.Left + 18 + barWidth, Bottom: inner.Top + 13}, rgb(202, 151, 63))
		fillOverlayRect(hdc, rect{Left: inner.Right - 18 - barWidth, Top: inner.Bottom - 13, Right: inner.Right - 18, Bottom: inner.Bottom - 10}, rgb(66, 133, 154))
		drawMetalRivet(hdc, inner.Left+18, inner.Top+18, 5)
		drawMetalRivet(hdc, inner.Right-18, inner.Top+18, 5)
		drawMetalRivet(hdc, inner.Left+18, inner.Bottom-18, 5)
		drawMetalRivet(hdc, inner.Right-18, inner.Bottom-18, 5)
		fillOverlayEllipse(hdc, inner.Left+31, inner.Top+19, 4, rgb(242, 185, 72))
	}

	smallFont := createOverlayFont(maxInt32(14, minInt32(20, height/48)), 600, "Bahnschrift SemiBold")
	labelColor := uint32(rgb(165, 180, 195))
	drawOverlayText(hdc, "LOCK CHAIN  /  COUNTER", panel.Left+(panel.Right-panel.Left)/2, panel.Top+46, smallFont, labelColor)

	countText := fmt.Sprint(count)
	numberHeight := int32((panel.Bottom - panel.Top) * 45 / 100)
	if len(countText) > 4 {
		numberHeight = numberHeight * 4 / int32(len(countText))
	}
	numberHeight = clampInt32(numberHeight, 48, 104)
	numberFont := createOverlayFont(numberHeight, fwBold, "Bahnschrift SemiBold")
	numberY := panel.Top + (panel.Bottom-panel.Top)/2 - numberHeight/2 + 8
	drawOverlayText(hdc, countText, panel.Left+(panel.Right-panel.Left)/2+3, numberY+3, numberFont, rgb(0, 0, 0))
	drawOverlayText(hdc, countText, panel.Left+(panel.Right-panel.Left)/2, numberY, numberFont, rgb(246, 250, 255))

	metaHeight := maxInt32(13, minInt32(18, height/54))
	metaFont := createOverlayFont(metaHeight, 500, "Bahnschrift")
	drawOverlayText(hdc, "REMAINING LINKS", panel.Left+(panel.Right-panel.Left)/2, panel.Bottom-53, metaFont, rgb(164, 184, 209))

	for _, font := range []uintptr{smallFont, numberFont, metaFont} {
		if font != 0 {
			_, _, _ = procDeleteObj.Call(font)
		}
	}
}

func counterPlateRect(width, height int32) rect {
	maxWidth := maxInt32(64, width-24)
	maxHeight := maxInt32(64, height-20)
	panelWidth := clampInt32(width*36/100, 340, 520)
	panelHeight := clampInt32(height*23/100, 172, 232)
	panelWidth = minInt32(panelWidth, maxWidth)
	panelHeight = minInt32(panelHeight, maxHeight)
	return rect{
		Left:   (width - panelWidth) / 2,
		Top:    (height - panelHeight) / 2,
		Right:  (width + panelWidth) / 2,
		Bottom: (height + panelHeight) / 2,
	}
}

func fillChamfer(hdc uintptr, rc rect, color uint32) {
	cut := minInt32(24, maxInt32(12, (rc.Bottom-rc.Top)/7))
	points := []winPoint{
		{X: rc.Left + cut, Y: rc.Top},
		{X: rc.Right - cut, Y: rc.Top},
		{X: rc.Right, Y: rc.Top + cut},
		{X: rc.Right, Y: rc.Bottom - cut},
		{X: rc.Right - cut, Y: rc.Bottom},
		{X: rc.Left + cut, Y: rc.Bottom},
		{X: rc.Left, Y: rc.Bottom - cut},
		{X: rc.Left, Y: rc.Top + cut},
	}
	brush, _, _ := procCreateBrush.Call(uintptr(color))
	pen, _, _ := procCreatePen.Call(0, 1, uintptr(color))
	oldBrush, _, _ := procSelectObj.Call(hdc, brush)
	oldPen, _, _ := procSelectObj.Call(hdc, pen)
	_, _, _ = procPolygon.Call(hdc, uintptr(unsafe.Pointer(&points[0])), uintptr(len(points)))
	_, _, _ = procSelectObj.Call(hdc, oldBrush)
	_, _, _ = procSelectObj.Call(hdc, oldPen)
	_, _, _ = procDeleteObj.Call(brush)
	_, _, _ = procDeleteObj.Call(pen)
}

func fillOverlayRect(hdc uintptr, rc rect, color uint32) {
	brush, _, _ := procCreateBrush.Call(uintptr(color))
	if brush == 0 {
		return
	}
	_, _, _ = procFillRect.Call(hdc, uintptr(unsafe.Pointer(&rc)), brush)
	_, _, _ = procDeleteObj.Call(brush)
}

func fillOverlayEllipse(hdc uintptr, x, y, radius int32, color uint32) {
	brush, _, _ := procCreateBrush.Call(uintptr(color))
	pen, _, _ := procCreatePen.Call(0, 1, uintptr(color))
	oldBrush, _, _ := procSelectObj.Call(hdc, brush)
	oldPen, _, _ := procSelectObj.Call(hdc, pen)
	_, _, _ = procEllipse.Call(hdc, uintptr(x-radius), uintptr(y-radius), uintptr(x+radius), uintptr(y+radius))
	_, _, _ = procSelectObj.Call(hdc, oldBrush)
	_, _, _ = procSelectObj.Call(hdc, oldPen)
	_, _, _ = procDeleteObj.Call(brush)
	_, _, _ = procDeleteObj.Call(pen)
}

func drawMetalRivet(hdc uintptr, x, y, radius int32) {
	fillOverlayEllipse(hdc, x, y, radius+1, rgb(2, 3, 5))
	fillOverlayEllipse(hdc, x, y, radius, rgb(91, 98, 112))
	fillOverlayEllipse(hdc, x-1, y-1, maxInt32(1, radius-2), rgb(156, 163, 176))
}

func drawCornerBrackets(hdc uintptr, rc rect) {
	length := maxInt32(18, (rc.Right-rc.Left)/12)
	color := uint32(rgb(84, 226, 252))
	drawOverlayLine(hdc, rc.Left+8, rc.Top+16, rc.Left+8+length, rc.Top+16, 2, color)
	drawOverlayLine(hdc, rc.Left+8, rc.Top+16, rc.Left+8, rc.Top+16+length, 2, color)
	drawOverlayLine(hdc, rc.Right-8, rc.Top+16, rc.Right-8-length, rc.Top+16, 2, color)
	drawOverlayLine(hdc, rc.Right-8, rc.Top+16, rc.Right-8, rc.Top+16-length, 2, color)
	drawOverlayLine(hdc, rc.Left+8, rc.Bottom-16, rc.Left+8+length, rc.Bottom-16, 2, color)
	drawOverlayLine(hdc, rc.Left+8, rc.Bottom-16, rc.Left+8, rc.Bottom-16-length, 2, color)
	drawOverlayLine(hdc, rc.Right-8, rc.Bottom-16, rc.Right-8-length, rc.Bottom-16, 2, color)
	drawOverlayLine(hdc, rc.Right-8, rc.Bottom-16, rc.Right-8, rc.Bottom-16-length, 2, color)
}

func createOverlayFont(height, weight int32, face string) uintptr {
	facePtr, _ := windows.UTF16PtrFromString(face)
	font, _, _ := procCreateFont.Call(
		uintptr(uint32(-height)),
		0,
		0,
		0,
		uintptr(weight),
		0,
		0,
		0,
		0,
		0,
		0,
		0,
		0,
		uintptr(unsafe.Pointer(facePtr)),
	)
	return font
}

func drawOverlayText(hdc uintptr, text string, x, y int32, font uintptr, color uint32) {
	if text == "" || font == 0 {
		return
	}
	oldFont, _, _ := procSelectObj.Call(hdc, font)
	_, _, _ = procSetTxtColor.Call(hdc, uintptr(color))
	_, _, _ = procSetBkMode.Call(hdc, uintptr(bkTransparent))
	_, _, _ = procSetAlign.Call(hdc, uintptr(taCenter))
	textPtr, _ := windows.UTF16PtrFromString(text)
	encoded, _ := windows.UTF16FromString(text)
	characters := len(encoded) - 1
	_, _, _ = procTextOut.Call(hdc, uintptr(x), uintptr(y), uintptr(unsafe.Pointer(textPtr)), uintptr(characters))
	_, _, _ = procSelectObj.Call(hdc, oldFont)
}

func insetRect(rc rect, amount int32) rect {
	return rect{Left: rc.Left + amount, Top: rc.Top + amount, Right: rc.Right - amount, Bottom: rc.Bottom - amount}
}

func offsetRect(rc rect, x, y int32) rect {
	return rect{Left: rc.Left + x, Top: rc.Top + y, Right: rc.Right + x, Bottom: rc.Bottom + y}
}

func minInt32(a, b int32) int32 {
	if a < b {
		return a
	}
	return b
}

func maxInt32(a, b int32) int32 {
	if a > b {
		return a
	}
	return b
}

func clampInt32(value, minimum, maximum int32) int32 {
	if value < minimum {
		return minimum
	}
	if value > maximum {
		return maximum
	}
	return value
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

// isForegroundTarget reports whether the foreground window is the target
// itself or one of its child windows (same-process popups, embedded browser
// surfaces, host-owned dialogs). Child windows previously counted as "not
// the target", which hid the overlay even though the user was looking at the
// right application.
func isForegroundTarget(foreground, target uintptr) bool {
	if foreground == 0 || target == 0 {
		return false
	}
	defer func() { _ = recover() }()
	if foreground == target {
		return true
	}
	if isChild, _, _ := procIsChild.Call(target, foreground); isChild != 0 {
		return true
	}
	rootFg, _, _ := procGetAncestor.Call(foreground, uintptr(gaRoot))
	rootTarget, _, _ := procGetAncestor.Call(target, uintptr(gaRoot))
	return rootFg != 0 && rootFg == rootTarget
}

func scanTarget(want string, exact bool) (rect, uintptr, bool) {
	type candidate struct {
		rc   rect
		hwnd uintptr
	}
	var matches []candidate
	cb := windows.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		defer func() { _ = recover() }()
		buf := make([]uint16, winTextBufSize)
		n, _, _ := procGetWinText.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(winTextBufSize))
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
		rc := frameRect(hwnd)
		if rc.Right <= rc.Left || rc.Bottom <= rc.Top {
			return 1
		}
		// EnumWindows walks topmost-first, so the first collected match is
		// the visible topmost candidate; collecting instead of stopping
		// keeps the choice stable across repeated scans.
		matches = append(matches, candidate{rc: rc, hwnd: hwnd})
		return 1
	})
	_, _, _ = procEnumWins.Call(cb, 0)
	if len(matches) == 0 {
		return rect{}, 0, false
	}
	return matches[0].rc, matches[0].hwnd, true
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

// virtualScreenRect covers every monitor in a multi-screen setup. The old
// primary-only rectangle left fullscreen games on secondary monitors locked
// with no visible overlay.
func virtualScreenRect() rect {
	x, _, _ := procGetMetric.Call(uintptr(smXVirtual))
	y, _, _ := procGetMetric.Call(uintptr(smYVirtual))
	w, _, _ := procGetMetric.Call(uintptr(smCXVirtual))
	h, _, _ := procGetMetric.Call(uintptr(smCYVirtual))
	left, top, width, height := int32(x), int32(y), int32(w), int32(h)
	if width <= 0 || height <= 0 {
		sw, sh := screenSize()
		return rect{Right: sw, Bottom: sh}
	}
	return rect{Left: left, Top: top, Right: left + width, Bottom: top + height}
}

func enumMonitorProc(hmonitor, _ uintptr, _ uintptr, _ uintptr) uintptr {
	defer func() { _ = recover() }()
	var info monitorInfo
	info.Size = uint32(unsafe.Sizeof(info))
	ok, _, _ := procMonitorInfo.Call(hmonitor, uintptr(unsafe.Pointer(&info)))
	if ok != 0 && info.Monitor.Right > info.Monitor.Left && info.Monitor.Bottom > info.Monitor.Top {
		monitorScanRects = append(monitorScanRects, info.Monitor)
	}
	return 1
}

func sortMonitorRects(rects []rect) []rect {
	out := append([]rect(nil), rects...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Top != out[j].Top {
			return out[i].Top < out[j].Top
		}
		return out[i].Left < out[j].Left
	})
	return out
}

// monitorRects returns one independent physical display rectangle per monitor.
// Windows coordinates may be negative when a display is positioned left of or
// above the primary display.
func monitorRects() []rect {
	monitorScanRects = nil
	_, _, _ = procEnumMonitor.Call(0, 0, monitorEnumCallback, 0)
	if len(monitorScanRects) == 0 {
		return []rect{virtualScreenRect()}
	}
	return sortMonitorRects(monitorScanRects)
}

func overlayDirtyRect(width, height int32, full bool) (rect, bool) {
	if full {
		return rect{}, true
	}
	panel := counterPlateRect(width, height)
	pad := int32(28)
	panel.Left = maxInt32(0, panel.Left-pad)
	panel.Top = maxInt32(0, panel.Top-pad)
	panel.Right = minInt32(width, panel.Right+pad)
	panel.Bottom = minInt32(height, panel.Bottom+pad)
	return panel, false
}

func invalidateOverlay(hwnd uintptr, full bool) {
	var invalidRect uintptr
	var client rect
	_, _, _ = procGetClient.Call(hwnd, uintptr(unsafe.Pointer(&client)))
	dirty, wholeWindow := overlayDirtyRect(client.Right-client.Left, client.Bottom-client.Top, full)
	if !wholeWindow {
		invalidRect = uintptr(unsafe.Pointer(&dirty))
	}
	_, _, _ = procInvalidate.Call(hwnd, invalidRect, 0)
	_, _, _ = procUpdateWin.Call(hwnd)
}

func setOverlayDiag(message string) {
	if overlayDiag() == message {
		return
	}
	overlayDiagnostic.Store(message)
	protocolLog("debug", "overlay: "+message)
}

func hideOverlayWindow(window *overlayWindow) {
	if window == nil {
		return
	}
	if window.visible {
		_, _, _ = procShowWin.Call(window.hwnd, uintptr(swHide))
		window.visible = false
	}
}

func hideAllOverlays() {
	hookTargetHwnd.Store(0)
	for index := range overlayWindows {
		hideOverlayWindow(&overlayWindows[index])
	}
}

func createOverlayWindow(area rect) (uintptr, error) {
	if overlayInstance == 0 || overlayClassName == nil {
		return 0, fmt.Errorf("overlay window class is not ready")
	}
	hwnd, _, callErr := procCreateWin.Call(
		overlayExStyle(),
		uintptr(unsafe.Pointer(overlayClassName)), 0, uintptr(wsPopup),
		uintptr(area.Left), uintptr(area.Top),
		uintptr(area.Right-area.Left), uintptr(area.Bottom-area.Top),
		0, 0, overlayInstance, 0)
	if hwnd == 0 {
		return 0, fmt.Errorf("create overlay window: %w", callErr)
	}
	if ok, _, err := procSetLayered.Call(hwnd, uintptr(overlayTransparentKey()), 255, uintptr(lwaColorkey)); ok == 0 {
		_, _, _ = procDestroyWin.Call(hwnd)
		return 0, fmt.Errorf("layered attributes: %w", err)
	}
	return hwnd, nil
}

// syncOverlayWindows keeps exactly one overlay HWND per monitor. Existing
// windows are reused by sorted monitor position; extra windows are destroyed
// when a display is removed and new windows are created when one is added.
func syncOverlayWindows(monitors []rect) error {
	if len(monitors) == 0 {
		hideAllOverlays()
		return fmt.Errorf("no display monitors found")
	}
	for index := 0; index < len(overlayWindows) && index < len(monitors); index++ {
		exists, _, _ := procIsWindow.Call(overlayWindows[index].hwnd)
		if exists != 0 {
			continue
		}
		hwnd, err := createOverlayWindow(monitors[index])
		if err != nil {
			return err
		}
		overlayWindows[index] = overlayWindow{hwnd: hwnd, rect: monitors[index]}
	}
	for len(overlayWindows) < len(monitors) {
		area := monitors[len(overlayWindows)]
		hwnd, err := createOverlayWindow(area)
		if err != nil {
			return err
		}
		overlayWindows = append(overlayWindows, overlayWindow{hwnd: hwnd, rect: area})
	}
	for len(overlayWindows) > len(monitors) {
		index := len(overlayWindows) - 1
		window := overlayWindows[index]
		hideOverlayWindow(&window)
		_, _, _ = procDestroyWin.Call(window.hwnd)
		overlayWindows = overlayWindows[:index]
	}
	return nil
}

func refreshWindowOverlay(count int, c pluginConfig) {
	if len(overlayWindows) == 0 {
		if err := syncOverlayWindows(monitorRects()); err != nil {
			hideAllOverlays()
			setOverlayDiag("window overlay unavailable: " + err.Error())
			return
		}
	}
	window := &overlayWindows[0]
	for index := 1; index < len(overlayWindows); index++ {
		hideOverlayWindow(&overlayWindows[index])
	}
	if c.TargetTitle == "" {
		hideOverlayWindow(window)
		overlayRuntime.targetHwnd = 0
		overlayRuntime.targetTitle = ""
		setOverlayDiag("window mode missing target")
		return
	}
	if overlayRuntime.targetTitle != c.TargetTitle {
		overlayRuntime.targetHwnd = 0
		overlayRuntime.targetTitle = c.TargetTitle
		hideOverlayWindow(window)
	}
	rc, ok := usableTargetRect(overlayRuntime.targetHwnd)
	if !ok {
		rc, overlayRuntime.targetHwnd, ok = findTargetRect(c.TargetTitle)
	}
	if !ok {
		hideOverlayWindow(window)
		setOverlayDiag("window target not found: " + c.TargetTitle)
		return
	}
	hookTargetHwnd.Store(overlayRuntime.targetHwnd)
	foreground, _, _ := procGetFgWin.Call()
	if !isForegroundTarget(foreground, overlayRuntime.targetHwnd) {
		hideOverlayWindow(window)
		setOverlayDiag("window waiting for target foreground: " + c.TargetTitle)
		return
	}
	geometryChanged := !window.visible || rc != window.rect
	placed, err := placeOverlay(window.hwnd, rc, geometryChanged)
	if !placed {
		hideOverlayWindow(window)
		setOverlayDiag("window topmost failed: " + err.Error())
		return
	}
	if geometryChanged {
		invalidateOverlay(window.hwnd, true)
	} else if count != overlayRuntime.lastCount {
		invalidateOverlay(window.hwnd, false)
	}
	window.visible = true
	window.rect = rc
	overlayRuntime.lastCount = count
	setOverlayDiag("window following foreground target on window thread: " + c.TargetTitle)
}

func refreshFullscreenOverlays(count int) {
	monitors := monitorRects()
	if err := syncOverlayWindows(monitors); err != nil {
		hideAllOverlays()
		setOverlayDiag("fullscreen overlay unavailable: " + err.Error())
		return
	}
	overlayRuntime.targetHwnd = 0
	overlayRuntime.targetTitle = ""
	hookTargetHwnd.Store(0)
	shown := 0
	var firstErr error
	for index := range overlayWindows {
		window := &overlayWindows[index]
		rc := monitors[index]
		geometryChanged := !window.visible || rc != window.rect
		placed, err := placeOverlay(window.hwnd, rc, geometryChanged)
		if !placed {
			hideOverlayWindow(window)
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if geometryChanged {
			invalidateOverlay(window.hwnd, true)
		} else if count != overlayRuntime.lastCount {
			invalidateOverlay(window.hwnd, false)
		}
		window.visible = true
		window.rect = rc
		shown++
	}
	overlayRuntime.lastCount = count
	if shown == 0 {
		if firstErr == nil {
			firstErr = fmt.Errorf("no overlay window could be shown")
		}
		setOverlayDiag("fullscreen topmost failed: " + firstErr.Error())
		return
	}
	if shown < len(monitors) {
		setOverlayDiag(fmt.Sprintf("fullscreen topmost shown on %d/%d independent displays", shown, len(monitors)))
		return
	}
	setOverlayDiag(fmt.Sprintf("fullscreen topmost shown on %d independent displays", shown))
}

func refreshOverlay() {
	count, locked, hidden := st.Snapshot()
	c := configSnapshot()
	if c.Mode != overlayRuntime.mode {
		overlayRuntime.mode = c.Mode
		overlayRuntime.targetHwnd = 0
		overlayRuntime.targetTitle = ""
		overlayRuntime.lastCount = -1
		hookTargetHwnd.Store(0)
	}
	if !locked || hidden || c.Mode == "browser" {
		hideAllOverlays()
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
		refreshWindowOverlay(count, c)
		return
	}
	if c.Mode != "fullscreen" {
		hideAllOverlays()
		setOverlayDiag("unsupported overlay mode: " + c.Mode)
		return
	}
	refreshFullscreenOverlays(count)
}

func overlayThread() {
	runtime.LockOSThread()
	setOverlayDiag("starting")
	instance, _, _ := procGetModule.Call(0)
	clsName, _ := windows.UTF16PtrFromString("SrelmChainOverlay")
	overlayInstance = instance
	overlayClassName = clsName
	overlayProcCallback = windows.NewCallback(overlayProc)
	cls := wndClassEx{Proc: overlayProcCallback, Instance: instance, ClassName: clsName}
	cls.Size = uint32(unsafe.Sizeof(cls))
	if atom, _, err := procRegisterCls.Call(uintptr(unsafe.Pointer(&cls))); atom == 0 {
		setOverlayDiag("register class failed: " + err.Error())
		signalOverlayReady(fmt.Errorf("register class: %w", err))
		return
	}
	hwnd, _, err := procCreateWin.Call(
		uintptr(wsExToolwindow|wsExNoactivate),
		uintptr(unsafe.Pointer(clsName)), 0, uintptr(wsPopup),
		0, 0, 1, 1,
		0, 0, instance, 0)
	if hwnd == 0 {
		setOverlayDiag("create controller window failed: " + err.Error())
		signalOverlayReady(fmt.Errorf("create controller window: %w", err))
		return
	}
	overlayHwnd.Store(hwnd)
	if timer, _, timerErr := procSetTimer.Call(hwnd, overlayTimerID, overlayPollMS, 0); timer == 0 {
		setOverlayDiag("overlay timer failed: " + timerErr.Error())
		_, _, _ = procDestroyWin.Call(hwnd)
		signalOverlayReady(fmt.Errorf("overlay timer: %w", timerErr))
		return
	}
	monitors := monitorRects()
	if err := syncOverlayWindows(monitors); err != nil {
		setOverlayDiag("create monitor overlays failed: " + err.Error())
		_, _, _ = procDestroyWin.Call(hwnd)
		signalOverlayReady(fmt.Errorf("create monitor overlays: %w", err))
		return
	}
	setOverlayDiag(fmt.Sprintf("created hidden overlays for %d independent displays", len(monitors)))
	signalOverlayReady(nil)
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
		buf := make([]uint16, winTextBufSize)
		n, _, _ := procGetWinText.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(winTextBufSize))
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
