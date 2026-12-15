package main

import (
	"fmt"
	"math"
	"testing"
	"time"
)

func TestOverlayWindowRequestsTopmostStyle(t *testing.T) {
	if !hasTopmostStyle(overlayExStyle()) {
		t.Fatal("overlay window creation must request WS_EX_TOPMOST")
	}
	if overlayExStyle()&wsExNoactivate == 0 {
		t.Fatal("overlay window must not activate when shown")
	}
}

func TestOverlayRasterAssetsLoad(t *testing.T) {
	assets := ensureOverlayRasterAssets()
	if assets.err != nil {
		t.Fatalf("load raster assets: %v", assets.err)
	}
	if assets.chain == 0 || assets.chainWidth <= 0 || assets.chainHeight <= 0 {
		t.Fatal("chain overlay image was not loaded")
	}
	if assets.chainWidth < 3000 {
		t.Fatalf("seamless chain strip width = %d, want mirrored long strip", assets.chainWidth)
	}
}

func TestRasterOverlayDrawsSeamlessChainRails(t *testing.T) {
	hdc, _, _ := procCreateMemDC.Call(0)
	if hdc == 0 {
		t.Fatal("create raster DC")
	}
	defer func() {
		_, _, _ = procDeleteDC.Call(hdc)
	}()
	if !drawRasterOverlay(hdc, 1920, 1080) {
		t.Fatal("raster overlay did not draw the seamless chain rails")
	}
}

func TestHasTopmostStyle(t *testing.T) {
	if hasTopmostStyle(wsExLayered) {
		t.Fatal("layered-only style must not be treated as topmost")
	}
	if !hasTopmostStyle(wsExLayered | wsExTopmost) {
		t.Fatal("topmost flag must be detected")
	}
}

func TestOverlayPlacementFlagsAvoidStalePixels(t *testing.T) {
	moving := overlayPlacementFlags(true)
	if moving&swpNoCopyBits == 0 {
		t.Fatal("moving or resizing the overlay must discard copied stale pixels")
	}
	if moving&swpShowwindow == 0 {
		t.Fatal("first placement must show the overlay")
	}

	steady := overlayPlacementFlags(false)
	for _, flag := range []uintptr{swpNoMove, swpNoSize, swpNoRedraw} {
		if steady&flag == 0 {
			t.Fatalf("steady topmost refresh is missing flag 0x%X", flag)
		}
	}
	if steady&(swpShowwindow|swpNoCopyBits) != 0 {
		t.Fatal("steady topmost refresh must not resize, copy, or show the window")
	}
}

func TestWindowTitleMatches(t *testing.T) {
	tests := []struct {
		name  string
		title string
		want  string
		exact bool
		ok    bool
	}{
		{name: "exact trims whitespace", title: "  Game Window ", want: "game window", exact: true, ok: true},
		{name: "fuzzy ignores case", title: "My Game - Level 1", want: "my game", ok: true},
		{name: "empty target", title: "Game Window", want: " ", ok: false},
		{name: "different title", title: "Game Window", want: "Editor", ok: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := windowTitleMatches(test.title, test.want, test.exact); got != test.ok {
				t.Fatalf("windowTitleMatches(%q, %q, %t) = %t, want %t", test.title, test.want, test.exact, got, test.ok)
			}
		})
	}
}

func TestCounterPlateStaysInsideResponsiveViewports(t *testing.T) {
	for _, size := range []struct {
		width  int32
		height int32
	}{
		{width: 1920, height: 1080},
		{width: 1280, height: 720},
		{width: 800, height: 450},
		{width: 3440, height: 1440},
		{width: 1440, height: 1080},
		{width: 1080, height: 1920},
		{width: 320, height: 200},
	} {
		rc := counterPlateRect(size.width, size.height)
		if rc.Left < 0 || rc.Top < 0 || rc.Right > size.width || rc.Bottom > size.height {
			t.Fatalf("counter plate %+v outside viewport %dx%d", rc, size.width, size.height)
		}
		if rc.Right <= rc.Left || rc.Bottom <= rc.Top {
			t.Fatalf("counter plate has invalid size: %+v", rc)
		}
		ratio := float64(rc.Right-rc.Left) / float64(rc.Bottom-rc.Top)
		if math.Abs(ratio-1/0.405) > 0.02 {
			t.Fatalf("counter plate ratio = %.4f for %dx%d, want uniform design ratio", ratio, size.width, size.height)
		}
	}
}

