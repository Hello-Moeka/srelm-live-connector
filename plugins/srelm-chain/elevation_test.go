package main

import "testing"

func TestEvaluateForegroundUIPI(t *testing.T) {
	probeCalls := 0
	probe := func() (bool, uint32, string) {
		probeCalls++
		return true, 4242, "AdminGame"
	}

	if blocked, _, _ := evaluateForegroundUIPI(true, true, "fullscreen", probe); blocked || probeCalls != 0 {
		t.Fatalf("elevated process must skip probe, got blocked=%v calls=%d", blocked, probeCalls)
	}
	if blocked, _, _ := evaluateForegroundUIPI(false, false, "fullscreen", probe); blocked || probeCalls != 0 {
		t.Fatalf("inactive lock must skip probe, got blocked=%v calls=%d", blocked, probeCalls)
	}
	if blocked, _, _ := evaluateForegroundUIPI(false, true, "browser", probe); blocked || probeCalls != 0 {
		t.Fatalf("browser mode must skip probe, got blocked=%v calls=%d", blocked, probeCalls)
	}

	blocked, pid, title := evaluateForegroundUIPI(false, true, "fullscreen", probe)
	if !blocked || pid != 4242 || title != "AdminGame" || probeCalls != 1 {
		t.Fatalf("unexpected probe result: blocked=%v pid=%d title=%q calls=%d", blocked, pid, title, probeCalls)
	}
}

func TestUpdateUIPIBlockStateAndBrowserSnapshot(t *testing.T) {
	savedElevated := processElevatedCheck
	savedProbe := foregroundUIPIProbe
	savedDiag := inputDiagText()
	savedBlocked := foregroundUIPIBlocked.Load()
	defer func() {
		processElevatedCheck = savedElevated
		foregroundUIPIProbe = savedProbe
		foregroundUIPIBlocked.Store(savedBlocked)
		inputDiag.Store(savedDiag)
		lastUIPIWarnMu.Lock()
		lastUIPIWarnPID = 0
		lastUIPIWarnMu.Unlock()
	}()

	processElevatedCheck = func() bool { return false }
	inputDiag.Store(inputDiagHooksInstalled)

	foregroundUIPIProbe = func() (bool, uint32, string) {
		return true, 8888, "AdminApp"
	}
	updateUIPIBlockState(true, "fullscreen")
	if !foregroundUIPIBlocked.Load() {
		t.Fatal("expected foregroundUIPIBlocked=true")
	}
	if inputDiagText() != inputDiagUIPIBlocked {
		t.Fatalf("inputDiag = %q, want %q", inputDiagText(), inputDiagUIPIBlocked)
	}
	snap := currentBrowserState()
	if snap.Elevated || !snap.UIPIBlocked {
		t.Fatalf("unexpected snapshot flags: elevated=%v uipiBlocked=%v", snap.Elevated, snap.UIPIBlocked)
	}

	// Same PID repeated call keeps blocked state and tracked PID.
	updateUIPIBlockState(true, "fullscreen")
	lastUIPIWarnMu.Lock()
	warnedPID := lastUIPIWarnPID
	lastUIPIWarnMu.Unlock()
	if warnedPID != 8888 {
		t.Fatalf("lastUIPIWarnPID = %d, want 8888", warnedPID)
	}

	// Clearing block restores hook-installed diagnostic and resets warned PID.
	foregroundUIPIProbe = func() (bool, uint32, string) {
		return false, 0, ""
	}
	updateUIPIBlockState(true, "fullscreen")
	if foregroundUIPIBlocked.Load() {
		t.Fatal("expected foregroundUIPIBlocked=false after leaving admin window")
	}
	if inputDiagText() != inputDiagHooksInstalled {
		t.Fatalf("inputDiag = %q, want %q", inputDiagText(), inputDiagHooksInstalled)
	}
	lastUIPIWarnMu.Lock()
	warnedPID = lastUIPIWarnPID
	lastUIPIWarnMu.Unlock()
	if warnedPID != 0 {
		t.Fatalf("lastUIPIWarnPID = %d, want 0", warnedPID)
	}
}
