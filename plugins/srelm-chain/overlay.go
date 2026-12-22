package main

import (
	"fmt"
	"math"
	"os"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wsExLayered             = 0x00080000
	wsExTransparent         = 0x00000020
	wsExTopmost             = 0x00000008
	wsExToolwindow          = 0x00000080
	wsExNoactivate          = 0x08000000
	wsPopup                 = 0x80000000
	swShowNoactivate        = 4
	swHide                  = 0
	wmPaint                 = 0x000F
	wmTimer                 = 0x0113
	wmNCHitTest             = 0x0084
	wmEraseBkgnd            = 0x0014
	wmClose                 = 0x0010
	wmDestroy               = 0x0002
	lwaColorkey             = 0x00000001
	smCxscreen              = 0
	smCyscreen              = 1
	smXVirtual              = 76
	smYVirtual              = 77
	smCXVirtual             = 78
	smCYVirtual             = 79
	fwBold                  = 700
	taCenter                = 6
	taRight                 = 2
	bkTransparent           = 1
	gwlExStyle              = ^uintptr(19)
	htTransparent           = ^uintptr(0)
	overlayTimerID          = 1
	overlayPollMS           = 16
	overlayMonitorRefreshMS = 1000
	overlayTargetScanMS     = 100
	overlayTopmostCheckMS   = 500
	overlayCountAnimMS      = 140
	srcCopy                 = 0x00CC0020
	wmApp                   = 0x8000
	wmOverlayRefresh        = wmApp + 1
	dcBrush                 = 18
	// winTextBufSize covers long browser/document titles that the old
	// 256-character buffer truncated, which broke target matching.
	winTextBufSize = 1024
)

var (
	selfPID          = uint32(os.Getpid())
	parentPID        = uint32(os.Getppid())
	modKernel32      = windows.NewLazySystemDLL("kernel32.dll")
	modGdi32         = windows.NewLazySystemDLL("gdi32.dll")
	modDwmapi        = windows.NewLazySystemDLL("dwmapi.dll")
	procRegisterCls  = modUser32.NewProc("RegisterClassExW")
	procCreateWin    = modUser32.NewProc("CreateWindowExW")
	procGetModule    = modKernel32.NewProc("GetModuleHandleW")
	procShowWin      = modUser32.NewProc("ShowWindow")
	procSetLayered   = modUser32.NewProc("SetLayeredWindowAttributes")
	procSetPos       = modUser32.NewProc("SetWindowPos")
	procGetRect      = modUser32.NewProc("GetWindowRect")
	procGetClient    = modUser32.NewProc("GetClientRect")
	procBeginPaint   = modUser32.NewProc("BeginPaint")
	procEndPaint     = modUser32.NewProc("EndPaint")
	procInvalidate   = modUser32.NewProc("InvalidateRect")
	procUpdateWin    = modUser32.NewProc("UpdateWindow")
	procDefProc      = modUser32.NewProc("DefWindowProcW")
	procPostQuit     = modUser32.NewProc("PostQuitMessage")
	procGetMetric    = modUser32.NewProc("GetSystemMetrics")
	procEnumWins     = modUser32.NewProc("EnumWindows")
	procEnumMonitor  = modUser32.NewProc("EnumDisplayMonitors")
	procMonitorInfo  = modUser32.NewProc("GetMonitorInfoW")
	procGetWinText   = modUser32.NewProc("GetWindowTextW")
	procGetFgWin     = modUser32.NewProc("GetForegroundWindow")
	procIsWindow     = modUser32.NewProc("IsWindow")
	procIsIconic     = modUser32.NewProc("IsIconic")
	procIsVisible    = modUser32.NewProc("IsWindowVisible")
	procGetWinPID    = modUser32.NewProc("GetWindowThreadProcessId")
	procGetDpiForWin = modUser32.NewProc("GetDpiForWindow")
	procSetTimer     = modUser32.NewProc("SetTimer")
	procKillTimer    = modUser32.NewProc("KillTimer")
	procGetLongPtr   = modUser32.NewProc("GetWindowLongPtrW")
	procDwmAttr      = modDwmapi.NewProc("DwmGetWindowAttribute")
	procCreatePen    = modGdi32.NewProc("CreatePen")
	procCreateBrush  = modGdi32.NewProc("CreateSolidBrush")
	procGetStockObj  = modGdi32.NewProc("GetStockObject")
	procSetDCBrush   = modGdi32.NewProc("SetDCBrushColor")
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
	procTextExtent  = modGdi32.NewProc("GetTextExtentPoint32W")
	procSaveDC      = modGdi32.NewProc("SaveDC")
	procRestoreDC   = modGdi32.NewProc("RestoreDC")
	procClipRect    = modGdi32.NewProc("IntersectClipRect")
	procPolygon     = modGdi32.NewProc("Polygon")
	procEllipse     = modGdi32.NewProc("Ellipse")
	procPostMessage = modUser32.NewProc("PostMessageW")
)

// overlayReady carries the overlay thread's initialization result to main so
// a failed window/layered/timer setup blocks the ready signal.
var overlayReady = make(chan error, 1)

// overlayProcCallback keeps the window procedure stub alive for the process
// lifetime. Dropping the NewCallback reference would let the GC reclaim it.
var overlayProcCallback uintptr

// monitorEnumCallback is allocated once. Creating a new Win32 callback on
// every overlay refresh would leak callback stubs while monitors are polled.
var monitorEnumCallback = windows.NewCallback(enumMonitorProc)

type targetScanContext struct {
	want    string
	matches []targetScanMatch
}

type targetScanMatch struct {
	rect rect
	hwnd uintptr
}

var (
	// EnumWindows calls the same cached stub for every scan. The mutex protects
	// the single active scan context so callbacks never need an unsafe lParam
	// round-trip.
	targetScanMu            sync.Mutex
	targetScanActiveContext *targetScanContext
	targetScanCallbackAlloc atomic.Uint64
	targetExactScanCallback = newTargetScanCallback(true)
	targetFuzzyScanCallback = newTargetScanCallback(false)
	monitorScanMu           sync.Mutex
	monitorScanTarget       *[]rect
	windowListMu            sync.Mutex
	windowListTarget        *[]winItem
	windowListCallback      = windows.NewCallback(enumWindowListItemProc)
	overlayDone             = make(chan struct{})
	overlayEmergencyAction  = func() { st.Emergency(); hooksOn.Store(false) }
)

func newTargetScanCallback(exact bool) uintptr {
	targetScanCallbackAlloc.Add(1)
	if exact {
		return windows.NewCallback(enumExactTargetProc)
	}
	return windows.NewCallback(enumFuzzyTargetProc)
}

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
	overlayHwnd         atomic.Uintptr
	overlayDiagnostic   atomic.Value
	overlayWakeRevision atomic.Uint64
)

