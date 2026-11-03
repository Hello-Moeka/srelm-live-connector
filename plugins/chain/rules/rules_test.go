package rules

import (
	"testing"

	"lockchain-base/internal/events"
)

func TestApplyGift(t *testing.T) {
	rules := Default()
	event := events.NewSim("gift", "g1", "送了小花")
	event.Data = map[string]any{"price": 1.0}
	if delta := Apply(rules, event); delta != 10 {
		t.Fatalf("want 10 got %d", delta)
	}
	event = events.NewSim("danmu", "d1", "哈哈")
	if delta := Apply(rules, event); delta != 0 {
		t.Fatalf("want 0 got %d", delta)
	}
}

func TestApplyBlindGiftByOriginalOrRevealedName(t *testing.T) {
	rule := []Rule{{
		ID:    "blind-example",
		Match: Match{Kind: "gift", GiftName: "心动盲盒"},
		Delta: 20,
	}}
	event := events.NewSim("gift", "blind-1", "")
	event.Data = map[string]any{
		"giftName":      "爱心抱枕",
		"blindGiftName": "心动盲盒",
		"price":         1.0,
	}
	if delta := Apply(rule, event); delta != 20 {
		t.Fatalf("blind box name did not match: %d", delta)
	}

	rule[0].Match.GiftName = "爱心抱枕"
	if delta := Apply(rule, event); delta != 20 {
		t.Fatalf("revealed gift name did not match: %d", delta)
	}
}
