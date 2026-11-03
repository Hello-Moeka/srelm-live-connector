package rules

import (
	"testing"

	"lockchain-base/internal/events"
)

func TestApplyGift(t *testing.T) {
	rules := Default()
	event := events.NewSim("gift", "g1", "送了小花")
	event.Data = map[string]any{"giftName": "送了小花", "quantity": 1.0, "unitPrice": 1.0}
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
		"quantity":      1.0,
		"unitPrice":     1.0,
	}
	if delta := Apply(rule, event); delta != 20 {
		t.Fatalf("blind box name did not match: %d", delta)
	}

	rule[0].Match.GiftName = "爱心抱枕"
	if delta := Apply(rule, event); delta != 20 {
		t.Fatalf("revealed gift name did not match: %d", delta)
	}
}

func TestApplyKeywordUsesDataText(t *testing.T) {
	rule := []Rule{{
		ID:    "danmu-keyword",
		Match: Match{Kind: "danmu", Keyword: "营业"},
		Delta: 2,
	}}
	event := events.NewSim("danmu", "d2", "主播正在营业")
	if delta := Apply(rule, event); delta != 2 {
		t.Fatalf("data.text keyword delta = %d, want 2", delta)
	}
	event.Data["text"] = "今天休息"
	if delta := Apply(rule, event); delta != 0 {
		t.Fatalf("unexpected keyword match: %d", delta)
	}
}
