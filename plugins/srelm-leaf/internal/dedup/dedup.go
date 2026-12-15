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

type EventWindow struct {
	mu       sync.Mutex
	ttl      time.Duration
	maxItems int
	seen     map[string]time.Time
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

func (w *EventWindow) MarkIfNew(id string) bool {
	if id == "" {
		return false
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.now()
	for k, seenAt := range w.seen {
		if now.Sub(seenAt) >= w.ttl {
			delete(w.seen, k)
		}
	}
	if seenAt, ok := w.seen[id]; ok && now.Sub(seenAt) < w.ttl {
		return false
	}
	if len(w.seen) >= w.maxItems {
		// Evict one oldest entry to preserve bounded memory
		var oldestKey string
		var oldestTime time.Time
		for k, t := range w.seen {
			if oldestKey == "" || t.Before(oldestTime) {
				oldestKey = k
				oldestTime = t
			}
		}
		if oldestKey != "" {
			delete(w.seen, oldestKey)
		}
	}
	w.seen[id] = now
	return true
}

func (w *EventWindow) Len() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.now()
	for k, seenAt := range w.seen {
		if now.Sub(seenAt) >= w.ttl {
			delete(w.seen, k)
		}
	}
	return len(w.seen)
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
