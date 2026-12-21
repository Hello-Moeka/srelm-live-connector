package dedup

import (
	"fmt"
	"testing"
	"time"
)

func TestEventWindowTTLAndFIFOCap(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	win := NewEventWindow(5*time.Minute, 3)
	win.now = func() time.Time { return now }

	if !win.MarkIfNew("a") || !win.MarkIfNew("b") || !win.MarkIfNew("c") {
		t.Fatal("expected initial unique IDs to be accepted")
	}
	if win.MarkIfNew("a") {
		t.Fatal("expected duplicate ID 'a' to be rejected")
	}
	if win.Len() != 3 {
		t.Fatalf("expected Len=3, got %d", win.Len())
	}

	// Adding 4th item at maxItems=3 must evict oldest ('a') in FIFO order
	if !win.MarkIfNew("d") {
		t.Fatal("expected 'd' to be accepted")
	}
	if win.Len() != 3 {
		t.Fatalf("expected Len=3 after FIFO eviction, got %d", win.Len())
	}
	// 'a' was evicted, so it should be treated as new again (and evict 'b')
	if !win.MarkIfNew("a") {
		t.Fatal("expected evicted 'a' to be accepted as new")
	}
	if win.MarkIfNew("c") {
		t.Fatal("expected 'c' to still be deduplicated")
	}

	// Advancing past TTL expires all remaining entries
	now = now.Add(6 * time.Minute)
	if win.Len() != 0 {
		t.Fatalf("expected Len=0 after TTL expiry, got %d", win.Len())
	}
	if !win.MarkIfNew("c") || !win.MarkIfNew("d") {
		t.Fatal("expected expired IDs to be accepted again")
	}
}

func TestEventWindowCompactionUnderBurst(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	win := NewEventWindow(time.Minute, 64)
	win.now = func() time.Time { return now }

	for i := 0; i < 1000; i++ {
		id := fmt.Sprintf("ev-%d", i)
		if !win.MarkIfNew(id) {
			t.Fatalf("expected %s to be new", id)
		}
		now = now.Add(50 * time.Millisecond)
	}
	if win.Len() > 64 {
		t.Fatalf("expected Len <= 64, got %d", win.Len())
	}
}

func TestEventWindowReset(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	win := NewEventWindow(5*time.Minute, 10)
	win.now = func() time.Time { return now }

	if !win.MarkIfNew("ev-reset-1") {
		t.Fatal("expected initial id to be accepted")
	}
	if win.MarkIfNew("ev-reset-1") {
		t.Fatal("expected duplicate id to be rejected before Reset")
	}
	win.Reset()
	if win.Len() != 0 {
		t.Fatalf("expected Len=0 after Reset, got %d", win.Len())
	}
	if !win.MarkIfNew("ev-reset-1") {
		t.Fatal("expected same id to be accepted again after Reset")
	}
}
