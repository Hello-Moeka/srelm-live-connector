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
