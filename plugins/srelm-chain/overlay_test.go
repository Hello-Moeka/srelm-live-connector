package main

import "testing"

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
	if assets.plate == 0 || assets.plateWidth <= 0 || assets.plateHeight <= 0 {
		t.Fatal("counter plate image was not loaded")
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
		{width: 320, height: 200},
	} {
		rc := counterPlateRect(size.width, size.height)
		if rc.Left < 0 || rc.Top < 0 || rc.Right > size.width || rc.Bottom > size.height {
			t.Fatalf("counter plate %+v outside viewport %dx%d", rc, size.width, size.height)
		}
		if rc.Right <= rc.Left || rc.Bottom <= rc.Top {
			t.Fatalf("counter plate has invalid size: %+v", rc)
		}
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
