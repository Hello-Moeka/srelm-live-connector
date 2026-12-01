package main

import (
	"fmt"
	"testing"
)

func TestSeenEventIDDropsReplay(t *testing.T) {
	resetSeenEventIDs()
	if seenEventID("evt-1") {
		t.Fatal("first delivery must not be a replay")
	}
	if !seenEventID("evt-1") {
		t.Fatal("second delivery of the same ID must be dropped")
	}
	if seenEventID("evt-2") {
		t.Fatal("different ID must not be dropped")
	}
}

func TestSeenEventIDsAreBounded(t *testing.T) {
	s := newSeenEventIDs(4)
	for i := 0; i < 6; i++ {
		if s.seenOrRecord(fmt.Sprintf("id-%d", i)) {
			t.Fatalf("id-%d first sighting must not be a replay", i)
		}
	}
	if len(s.set) > 4 || len(s.order) > 4 {
		t.Fatalf("window grew unbounded: %d ids", len(s.set))
	}
	// The last 4 IDs are still known: re-sighting them reports a replay.
	for _, id := range []string{"id-2", "id-3", "id-4", "id-5"} {
		if !s.seenOrRecord(id) {
			t.Fatalf("%s should still be inside the window", id)
		}
	}
	// The oldest IDs were evicted: re-sighting them looks like a first sight.
	fresh := newSeenEventIDs(4)
	for i := 0; i < 6; i++ {
		fresh.seenOrRecord(fmt.Sprintf("id-%d", i))
	}
	if fresh.seenOrRecord("id-0") {
		t.Fatal("id-0 should have been evicted from the bounded window")
	}
}

func TestSeenEventIDIgnoresEmpty(t *testing.T) {
	resetSeenEventIDs()
	if seenEventID("") {
		t.Fatal("empty ID must never count as a replay")
	}
}

func TestSeenEventIDsSnapshotAndRestore(t *testing.T) {
	s := newSeenEventIDs(3)
	s.restore([]string{"old", "new", "new", "latest", "newest"})
	got := s.snapshot()
	want := []string{"new", "latest", "newest"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("restored window = %v, want %v", got, want)
	}
	if !s.seenOrRecord("new") || !s.seenOrRecord("latest") || !s.seenOrRecord("newest") {
		t.Fatal("restored IDs must remain deduplicated")
	}
	if s.seenOrRecord("old") {
		t.Fatal("IDs older than the capacity must not be restored as seen")
	}
}
