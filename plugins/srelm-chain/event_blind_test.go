package main

import (
	"testing"
	"time"

	"srelm-chain/internal/eventrules"
	"srelm-chain/internal/events"
)

// blindBoxRules mirrors a deliberate user setup: one rule watches the blind
// box name (心动盲盒) and another watches the unboxed gift (爱心抱枕). Both
// must fire for the same blind-box event.
func blindBoxRules() eventrules.Document {
	return eventrules.Document{
		SchemaVersion: eventrules.SchemaVersion,
		Rules: []eventrules.Rule{
			{
				ID: "blind-box", Title: "心动盲盒", Enabled: true, Event: eventrules.EventGift,
				Match:  eventrules.Match{GiftName: "心动盲盒", MinQuantity: 1},
				Action: eventrules.Action{Type: eventrules.ActionAdd, Value: 10},
			},
			{
				ID: "unboxed-gift", Title: "爱心抱枕", Enabled: true, Event: eventrules.EventGift,
				Match:  eventrules.Match{GiftName: "爱心抱枕", MinQuantity: 1},
				Action: eventrules.Action{Type: eventrules.ActionAdd, Value: 20},
			},
		},
	}
}

func blindBoxEvent(id string) events.Event {
	return events.Event{
		SchemaVersion: events.SchemaVersion,
		ID:            id,
		Kind:          eventrules.EventGift,
		Source:        "bilibili",
		TS:            time.Now().UTC().Format(time.RFC3339),
		User:          &events.User{UID: 10450385, Uname: "test-user"},
		Data: map[string]any{
			"giftName":      "爱心抱枕",
			"blindGiftName": "心动盲盒",
			"quantity":      float64(1),
			"unitPrice":     float64(10),
		},
	}
}

// apply Validated event the same way the main loop does: validate, drop ID
// replays, then apply rules atomically.
func applyValidatedEvent(t *testing.T, doc eventrules.Document, s *State, e events.Event) bool {
	t.Helper()
	if err := validateIncomingEvent(e); err != nil {
		t.Fatalf("test event invalid: %v", err)
	}
	if seenEventID(e.ID) {
		return false
	}
	changed := false
	s.UpdateCount(func(current int) int {
		next := eventrules.ApplyRules(doc, e, int64(current))
		changed = next != int64(current)
		return int(next)
	})
	return changed
}

func TestBlindBoxNameAndUnboxedGiftBothFire(t *testing.T) {
	resetSeenEventIDs()
	doc := blindBoxRules()
	var s State
	if !applyValidatedEvent(t, doc, &s, blindBoxEvent("blind-1")) {
		t.Fatal("blind-box event was not applied")
	}
	if c, _, _ := s.Snapshot(); c != 30 {
		t.Fatalf("count = %d, want 30 (10 blind-box + 20 unboxed)", c)
	}
}

func TestBlindBoxReplayWithSameIDAppliesOnce(t *testing.T) {
	resetSeenEventIDs()
	doc := blindBoxRules()
	var s State
	event := blindBoxEvent("blind-replay-1")
	if !applyValidatedEvent(t, doc, &s, event) {
		t.Fatal("first delivery was not applied")
	}
	if applied := applyValidatedEvent(t, doc, &s, event); applied {
		t.Fatal("replay with the same event.ID must not apply twice")
	}
	if c, _, _ := s.Snapshot(); c != 30 {
		t.Fatalf("count = %d, want 30 after replay", c)
	}
	// A genuinely new delivery (different ID, same content) still counts.
	followUp := blindBoxEvent("blind-replay-2")
	if !applyValidatedEvent(t, doc, &s, followUp) {
		t.Fatal("new event ID with the same content must still apply")
	}
	if c, _, _ := s.Snapshot(); c != 60 {
		t.Fatalf("count = %d, want 60 after follow-up", c)
	}
}
