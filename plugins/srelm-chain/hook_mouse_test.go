package main

import "testing"

func TestMouseButtonEdgeMapsBoundButtons(t *testing.T) {
	if down, up := mouseButtonEdge(VKMouseLeft, wmLButtonDown); !down || up {
		t.Fatalf("left down = %v/%v, want true/false", down, up)
	}
	if down, up := mouseButtonEdge(VKMouseLeft, wmLButtonUp); down || !up {
		t.Fatalf("left up = %v/%v, want false/true", down, up)
	}
	if down, up := mouseButtonEdge(VKMouseRight, wmRButtonDown); !down || up {
		t.Fatalf("right down = %v/%v, want true/false", down, up)
	}
	if down, up := mouseButtonEdge(VKMouseMiddle, wmMButtonUp); down || !up {
		t.Fatalf("middle up = %v/%v, want false/true", down, up)
	}
	// Keyboard bindings never match mouse traffic.
	if down, up := mouseButtonEdge(0x20, wmLButtonDown); down || up {
		t.Fatalf("space on mouse msg = %v/%v, want false/false", down, up)
	}
	// A left binding ignores right-button traffic.
	if down, up := mouseButtonEdge(VKMouseLeft, wmRButtonDown); down || up {
		t.Fatalf("left binding on right msg = %v/%v, want false/false", down, up)
	}
}

func TestMouseProcPassesThroughWhenRoundIdle(t *testing.T) {
	wasOn := hooksOn.Load()
	wasFullscreen := hookFullscreen.Load()
	wasUnlock, wasEmergency := vkUnlock.Load(), vkEmergency.Load()
	defer func() {
		hooksOn.Store(wasOn)
		hookFullscreen.Store(wasFullscreen)
		vkUnlock.Store(wasUnlock)
		vkEmergency.Store(wasEmergency)
		mouseUnlockHeld = false
		mouseEmergencyHeld = false
	}()
	hooksOn.Store(false)
	hookFullscreen.Store(true)
	vkUnlock.Store(VKMouseLeft)
	vkEmergency.Store(0x7B)
	mouseUnlockHeld = false
	mouseEmergencyHeld = false
	// Idle rounds must pass mouse input through, never swallow it.
	if got := mouseProc(0, uintptr(wmLButtonDown), 0); got == 1 {
		t.Fatal("idle round must not swallow mouse input")
	}
}

func TestMouseProcSwallowsHeldReleaseWhenRoundIdle(t *testing.T) {
	wasOn := hooksOn.Load()
	wasFullscreen := hookFullscreen.Load()
	wasUnlock, wasEmergency := vkUnlock.Load(), vkEmergency.Load()
	defer func() {
		hooksOn.Store(wasOn)
		hookFullscreen.Store(wasFullscreen)
		vkUnlock.Store(wasUnlock)
		vkEmergency.Store(wasEmergency)
		mouseUnlockHeld = false
		mouseEmergencyHeld = false
	}()

	hooksOn.Store(false)
	hookFullscreen.Store(true)
	vkUnlock.Store(VKMouseLeft)
	vkEmergency.Store(0x7B)
	mouseUnlockHeld = true
	mouseEmergencyHeld = false

	if got := mouseProc(0, uintptr(wmLButtonUp), 0); got != 1 {
		t.Fatal("release of a held bound mouse button must be swallowed")
	}
	if mouseUnlockHeld {
		t.Fatal("held mouse state must clear when the release is swallowed")
	}
}
