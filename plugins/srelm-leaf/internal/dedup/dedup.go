package dedup

import (
	"math"
	"sync"
	"time"
)

const (
	DefaultWindowTTL = 5 * time.Minute
	DefaultMaxItems  = 4096
)

type dedupEntry struct {
	id     string
	seenAt time.Time
}

type EventWindow struct {
	mu       sync.Mutex
	ttl      time.Duration
	maxItems int
	seen     map[string]time.Time
	order    []dedupEntry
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

func (w *EventWindow) compactOrderLocked() {
	if w.head > 256 && w.head*2 >= len(w.order) {
		rem := len(w.order) - w.head
		copy(w.order, w.order[w.head:])
		for i := rem; i < len(w.order); i++ {
			w.order[i] = dedupEntry{}
		}
		w.order = w.order[:rem]
		w.head = 0
	}
}

func (w *EventWindow) pruneExpiredLocked(now time.Time) {
	for w.head < len(w.order) {
		e := w.order[w.head]
		if now.Sub(e.seenAt) < w.ttl {
			break
		}
		if cur, ok := w.seen[e.id]; ok && cur.Equal(e.seenAt) && now.Sub(cur) >= w.ttl {
			delete(w.seen, e.id)
		}
		w.order[w.head] = dedupEntry{}
		w.head++
	}
	w.compactOrderLocked()
}

func (w *EventWindow) MarkIfNew(id string) bool {
	if id == "" {
		return false
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.now()
	w.pruneExpiredLocked(now)
	if seenAt, ok := w.seen[id]; ok && now.Sub(seenAt) < w.ttl {
		return false
	}
	for len(w.seen) >= w.maxItems && w.head < len(w.order) {
		e := w.order[w.head]
		w.order[w.head] = dedupEntry{}
		w.head++
		if cur, ok := w.seen[e.id]; ok && cur.Equal(e.seenAt) {
			delete(w.seen, e.id)
		}
	}
	w.compactOrderLocked()
	w.seen[id] = now
	w.order = append(w.order, dedupEntry{id: id, seenAt: now})
	return true
}

func (w *EventWindow) Len() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.pruneExpiredLocked(w.now())
	return len(w.seen)
}

func (w *EventWindow) Reset() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.seen = make(map[string]time.Time)
	w.order = nil
	w.head = 0
}

// GuardAmount calculates Bilibili guard RMB price * quantity.
// 3 = 舰长 (198), 2 = 提督 (1998), 1 = 总督 (19998).
func GuardAmount(level, quantity int64) (int64, bool) {
	var unit int64
	switch level {
	case 3:
		unit = 198
	case 2:
		unit = 1998
	case 1:
		unit = 19998
	default:
		return 0, false
	}
	if quantity <= 0 || unit > math.MaxInt64/quantity {
		return 0, false
	}
	return unit * quantity, true
}
