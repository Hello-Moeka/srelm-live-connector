package main

import "testing"

func TestSetCountKeepsNegative(t *testing.T) {
	var s State
	s.SetCount(-5)
	if c, l, _ := s.Snapshot(); c != -5 || l {
		t.Fatalf("want -5/unlocked, got %d/%v", c, l)
	}
	// Existing key logic stays: negative count never triggers a decrement.
	s.PressUnlock()
	if c, _, _ := s.Snapshot(); c != -5 {
		t.Fatalf("negative count must not decrement, got %d", c)
	}
}

func TestSetCountLockPolicy(t *testing.T) {
	var s State
	s.SetCount(3)
	if c, l, _ := s.Snapshot(); c != 3 || !l {
		t.Fatalf("want 3/locked, got %d/%v", c, l)
	}
	s.SetCount(0)
	if c, l, _ := s.Snapshot(); c != 0 || l {
		t.Fatalf("want 0/idle, got %d/%v", c, l)
	}
}

func TestAddStillClampsWhileSetCountAllowsNegative(t *testing.T) {
	var s State
	s.Add(-10)
	if c, _, _ := s.Snapshot(); c != 0 {
		t.Fatalf("Add must clamp at zero, got %d", c)
	}
	s.SetCount(-10)
	if c, _, _ := s.Snapshot(); c != -10 {
		t.Fatalf("SetCount must keep negative, got %d", c)
	}
}

func TestRestorePersistedStartsHiddenAndUnlocked(t *testing.T) {
	var s State
	s.RestorePersisted(12)
	if c, l, h := s.Snapshot(); c != 12 || l || !h {
		t.Fatalf("restored state = %d/%v/%v, want 12/false/true", c, l, h)
	}
}

func TestRestorePersistedKeepsNegativeCount(t *testing.T) {
	var s State
	s.RestorePersisted(-4)
	if c, l, h := s.Snapshot(); c != -4 || l || h {
		t.Fatalf("negative restore = %d/%v/%v, want -4/false/false", c, l, h)
	}
}

func TestHoldForResumeCountdownKeepsInputReleased(t *testing.T) {
	var s State
	s.SetCount(8)
	s.HoldForResumeCountdown()
	if c, l, h := s.Snapshot(); c != 8 || l || !h {
		t.Fatalf("countdown state = %d/%v/%v, want 8/false/true", c, l, h)
	}
}

func TestSnapshotWithRevisionIsConsistent(t *testing.T) {
	var s State
	s.SetCount(3)
	count, locked, hidden, firstRevision := s.SnapshotWithRevision()
	if count != 3 || !locked || hidden {
		t.Fatalf("snapshot = %d/%v/%v, want 3/true/false", count, locked, hidden)
	}

	s.Emergency()
	count, locked, hidden, secondRevision := s.SnapshotWithRevision()
	if count != 3 || !locked || !hidden {
		t.Fatalf("hidden snapshot = %d/%v/%v, want 3/true/true", count, locked, hidden)
	}
	if secondRevision <= firstRevision {
		t.Fatalf("revision did not advance: %d -> %d", firstRevision, secondRevision)
	}
}

func TestZeroCountClearsHiddenAcrossRounds(t *testing.T) {
	var s State
	s.SetCount(5)
	s.Emergency()
	s.SetCount(0)
	if c, l, h := s.Snapshot(); c != 0 || l || h {
		t.Fatalf("after clearing count = %d/%v/%v, want 0/false/false", c, l, h)
	}
	s.Add(2)
	if c, l, h := s.Snapshot(); c != 2 || !l || h {
		t.Fatalf("next round after zero = %d/%v/%v, want 2/true/false", c, l, h)
	}
}
