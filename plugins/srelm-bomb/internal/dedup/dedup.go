package dedup

import (
	"sync"
	"time"
)

const (
	DefaultWindowTTL = 5 * time.Minute
	DefaultMaxItems  = 4096
)

type entry struct {
	id     string
	seenAt time.Time
}

// EventWindow provides bounded idempotent deduplication keyed by event ID.
type EventWindow struct {
	mu       sync.Mutex
	ttl      time.Duration
	maxItems int
	seen     map[string]time.Time
	order    []entry
	head     int
	now      func() time.Time
}

func NewEventWindow(ttl time.Duration, maxItems int) *EventWindow {
	if ttl <= 0 {
		ttl = DefaultWindowTTL
	}
	if maxItems <= 0 {
		maxItems = DefaultMaxItems
	}
	return &EventWindow{
		ttl:      ttl,
		maxItems: maxItems,
		seen:     make(map[string]time.Time),
		now:      time.Now,
	}
}

func (w *EventWindow) compactLocked() {
	if w.head > 256 && w.head*2 >= len(w.order) {
		rem := len(w.order) - w.head
		copy(w.order, w.order[w.head:])
		for i := rem; i < len(w.order); i++ {
			w.order[i] = entry{}
		}
		w.order = w.order[:rem]
		w.head = 0
	}
}

func (w *EventWindow) pruneLocked(now time.Time) {
	for w.head < len(w.order) {
		e := w.order[w.head]
		if now.Sub(e.seenAt) < w.ttl {
			break
		}
		if cur, ok := w.seen[e.id]; ok && cur.Equal(e.seenAt) && now.Sub(cur) >= w.ttl {
			delete(w.seen, e.id)
		}
		w.order[w.head] = entry{}
		w.head++
	}
	w.compactLocked()
}

// MarkIfNew returns true if id has not been seen within the active window.
func (w *EventWindow) MarkIfNew(id string) bool {
	if id == "" {
		return false
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.now()
	w.pruneLocked(now)
	if seenAt, ok := w.seen[id]; ok && now.Sub(seenAt) < w.ttl {
		return false
	}
	for len(w.seen) >= w.maxItems && w.head < len(w.order) {
		e := w.order[w.head]
		w.order[w.head] = entry{}
		w.head++
		if cur, ok := w.seen[e.id]; ok && cur.Equal(e.seenAt) {
			delete(w.seen, e.id)
		}
	}
	w.compactLocked()
	w.seen[id] = now
	w.order = append(w.order, entry{id: id, seenAt: now})
	return true
}

func (w *EventWindow) Len() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.pruneLocked(w.now())
	return len(w.seen)
}
