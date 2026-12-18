package eventrules

import (
	"encoding/json"
	"testing"

	"lockchain-base/internal/events"
)

func TestEvaluateGiftUsesQuantityAndOptionalUserFilter(t *testing.T) {
	rule := Rule{
		ID:      "gift",
		Title:   "人气票",
		Enabled: true,
		Event:   EventGift,
		UserFilter: UserFilter{
			Enabled: true,
			UIDs:    []int64{1001, 1002},
		},
		Match:  Match{GiftName: "人气票", MinQuantity: 2},
		Action: Action{Type: ActionAdd, Value: 10},
	}
	event := events.Event{
		Kind: EventGift,
		User: &events.User{UID: 1002, Uname: "测试用户"},
		Data: map[string]any{
			"giftName":  "人气票",
			"quantity":  10.0,
			"unitPrice": 0.1,
		},
	}
	result := EvaluateRule(rule, event, 5)
	if !result.Matched {
		t.Fatalf("rule did not match: %+v", result.Conditions)
	}
	if result.ValueAfter != 105 || result.Multiplier != 10 {
		t.Fatalf("result = %+v, want after=105 multiplier=10", result)
	}
}

func TestEvaluateSuperChatUsesIntegerAmountMultiplier(t *testing.T) {
	rule := Rule{
		ID: "sc", Title: "SC", Enabled: true, Event: EventSuperChat,
		Match:  Match{MinAmount: 30},
		Action: Action{Type: ActionAdd, Value: 100},
	}
	event := events.Event{
		Kind: EventSuperChat,
		Data: map[string]any{"text": "留言", "amount": 50.0},
	}
	result := EvaluateRule(rule, event, 0)
	if !result.Matched || result.ValueAfter != 5000 {
		t.Fatalf("result = %+v, want after=5000", result)
	}
}

func TestEvaluateSetIsAbsoluteForBatchedEvents(t *testing.T) {
	cases := []struct {
		name  string
		event events.Event
		rule  Rule
	}{
		{
			name: "gift quantity",
			event: events.Event{Kind: EventGift, Data: map[string]any{
				"giftName": "人气票", "quantity": 5.0, "unitPrice": 0.1,
			}},
			rule: Rule{
				Enabled: true, Event: EventGift,
				Match:  Match{GiftName: "人气票", MinQuantity: 1},
				Action: Action{Type: ActionSet, Value: 100},
			},
		},
		{
			name: "superchat amount",
			event: events.Event{Kind: EventSuperChat, Data: map[string]any{
				"text": "留言", "amount": 5.0,
			}},
			rule: Rule{
				Enabled: true, Event: EventSuperChat,
				Match:  Match{MinAmount: 1},
				Action: Action{Type: ActionSet, Value: 100},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := EvaluateRule(tc.rule, tc.event, 7)
			if !result.Matched || result.ValueAfter != 100 {
				t.Fatalf("result = %+v, want absolute set value 100", result)
			}
		})
	}
}

func TestEvaluateMultiplicationSaturatesInsteadOfOverflowing(t *testing.T) {
	rule := Rule{
		Enabled: true, Event: EventGift,
		Match:  Match{GiftName: "礼物", MinQuantity: 1},
		Action: Action{Type: ActionAdd, Value: maxInt64},
	}
	event := events.Event{Kind: EventGift, Data: map[string]any{
		"giftName": "礼物", "quantity": 2.0, "unitPrice": 1.0,
	}}
	result := EvaluateRule(rule, event, 1)
	if !result.Matched || result.ValueAfter != maxInt64 {
		t.Fatalf("result = %+v, want saturation at maxInt64", result)
	}
}