type overlayRuntimeState struct {
	mode               string
	targetHwnd         uintptr
	targetTitle        string
	activeDPI          uint32
	lastTargetScan     time.Time
	lastRevision       uint64
	lastLocked         bool
	lastPaceCheck      time.Time
	lastPaceSig        string
	displayInitialized bool
	displayCount       int
	animationFrom      int
	animationTo        int
	animationStarted   time.Time
	monitors           []rect
	monitorsAt         time.Time
}

// overlayRuntime is only read and written by the overlay window thread.
var overlayRuntime overlayRuntimeState

type overlayWindow struct {
	hwnd         uintptr
	rect         rect
	visible      bool
	lastPlacedAt time.Time
	cache        overlayWindowCache
}

// overlayWindowCache contains the static chain, plate, labels and fonts for
// one monitor. Count-only repaints reuse it and redraw just the number.
type overlayWindowCache struct {
	memDC     uintptr
	bitmap    uintptr
	oldBitmap uintptr
	width     int32
	height    int32
	dpi       uint32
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
		defer func() {
			_, _, _ = procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		}()
		var rc rect
		_, _, _ = procGetClient.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
		w := rc.Right - rc.Left
		h := rc.Bottom - rc.Top
		count := overlayDisplayedCount()
		winDPI := readWindowDPI(hwnd)
		if winDPI < 96 {
			winDPI = 96
		}
		overlayRuntime.activeDPI = winDPI
		window := overlayWindowForHwnd(hwnd)
		if window != nil && w > 0 && h > 0 {
			dirty := overlayPaintRect(&ps, rc)
			if ensureOverlayWindowCache(window, hdc, w, h, winDPI) &&
				blitOverlayBackground(hdc, &window.cache, dirty) {
				drawCounterValue(hdc, w, h, count)
				return 0
			}
		}

		fillOverlayRect(hdc, rc, overlayTransparentKey())
		drawOverlayScene(hdc, w, h, count)
		return 0
	}
	if msg == wmTimer && wp == overlayTimerID {
		refreshOverlay()
		return 0
	}
	if msg == wmOverlayRefresh {
		refreshOverlay()
		return 0
	}
	if msg == wmEraseBkgnd {
		return 1
	}
	if msg == wmNCHitTest {
		return htTransparent
	}
	if msg == wmClose {
		if hwnd == overlayHwnd.Load() {
			_, _, _ = procDestroyWin.Call(hwnd)
		}
		return 0
	}
	if msg == wmDestroy {
		if hwnd == overlayHwnd.Load() {
			defer func() {
				_, _, _ = procPostQuit.Call(0)
			}()
			cleanupOverlayControllerResources(hwnd)
		} else if window := overlayWindowForHwnd(hwnd); window != nil {
			destroyOverlayWindowCache(&window.cache)
		}
		return 0
	}
	r, _, _ := procDefProc.Call(hwnd, uintptr(msg), wp, lp)
	return r
}

func cleanupOverlayControllerResources(controller uintptr) {
	_, _, _ = procKillTimer.Call(controller, overlayTimerID)
	overlayHwnd.Store(0)
	for index := range overlayWindows {
		window := &overlayWindows[index]
		hideOverlayWindow(window)
		destroyOverlayWindowCache(&window.cache)
		_, _, _ = procDestroyWin.Call(window.hwnd)
	}
	overlayWindows = nil
	overlayRuntime = overlayRuntimeState{}
	disposeOverlayFonts()
	disposeOverlayRasterAssets()
	overlayDiagnostic.Store("overlay stopped")
}

func overlayDisplayedCount() int64 {
	if !overlayRuntime.displayInitialized {
		return 0
	}
	return int64(overlayRuntime.displayCount)
}

func readWindowDPI(hwnd uintptr) uint32 {
	if hwnd == 0 || procGetDpiForWin.Find() != nil {
		return 96
	}
	dpi, _, _ := procGetDpiForWin.Call(hwnd)
	if dpi < 96 || dpi > 480 {
		return 96
	}
	return uint32(dpi)
}

func wakeOverlay() {
	publishLiveState()
	hwnd := overlayHwnd.Load()
	if hwnd != 0 {
		_, _, _ = procPostMessage.Call(hwnd, wmOverlayRefresh, 0, 0)
	}
}

// readStateRevisionSnapshot keeps the revision and rendered state from one
// state lock acquisition.
func readStateRevisionSnapshot() (count int, locked, hidden bool, revision uint64) {
	return st.SnapshotWithRevision()
}

func advanceOverlayCount(count int, now time.Time) bool {
	if !overlayRuntime.displayInitialized {
		overlayRuntime.displayInitialized = true
		overlayRuntime.displayCount = count
		overlayRuntime.animationFrom = count
		overlayRuntime.animationTo = count
		overlayRuntime.animationStarted = time.Time{}
		return true
	}
	if count != overlayRuntime.animationTo {
		overlayRuntime.animationFrom = overlayRuntime.displayCount
		overlayRuntime.animationTo = count
		overlayRuntime.animationStarted = now
	}
	next := count
	if !overlayRuntime.animationStarted.IsZero() {
		progress := float64(now.Sub(overlayRuntime.animationStarted)) / float64(overlayCountAnimMS*time.Millisecond)
		if progress < 1 {
			if progress < 0 {
				progress = 0
			}
			eased := 1 - math.Pow(1-progress, 3)
			next = overlayRuntime.animationFrom +
				int(math.Round(float64(overlayRuntime.animationTo-overlayRuntime.animationFrom)*eased))
		} else {
			overlayRuntime.animationStarted = time.Time{}
			overlayRuntime.animationFrom = count
		}
	}
	if next == overlayRuntime.displayCount {
		return false
	}
	overlayRuntime.displayCount = next
	return true
}

func snapOverlayCount(count int) {
	overlayRuntime.displayInitialized = true
	overlayRuntime.displayCount = count
	overlayRuntime.animationFrom = count
	overlayRuntime.animationTo = count
	overlayRuntime.animationStarted = time.Time{}
}

func stopOverlayForSafety(reason string) {
	if reason != "" {
		setOverlayDiag("safety stop: " + reason)
		protocolLog("warn", "覆盖层安全保护已解除锁定："+reason)
	}
	if hookPanic != nil {
		hookPanic()
		return
	}
	overlayEmergencyAction()
}

func waitOverlayShutdown(done <-chan struct{}, timeout time.Duration) bool {
	if done == nil {
		return false
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-done:
		return true
	case <-timer.C:
		return false
	}
}

func requestOverlayShutdown(timeout time.Duration) bool {
	hwnd := overlayHwnd.Load()
	if hwnd == 0 {
		select {
		case <-overlayDone:
			return true
		default:
			return false
		}
	}
	_, _, _ = procPostMessage.Call(hwnd, wmClose, 0, 0)
	return waitOverlayShutdown(overlayDone, timeout)
}

func overlayWindowForHwnd(hwnd uintptr) *overlayWindow {
	for index := range overlayWindows {
		if overlayWindows[index].hwnd == hwnd {
			return &overlayWindows[index]
		}
	}
	return nil
}