func TestCounterPlateUsesCompactMaxWidth(t *testing.T) {
	tests := []struct {
		width      int32
		height     int32
		wantWidth  int32
		wantHeight int32
	}{
		{width: 1920, height: 1080, wantWidth: 500, wantHeight: 202},
		{width: 1280, height: 720, wantWidth: 360, wantHeight: 145},
		{width: 1080, height: 1920, wantWidth: 500, wantHeight: 202},
	}
	for _, tc := range tests {
		rc := counterPlateRect(tc.width, tc.height)
		gotWidth := rc.Right - rc.Left
		gotHeight := rc.Bottom - rc.Top
		if gotWidth != tc.wantWidth || gotHeight != tc.wantHeight {
			t.Fatalf("counterPlateRect(%d, %d) size = %dx%d, want %dx%d", tc.width, tc.height, gotWidth, gotHeight, tc.wantWidth, tc.wantHeight)
		}
	}
}

func TestChainRailsUseOneUniformBeamScale(t *testing.T) {
	for _, size := range []struct {
		width  int32
		height int32
	}{
		{width: 1920, height: 1080},
		{width: 3440, height: 1440},
		{width: 1440, height: 1080},
		{width: 1080, height: 1920},
	} {
		panel := counterPlateRect(size.width, size.height)
		rails := chainRails(size.width, size.height, panel)
		if len(rails) != 4 {
			t.Fatalf("chain rails for %dx%d = %d, want 4", size.width, size.height, len(rails))
		}
		wantHeight := chainRailBeamHeight(size.width, size.height)
		for _, rail := range rails {
			if rail.beamHeight != wantHeight {
				t.Fatalf("rail beam height = %d, want %d", rail.beamHeight, wantHeight)
			}
			if rail.length <= float64(rail.beamHeight) {
				t.Fatalf("rail length %.2f is too short for beam height %d", rail.length, rail.beamHeight)
			}
		}
	}
}

func TestSplitCounterTextKeepsNegativeSignWithDigits(t *testing.T) {
	lines := splitCounterText("-12345678901234567890")
	if len(lines) != 2 {
		t.Fatalf("counter lines = %d, want 2", len(lines))
	}
	if lines[0] == "-" || lines[0][0] != '-' {
		t.Fatalf("negative sign was split away from digits: %#v", lines)
	}
	if lines[0]+lines[1] != "-12345678901234567890" {
		t.Fatalf("split counter text changed value: %#v", lines)
	}
}

func TestLongCounterTextFitsNarrowPlateWithTwoLines(t *testing.T) {
	hdc, _, _ := procCreateMemDC.Call(0)
	if hdc == 0 {
		t.Fatal("create measurement DC")
	}
	defer func() {
		_, _, _ = procDeleteDC.Call(hdc)
	}()

	panel := counterPlateRect(320, 200)
	text := "12345678901234567890"
	layout := fitCounterText(hdc, text, panel)
	if len(layout.lines) != 2 {
		t.Fatalf("long counter layout lines = %d, want 2", len(layout.lines))
	}
	if layout.lines[0]+layout.lines[1] != text {
		t.Fatalf("long counter layout changed text: %#v", layout.lines)
	}
	maxWidth := (panel.Right - panel.Left) * 82 / 100
	totalHeight := int32(0)
	for _, line := range layout.lines {
		width, height := measureOverlayText(hdc, line, layout.font)
		if width > maxWidth {
			t.Fatalf("counter line %q width %d exceeds %d", line, width, maxWidth)
		}
		totalHeight += height
	}
	totalHeight += int32(len(layout.lines)-1) * maxInt32(2, (panel.Bottom-panel.Top)*12/1000)
	if totalHeight > (panel.Bottom-panel.Top)*46/100 {
		t.Fatalf("long counter height %d exceeds compact plate budget", totalHeight)
	}
}