func TestApplyRulesBlindBoxAndRevealedGiftRulesCanBothTrigger(t *testing.T) {
	event := events.Event{
		Kind: EventGift,
		Data: map[string]any{
			"giftName":      "爱心抱枕",
			"blindGiftName": "心动盲盒",
			"quantity":      1.0,
			"unitPrice":     10.0,
		},
	}
	doc := Document{
		SchemaVersion: SchemaVersion,
		Rules: []Rule{
			{
				ID: "box", Title: "盲盒名", Enabled: true, Event: EventGift,
				Match:  Match{GiftName: "心动盲盒", MinQuantity: 1},
				Action: Action{Type: ActionAdd, Value: 100},
			},
			{
				ID: "revealed", Title: "爆出物", Enabled: true, Event: EventGift,
				Match:  Match{GiftName: "爱心抱枕", MinQuantity: 1},
				Action: Action{Type: ActionAdd, Value: 10},
			},
		},
	}
	if got := ApplyRules(doc, event, 0); got != 110 {
		t.Fatalf("blind-box value = %d, want both rules to total 110", got)
	}
}

func TestApplyRulesOrderAndNegativePolicy(t *testing.T) {
	doc := Document{
		SchemaVersion: SchemaVersion,
		Rules: []Rule{
			{
				ID: "add", Title: "关注", Enabled: true, Event: EventInteract,
				Match:  Match{InteractType: 2},
				Action: Action{Type: ActionAdd, Value: 10},
			},
			{
				ID: "sub", Title: "扣减", Enabled: true, Event: EventInteract,
				Match:  Match{InteractType: 2},
				Action: Action{Type: ActionSubtract, Value: 30, AllowNegative: true},
			},
			{
				ID: "clamp", Title: "最低零", Enabled: true, Event: EventInteract,
				Match:  Match{InteractType: 2},
				Action: Action{Type: ActionSubtract, Value: 1},
			},
		},
	}
	event := events.Event{Kind: EventInteract, Data: map[string]any{"msgType": 2.0}}
	if got := ApplyRules(doc, event, 5); got != 0 {
		t.Fatalf("ApplyRules() = %d, want 0", got)
	}
}

func TestEvaluateInteractionSingleType(t *testing.T) {
	rule := Rule{
		ID: "like", Title: "点赞", Enabled: true, Event: EventInteract,
		Match:  Match{InteractType: 6},
		Action: Action{Type: ActionAdd, Value: 1},
	}
	result := EvaluateRule(rule, events.Event{
		Kind: EventInteract,
		Data: map[string]any{"msgType": 6.0},
	}, 9)
	if !result.Matched || result.ValueAfter != 10 {
		t.Fatalf("result = %+v", result)
	}

	scRule := Rule{
		ID: "sc", Title: "SC", Enabled: true, Event: EventSuperChat,
		Match:  Match{MinAmount: 30},
		Action: Action{Type: ActionAdd, Value: 5},
	}
	scRes := EvaluateRule(scRule, events.Event{
		Kind: EventSuperChat,
		Data: map[string]any{"text": "加油", "amount": json.Number("30.0")},
	}, 0)
	if !scRes.Matched || scRes.ValueAfter != 150 || scRes.Multiplier != 30 {
		t.Fatalf("json.Number decimal amount failed: %+v", scRes)
	}
}

