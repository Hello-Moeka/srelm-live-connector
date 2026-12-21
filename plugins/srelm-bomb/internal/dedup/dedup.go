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

// Snapshot returns up to maxIDs most recent non-expired event IDs for persistence.
func (w *EventWindow) Snapshot(maxIDs int) []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.now()
	w.pruneLocked(now)
	if len(w.seen) == 0 {
		return nil
	}
	out := make([]string, 0, len(w.order)-w.head)
	seenOut := make(map[string]struct{}, len(w.seen))
	for i := len(w.order) - 1; i >= w.head; i-- {
		e := w.order[i]
		if _, dup := seenOut[e.id]; dup {
			continue
		}
		if cur, ok := w.seen[e.id]; ok && cur.Equal(e.seenAt) {
			seenOut[e.id] = struct{}{}
			out = append(out, e.id)
			if maxIDs > 0 && len(out) >= maxIDs {
				break
			}
		}
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

// Restore seeds the deduplication window with previously persisted event IDs.
func (w *EventWindow) Restore(ids []string) {
	if len(ids) == 0 {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.now()
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, ok := w.seen[id]; ok {
			continue
		}
		if len(w.seen) >= w.maxItems {
			break
		}
		w.seen[id] = now
		w.order = append(w.order, entry{id: id, seenAt: now})
	}
}
