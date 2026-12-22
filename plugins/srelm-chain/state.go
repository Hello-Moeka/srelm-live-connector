package main

import (
	"math"
	"sync"
	"time"
)

func clampChainCount(n int) int {
	if n > math.MaxInt32 {
		return math.MaxInt32
	}
	if n < math.MinInt32 {
		return math.MinInt32
	}
	return n
}

// Round states: idle, locked, hidden (emergency).
type State struct {
	mu       sync.Mutex
	Count    int
	Locked   bool
	Hidden   bool
	revision uint64
	pace     paceTracker
}

func (s *State) Add(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sum := int64(s.Count) + int64(n)
	if sum > math.MaxInt32 {
		sum = math.MaxInt32
	}
	if sum <= 0 {
		sum = 0
	}
	s.Count = int(sum)
	if s.Count > 0 && !s.Hidden {
		s.Locked = true
	}
	if s.Count == 0 {
		s.Locked = false
		s.Hidden = false
	}
	s.revision++
}

// SetCount replaces the absolute count with n.
// Unlike Add it keeps negative values so allowNegative rules can go below zero.
// Locking follows the same policy as Add: positive + visible => locked,
// zero or negative => unlocked; non-positive clears Hidden so future rounds lock cleanly.
func (s *State) SetCount(n int) {
	s.UpdateCount(func(int) int { return n })
}

func (s *State) UpdateCount(update func(current int) int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Count = clampChainCount(update(s.Count))
	if s.Count > 0 && !s.Hidden {
		s.Locked = true
	}
	if s.Count <= 0 {
		s.Locked = false
		s.Hidden = false
	}
	s.revision++
}

func (s *State) PressUnlock() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.Locked || s.Hidden || s.Count <= 0 {
		return
	}
	s.Count--
	s.pace.recordAt(1, time.Now())
	if s.Count == 0 {
		s.Locked = false
	}
	s.revision++
}

func (s *State) Emergency() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.Locked {
		return
	}
	s.Hidden = true
	s.revision++
}

func (s *State) Resume() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Hidden = false
	s.Locked = s.Count > 0
	s.revision++
}

func (s *State) EndRound() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Count = 0
	s.Locked = false
	s.Hidden = false
	s.pace.reset()
	s.revision++
}

func (s *State) Snapshot() (count int, locked, hidden bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Count, s.Locked, s.Hidden
}

// SnapshotWithRevision returns all state fields needed by the hook and
// overlay paths from one lock acquisition. This prevents a count/revision
// mismatch from being observed between separate Snapshot and Revision calls.
func (s *State) SnapshotWithRevision() (count int, locked, hidden bool, revision uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Count, s.Locked, s.Hidden, s.revision
}

// RestorePersisted restores the count from a previous process, but deliberately
// starts hidden and unlocked so a restored round cannot take over input before
// the user explicitly starts the resume countdown.
func (s *State) RestorePersisted(count int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	count = clampChainCount(count)
	if count > 0 {
		s.Count = count
		s.Locked = false
		s.Hidden = true
	} else {
		s.Count = count
		s.Locked = false
		s.Hidden = false
	}
	s.revision++
}

// HoldForResumeCountdown keeps the round hidden and unlocks input while the
// ten-second resume delay is in progress.
func (s *State) HoldForResumeCountdown() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Count <= 0 {
		s.Count = 0
		s.Locked = false
		s.Hidden = false
	} else {
		s.Locked = false
		s.Hidden = true
	}
	s.revision++
}

func (s *State) Revision() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.revision
}

func (s *State) PaceSnapshot(now time.Time) paceSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pace.snapshotAt(s.Count, now)
}

func (s *State) ExportPace(now time.Time) *persistedPaceWindow {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pace.exportAt(now)
}

func (s *State) RestorePace(raw *persistedPaceWindow, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pace.importAt(raw, now)
}