func TestEvaluateMultiplyAction(t *testing.T) {
	giftRule := Rule{
		ID: "mul-gift", Title: "礼物翻倍", Enabled: true, Event: EventGift,
		Match:  Match{GiftName: "摩天轮", MinQuantity: 1},
		Action: Action{Type: ActionMultiply, Value: 2},
	}
	doc := Document{SchemaVersion: SchemaVersion, Rules: []Rule{giftRule}}

	// 100 -> 送 1 个 -> 200 -> 再送 1 个 -> 400
	oneGift := events.Event{Kind: EventGift, Data: map[string]any{"giftName": "摩天轮", "quantity": int64(1)}}
	first := ApplyRules(doc, oneGift, 100)
	if first != 200 {
		t.Fatalf("first gift = %d, want 200", first)
	}
	second := ApplyRules(doc, oneGift, first)
	if second != 400 {
		t.Fatalf("second gift = %d, want 400", second)
	}

	// 100 -> 一次送 2 个 -> 100 * 2 * 2 = 400；一次送 3 个 -> 800
	twoGifts := EvaluateRule(giftRule, events.Event{
		Kind: EventGift,
		Data: map[string]any{"giftName": "摩天轮", "quantity": int64(2)},
	}, 100)
	if !twoGifts.Matched || twoGifts.ValueAfter != 400 || twoGifts.Delta != 300 || twoGifts.Multiplier != 2 {
		t.Fatalf("two gifts multiply = %+v, want after=400 delta=300 multiplier=2", twoGifts)
	}
	threeGifts := EvaluateRule(giftRule, events.Event{
		Kind: EventGift,
		Data: map[string]any{"giftName": "摩天轮", "quantity": int64(3)},
	}, 100)
	if !threeGifts.Matched || threeGifts.ValueAfter != 800 {
		t.Fatalf("three gifts multiply = %+v, want after=800", threeGifts)
	}

	// 当前为 0 时保持 0
	if zeroRes := EvaluateRule(giftRule, oneGift, 0); !zeroRes.Matched || zeroRes.ValueAfter != 0 {
		t.Fatalf("zero current multiply = %+v, want after=0", zeroRes)
	}

	// 上舰按数量连乘：10 * 3 * 3 = 90
	guardRule := Rule{
		ID: "mul-guard", Title: "上舰翻倍", Enabled: true, Event: EventGuard,
		Match:  Match{GuardLevel: 3, MinQuantity: 1},
		Action: Action{Type: ActionMultiply, Value: 3},
	}
	guardRes := EvaluateRule(guardRule, events.Event{
		Kind: EventGuard,
		Data: map[string]any{"guardLevel": int64(3), "quantity": int64(2)},
	}, 10)
	if !guardRes.Matched || guardRes.ValueAfter != 90 || guardRes.Multiplier != 2 {
		t.Fatalf("guard multiply = %+v, want after=90 multiplier=2", guardRes)
	}

	// 醒目留言只乘一次，不按金额指数爆炸
	scRule := Rule{
		ID: "mul-sc", Title: "SC 翻倍", Enabled: true, Event: EventSuperChat,
		Match:  Match{MinAmount: 30},
		Action: Action{Type: ActionMultiply, Value: 2},
	}
	scRes := EvaluateRule(scRule, events.Event{
		Kind: EventSuperChat,
		Data: map[string]any{"text": "翻倍", "amount": int64(50)},
	}, 100)
	if !scRes.Matched || scRes.ValueAfter != 200 || scRes.Multiplier != 1 {
		t.Fatalf("superchat multiply = %+v, want after=200 multiplier=1", scRes)
	}

	// 弹幕/互动只乘一次
	danmuRule := Rule{
		ID: "mul-danmu", Title: "弹幕翻倍", Enabled: true, Event: EventDanmu,
		Match:  Match{Text: "翻倍", TextMode: TextExact},
		Action: Action{Type: ActionMultiply, Value: 2},
	}
	danmuRes := EvaluateRule(danmuRule, events.Event{Kind: EventDanmu, Data: map[string]any{"text": "翻倍"}}, 15)
	if !danmuRes.Matched || danmuRes.ValueAfter != 30 {
		t.Fatalf("danmu multiply = %+v, want after=30", danmuRes)
	}

	// 极大数量快速饱和到 maxInt64
	hugeRes := EvaluateRule(giftRule, events.Event{
		Kind: EventGift,
		Data: map[string]any{"giftName": "摩天轮", "quantity": int64(1_000_000_000)},
	}, 100)
	if !hugeRes.Matched || hugeRes.ValueAfter != maxInt64 {
		t.Fatalf("huge multiply = %+v, want saturation at maxInt64", hugeRes)
	}

	// 负数处理遵循 AllowNegative
	negClamp := EvaluateRule(giftRule, oneGift, -10)
	if negClamp.ValueAfter != 0 {
		t.Fatalf("negative multiply without allowNegative = %d, want 0", negClamp.ValueAfter)
	}
	allowNegRule := giftRule
	allowNegRule.Action.AllowNegative = true
	negAllow := EvaluateRule(allowNegRule, oneGift, -10)
	if negAllow.ValueAfter != -20 {
		t.Fatalf("negative multiply with allowNegative = %d, want -20", negAllow.ValueAfter)
	}
}
