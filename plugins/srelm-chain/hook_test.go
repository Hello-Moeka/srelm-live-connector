package main

import "testing"

func TestKeyboardBlockedOnlyProtectsOverlayKeysOutsideFullscreen(t *testing.T) {
	const (
		unlock    = 0x20
		emergency = 0x7B
		letterA   = 0x41
	)

	if keyboardBlocked(letterA, unlock, emergency, false) {
		t.Fatal("window/browser mode must pass ordinary keyboard input through")
	}
	if !keyboardBlocked(unlock, unlock, emergency, false) {
		t.Fatal("window/browser mode must swallow the decrement key")
	}
	if !keyboardBlocked(emergency, unlock, emergency, false) {
		t.Fatal("window/browser mode must swallow the emergency key")
	}
	if !keyboardBlocked(letterA, unlock, emergency, true) {
		t.Fatal("fullscreen mode must swallow ordinary keyboard input")
	}
}

func TestUnlockReleaseIsSwallowedAfterRoundEnds(t *testing.T) {
	const (
		unlock    = 0x20
		emergency = 0x7B
	)
	unlockHeld := false
	emergencyHeld := false

	down := classifyKeyEvent(
		unlock,
		true,
		false,
		true,
		false,
		unlock,
		emergency,
		&unlockHeld,
		&emergencyHeld,
	)
	if down != keyUnlock {
		t.Fatalf("active unlock down = %v, want keyUnlock", down)
	}

	// Pressing the last decrement turns hooksOn off before keyup arrives.
	up := classifyKeyEvent(
		unlock,
		false,
		true,
		false,
		false,
		unlock,
		emergency,
		&unlockHeld,
		&emergencyHeld,
	)
	if up != keySwallow {
		t.Fatalf("unlock release after round end = %v, want keySwallow", up)
	}
	if unlockHeld {
		t.Fatal("unlock-held state must clear after its release")
	}
}

func TestEmergencyReleaseIsSwallowedAfterHooksDisable(t *testing.T) {
	const (
		unlock    = 0x20
		emergency = 0x7B
	)
	unlockHeld := false
	emergencyHeld := false

	down := classifyKeyEvent(
		emergency,
		true,
		false,
		true,
		false,
		unlock,
		emergency,
		&unlockHeld,
		&emergencyHeld,
	)
	if down != keyEmergency {
		t.Fatalf("active emergency down = %v, want keyEmergency", down)
	}

	up := classifyKeyEvent(
		emergency,
		false,
		true,
		false,
		false,
		unlock,
		emergency,
		&unlockHeld,
		&emergencyHeld,
	)
	if up != keySwallow {
		t.Fatalf("emergency release after hooks disable = %v, want keySwallow", up)
	}
	if emergencyHeld {
		t.Fatal("emergency-held state must clear after its release")
	}
}

func TestWindowModePassesOrdinaryKeysAndKeepsUnlockCaptured(t *testing.T) {
	const (
		unlock    = 0x20
		emergency = 0x7B
		letterA   = 0x41
	)
	unlockHeld := false
	emergencyHeld := false

	if got := classifyKeyEvent(
		letterA,
		true,
		false,
		true,
		false,
		unlock,
		emergency,
		&unlockHeld,
		&emergencyHeld,
	); got != keyPass {
		t.Fatalf("ordinary windowed key = %v, want keyPass", got)
	}

	if got := classifyKeyEvent(
		unlock,
		true,
		false,
		true,
		false,
		unlock,
		emergency,
		&unlockHeld,
		&emergencyHeld,
	); got != keyUnlock {
		t.Fatalf("windowed unlock key = %v, want keyUnlock", got)
	}

	if got := classifyKeyEvent(
		unlock,
		false,
		true,
		true,
		false,
		unlock,
		emergency,
		&unlockHeld,
		&emergencyHeld,
	); got != keySwallow {
		t.Fatalf("windowed unlock release = %v, want keySwallow", got)
	}
}

func TestNormalizeHookVKAndFullscreenReleasePassThrough(t *testing.T) {
	for _, tc := range []struct {
		raw  uint32
		want uint32
	}{
		{0xA0, 0x10}, // VK_LSHIFT
		{0xA1, 0x10}, // VK_RSHIFT
		{0xA2, 0x11}, // VK_LCONTROL
		{0xA3, 0x11}, // VK_RCONTROL
		{0xA4, 0x12}, // VK_LMENU
		{0xA5, 0x12}, // VK_RMENU
		{0x60, 0x30}, // VK_NUMPAD0
		{0x69, 0x39}, // VK_NUMPAD9
		{0x7B, 0x7B}, // F12
	} {
		if got := normalizeHookVK(tc.raw); got != tc.want {
			t.Fatalf("normalizeHookVK(0x%X) = 0x%X, want 0x%X", tc.raw, got, tc.want)
		}
	}

	ctrl, err := ParseVK("Ctrl")
	if err != nil {
		t.Fatal(err)
	}
	unlockHeld := false
	emergencyHeld := false
	// Simulate LL hook receiving VK_LCONTROL (0xA2) when emergency is Ctrl.
	got := classifyKeyEvent(
		normalizeHookVK(0xA2),
		true,
		false,
		true,
		true,
		0x20,
		ctrl,
		&unlockHeld,
		&emergencyHeld,
	)
	if got != keyEmergency {
		t.Fatalf("normalized VK_LCONTROL action = %v, want keyEmergency", got)
	}

	// Ordinary key down is swallowed in fullscreen, while its key up passes through to avoid sticky keys.
	if down := classifyKeyEvent(0x57, true, false, true, true, 0x20, ctrl, &unlockHeld, &emergencyHeld); down != keySwallow {
		t.Fatalf("fullscreen ordinary keydown = %v, want keySwallow", down)
	}
	if up := classifyKeyEvent(0x57, false, true, true, true, 0x20, ctrl, &unlockHeld, &emergencyHeld); up != keyPass {
		t.Fatalf("fullscreen ordinary keyup = %v, want keyPass", up)
	}
}
