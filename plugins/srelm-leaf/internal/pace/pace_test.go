package pace

import (
	"encoding/json"
	"math"
	"testing"
	"time"
)

func TestParseSaveStateAndSnapshot(t *testing.T) {
	now := time.Unix(1_700_000_600, 0)
	// Simulate 30 leaves collected in the last 30s, 60 remaining.
	raw := json.RawMessage(`{
		"version": 3,
		"shiftCollected": 30,
		"remainingLeaves": 60,
		"paceWindow": {
			"activeSinceMs": 1700000570000,
			"lastSec": 1700000600,
			"entries": [[0, 30]]
		},
		"futureField": "ignored"
	}`)
	st := ParseSaveState(raw)
	if st.RemainingLeaves != 60 || !st.HasCollected {
		t.Fatalf("unexpected parsed state: %+v", st)
	}
	snap := st.Snapshot(now)
	if math.Abs(snap.AvgPerMin-60.0) > 0.01 {
		t.Fatalf("avgPerMin = %.4f, want 60.0", snap.AvgPerMin)
	}
	if snap.AvgSpeedText != "60.0叶/分" || snap.ETAText != "1分" || snap.ETASeconds != 60 {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}

	// Expired after 10 minutes.
	expired := st.Snapshot(now.Add(600 * time.Second))
	if expired.AvgSpeedText != "--" || expired.ETAText != "--" || expired.ETASeconds != -1 {
		t.Fatalf("expected expired snapshot, got %+v", expired)
	}
}

func TestParseSaveStateFallbackLegacyRemaining(t *testing.T) {
	raw := json.RawMessage(`{
		"shiftCollected": 10,
		"pendingSegs": [{"count": 25}, {"count": 15}],
		"board": {"leaves": [1,2,3,4,5,6,7, 8,9,10,11,12,13,14]}
	}`)
	st := ParseSaveState(raw)
	if st.RemainingLeaves != 42 {
		t.Fatalf("legacy remainingLeaves = %d, want 42", st.RemainingLeaves)
	}
	snap := st.Snapshot(time.Now())
	if snap.AvgSpeedText != "--" || snap.ETAText != "--" {
		t.Fatalf("unexpected empty pace snapshot: %+v", snap)
	}
}

func TestFormatAvgSpeedAndETA(t *testing.T) {
	cases := []struct {
		speed float64
		want  string
	}{
		{0, "--"},
		{0.05, "<0.1叶/分"},
		{12.34, "12.3叶/分"},
		{125.6, "126叶/分"},
		{1250, "1.3K叶/分"},
		{1500000, "1.5M叶/分"},
	}
	for _, tc := range cases {
		if got := FormatAvgSpeed(tc.speed); got != tc.want {
			t.Fatalf("FormatAvgSpeed(%v) = %q, want %q", tc.speed, got, tc.want)
		}
	}

	if got := FormatETADuration(0, 0, true); got != "已完成" {
		t.Fatalf("completed ETA = %q, want 已完成", got)
	}
	if got := FormatETADuration(0, -1, false); got != "--" {
		t.Fatalf("idle ETA = %q, want --", got)
	}
	if got := FormatETADuration(10, 45, true); got != "45秒" {
		t.Fatalf("45s ETA = %q", got)
	}
	if got := FormatETADuration(10, 125, true); got != "2分5秒" {
		t.Fatalf("125s ETA = %q", got)
	}
	if got := FormatETADuration(10, 3900, true); got != "1小时5分" {
		t.Fatalf("3900s ETA = %q", got)
	}
	if got := FormatETADuration(10, 93600, true); got != "1天2小时" {
		t.Fatalf("93600s ETA = %q", got)
	}
	if got := FormatETADuration(10, 86400*100, true); got != ">99天" {
		t.Fatalf("100d ETA = %q", got)
	}
}