func overlayPaintRect(ps *paintStruct, client rect) rect {
	if ps == nil {
		return client
	}
	dirty := rect{
		Left:   ps.Paint[0],
		Top:    ps.Paint[1],
		Right:  ps.Paint[2],
		Bottom: ps.Paint[3],
	}
	if dirty.Right <= dirty.Left || dirty.Bottom <= dirty.Top {
		return client
	}
	if dirty.Left < client.Left {
		dirty.Left = client.Left
	}
	if dirty.Top < client.Top {
		dirty.Top = client.Top
	}
	if dirty.Right > client.Right {
		dirty.Right = client.Right
	}
	if dirty.Bottom > client.Bottom {
		dirty.Bottom = client.Bottom
	}
	return dirty
}

func ensureOverlayWindowCache(window *overlayWindow, hdc uintptr, width, height int32, dpi uint32) bool {
	if window == nil || width <= 0 || height <= 0 {
		return false
	}
	if dpi < 96 {
		dpi = 96
	}
	cache := &window.cache
	if cache.memDC != 0 && cache.bitmap != 0 && cache.width == width && cache.height == height && cache.dpi == dpi {
		return true
	}
	destroyOverlayWindowCache(cache)

	memDC, _, _ := procCreateMemDC.Call(hdc)
	if memDC == 0 {
		return false
	}
	bitmap, _, _ := procCreateBmp.Call(hdc, uintptr(width), uintptr(height))
	if bitmap == 0 {
		_, _, _ = procDeleteDC.Call(memDC)
		return false
	}
	oldBitmap, _, _ := procSelectObj.Call(memDC, bitmap)
	if oldBitmap == 0 || oldBitmap == ^uintptr(0) {
		_, _, _ = procDeleteObj.Call(bitmap)
		_, _, _ = procDeleteDC.Call(memDC)
		return false
	}
	cache.memDC = memDC
	cache.bitmap = bitmap
	cache.oldBitmap = oldBitmap
	cache.width = width
	cache.height = height
	cache.dpi = dpi

	prevDPI := overlayRuntime.activeDPI
	overlayRuntime.activeDPI = dpi
	fillOverlayRect(memDC, rect{Right: width, Bottom: height}, overlayTransparentKey())
	drawOverlayStaticScene(memDC, width, height)
	overlayRuntime.activeDPI = prevDPI
	return true
}

func blitOverlayBackground(hdc uintptr, cache *overlayWindowCache, dirty rect) bool {
	if cache == nil || cache.memDC == 0 || dirty.Right <= dirty.Left || dirty.Bottom <= dirty.Top {
		return false
	}
	width := dirty.Right - dirty.Left
	height := dirty.Bottom - dirty.Top
	copied, _, _ := procBitBlt.Call(
		hdc,
		uintptr(dirty.Left),
		uintptr(dirty.Top),
		uintptr(width),
		uintptr(height),
		cache.memDC,
		uintptr(dirty.Left),
		uintptr(dirty.Top),
		srcCopy,
	)
	return copied != 0
}

func destroyOverlayWindowCache(cache *overlayWindowCache) {
	if cache == nil {
		return
	}
	if cache.memDC != 0 && cache.oldBitmap != 0 {
		_, _, _ = procSelectObj.Call(cache.memDC, cache.oldBitmap)
	}
	if cache.bitmap != 0 {
		_, _, _ = procDeleteObj.Call(cache.bitmap)
	}
	if cache.memDC != 0 {
		_, _, _ = procDeleteDC.Call(cache.memDC)
	}
	*cache = overlayWindowCache{}
}

func drawOverlayScene(hdc uintptr, width, height int32, count int64) {
	drawOverlayStaticScene(hdc, width, height)
	drawCounterValue(hdc, width, height, count)
}

func drawOverlayStaticScene(hdc uintptr, width, height int32) {
	if !drawRasterOverlay(hdc, width, height) {
		drawMetalChains(hdc, width, height)
	}
	drawCounterPlateStatic(hdc, width, height)
}

type chainRail struct {
	startX     float64
	startY     float64
	length     float64
	angle      float64
	beamHeight int32
}

func chainRailBeamHeight(width, height int32) int32 {
	return clampInt32(minInt32(width, height)*85/1000, 46, 108)
}

