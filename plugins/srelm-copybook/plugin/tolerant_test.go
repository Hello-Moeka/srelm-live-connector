package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestFutureBaseUnknownFieldsTolerantReader(t *testing.T) {
	tmp := t.TempDir()
	mgr, _ := NewCopybookManager(tmp, DefaultStrokeCatalog(), false)

	if _, err := mgr.SaveRules([]Rule{
		{
			ID:      "r-blind",
			Title:   "心动盲盒加4字",
			Enabled: true,
			Event:   RuleEventGift,
			Match: RuleMatch{
				GiftName:    "心动盲盒",
				MinQuantity: 1,
			},
			Action: RuleAction{
				Type:  RuleActionAdd,
				Value: 4,
			},
		},
	}); err != nil {
		t.Fatalf("SaveRules: %v", err)
	}

	var out bytes.Buffer
	writer := NewIPCWriter(&out)

	// Construct events carrying unknown fields on envelope, payload top-level, user, and data
	giftLine := `{"v":1,"type":"event","id":"ev-1","futureEnvelope":1,"payload":{"schemaVersion":1,"id":"bili-gift-future","kind":"gift","source":"bilibili","ts":"2026-12-17T00:00:00Z","futurePayload":"xyz","user":{"uid":20001,"uname":"粉丝A","face":"https://i0.hdslb.com/bfs/face/test.jpg","futureUserField":123},"data":{"giftName":"爱心抱枕","blindGiftName":"心动盲盒","quantity":1,"unitPrice":15,"futureDataField":{"nested":true}}}}`
	danmuLine := `{"v":1,"type":"event","id":"ev-2","payload":{"schemaVersion":1,"id":"bili-danmu-future","kind":"danmu","source":"bilibili","ts":"2026-12-17T00:00:01Z","futureTop":true,"user":{"uid":20001,"uname":"粉丝A","futureUser":99},"data":{"text":"你好世界","futureDanmuField":"ok"}}}`
	// Also test event missing room & user & face safely (e.g. system event)
	sysLine := `{"v":1,"type":"event","id":"ev-3","payload":{"schemaVersion":1,"id":"bili-sys","kind":"system","source":"bilibili","ts":"2026-12-17T00:00:02Z","data":{"command":"ONLINE_RANK_COUNT","unknown":true}}}`

	input := strings.Join([]string{giftLine, danmuLine, sysLine}, "\n") + "\n"
	RunProtocolLoop(strings.NewReader(input), ProtocolLoopCallbacks{
		Manager: mgr,
		Writer:  writer,
	})

	snap := mgr.Snapshot()
	if len(snap.Queue) != 1 {
		t.Fatalf("expected 1 card created despite unknown fields, got %d", len(snap.Queue))
	}
	card := snap.Queue[0]
	if card.UID != 20001 || card.TargetCount != 4 || card.CollectedCount != 4 || card.Collecting {
		t.Fatalf("unexpected card state: %+v", card)
	}
	if len(card.Chars) != 4 {
		t.Fatalf("expected 4 collected chars, got %d", len(card.Chars))
	}
	if snap.EventsReceived != 3 {
		t.Fatalf("expected 3 events processed, got %d", snap.EventsReceived)
	}
}
