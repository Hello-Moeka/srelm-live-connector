package main

import (
	"testing"

	"lockchain-base/internal/eventrules"
	"lockchain-base/internal/events"
)

func TestEventFromTestInputGift(t *testing.T) {
	rule := eventrules.Rule{ID: "g", Event: eventrules.EventGift}
	input := eventrules.TestInput{GiftName: "人气票", Quantity: 2, UID: 1001, UName: "u", Current: 5}
	event := eventFromTestInput(rule, input)
	if event.Kind != eventrules.EventGift {
		t.Fatalf("kind = %q", event.Kind)
	}
	if event.Data["giftName"] != "人气票" {
		t.Fatalf("giftName = %v", event.Data["giftName"])
	}
	if event.User == nil || event.User.UID != 1001 {
		t.Fatalf("user = %+v, want UID 1001", event.User)
	}
}

func TestEventFlowUsesApplyRulesAndSetCount(t *testing.T) {
	doc := eventrules.Document{
		SchemaVersion: eventrules.SchemaVersion,
		Rules: []eventrules.Rule{{
			ID:      "gift-popularity-ticket",
			Title:   "人气票",
			Enabled: true,
			Event:   eventrules.EventGift,
			Match:   eventrules.Match{GiftName: "人气票", MinQuantity: 1},
			Action:  eventrules.Action{Type: eventrules.ActionAdd, Value: 10},
		}},
	}
	var s State
	s.SetCount(0)
	current, _, _ := s.Snapshot()
	event := events.Event{Kind: eventrules.EventGift, Data: map[string]any{
		"giftName": "人气票", "quantity": int64(2),
	}}
	next := eventrules.ApplyRules(doc, event, int64(current))
	if next != 20 {
		t.Fatalf("next = %d, want 20", next)
	}
	s.SetCount(int(next))
	if c, l, _ := s.Snapshot(); c != 20 || !l {
		t.Fatalf("want 20/locked, got %d/%v", c, l)
	}
	// allowNegative subtract may drive the state negative via SetCount.
	sub := eventrules.Rule{
		ID: "sub", Title: "sub", Enabled: true, Event: eventrules.EventInteract,
		Match:  eventrules.Match{InteractType: 2},
		Action: eventrules.Action{Type: eventrules.ActionSubtract, Value: 30, AllowNegative: true},
	}
	interact := events.Event{Kind: eventrules.EventInteract, Data: map[string]any{"msgType": int64(2)}}
	neg := eventrules.ApplyRules(
		eventrules.Document{SchemaVersion: eventrules.SchemaVersion, Rules: []eventrules.Rule{sub}},
		interact, 5,
	)
	if neg != -25 {
		t.Fatalf("neg = %d, want -25", neg)
	}
	s.SetCount(int(neg))
	if c, _, _ := s.Snapshot(); c != -25 {
		t.Fatalf("state = %d, want -25", c)
	}
}

func TestEvaluateTestInputNeverMutatesState(t *testing.T) {
	var s State
	s.SetCount(7)
	before, _, _ := s.Snapshot()
	rule := eventrules.Rule{
		ID: "t", Title: "t", Enabled: true, Event: eventrules.EventGift,
		Match:  eventrules.Match{GiftName: "人气票", MinQuantity: 1},
		Action: eventrules.Action{Type: eventrules.ActionAdd, Value: 10},
	}
	input := eventrules.TestInput{GiftName: "人气票", Quantity: 3, Current: 7}
	event := eventFromTestInput(rule, input)
	result := eventrules.EvaluateRule(rule, event, input.Current)
	if !result.Matched || result.ValueAfter != 37 {
		t.Fatalf("result = %+v, want after=37", result)
	}
	if after, _, _ := s.Snapshot(); after != before {
		t.Fatalf("test-rules mutated state: %d -> %d", before, after)
	}
}
