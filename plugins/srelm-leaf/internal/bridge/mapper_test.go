package bridge

import (
	"encoding/json"
	"testing"
)

func TestParseAndMapEvents(t *testing.T) {
	// Gift with blindGiftName
	rawGift := json.RawMessage(`{
		"schemaVersion":1,
		"id":"ev-1",
		"kind":"gift",
		"source":"bilibili",
		"ts":"2026-12-14T00:00:00Z",
		"user":{"uid":1001,"uname":"测试观众"},
		"data":{"giftName":"爱心抱枕","blindGiftName":"心动盲盒","quantity":2,"unitPrice":1.5}
	}`)
	kind, leaf, err := ParseAndMap(rawGift)
	if err != nil {
		t.Fatalf("gift parse error: %v", err)
	}
	if kind != "gift" || leaf == nil || leaf.Price != 3 || leaf.BlindGiftName != "心动盲盒" || leaf.UserName != "测试观众" {
		t.Fatalf("unexpected gift mapping: kind=%s leaf=%+v", kind, leaf)
	}

	// Guard level 3 * quantity 2 = 396
	rawGuard := json.RawMessage(`{
		"schemaVersion":1,
		"id":"ev-2",
		"kind":"guard",
		"source":"bilibili",
		"ts":"2026-12-14T00:00:00Z",
		"user":{"uid":1002,"uname":"舰长"},
		"data":{"guardLevel":3,"quantity":2}
	}`)
	kind, leaf, err = ParseAndMap(rawGuard)
	if err != nil || kind != "guard" || leaf == nil || leaf.Price != 396 {
		t.Fatalf("unexpected guard mapping: err=%v kind=%s leaf=%+v", err, kind, leaf)
	}

	// Superchat
	rawSC := json.RawMessage(`{
		"schemaVersion":1,
		"id":"ev-3",
		"kind":"superchat",
		"source":"sim",
		"ts":"2026-12-14T00:00:00Z",
		"data":{"text":"加油","amount":30}
	}`)
	kind, leaf, err = ParseAndMap(rawSC)
	if err != nil || kind != "superchat" || leaf == nil || leaf.Price != 30 {
		t.Fatalf("unexpected sc mapping: err=%v kind=%s leaf=%+v", err, kind, leaf)
	}

	// Reject legacy alias fields (data.price / data.num)
	rawLegacy := json.RawMessage(`{
		"schemaVersion":1,
		"id":"ev-bad",
		"kind":"gift",
		"source":"sim",
		"ts":"2026-12-14T00:00:00Z",
		"data":{"giftName":"辣条","num":1,"price":1}
	}`)
	if _, _, err := ParseAndMap(rawLegacy); err == nil {
		t.Fatalf("expected error for legacy gift fields")
	}

	// Valid danmu does not produce leaves
	rawDanmu := json.RawMessage(`{
		"schemaVersion":1,
		"id":"ev-4",
		"kind":"danmu",
		"source":"bilibili",
		"ts":"2026-12-14T00:00:00Z",
		"data":{"text":"你好"}
	}`)
	kind, leaf, err = ParseAndMap(rawDanmu)
	if err != nil || kind != "danmu" || leaf != nil {
		t.Fatalf("unexpected danmu mapping: err=%v kind=%s leaf=%+v", err, kind, leaf)
	}
}
