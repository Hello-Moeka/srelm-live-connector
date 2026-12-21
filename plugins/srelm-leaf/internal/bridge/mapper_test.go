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

	// Non-billable events (danmu, interact/like, system) and free gifts are silently ignored
	rawDanmu := json.RawMessage(`{
		"schemaVersion":1,
		"id":"ev-4",
		"kind":"danmu",
		"source":"bilibili",
		"ts":"2026-12-14T00:00:00Z",
		"data":{"text":"你好"}
	}`)
	kind, leaf, err = ParseAndMap(rawDanmu)
	if err != nil || kind != "" || leaf != nil {
		t.Fatalf("expected danmu to be ignored, err=%v kind=%s leaf=%+v", err, kind, leaf)
	}

	rawLike := json.RawMessage(`{
		"schemaVersion":1,
		"id":"ev-like-1",
		"kind":"interact",
		"source":"bilibili",
		"ts":"2026-12-14T00:00:00Z",
		"user":{"uid":1009,"uname":"点赞观众"},
		"data":{"msgType":6}
	}`)
	kind, leaf, err = ParseAndMap(rawLike)
	if err != nil || kind != "" || leaf != nil {
		t.Fatalf("expected interact/like to be ignored, err=%v kind=%s leaf=%+v", err, kind, leaf)
	}

	rawFreeGift := json.RawMessage(`{
		"schemaVersion":1,
		"id":"ev-free-gift-1",
		"kind":"gift",
		"source":"bilibili",
		"ts":"2026-12-14T00:00:00Z",
		"user":{"uid":1010,"uname":"白嫖观众"},
		"data":{"giftName":"辣条","quantity":5,"unitPrice":0}
	}`)
	kind, leaf, err = ParseAndMap(rawFreeGift)
	if err != nil || kind != "" || leaf != nil {
		t.Fatalf("expected zero-price gift to be ignored, err=%v kind=%s leaf=%+v", err, kind, leaf)
	}
}

func TestParseAndMapAcceptsUserFaceAndFutureFields(t *testing.T) {
	// Gift with user.face and extra future fields across envelope, user, and data
	rawGift := json.RawMessage(`{
		"schemaVersion":1,
		"id":"ev-face-gift-1",
		"kind":"gift",
		"source":"bilibili",
		"ts":"2026-12-15T12:00:00Z",
		"room":"23617630",
		"futureEnvelopeField":"ignored",
		"user":{"uid":10450385,"uname":"桃桃摩卡","face":"https://i0.hdslb.com/bfs/face/test.jpg","medal":{"level":10}},
		"data":{"giftName":"小花花","quantity":3,"unitPrice":0.1,"comboId":"c-1"}
	}`)
	kind, leaf, err := ParseAndMap(rawGift)
	if err != nil {
		t.Fatalf("expected gift with user.face and extra fields to succeed, got err=%v", err)
	}
	if kind != "gift" || leaf == nil || leaf.GiftName != "小花花" || leaf.UserName != "桃桃摩卡" || leaf.UID != 10450385 {
		t.Fatalf("unexpected mapped gift: kind=%s leaf=%+v", kind, leaf)
	}
	if leaf.Price < 0.299 || leaf.Price > 0.301 {
		t.Fatalf("expected total price ~0.3, got %v", leaf.Price)
	}

	// Superchat with user.face and extra field
	rawSC := json.RawMessage(`{
		"schemaVersion":1,
		"id":"ev-face-sc-1",
		"kind":"superchat",
		"source":"bilibili",
		"ts":"2026-12-15T12:00:01Z",
		"user":{"uid":2001,"uname":"老板","face":"https://i0.hdslb.com/bfs/face/sc.jpg"},
		"data":{"text":"加油","amount":50,"color":"#FF0000"}
	}`)
	kind, leaf, err = ParseAndMap(rawSC)
	if err != nil || kind != "superchat" || leaf == nil || leaf.Price != 50 {
		t.Fatalf("expected superchat with user.face to succeed, err=%v kind=%s leaf=%+v", err, kind, leaf)
	}

	// Guard with user.face and extra field
	rawGuard := json.RawMessage(`{
		"schemaVersion":1,
		"id":"ev-face-guard-1",
		"kind":"guard",
		"source":"bilibili",
		"ts":"2026-12-15T12:00:02Z",
		"user":{"uid":2002,"uname":"舰长大人","face":"https://i0.hdslb.com/bfs/face/guard.jpg"},
		"data":{"guardLevel":3,"quantity":1,"toastMsg":"上舰"}
	}`)
	kind, leaf, err = ParseAndMap(rawGuard)
	if err != nil || kind != "guard" || leaf == nil || leaf.Price != 198 {
		t.Fatalf("expected guard with user.face to succeed, err=%v kind=%s leaf=%+v", err, kind, leaf)
	}
}
