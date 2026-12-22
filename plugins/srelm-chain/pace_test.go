package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPaceTrackerWarmupAndSteadyWindow(t *testing.T) {
	var p paceTracker
	base := time.Unix(1_700_000_000, 0)

	// Empty state has no speed and "--" ETA.
	empty := p.snapshotAt(100, base)
	if empty.AvgPerMin != 0 || empty.AvgSpeedText != "--" || empty.ETAText != "--" || empty.ETASeconds != -1 {
		t.Fatalf("empty snapshot = %+v, want zero speed and --", empty)
	}

	// Warmup: 10 unlocks over 20s => 0.5/s => 30.0/min, NOT divided by 600s.
	p.recordAt(10, base)
	snap := p.snapshotAt(30, base.Add(20*time.Second))
	if math.Abs(snap.AvgPerMin-30.0) > 0.01 {
		t.Fatalf("warmup avgPerMin = %.4f, want 30.0", snap.AvgPerMin)
	}
	if snap.AvgSpeedText != "30.0次/分" {
		t.Fatalf("warmup speed text = %q, want 30.0次/分", snap.AvgSpeedText)
	}
	if snap.ETASeconds != 60 || snap.ETAText != "1分" {
		t.Fatalf("warmup ETA = %ds/%q, want 60/1分", snap.ETASeconds, snap.ETAText)
	}

	// Full 10-minute window: 10 unlocks still inside 600s boundary at +599s -> ~1.0017/min.
	snapFull := p.snapshotAt(10, base.Add(599*time.Second))
	wantPerMin := 10.0 / 599.0 * 60.0
	if math.Abs(snapFull.AvgPerMin-wantPerMin) > 0.01 {
		t.Fatalf("full window avgPerMin = %.4f, want %.4f", snapFull.AvgPerMin, wantPerMin)
	}

	// Once past 600s, old buckets expire and window resets.
	expired := p.snapshotAt(10, base.Add(600*time.Second))
	if expired.WindowCount != 0 || expired.AvgPerMin != 0 || expired.AvgSpeedText != "--" || expired.ETAText != "--" {
		t.Fatalf("expired snapshot = %+v, want cleared window", expired)
	}

	// Recording after silence restarts activeSinceMs cleanly.
	afterSilence := base.Add(700 * time.Second)
	p.recordAt(5, afterSilence)
	restarted := p.snapshotAt(10, afterSilence.Add(5*time.Second))
	if math.Abs(restarted.AvgPerMin-60.0) > 0.01 {
		t.Fatalf("restarted avgPerMin = %.4f, want 60.0", restarted.AvgPerMin)
	}
}

func TestPaceTrackerClockRollbackAndPersistence(t *testing.T) {
	var p paceTracker
	base := time.Unix(1_700_001_000, 0)
	p.recordAt(12, base)
	p.recordAt(8, base.Add(30*time.Second))

	// Backward clock shift must not clear buckets.
	rolled := p.snapshotAt(40, base.Add(10*time.Second))
	if rolled.WindowCount != 20 {
		t.Fatalf("clock rollback dropped buckets: count=%d, want 20", rolled.WindowCount)
	}

	// Export and import after 10s elapsed.
	exported := p.exportAt(base.Add(40 * time.Second))
	if exported == nil || len(exported.Entries) != 2 {
		t.Fatalf("unexpected exported pace window: %+v", exported)
	}
	var restored paceTracker
	restored.importAt(exported, base.Add(50*time.Second))
	got := restored.snapshotAt(100, base.Add(50*time.Second))
	if got.WindowCount != 20 {
		t.Fatalf("restored windowCount = %d, want 20", got.WindowCount)
	}
	if math.Abs(got.AvgPerMin-24.0) > 0.05 {
		t.Fatalf("restored avgPerMin = %.4f, want 24.0", got.AvgPerMin)
	}

	// Importing stale or invalid entries yields empty state.
	restored.importAt(exported, base.Add(700*time.Second))
	if restored.snapshotAt(10, base.Add(700*time.Second)).WindowCount != 0 {
		t.Fatal("stale pace window must be discarded on import")
	}
	restored.importAt(&persistedPaceWindow{
		LastSec: base.Unix(),
		Entries: [][2]int{{-1, 5}, {paceWindowSec, 5}, {1, 0}, {2, -3}},
	}, base)
	if restored.snapshotAt(10, base).WindowCount != 0 {
		t.Fatal("invalid pace entries must be ignored on import")
	}
}