// chainRails keeps the chain artwork at a uniform scale. The seamless strip is
// repeated along each rail; it is never stretched to the viewport aspect ratio.
func chainRails(width, height int32, panel rect) []chainRail {
	beamHeight := chainRailBeamHeight(width, height)
	plateWidth := panel.Right - panel.Left
	plateHeight := panel.Bottom - panel.Top
	anchorX := int32(float64(plateWidth) * 0.18)
	anchorY := int32(float64(plateHeight) * 0.33)
	overshoot := float64(beamHeight) * 1.1
	backstop := float64(beamHeight) * 0.72
	anchors := [][4]float64{
		{float64(panel.Left + anchorX), float64(panel.Top + anchorY), -overshoot, -overshoot},
		{float64(panel.Right - anchorX), float64(panel.Top + anchorY), float64(width) + overshoot, -overshoot},
		{float64(panel.Left + anchorX), float64(panel.Bottom - anchorY), -overshoot, float64(height) + overshoot},
		{float64(panel.Right - anchorX), float64(panel.Bottom - anchorY), float64(width) + overshoot, float64(height) + overshoot},
	}
	rails := make([]chainRail, 0, len(anchors))
	for _, points := range anchors {
		dx := points[2] - points[0]
		dy := points[3] - points[1]
		distance := math.Hypot(dx, dy)
		if distance < float64(beamHeight) {
			continue
		}
		angle := math.Atan2(dy, dx)
		rails = append(rails, chainRail{
			startX:     points[0] - math.Cos(angle)*backstop,
			startY:     points[1] - math.Sin(angle)*backstop,
			length:     distance + backstop + overshoot*0.35,
			angle:      angle,
			beamHeight: beamHeight,
		})
	}
	return rails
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
	if brush == 0 || pen == 0 {
		if brush != 0 {
			_, _, _ = procDeleteObj.Call(brush)
		}
		if pen != 0 {
			_, _, _ = procDeleteObj.Call(pen)
		}
		return
	}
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

func drawCounterPlateStatic(hdc uintptr, width, height int32) {
	panel := counterPlateRect(width, height)
	panelWidth := panel.Right - panel.Left
	panelHeight := panel.Bottom - panel.Top

	drawPlateSideLug(hdc, panel, false)
	drawPlateSideLug(hdc, panel, true)
	fillChamfer(hdc, offsetRect(panel, 0, maxInt32(8, panelHeight*10/100)), rgb(1, 2, 2))
	fillChamfer(hdc, offsetRect(panel, 0, maxInt32(4, panelHeight*5/100)), rgb(7, 8, 7))
	fillChamferGradient(hdc, panel, plateRimColorAt)

	inner := insetRect(panel, maxInt32(2, panelHeight*22/1000))
	fillChamferGradient(hdc, inner, func(t float64) uint32 {
		return blendRGB(rgb(52, 56, 52), rgb(10, 12, 11), t)
	})

	faceInset := maxInt32(5, panelHeight*38/1000)
	face := insetRect(panel, faceInset)
	fillChamferGradient(hdc, face, func(t float64) uint32 {
		return blendRGB(rgb(43, 47, 44), rgb(10, 11, 11), t)
	})
	drawPlateFaceTint(hdc, face)

	textureStep := maxInt32(5, panelHeight/34)
	for y := face.Top + panelHeight*28/100; y < face.Bottom-panelHeight*28/100; y += textureStep {
		drawOverlayLine(
			hdc,
			face.Left+panelWidth*11/100,
			y,
			face.Right-panelWidth*11/100,
			y,
			1,
			rgb(17, 20, 18),
		)
	}
	drawOverlayLine(
		hdc,
		face.Left+panelWidth*13/100,
		panel.Top+panelHeight/2,
		face.Right-panelWidth*13/100,
		panel.Top+panelHeight/2,
		1,
		rgb(45, 50, 46),
	)

	rivetRadius := maxInt32(3, panelHeight*47/2000)
	rivetX := panelWidth * 31 / 1000
	drawMetalRivet(hdc, panel.Left+rivetX, panel.Top+panelHeight*18/100, rivetRadius)
	drawMetalRivet(hdc, panel.Right-rivetX, panel.Top+panelHeight*18/100, rivetRadius)
	drawMetalRivet(hdc, panel.Left+rivetX, panel.Bottom-panelHeight*18/100, rivetRadius)
	drawMetalRivet(hdc, panel.Right-rivetX, panel.Bottom-panelHeight*18/100, rivetRadius)

	dpi := overlayRuntime.activeDPI
	if dpi == 0 {
		dpi = 96
	}
	scaleMin := func(v int32) int32 { return v * int32(dpi) / 96 }
	if panelWidth >= 300 {
		protocolHeight := clampInt32(panelWidth*22/1000, scaleMin(7), scaleMin(18))
		protocolFont := getOverlayFont(protocolHeight, 600, "Bahnschrift Condensed")
		drawOverlayTextAligned(
			hdc,
			"SR / CHAIN",
			panel.Right-panelWidth*85/1000,
			panel.Top+panelHeight*12/100,
			protocolFont,
			rgb(240, 181, 127),
			taRight,
		)
	}
}

func drawCounterValue(hdc uintptr, width, height int32, count int64) {
	panel := counterPlateRect(width, height)
	if panel.Right <= panel.Left || panel.Bottom <= panel.Top {
		return
	}
	saved, _, _ := procSaveDC.Call(hdc)
	if saved != 0 {
		defer func() {
			_, _, _ = procRestoreDC.Call(hdc, saved)
		}()
	}
	_, _, _ = procClipRect.Call(
		hdc,
		uintptr(panel.Left),
		uintptr(panel.Top),
		uintptr(panel.Right),
		uintptr(panel.Bottom),
	)
	panelWidth := panel.Right - panel.Left
	panelHeight := panel.Bottom - panel.Top

	released := count == 0
	statusColor := uint32(rgb(228, 229, 220))
	statusZh := "封链中"
	statusEn := "CHAIN LOCKED"
	signalColor := uint32(rgb(141, 225, 204))
	countColor := uint32(rgb(245, 241, 232))
	if released {
		statusZh = "已解除"
		statusEn = "CHAIN RELEASED"
		signalColor = rgb(240, 181, 127)
		countColor = rgb(213, 207, 195)
	}

	dpi := overlayRuntime.activeDPI
	if dpi == 0 {
		dpi = 96
	}
	scaleMin := func(v int32) int32 { return v * int32(dpi) / 96 }
	statusHeight := clampInt32(panelWidth*26/1000, scaleMin(8), scaleMin(20))
	statusFont := getOverlayFont(statusHeight, 600, "Microsoft YaHei UI")
	statusEnFont := getOverlayFont(clampInt32(panelWidth*19/1000, scaleMin(6), scaleMin(15)), 500, "Bahnschrift")
	statusX := panel.Left + panelWidth*10/100
	statusY := panel.Top + panelHeight*12/100
	dotRadius := maxInt32(2, panelWidth*7/1000)
	fillOverlayEllipse(hdc, statusX+dotRadius, statusY+statusHeight/2, dotRadius, signalColor)
	statusTextX := statusX + dotRadius*3
	drawOverlayTextAligned(hdc, statusZh, statusTextX, statusY, statusFont, statusColor, 0)
	zhWidth, _ := measureOverlayText(hdc, statusZh, statusFont)
	if panelWidth >= 300 {
		drawOverlayTextAligned(
			hdc,
			statusEn,
			statusTextX+zhWidth+maxInt32(4, panelWidth*12/1000),
			statusY+maxInt32(1, statusHeight/10),
			statusEnFont,
			rgb(140, 147, 141),
			0,
		)
	}

	countText := fmt.Sprint(count)
	layout := fitCounterText(hdc, countText, panel)
	if layout.font == 0 || len(layout.lines) == 0 {
		return
	}
	totalHeight := int32(0)
	for _, line := range layout.lines {
		_, textHeight := measureOverlayText(hdc, line, layout.font)
		totalHeight += textHeight
	}
	if len(layout.lines) > 1 {
		totalHeight += int32(len(layout.lines)-1) * counterLineGap(panelHeight)
	}
	y := panel.Top + panelHeight*52/100 - totalHeight/2
	for lineIndex, line := range layout.lines {
		_, textHeight := measureOverlayText(hdc, line, layout.font)
		drawOverlayTextAligned(hdc, line, (panel.Left+panel.Right)/2+3, y+3, layout.font, rgb(0, 0, 0), taCenter)
		drawOverlayTextAligned(hdc, line, (panel.Left+panel.Right)/2, y, layout.font, countColor, taCenter)
		y += textHeight
		if lineIndex < len(layout.lines)-1 {
			y += counterLineGap(panelHeight)
		}
	}

	drawOverlayFooterPace(hdc, panel, dpi, released)
}

func drawOverlayFooterPace(hdc uintptr, panel rect, dpi uint32, released bool) {
	panelWidth := panel.Right - panel.Left
	panelHeight := panel.Bottom - panel.Top
	if panelWidth <= 20 || panelHeight <= 20 {
		return
	}
	pace := st.PaceSnapshot(time.Now())
	if dpi < 96 {
		dpi = 96
	}
	scaleMin := func(v int32) int32 { return v * int32(dpi) / 96 }
	footerHeight := clampInt32(panelWidth*22/1000, scaleMin(7), scaleMin(18))
	footerFont := getOverlayFont(footerHeight, 500, "Microsoft YaHei UI")
	etaFont := getOverlayFont(footerHeight, 600, "Microsoft YaHei UI")
	footerY := panel.Bottom - panelHeight*15/100
	etaColor := uint32(rgb(141, 225, 204))
	if released {
		etaColor = rgb(240, 181, 127)
	}
	speedColor := uint32(rgb(174, 183, 176))
	labelColor := uint32(rgb(151, 157, 151))
	etaPart := "预计 " + pace.ETAText

	if panelWidth < 300 {
		speedPart := "均速 " + pace.AvgSpeedText + " · "
		fullText := speedPart + etaPart
		maxWidth := panelWidth * 84 / 100
		if w, _ := measureOverlayText(hdc, fullText, footerFont); w > maxWidth {
			speedPart = pace.AvgSpeedText + " · "
		}
		speedW, _ := measureOverlayText(hdc, speedPart, footerFont)
		etaW, _ := measureOverlayText(hdc, etaPart, etaFont)
		startX := (panel.Left + panel.Right - speedW - etaW) / 2
		drawOverlayTextAligned(hdc, speedPart, startX, footerY, footerFont, speedColor, 0)
		drawOverlayTextAligned(hdc, etaPart, startX+speedW, footerY, etaFont, etaColor, 0)
		return
	}

	leftX := panel.Left + panelWidth*85/1000
	rightX := panel.Right - panelWidth*85/1000
	labelText := "剩余次数"
	drawOverlayTextAligned(hdc, labelText, leftX, footerY, footerFont, labelColor, 0)
	labelW, _ := measureOverlayText(hdc, labelText, footerFont)
	availRight := rightX - (leftX + labelW + maxInt32(8, panelWidth*22/1000))
	etaW, _ := measureOverlayText(hdc, etaPart, etaFont)

	speedCandidates := []string{
		"近10分均速 " + pace.AvgSpeedText + " · ",
		"均速 " + pace.AvgSpeedText + " · ",
		pace.AvgSpeedText + " · ",
	}
	chosenSpeed := speedCandidates[len(speedCandidates)-1]
	for _, cand := range speedCandidates {
		w, _ := measureOverlayText(hdc, cand, footerFont)
		if w+etaW <= availRight {
			chosenSpeed = cand
			break
		}
	}
	drawOverlayTextAligned(hdc, etaPart, rightX, footerY, etaFont, etaColor, taRight)
	drawOverlayTextAligned(hdc, chosenSpeed, rightX-etaW, footerY, footerFont, speedColor, taRight)
}

func counterPlateRect(width, height int32) rect {
	return counterPlateRectForDPI(width, height, overlayRuntime.activeDPI)
}

func counterPlateRectForDPI(width, height int32, dpi uint32) rect {
	if dpi < 96 {
		dpi = 96
	}
	maxCap := int32(500)
	if dpi > 96 {
		maxCap = int32(math.Round(500.0 * float64(dpi) / 96.0))
	}
	maxWidth := maxInt32(1, width-24)
	maxHeight := maxInt32(1, height-20)
	portrait := height > 0 && float64(width)/float64(height) < 0.82
	var panelWidth int32
	if portrait {
		panelWidth = minInt32(minInt32(minInt32(maxInt32(1, width-32), width*60/100), height*32/100), maxCap)
	} else {
		panelWidth = minInt32(minInt32(maxInt32(1, width-40), height*50/100), maxCap)
	}
	minPlate := int32(224)
	if dpi > 96 {
		minPlate = int32(math.Round(224.0 * float64(dpi) / 96.0))
	}
	panelWidth = maxInt32(panelWidth, minInt32(minPlate, maxWidth))
	panelWidth = minInt32(panelWidth, maxWidth)
	panelHeight := int32(float64(panelWidth) * 0.405)
	panelHeight = minInt32(panelHeight, maxHeight)
	return rect{
		Left:   (width - panelWidth) / 2,
		Top:    (height - panelHeight) / 2,
		Right:  (width + panelWidth) / 2,
		Bottom: (height + panelHeight) / 2,
	}
}

func drawPlateSideLug(hdc uintptr, panel rect, right bool) {
	panelWidth := panel.Right - panel.Left
	panelHeight := panel.Bottom - panel.Top
	lugWidth := maxInt32(7, panelWidth*52/1000)
	lugHeight := panelHeight * 23 / 100
	top := (panel.Top + panel.Bottom - lugHeight) / 2
	var lug rect
	if right {
		lug = rect{
			Left:   panel.Right - lugWidth/3,
			Top:    top,
			Right:  panel.Right + lugWidth,
			Bottom: top + lugHeight,
		}
	} else {
		lug = rect{
			Left:   panel.Left - lugWidth,
			Top:    top,
			Right:  panel.Left + lugWidth/3,
			Bottom: top + lugHeight,
		}
	}
	fillOverlayRect(hdc, lug, rgb(24, 27, 25))
	drawOverlayLine(hdc, lug.Left+1, lug.Top+1, lug.Right-1, lug.Top+1, 1, rgb(105, 110, 105))
	drawOverlayLine(hdc, lug.Left+1, lug.Bottom-1, lug.Right-1, lug.Bottom-1, 1, rgb(56, 61, 57))
}

func fillChamferGradient(hdc uintptr, rc rect, colorAt func(float64) uint32) {
	width := rc.Right - rc.Left
	height := rc.Bottom - rc.Top
	if width <= 0 || height <= 0 || colorAt == nil {
		return
	}
	cutX := maxInt32(8, width*7/100)
	cutY := maxInt32(6, height*20/100)
	if cutX*2 >= width {
		cutX = maxInt32(1, width/4)
	}
	if cutY*2 >= height {
		cutY = maxInt32(1, height/4)
	}
	denominator := maxInt32(1, height-1)
	dcBrushHandle := uintptr(0)
	if procSetDCBrush.Find() == nil {
		dcBrushHandle, _, _ = procGetStockObj.Call(uintptr(dcBrush))
	}
	var oldBrush uintptr
	if dcBrushHandle != 0 {
		oldBrush, _, _ = procSelectObj.Call(hdc, dcBrushHandle)
	}
	for y := int32(0); y < height; y++ {
		inset := int32(0)
		if y < cutY {
			inset = int32(float64(cutX) * float64(cutY-y) / float64(cutY))
		} else if remaining := height - 1 - y; remaining < cutY {
			inset = int32(float64(cutX) * float64(cutY-remaining) / float64(cutY))
		}
		row := rect{
			Left:   rc.Left + inset,
			Top:    rc.Top + y,
			Right:  rc.Right - inset,
			Bottom: rc.Top + y + 1,
		}
		c := colorAt(float64(y) / float64(denominator))
		if dcBrushHandle != 0 {
			_, _, _ = procSetDCBrush.Call(hdc, uintptr(c))
			_, _, _ = procFillRect.Call(hdc, uintptr(unsafe.Pointer(&row)), dcBrushHandle)
		} else {
			fillOverlayRect(hdc, row, c)
		}
	}
	if dcBrushHandle != 0 && oldBrush != 0 {
		_, _, _ = procSelectObj.Call(hdc, oldBrush)
	}
}

type colorStop struct {
	position float64
	color    uint32
}

func plateRimColorAt(t float64) uint32 {
	stops := [...]colorStop{
		{position: 0, color: rgb(238, 230, 214)},
		{position: 0.15, color: rgb(108, 112, 107)},
		{position: 0.36, color: rgb(30, 33, 31)},
		{position: 0.52, color: rgb(9, 10, 10)},
		{position: 0.7, color: rgb(51, 55, 51)},
		{position: 0.88, color: rgb(210, 199, 181)},
		{position: 1, color: rgb(75, 79, 75)},
	}
	if t <= stops[0].position {
		return stops[0].color
	}
	for index := 1; index < len(stops); index++ {
		if t <= stops[index].position {
			start := stops[index-1]
			end := stops[index]
			amount := (t - start.position) / maxFloat64(0.0001, end.position-start.position)
			return blendRGB(start.color, end.color, amount)
		}
	}
	return stops[len(stops)-1].color
}

func drawPlateFaceTint(hdc uintptr, face rect) {
	width := face.Right - face.Left
	height := face.Bottom - face.Top
	if width <= 0 || height <= 0 {
		return
	}
	drawOverlayLine(
		hdc,
		face.Left+width*2/100,
		face.Top+height*22/100,
		face.Left+width*2/100,
		face.Bottom-height*22/100,
		maxInt32(1, width/240),
		rgb(112, 73, 50),
	)
	drawOverlayLine(
		hdc,
		face.Right-width*2/100,
		face.Top+height*22/100,
		face.Right-width*2/100,
		face.Bottom-height*22/100,
		maxInt32(1, width/260),
		rgb(49, 105, 93),
	)
	drawOverlayLine(
		hdc,
		face.Left+width*10/100,
		face.Top+maxInt32(2, height*18/1000),
		face.Right-width*10/100,
		face.Top+maxInt32(2, height*18/1000),
		1,
		rgb(59, 64, 60),
	)
}

func blendRGB(a, b uint32, t float64) uint32 {
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	ar, ag, ab := a&0xFF, (a>>8)&0xFF, (a>>16)&0xFF
	br, bg, bb := b&0xFF, (b>>8)&0xFF, (b>>16)&0xFF
	r := uint32(float64(ar) + (float64(br)-float64(ar))*t)
	g := uint32(float64(ag) + (float64(bg)-float64(ag))*t)
	bv := uint32(float64(ab) + (float64(bb)-float64(ab))*t)
	return rgb(r, g, bv)
}

func maxFloat64(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

type counterTextLayout struct {
	lines []string
	font  uintptr
}

func splitCounterTextInto(text string, parts int) []string {
	if text == "" {
		return nil
	}
	runes := []rune(text)
	negative := runes[0] == '-' && len(runes) > 1
	body := runes
	if negative {
		body = runes[1:]
	}
	if parts <= 1 || len(body) <= 1 {
		return []string{text}
	}
	if parts > len(body) {
		parts = len(body)
	}
	lines := make([]string, 0, parts)
	for index := 0; index < parts; index++ {
		start := index * len(body) / parts
		end := (index + 1) * len(body) / parts
		line := string(body[start:end])
		if index == 0 && negative {
			line = "-" + line
		}
		lines = append(lines, line)
	}
	return lines
}

func splitCounterText(text string) []string {
	return splitCounterTextInto(text, 2)
}

func counterLineGap(panelHeight int32) int32 {
	if panelHeight < 24 {
		return 0
	}
	return clampInt32(panelHeight*12/1000, 1, 4)
}

func counterLayoutFits(
	hdc uintptr,
	lines []string,
	font uintptr,
	maxWidth int32,
	maxHeight int32,
	panelHeight int32,
) bool {
	if font == 0 || len(lines) == 0 || maxWidth <= 0 || maxHeight <= 0 {
		return false
	}
	totalHeight := int32(len(lines)-1) * counterLineGap(panelHeight)
	for _, line := range lines {
		width, height := measureOverlayText(hdc, line, font)
		if width <= 0 || height <= 0 || width > maxWidth {
			return false
		}
		totalHeight += height
	}
	return totalHeight <= maxHeight
}

func fitCounterText(hdc uintptr, text string, panel rect) counterTextLayout {
	panelWidth := panel.Right - panel.Left
	panelHeight := panel.Bottom - panel.Top
	if hdc == 0 || text == "" || panelWidth <= 4 || panelHeight <= 4 {
		return counterTextLayout{}
	}
	runes := []rune(text)
	maxHeight := panelHeight * 46 / 100
	for parts := 1; parts <= len(runes); parts++ {
		lines := splitCounterTextInto(text, parts)
		maxWidth := panelWidth * 90 / 100
		if parts == 1 {
			maxWidth = panelWidth * 76 / 100
		}
		high := maxHeight
		if parts > 1 {
			high = minInt32(high, maxInt32(4, panelHeight/int32(parts)))
		}
		minimum := int32(4)
		if parts == 1 && panelHeight >= 40 {
			minimum = 18
		}
		if high < minimum {
			continue
		}
		lo, hi := minimum, high
		var best counterTextLayout
		for lo <= hi {
			mid := lo + (hi-lo)/2
			font := getOverlayFont(mid, fwBold, "Bahnschrift SemiBold")
			if counterLayoutFits(hdc, lines, font, maxWidth, maxHeight, panelHeight) {
				best = counterTextLayout{lines: lines, font: font}
				lo = mid + 1
			} else {
				hi = mid - 1
			}
		}
		if best.font != 0 {
			return best
		}
	}
	return counterTextLayout{}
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
	if brush == 0 || pen == 0 {
		if brush != 0 {
			_, _, _ = procDeleteObj.Call(brush)
		}
		if pen != 0 {
			_, _, _ = procDeleteObj.Call(pen)
		}
		return
	}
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
	if brush == 0 || pen == 0 {
		if brush != 0 {
			_, _, _ = procDeleteObj.Call(brush)
		}
		if pen != 0 {
			_, _, _ = procDeleteObj.Call(pen)
		}
		return
	}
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

type overlayFontSpec struct {
	height int32
	weight int32
	face   string
}

var (
	overlayFontMu sync.Mutex
	overlayFonts  = make(map[overlayFontSpec]uintptr)
)

func getOverlayFont(height, weight int32, face string) uintptr {
	spec := overlayFontSpec{height: height, weight: weight, face: face}
	overlayFontMu.Lock()
	defer overlayFontMu.Unlock()
	if font := overlayFonts[spec]; font != 0 {
		return font
	}
	font := createOverlayFont(height, weight, face)
	if font != 0 {
		overlayFonts[spec] = font
	}
	return font
}

func disposeOverlayFonts() {
	overlayFontMu.Lock()
	defer overlayFontMu.Unlock()
	for _, font := range overlayFonts {
		if font != 0 {
			_, _, _ = procDeleteObj.Call(font)
		}
	}
	clear(overlayFonts)
}

func drawOverlayText(hdc uintptr, text string, x, y int32, font uintptr, color uint32) {
	drawOverlayTextAligned(hdc, text, x, y, font, color, taCenter)
}

func drawOverlayTextAligned(hdc uintptr, text string, x, y int32, font uintptr, color uint32, align uintptr) {
	if text == "" || font == 0 {
		return
	}
	oldFont, _, _ := procSelectObj.Call(hdc, font)
	_, _, _ = procSetTxtColor.Call(hdc, uintptr(color))
	_, _, _ = procSetBkMode.Call(hdc, uintptr(bkTransparent))
	_, _, _ = procSetAlign.Call(hdc, align)
	textPtr, _ := windows.UTF16PtrFromString(text)
	encoded, _ := windows.UTF16FromString(text)
	characters := len(encoded) - 1
	_, _, _ = procTextOut.Call(hdc, uintptr(x), uintptr(y), uintptr(unsafe.Pointer(textPtr)), uintptr(characters))
	_, _, _ = procSelectObj.Call(hdc, oldFont)
}

type overlayTextSize struct {
	Width  int32
	Height int32
}

func measureOverlayText(hdc uintptr, text string, font uintptr) (int32, int32) {
	if hdc == 0 || text == "" || font == 0 {
		return 0, 0
	}
	oldFont, _, _ := procSelectObj.Call(hdc, font)
	defer func() {
		_, _, _ = procSelectObj.Call(hdc, oldFont)
	}()
	textPtr, _ := windows.UTF16PtrFromString(text)
	encoded, _ := windows.UTF16FromString(text)
	var size overlayTextSize
	ok, _, _ := procTextExtent.Call(
		hdc,
		uintptr(unsafe.Pointer(textPtr)),
		uintptr(len(encoded)-1),
		uintptr(unsafe.Pointer(&size)),
	)
	if ok == 0 {
		return 0, 0
	}
	return size.Width, size.Height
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
	return scanTarget(want, true)
}

func isOwnOrParentProcessWindow(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	var pid uint32
	_, _, _ = procGetWinPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return false
	}
	return pid == selfPID || (parentPID > 1 && pid == parentPID)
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
	if strings.TrimSpace(want) == "" {
		return rect{}, 0, false
	}
	targetScanMu.Lock()
	defer targetScanMu.Unlock()

	context := &targetScanContext{want: want}
	targetScanActiveContext = context
	defer func() {
		targetScanActiveContext = nil
	}()
	callback := targetFuzzyScanCallback
	if exact {
		callback = targetExactScanCallback
	}
	_, _, _ = procEnumWins.Call(callback, 0)
	runtime.KeepAlive(context)
	if len(context.matches) == 0 {
		return rect{}, 0, false
	}
	return context.matches[0].rect, context.matches[0].hwnd, true
}

func enumExactTargetProc(hwnd, _ uintptr) uintptr {
	return enumTargetProc(hwnd, true)
}

func enumFuzzyTargetProc(hwnd, _ uintptr) uintptr {
	return enumTargetProc(hwnd, false)
}

func enumTargetProc(hwnd uintptr, exact bool) uintptr {
	defer func() { _ = recover() }()
	if hwnd == 0 || isOwnOrParentProcessWindow(hwnd) {
		return 1
	}
	context := targetScanActiveContext
	if context == nil {
		return 1
	}
	buf := make([]uint16, winTextBufSize)
	n, _, _ := procGetWinText.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(winTextBufSize))
	if int(n) <= 0 {
		return 1
	}
	title := windows.UTF16ToString(buf[:n])
	if !windowTitleMatches(title, context.want, exact) {
		return 1
	}
	visible, _, _ := procIsVisible.Call(hwnd)
	if visible == 0 {
		return 1
	}
	minimized, _, _ := procIsIconic.Call(hwnd)
	if minimized != 0 {
		return 1
	}
	rc := frameRect(hwnd)
	if rc.Right <= rc.Left || rc.Bottom <= rc.Top {
		return 1
	}
	// EnumWindows walks topmost-first, so the first collected match is the
	// visible topmost candidate.
	context.matches = append(context.matches, targetScanMatch{rect: rc, hwnd: hwnd})
	return 1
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
	target := monitorScanTarget
	if target == nil {
		return 1
	}
	var info monitorInfo
	info.Size = uint32(unsafe.Sizeof(info))
	ok, _, _ := procMonitorInfo.Call(hmonitor, uintptr(unsafe.Pointer(&info)))
	if ok != 0 && info.Monitor.Right > info.Monitor.Left && info.Monitor.Bottom > info.Monitor.Top {
		*target = append(*target, info.Monitor)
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
	monitorScanMu.Lock()
	defer monitorScanMu.Unlock()
	var rects []rect
	monitorScanTarget = &rects
	defer func() {
		monitorScanTarget = nil
	}()
	_, _, _ = procEnumMonitor.Call(0, 0, monitorEnumCallback, 0)
	runtime.KeepAlive(rects)
	if len(rects) == 0 {
		return []rect{virtualScreenRect()}
	}
	return sortMonitorRects(rects)
}

func overlayDirtyRect(width, height int32, full bool) (rect, bool) {
	return overlayDirtyRectForDPI(width, height, overlayRuntime.activeDPI, full)
}

func overlayDirtyRectForDPI(width, height int32, dpi uint32, full bool) (rect, bool) {
	if full {
		return rect{}, true
	}
	panel := counterPlateRectForDPI(width, height, dpi)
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
	dpi := readWindowDPI(hwnd)
	dirty, wholeWindow := overlayDirtyRectForDPI(client.Right-client.Left, client.Bottom-client.Top, dpi, full)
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
		destroyOverlayWindowCache(&overlayWindows[index].cache)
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
		destroyOverlayWindowCache(&window.cache)
		_, _, _ = procDestroyWin.Call(window.hwnd)
		overlayWindows = overlayWindows[:index]
	}
	return nil
}

func overlayPlacementDue(window *overlayWindow, rc rect, now time.Time) (due bool, geometryChanged bool) {
	if window == nil {
		return true, true
	}
	geometryChanged = !window.visible || rc != window.rect
	if geometryChanged {
		return true, true
	}
	if window.lastPlacedAt.IsZero() || now.Sub(window.lastPlacedAt) >= overlayTopmostCheckMS*time.Millisecond {
		return true, false
	}
	return false, false
}

func refreshWindowOverlay(count int, c pluginConfig, revision uint64, countChanged bool, paceChanged bool) {
	now := time.Now()
	if len(overlayWindows) == 0 {
		if err := syncOverlayWindows(monitorRects()); err != nil {
			hideAllOverlays()
			stopOverlayForSafety("window overlay unavailable: " + err.Error())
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
		stopOverlayForSafety("window mode missing target")
		return
	}
	if overlayRuntime.targetTitle != c.TargetTitle {
		overlayRuntime.targetHwnd = 0
		overlayRuntime.targetTitle = c.TargetTitle
		overlayRuntime.lastTargetScan = time.Time{}
		hideOverlayWindow(window)
	}
	rc, ok := usableTargetRect(overlayRuntime.targetHwnd)
	if !ok && (overlayRuntime.lastTargetScan.IsZero() ||
		now.Sub(overlayRuntime.lastTargetScan) >= overlayTargetScanMS*time.Millisecond) {
		rc, overlayRuntime.targetHwnd, ok = findTargetRect(c.TargetTitle)
		overlayRuntime.lastTargetScan = now
	}
	if !ok {
		hideOverlayWindow(window)
		hookTargetHwnd.Store(0)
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
	place, geometryChanged := overlayPlacementDue(window, rc, now)
	if place {
		placed, err := placeOverlay(window.hwnd, rc, geometryChanged)
		if !placed {
			hideOverlayWindow(window)
			stopOverlayForSafety("window topmost failed: " + err.Error())
			return
		}
		window.lastPlacedAt = now
	}
	if geometryChanged {
		invalidateOverlay(window.hwnd, true)
	} else if countChanged || paceChanged || revision != overlayRuntime.lastRevision {
		invalidateOverlay(window.hwnd, false)
	}
	window.visible = true
	window.rect = rc
	overlayRuntime.lastRevision = revision
	setOverlayDiag("window following foreground target on window thread: " + c.TargetTitle)
}

func refreshFullscreenOverlays(count int, revision uint64, countChanged bool, paceChanged bool) {
	now := time.Now()
	monitors := overlayRuntime.monitors
	if len(monitors) == 0 || time.Since(overlayRuntime.monitorsAt) >= overlayMonitorRefreshMS*time.Millisecond {
		monitors = monitorRects()
		overlayRuntime.monitors = monitors
		overlayRuntime.monitorsAt = time.Now()
	}
	if err := syncOverlayWindows(monitors); err != nil {
		hideAllOverlays()
		stopOverlayForSafety("fullscreen overlay unavailable: " + err.Error())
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
		place, geometryChanged := overlayPlacementDue(window, rc, now)
		if place {
			placed, err := placeOverlay(window.hwnd, rc, geometryChanged)
			if !placed {
				hideOverlayWindow(window)
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			window.lastPlacedAt = now
		}
		if geometryChanged {
			invalidateOverlay(window.hwnd, true)
		} else if countChanged || paceChanged || revision != overlayRuntime.lastRevision {
			invalidateOverlay(window.hwnd, false)
		}
		window.visible = true
		window.rect = rc
		shown++
	}
	overlayRuntime.lastRevision = revision
	if shown == 0 {
		if firstErr == nil {
			firstErr = fmt.Errorf("no overlay window could be shown")
		}
		hideAllOverlays()
		stopOverlayForSafety("fullscreen topmost failed: " + firstErr.Error())
		return
	}
	if shown < len(monitors) {
		hideAllOverlays()
		stopOverlayForSafety(fmt.Sprintf(
			"fullscreen topmost missing on %d/%d independent displays",
			len(monitors)-shown,
			len(monitors),
		))
		return
	}
	setOverlayDiag(fmt.Sprintf("fullscreen topmost shown on %d independent displays", shown))
}

func refreshOverlay() {
	now := time.Now()
	count, locked, hidden, revision := readStateRevisionSnapshot()
	if locked && !overlayRuntime.lastLocked {
		snapOverlayCount(count)
	}
	countChanged := advanceOverlayCount(count, now)
	paceChanged := false
	if revision != overlayRuntime.lastRevision || overlayRuntime.lastPaceCheck.IsZero() || now.Sub(overlayRuntime.lastPaceCheck) >= 500*time.Millisecond {
		pace := st.PaceSnapshot(now)
		sig := pace.AvgSpeedText + "|" + pace.ETAText
		if sig != overlayRuntime.lastPaceSig {
			overlayRuntime.lastPaceSig = sig
			paceChanged = true
		}
		overlayRuntime.lastPaceCheck = now
	}
	overlayRuntime.lastLocked = locked
	c := configSnapshot()
	if c.Mode != overlayRuntime.mode {
		overlayRuntime.mode = c.Mode
		overlayRuntime.targetHwnd = 0
		overlayRuntime.targetTitle = ""
		overlayRuntime.lastTargetScan = time.Time{}
		overlayRuntime.lastRevision = 0
		overlayRuntime.lastLocked = false
		overlayRuntime.lastPaceCheck = time.Time{}
		overlayRuntime.lastPaceSig = ""
		overlayRuntime.monitors = nil
		overlayRuntime.monitorsAt = time.Time{}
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
		refreshWindowOverlay(count, c, revision, countChanged, paceChanged)
		return
	}
	if c.Mode != "fullscreen" {
		hideAllOverlays()
		stopOverlayForSafety("unsupported overlay mode: " + c.Mode)
		return
	}
	refreshFullscreenOverlays(count, revision, countChanged, paceChanged)
}

func overlayThread() {
	defer close(overlayDone)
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
		stopOverlayForSafety("register class failed: " + err.Error())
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
		stopOverlayForSafety("create controller window failed: " + err.Error())
		signalOverlayReady(fmt.Errorf("create controller window: %w", err))
		return
	}
	overlayHwnd.Store(hwnd)
	if timer, _, timerErr := procSetTimer.Call(hwnd, overlayTimerID, overlayPollMS, 0); timer == 0 {
		setOverlayDiag("overlay timer failed: " + timerErr.Error())
		_, _, _ = procDestroyWin.Call(hwnd)
		stopOverlayForSafety("overlay timer failed: " + timerErr.Error())
		signalOverlayReady(fmt.Errorf("overlay timer: %w", timerErr))
		return
	}
	monitors := monitorRects()
	if err := syncOverlayWindows(monitors); err != nil {
		setOverlayDiag("create monitor overlays failed: " + err.Error())
		_, _, _ = procDestroyWin.Call(hwnd)
		stopOverlayForSafety("create monitor overlays failed: " + err.Error())
		signalOverlayReady(fmt.Errorf("create monitor overlays: %w", err))
		return
	}
	setOverlayDiag(fmt.Sprintf("created hidden overlays for %d independent displays", len(monitors)))
	refreshOverlay()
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
	windowListMu.Lock()
	defer windowListMu.Unlock()
	var out []winItem
	windowListTarget = &out
	defer func() {
		windowListTarget = nil
	}()
	_, _, _ = procEnumWins.Call(windowListCallback, 0)
	runtime.KeepAlive(out)
	return out
}

func enumWindowListItemProc(hwnd, _ uintptr) uintptr {
	defer func() { _ = recover() }()
	if hwnd == 0 || isOwnOrParentProcessWindow(hwnd) {
		return 1
	}
	out := windowListTarget
	if out == nil || len(*out) >= 200 {
		return 0
	}
	visible, _, _ := procIsVisible.Call(hwnd)
	if visible == 0 {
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
	*out = append(*out, winItem{Title: title, W: rc.Right - rc.Left, H: rc.Bottom - rc.Top})
	return 1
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
