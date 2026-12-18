package main

import (
	"encoding/json"
	"testing"

	"srelm-chain/internal/eventrules"
	"srelm-chain/internal/events"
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

	// Multiply rule doubles sequentially and across gift quantity, and huge quantities clamp safely.
	mulDoc := eventrules.Document{
		SchemaVersion: eventrules.SchemaVersion,
		Rules: []eventrules.Rule{{
			ID:      "gift-mul",
			Title:   "摩天轮翻倍",
			Enabled: true,
			Event:   eventrules.EventGift,
			Match:   eventrules.Match{GiftName: "摩天轮", MinQuantity: 1},
			Action:  eventrules.Action{Type: eventrules.ActionMultiply, Value: 2},
		}},
	}
	s.SetCount(100)
	cur, _, _ := s.Snapshot()
	gotTwo := eventrules.ApplyRules(mulDoc, events.Event{
		Kind: eventrules.EventGift,
		Data: map[string]any{"giftName": "摩天轮", "quantity": int64(2)},
	}, int64(cur))
	if gotTwo != 400 {
		t.Fatalf("100 x2 x2 = %d, want 400", gotTwo)
	}
	s.SetCount(int(gotTwo))
	if c, _, _ := s.Snapshot(); c != 400 {
		t.Fatalf("state = %d, want 400", c)
	}

	hugeNext := eventrules.ApplyRules(mulDoc, events.Event{
		Kind: eventrules.EventGift,
		Data: map[string]any{"giftName": "摩天轮", "quantity": int64(1000000)},
	}, 400)
	if hugeNext < 0 {
		t.Fatalf("huge multiply should saturate instead of overflowing negative, got %d", hugeNext)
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

func TestIncomingEventToleratesFutureBaseFields(t *testing.T) {
	doc := eventrules.Document{
		SchemaVersion: eventrules.SchemaVersion,
		Rules: []eventrules.Rule{
			{
				ID: "g1", Title: "gift", Enabled: true, Event: eventrules.EventGift,
				Match:  eventrules.Match{GiftName: "人气票", MinQuantity: 1},
				Action: eventrules.Action{Type: eventrules.ActionAdd, Value: 5},
			},
			{
				ID: "d1", Title: "danmu", Enabled: true, Event: eventrules.EventDanmu,
				Match:  eventrules.Match{Text: "锁", TextMode: eventrules.TextContains},
				Action: eventrules.Action{Type: eventrules.ActionAdd, Value: 2},
			},
			{
				ID: "sc1", Title: "sc", Enabled: true, Event: eventrules.EventSuperChat,
				Match:  eventrules.Match{MinAmount: 30},
				Action: eventrules.Action{Type: eventrules.ActionAdd, Value: 1},
			},
			{
				ID: "gu1", Title: "guard", Enabled: true, Event: eventrules.EventGuard,
				Match:  eventrules.Match{GuardLevel: 3, MinQuantity: 1},
				Action: eventrules.Action{Type: eventrules.ActionAdd, Value: 20},
			},
			{
				ID: "in1", Title: "interact", Enabled: true, Event: eventrules.EventInteract,
				Match:  eventrules.Match{InteractType: 2},
				Action: eventrules.Action{Type: eventrules.ActionAdd, Value: 3},
			},
		},
	}

	fixtures := []struct {
		name     string
		raw      string
		wantNext int64
	}{
		{
			name:     "gift with unknown fields",
			raw:      `{"schemaVersion":1,"id":"f-gift","kind":"gift","source":"bilibili","ts":"2026-12-15T12:00:00Z","futureTop":"x","user":{"uid":1001,"uname":"观众A","face":"https://i0.hdslb.com/bfs/face/a.jpg","medal":{"level":12}},"data":{"giftName":"人气票","quantity":2,"unitPrice":0.1,"comboId":"c-1","extraMeta":{"k":"v"}}}`,
			wantNext: 10,
		},
		{
			name:     "danmu with unknown fields",
			raw:      `{"schemaVersion":1,"id":"f-danmu","kind":"danmu","source":"bilibili","ts":"2026-12-15T12:00:01Z","futureTop":1,"user":{"uid":1002,"uname":"观众B","face":"https://i0.hdslb.com/bfs/face/b.jpg","vip":true},"data":{"text":"来把锁","color":"#FFFFFF"}}`,
			wantNext: 2,
		},
		{
			name:     "superchat with unknown fields",
			raw:      `{"schemaVersion":1,"id":"f-sc","kind":"superchat","source":"bilibili","ts":"2026-12-15T12:00:02Z","user":{"uid":1003,"uname":"老板","face":"https://i0.hdslb.com/bfs/face/c.jpg"},"data":{"text":"加油","amount":30,"durationSec":60}}`,
			wantNext: 30,
		},
		{
			name:     "guard with unknown fields",
			raw:      `{"schemaVersion":1,"id":"f-guard","kind":"guard","source":"bilibili","ts":"2026-12-15T12:00:03Z","user":{"uid":1004,"uname":"舰长","face":"https://i0.hdslb.com/bfs/face/d.jpg"},"data":{"guardLevel":3,"quantity":1,"toastMsg":"上舰"}}`,
			wantNext: 20,
		},
		{
			name:     "interact with unknown fields",
			raw:      `{"schemaVersion":1,"id":"f-interact","kind":"interact","source":"bilibili","ts":"2026-12-15T12:00:04Z","user":{"uid":1005,"uname":"粉丝"},"data":{"msgType":2,"isFirst":true}}`,
			wantNext: 3,
		},
	}

	for _, tc := range fixtures {
		t.Run(tc.name, func(t *testing.T) {
			var ev events.Event
			if err := json.Unmarshal([]byte(tc.raw), &ev); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if err := validateIncomingEvent(ev); err != nil {
				t.Fatalf("validateIncomingEvent rejected future fields: %v", err)
			}
			got := eventrules.ApplyRules(doc, ev, 0)
			if got != tc.wantNext {
				t.Fatalf("ApplyRules = %d, want %d", got, tc.wantNext)
			}
		})
	}

	// Missing required field or invalid quantity still fails validation.
	for _, badRaw := range []string{
		`{"schemaVersion":1,"id":"bad-1","kind":"gift","source":"sim","ts":"2026-12-15T12:00:00Z","data":{"giftName":"辣条","num":1,"price":1}}`,
		`{"schemaVersion":1,"id":"bad-2","kind":"gift","source":"sim","ts":"2026-12-15T12:00:00Z","data":{"giftName":"辣条","quantity":0,"unitPrice":1}}`,
		`{"schemaVersion":2,"id":"bad-3","kind":"danmu","source":"sim","ts":"2026-12-15T12:00:00Z","data":{"text":"hi"}}`,
	} {
		var badEv events.Event
		if err := json.Unmarshal([]byte(badRaw), &badEv); err != nil {
			t.Fatal(err)
		}
		if err := validateIncomingEvent(badEv); err == nil {
			t.Fatalf("expected validateIncomingEvent error for %s", badRaw)
		}
	}
}
