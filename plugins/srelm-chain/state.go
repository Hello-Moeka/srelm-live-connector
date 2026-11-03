package main

import "sync"

// Round states: idle, locked, hidden (emergency).
type State struct {
	mu     sync.Mutex
	Count  int
	Locked bool
	Hidden bool
}

func (s *State) Add(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Count += n
	if s.Count < 0 {
		s.Count = 0
	}
	if s.Count > 0 && !s.Hidden {
		s.Locked = true
	}
	if s.Count == 0 {
		s.Locked = false
	}
}

// SetCount replaces the absolute count with n.
// Unlike Add it keeps negative values so allowNegative rules can go below zero.
// Locking follows the same policy as Add: positive + visible => locked,
// zero or negative => unlocked; hidden positive leaves Locked untouched.
func (s *State) SetCount(n int) {
	s.UpdateCount(func(int) int { return n })
}

func (s *State) UpdateCount(update func(current int) int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Count = update(s.Count)
	if s.Count > 0 && !s.Hidden {
		s.Locked = true
	}
	if s.Count <= 0 {
		s.Locked = false
	}
}

func (s *State) PressUnlock() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.Locked || s.Hidden || s.Count <= 0 {
		return
	}
	s.Count--
	if s.Count == 0 {
		s.Locked = false
	}
}

func (s *State) Emergency() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.Locked {
		return
	}
	s.Hidden = true
}

func (s *State) Resume() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Hidden = false
	s.Locked = s.Count > 0
}

func (s *State) EndRound() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Count = 0
	s.Locked = false
	s.Hidden = false
}

func (s *State) Snapshot() (count int, locked, hidden bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Count, s.Locked, s.Hidden
}