func TestCountRefreshOnlyInvalidatesCounterPlate(t *testing.T) {
	const width, height = int32(1920), int32(1080)
	dirty, full := overlayDirtyRect(width, height, false)
	if full {
		t.Fatal("count-only refresh must not invalidate the whole overlay")
	}
	if dirty.Left <= 0 || dirty.Top <= 0 || dirty.Right >= width || dirty.Bottom >= height {
		t.Fatalf("count-only refresh should be localized, got %+v", dirty)
	}
	panel := counterPlateRect(width, height)
	if dirty.Left > panel.Left || dirty.Top > panel.Top || dirty.Right < panel.Right || dirty.Bottom < panel.Bottom {
		t.Fatalf("dirty rect %+v does not cover counter plate %+v", dirty, panel)
	}
}

func TestOverlayPaintRectUsesAndClampsInvalidatedRegion(t *testing.T) {
	client := rect{Right: 800, Bottom: 600}
	ps := paintStruct{Paint: [4]int32{-5, 20, 900, 500}}
	got := overlayPaintRect(&ps, client)
	want := rect{Left: 0, Top: 20, Right: 800, Bottom: 500}
	if got != want {
		t.Fatalf("paint rect = %+v, want %+v", got, want)
	}

	empty := paintStruct{Paint: [4]int32{10, 10, 10, 10}}
	if got := overlayPaintRect(&empty, client); got != client {
		t.Fatalf("empty paint rect = %+v, want full client %+v", got, client)
	}
}

func TestDestroyEmptyOverlayCacheClearsDimensions(t *testing.T) {
	cache := overlayWindowCache{width: 1920, height: 1080}
	destroyOverlayWindowCache(&cache)
	if cache != (overlayWindowCache{}) {
		t.Fatalf("cache not cleared: %+v", cache)
	}
}

func TestOverlayFontCacheReusesHandle(t *testing.T) {
	first := getOverlayFont(23, 610, "Bahnschrift SemiBold")
	second := getOverlayFont(23, 610, "Bahnschrift SemiBold")
	if first == 0 || first != second {
		t.Fatalf("font cache handles = %v/%v, want one reusable handle", first, second)
	}
}

func TestCapsulePointsBuildClosedLinkGeometry(t *testing.T) {
	points := capsulePoints(200, 100, 120, 44, 0)
	if len(points) != 24 {
		t.Fatalf("capsule point count = %d, want 24", len(points))
	}
	for _, point := range points {
		if point.X < 139 || point.X > 261 || point.Y < 77 || point.Y > 123 {
			t.Fatalf("capsule point outside expected bounds: %+v", point)
		}
	}
}

func TestTargetScanReusesCachedCallbacks(t *testing.T) {
	if targetExactScanCallback == 0 || targetFuzzyScanCallback == 0 {
		t.Fatal("target scan callbacks must be allocated at package initialization")
	}
	if targetExactScanCallback == targetFuzzyScanCallback {
		t.Fatal("exact and fuzzy scans must use separate cached callback stubs")
	}
	before := targetScanCallbackAlloc.Load()
	for index := 0; index < 12; index++ {
		_, _, _ = scanTarget(fmt.Sprintf("__srelm_missing_window_%d__", index), true)
		_, _, _ = scanTarget(fmt.Sprintf("__srelm_missing_window_%d__", index), false)
	}
	if after := targetScanCallbackAlloc.Load(); after != before {
		t.Fatalf("scanTarget allocated %d callbacks, want zero after package init", after-before)
	}
}

