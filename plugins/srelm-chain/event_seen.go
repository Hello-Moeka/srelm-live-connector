package main

import "sync"

const maxSeenEventIDs = 1024

// seenEventIDs is a bounded FIFO set of recently applied event IDs. The base
// may redeliver the same event after a reconnect; replaying it would add
// chain counts twice, so repeats inside the window are dropped.
type seenEventIDs struct {
	mu       sync.Mutex
	set      map[string]struct{}
	order    []string
	capacity int
}

var seenEvents = newSeenEventIDs(maxSeenEventIDs)

func newSeenEventIDs(capacity int) *seenEventIDs {
	if capacity <= 0 {
		capacity = maxSeenEventIDs
	}
	return &seenEventIDs{set: make(map[string]struct{}, capacity), capacity: capacity}
}

// seenOrRecord reports whether id was already applied. Empty IDs are never
// deduplicated (they fail events.Validate before reaching here) and return
// false without recording.
func (s *seenEventIDs) seenOrRecord(id string) bool {
	if id == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.set[id]; ok {
		return true
	}
	s.set[id] = struct{}{}
	if s.capacity > 0 && len(s.order) >= s.capacity {
		for len(s.order) >= s.capacity {
			delete(s.set, s.order[0])
			copy(s.order, s.order[1:])
			s.order = s.order[:len(s.order)-1]
		}
	}
	s.order = append(s.order, id)
	return false
}

func (s *seenEventIDs) has(id string) bool {
	if id == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.set[id]
	return ok
}

func (s *seenEventIDs) snapshot() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.order...)
}

func (s *seenEventIDs) restore(ids []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.set = make(map[string]struct{}, s.capacity)
	s.order = s.order[:0]
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, ok := s.set[id]; ok {
			continue
		}
		s.set[id] = struct{}{}
		s.order = append(s.order, id)
		for len(s.order) > s.capacity {
			oldest := s.order[0]
			s.order = s.order[1:]
			delete(s.set, oldest)
		}
	}
}

func isSeenEventID(id string) bool {
	return seenEvents.has(id)
}

func recordSeenEventID(id string) {
	if id == "" {
		return
	}
	if !seenEvents.seenOrRecord(id) {
		scheduleRuntimeStateSave()
	}
}

// seenEventID records id in the process-wide window. Test code can reset the
// window with resetSeenEventIDs.
func seenEventID(id string) bool {
	seen := seenEvents.seenOrRecord(id)
	if !seen && id != "" {
		scheduleRuntimeStateSave()
	}
	return seen
}

func seenEventSnapshot() []string {
	return seenEvents.snapshot()
}

func restoreSeenEventIDs(ids []string) {
	seenEvents.restore(ids)
}

func resetSeenEventIDs() {
	seenEvents.restore(nil)
}
