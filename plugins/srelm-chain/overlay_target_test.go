package main

import (
	"testing"
	"unsafe"
)

func TestForegroundTargetNeedsRealHandles(t *testing.T) {
	if isForegroundTarget(0, 0) {
		t.Fatal("zero handles must never count as foreground")
	}
	if isForegroundTarget(12345, 0) {
		t.Fatal("missing target must never count as foreground")
	}
	if isForegroundTarget(0, 12345) {
		t.Fatal("missing foreground must never count as foreground")
	}
}

func TestTransparentKeyIsNotBlack(t *testing.T) {
	key := overlayTransparentKey()
	if key == rgb(0, 0, 0) {
		t.Fatal("colorkey must not be pure black: black UI pixels would punch holes")
	}
	if key == rgb(255, 255, 255) {
		t.Fatal("colorkey must not be pure white either")
	}
}

func TestVirtualScreenRectFallsBackToPrimary(t *testing.T) {
	rc := virtualScreenRect()
	if rc.Right <= rc.Left || rc.Bottom <= rc.Top {
		t.Fatalf("virtual screen rect invalid: %+v", rc)
	}
}

func TestSortMonitorRectsKeepsIndependentDisplays(t *testing.T) {
	left := rect{Left: -1920, Top: 0, Right: 0, Bottom: 1080}
	right := rect{Left: 0, Top: 0, Right: 2560, Bottom: 1440}
	got := sortMonitorRects([]rect{right, left})
	if len(got) != 2 {
		t.Fatalf("monitor count = %d, want 2", len(got))
	}
	if got[0] != left || got[1] != right {
		t.Fatalf("monitor rects were merged or reordered incorrectly: %+v", got)
	}
}

func TestMonitorInfoMatchesWin32Layout(t *testing.T) {
	if size := unsafe.Sizeof(monitorInfo{}); size != 40 {
		t.Fatalf("MONITORINFO size = %d, want 40", size)
	}
}