func TestOverlayCountAnimationAdvancesWithoutJumpingToTarget(t *testing.T) {
	saved := overlayRuntime
	t.Cleanup(func() { overlayRuntime = saved })
	overlayRuntime = overlayRuntimeState{}
	start := time.Unix(100, 0)
	if !advanceOverlayCount(10, start) {
		t.Fatal("initial count should initialize the display")
	}
	overlayRuntime.animationStarted = start
	overlayRuntime.animationTo = 10
	advanceOverlayCount(2, start)
	if overlayRuntime.animationTo != 2 || overlayRuntime.displayCount != 10 {
		t.Fatalf("animation start = target %d/display %d, want 2/10", overlayRuntime.animationTo, overlayRuntime.displayCount)
	}
	if !advanceOverlayCount(2, start.Add(overlayCountAnimMS*time.Millisecond/2)) {
		t.Fatal("mid-animation tick should repaint an intermediate count")
	}
	if overlayRuntime.displayCount >= 10 || overlayRuntime.displayCount <= 2 {
		t.Fatalf("mid-animation count = %d, want an intermediate value", overlayRuntime.displayCount)
	}
	advanceOverlayCount(2, start.Add(overlayCountAnimMS*time.Millisecond))
	if overlayRuntime.displayCount != 2 {
		t.Fatalf("final animation count = %d, want 2", overlayRuntime.displayCount)
	}
}

func TestOverlayPlacementIsThrottledOnlyWhileStable(t *testing.T) {
	now := time.Now()
	rc := rect{Right: 320, Bottom: 200}
	window := overlayWindow{rect: rc, visible: true, lastPlacedAt: now}
	if due, geometry := overlayPlacementDue(&window, rc, now.Add(100*time.Millisecond)); due || geometry {
		t.Fatal("stable visible overlay should not be repositioned every paint tick")
	}
	if due, geometry := overlayPlacementDue(&window, rc, now.Add(overlayTopmostCheckMS*time.Millisecond)); !due || geometry {
		t.Fatal("stable overlay should periodically verify topmost without a geometry redraw")
	}
	moved := rect{Right: 640, Bottom: 360}
	if due, geometry := overlayPlacementDue(&window, moved, now); !due || !geometry {
		t.Fatal("geometry changes must reposition immediately and trigger a full redraw")
	}
}

func TestOverlayFailureFallsBackToInputRelease(t *testing.T) {
	savedPanic := hookPanic
	savedAction := overlayEmergencyAction
	t.Cleanup(func() {
		hookPanic = savedPanic
		overlayEmergencyAction = savedAction
	})
	called := false
	hookPanic = nil
	overlayEmergencyAction = func() { called = true }
	stopOverlayForSafety("overlay unavailable")
	if !called {
		t.Fatal("overlay failure must release input through the emergency fallback")
	}
}

func TestWaitOverlayShutdownHandlesClosedAndTimeout(t *testing.T) {
	closed := make(chan struct{})
	close(closed)
	if !waitOverlayShutdown(closed, time.Second) {
		t.Fatal("closed overlay shutdown channel should be observed")
	}
	open := make(chan struct{})
	if waitOverlayShutdown(open, 5*time.Millisecond) {
		t.Fatal("open overlay shutdown channel must time out")
	}
}

func TestExtremeCounterLayoutNeverReturnsOverflowingLines(t *testing.T) {
	hdc, _, _ := procCreateMemDC.Call(0)
	if hdc == 0 {
		t.Fatal("create measurement DC")
	}
	defer func() {
		_, _, _ = procDeleteDC.Call(hdc)
	}()
	for _, size := range []struct {
		width  int32
		height int32
	}{
		{width: 160, height: 80},
		{width: 80, height: 40},
		{width: 48, height: 24},
	} {
		panel := counterPlateRect(size.width, size.height)
		layout := fitCounterText(hdc, "2147483647", panel)
		if layout.font == 0 {
			continue
		}
		maxWidth := (panel.Right - panel.Left) * 90 / 100
		maxHeight := (panel.Bottom - panel.Top) * 46 / 100
		totalHeight := int32(len(layout.lines)-1) * counterLineGap(panel.Bottom-panel.Top)
		reconstructed := ""
		for _, line := range layout.lines {
			width, height := measureOverlayText(hdc, line, layout.font)
			if width > maxWidth || height <= 0 {
				t.Fatalf("%dx%d layout line %q width=%d max=%d", size.width, size.height, line, width, maxWidth)
			}
			totalHeight += height
			reconstructed += line
		}
		if reconstructed != "2147483647" {
			t.Fatalf("%dx%d layout changed count to %q", size.width, size.height, reconstructed)
		}
		if totalHeight > maxHeight {
			t.Fatalf("%dx%d layout height=%d exceeds %d", size.width, size.height, totalHeight, maxHeight)
		}
	}
}
