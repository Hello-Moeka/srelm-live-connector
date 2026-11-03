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
	s.order = append(s.order, id)
	for len(s.order) > s.capacity {
		oldest := s.order[0]
		s.order = s.order[1:]
		delete(s.set, oldest)
	}
	return false
}

// seenEventID records id in the process-wide window. Test code can reset the
// window with resetSeenEventIDs.
func seenEventID(id string) bool { return seenEvents.seenOrRecord(id) }

func resetSeenEventIDs() { seenEvents = newSeenEventIDs(maxSeenEventIDs) }