func TestPaceFormattingBoundaries(t *testing.T) {
	speedCases := []struct {
		v    float64
		want string
	}{
		{0, "--"},
		{-1, "--"},
		{math.NaN(), "--"},
		{math.Inf(1), "--"},
		{0.05, "<0.1次/分"},
		{12.34, "12.3次/分"},
		{99.94, "99.9次/分"},
		{100, "100次/分"},
		{245.6, "246次/分"},
	}
	for _, tc := range speedCases {
		if got := formatChainAvgSpeed(tc.v); got != tc.want {
			t.Fatalf("formatChainAvgSpeed(%v) = %q, want %q", tc.v, got, tc.want)
		}
	}

	etaCases := []struct {
		remaining int
		sec       int64
		active    bool
		want      string
	}{
		{0, -1, false, "--"},
		{0, 0, true, "已完成"},
		{10, -1, false, "--"},
		{10, 0, true, "1秒"},
		{10, 45, true, "45秒"},
		{10, 60, true, "1分"},
		{10, 125, true, "2分5秒"},
		{10, 3600, true, "1小时"},
		{10, 3900, true, "1小时5分"},
		{10, 86400, true, "1天"},
		{10, 93600, true, "1天2小时"},
		{10, 86400 * 100, true, ">99天"},
	}
	for _, tc := range etaCases {
		if got := formatETADuration(tc.remaining, tc.sec, tc.active); got != tc.want {
			t.Fatalf("formatETADuration(%d, %d, %v) = %q, want %q", tc.remaining, tc.sec, tc.active, got, tc.want)
		}
	}
}

func TestStateEndRoundResetsPaceWhileNaturalZeroKeepsWindow(t *testing.T) {
	var s State
	s.Add(2)
	s.PressUnlock()
	s.PressUnlock()
	if snap := s.PaceSnapshot(time.Now()); snap.WindowCount != 2 || snap.ETAText != "已完成" {
		t.Fatalf("natural zero should retain recent window and show 已完成, got %+v", snap)
	}
	s.EndRound()
	if snap := s.PaceSnapshot(time.Now()); snap.WindowCount != 0 || snap.AvgSpeedText != "--" || snap.ETAText != "--" {
		t.Fatalf("EndRound should reset pace tracker, got %+v", snap)
	}
}

func TestRuntimeStatePersistsAndRestoresPaceWindow(t *testing.T) {
	st.EndRound()
	savedStore := runtimeStore
	path := filepath.Join(runtimeStateTestDir(t), "runtime-state.json")
	runtimeStore = &runtimeStateStore{path: path, debounce: time.Millisecond}
	t.Cleanup(func() {
		runtimeStore = savedStore
		st.EndRound()
	})

	st.Add(15)
	st.PressUnlock()
	st.PressUnlock()
	st.PressUnlock()
	runtimeStore.schedule()
	if err := runtimeStore.flushAndClose(); err != nil {
		t.Fatalf("flush runtime state: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read runtime state: %v", err)
	}
	var saved persistedRuntimeState
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatalf("unmarshal runtime state: %v", err)
	}
	if saved.PaceWindow == nil || len(saved.PaceWindow.Entries) == 0 {
		t.Fatalf("expected persisted paceWindow, got %+v", saved)
	}

	st.EndRound()
	runtimeStore = &runtimeStateStore{debounce: time.Millisecond}
	if _, err := configureRuntimeState(path); err != nil {
		t.Fatalf("configureRuntimeState: %v", err)
	}
	if snap := st.PaceSnapshot(time.Now()); snap.WindowCount != 3 {
		t.Fatalf("restored pace window count = %d, want 3", snap.WindowCount)
	}
}
