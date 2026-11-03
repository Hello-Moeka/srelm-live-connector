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
