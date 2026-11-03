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
