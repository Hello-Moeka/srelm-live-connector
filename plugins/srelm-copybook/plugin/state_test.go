package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestFilterDanmakuCharactersAndStrokeLimit(t *testing.T) {
	cat := DefaultStrokeCatalog()
	if cat.Count() < 5000 {
		t.Fatalf("expected embedded stroke catalog > 5000 chars, got %d", cat.Count())
	}

	// "齉" has > 30 strokes, "龘" has > 30 strokes; "大"(3) "好"(6) "a1"(ascii) "，！"(punct)
	raw := "大[doge]好，a1😀！龘齉"
	chars := FilterDanmakuText(raw, 18, cat)

	var gotStr strings.Builder
	writableCnt := 0
	punctCnt := 0
	for _, c := range chars {
		gotStr.WriteString(c.Char)
		if c.Writable {
			writableCnt++
		} else {
			punctCnt++
		}
	}
	if gotStr.String() != "大好，a1！" {
		t.Fatalf("unexpected filtered output: %q", gotStr.String())
	}
	if writableCnt != 4 || punctCnt != 2 {
		t.Fatalf("expected 4 writable and 2 punct, got %d / %d", writableCnt, punctCnt)
	}

	// Verify consecutive punctuation cap (20 periods trimmed to 2)
	punctBurst := FilterDanmakuText("好。。。。。。。。。。坏", 18, cat)
	var punctBurstStr strings.Builder
	for _, c := range punctBurst {
		punctBurstStr.WriteString(c.Char)
	}
	if punctBurstStr.String() != "好。。坏" {
		t.Fatalf("expected consecutive punctuation capped at 2, got %q", punctBurstStr.String())
	}

	// Verify stroke limit adjustability (e.g. "繁" is 17 strokes; limit=10 drops it, limit=18 keeps it)
	sCount, ok := cat.StrokeCount('繁')
	if !ok || sCount <= 10 || sCount > 18 {
		t.Fatalf("unexpected stroke count for '繁': %d (ok=%v)", sCount, ok)
	}
	if len(FilterDanmakuText("繁", 10, cat)) != 0 {
		t.Fatal("expected '繁' to be dropped when maxStrokes=10")
	}
	if len(FilterDanmakuText("繁", 18, cat)) != 1 {
		t.Fatal("expected '繁' to be kept when maxStrokes=18")
	}
}

func TestCollectionQueuePriorityFillAndDedupe(t *testing.T) {
	tmp := t.TempDir()
	mgr, _ := NewCopybookManager(tmp, DefaultStrokeCatalog(), false)

	_, err := mgr.SaveRules([]Rule{
		{
			ID:      "gift-5",
			Title:   "礼物加5字",
			Enabled: true,
			Event:   RuleEventGift,
			Match:   RuleMatch{GiftName: "小心心", MinQuantity: 1},
			Action:  RuleAction{Type: RuleActionAdd, Value: 5},
		},
	})
	if err != nil {
		t.Fatalf("SaveRules: %v", err)
	}

	// 1. User A gifts -> card 1 created (collecting=true, 0 chars)
	mgr.ProcessInboundEvent(InboundEvent{
		ID:   "ev-a-gift",
		Kind: RuleEventGift,
		User: &InboundUser{UID: 101, UName: "粉丝A"},
		Data: map[string]any{"giftName": "小心心", "quantity": 1},
	})
	// Duplicate event ID must be ignored
	if mgr.ProcessInboundEvent(InboundEvent{
		ID:   "ev-a-gift",
		Kind: RuleEventGift,
		User: &InboundUser{UID: 101, UName: "粉丝A"},
		Data: map[string]any{"giftName": "小心心", "quantity": 1},
	}) {
		t.Fatal("duplicate event id should not mutate state")
	}

	// 2. User B gifts and immediately sends danmu -> priority fill must activate User B!
	mgr.ProcessInboundEvent(InboundEvent{
		ID:   "ev-b-gift",
		Kind: RuleEventGift,
		User: &InboundUser{UID: 202, UName: "粉丝B"},
		Data: map[string]any{"giftName": "小心心", "quantity": 1},
	})
	mgr.ProcessInboundEvent(InboundEvent{
		ID:   "ev-b-danmu-1",
		Kind: RuleEventDanmu,
		User: &InboundUser{UID: 202, UName: "粉丝B"},
		Data: map[string]any{"text": "一二，三"},
	})
	// Multi-danmu concatenation + truncation at 5 writable chars
	mgr.ProcessInboundEvent(InboundEvent{
		ID:   "ev-b-danmu-2",
		Kind: RuleEventDanmu,
		User: &InboundUser{UID: 202, UName: "粉丝B"},
		Data: map[string]any{"text": "四五六七"},
	})

	snap := mgr.Snapshot()
	if len(snap.Queue) != 2 {
		t.Fatalf("expected 2 cards in queue, got %d", len(snap.Queue))
	}
	cardA := snap.Queue[0]
	cardB := snap.Queue[1]
	if cardA.Collecting != true || cardA.CollectedCount != 0 {
		t.Fatalf("expected card A still waiting in queue, got %+v", cardA)
	}
	if cardB.Collecting != false || cardB.CollectedCount != 5 {
		t.Fatalf("expected card B sealed at 5 chars, got %+v", cardB)
	}
	// Active card must point to card B (priority fill so streamer isn't blocked by A)
	if snap.ActiveCardID != cardB.ID || snap.ActiveCharIndex != 0 {
		t.Fatalf("expected active card B (%s), got %s idx=%d", cardB.ID, snap.ActiveCardID, snap.ActiveCharIndex)
	}

	// 3. Complete char 0 & 1, verify idempotency on duplicate CompleteChar and automatic punct skip!
	snap, err = mgr.CompleteChar(cardB.ID, 0, []InkStroke{{Points: []InkPoint{{X: 100, Y: 100, W: 20}}}})
	if err != nil {
		t.Fatalf("CompleteChar 0: %v", err)
	}
	// Duplicate CompleteChar on already-done char 0 must be idempotent
	snapDup, err := mgr.CompleteChar(cardB.ID, 0, nil)
	if err != nil {
		t.Fatalf("duplicate CompleteChar 0: %v", err)
	}
	if snapDup.TotalCompletedChars != 1 {
		t.Fatalf("expected idempotent TotalCompletedChars=1, got %d", snapDup.TotalCompletedChars)
	}
	snap, err = mgr.CompleteChar(cardB.ID, 1, []InkStroke{{Points: []InkPoint{{X: 100, Y: 200, W: 20}}}})
	if err != nil {
		t.Fatalf("CompleteChar 1: %v", err)
	}
	// Index 2 is '，' (punct), so activeCharIndex must jump to 3 ('三')
	if snap.ActiveCharIndex != 3 {
		t.Fatalf("expected activeCharIndex to skip punct to 3, got %d", snap.ActiveCharIndex)
	}

	// Skip char 3, complete 4 and 5 -> card B completes and archives to history!
	snap, err = mgr.SkipChar(cardB.ID, 3)
	if err != nil {
		t.Fatalf("SkipChar 3: %v", err)
	}
	snap, err = mgr.CompleteChar(cardB.ID, 4, nil)
	if err != nil {
		t.Fatalf("CompleteChar 4: %v", err)
	}
	snap, err = mgr.CompleteChar(cardB.ID, 5, nil)
	if err != nil {
		t.Fatalf("CompleteChar 5: %v", err)
	}

	if len(snap.Queue) != 1 || snap.Queue[0].ID != cardA.ID {
		t.Fatalf("expected only card A left in queue, got %+v", snap.Queue)
	}
	if len(snap.History) != 1 || snap.History[0].DoneCount != 4 || snap.History[0].SkippedCount != 1 {
		t.Fatalf("expected card B archived in history with 4 done / 1 skipped, got %+v", snap.History)
	}

	// 4. User A gifts again -> extends targetCount on same waiting card
	mgr.ProcessInboundEvent(InboundEvent{
		ID:   "ev-a-gift-2",
		Kind: RuleEventGift,
		User: &InboundUser{UID: 101, UName: "粉丝A"},
		Data: map[string]any{"giftName": "小心心", "quantity": 2},
	})
	snap = mgr.Snapshot()
	if snap.Queue[0].TargetCount != 15 {
		t.Fatalf("expected card A targetCount extended to 15, got %d", snap.Queue[0].TargetCount)
	}

	// 5. Streamer deletes waiting card A
	snap, err = mgr.DeleteCard(cardA.ID)
	if err != nil || len(snap.Queue) != 0 {
		t.Fatalf("expected card A deleted cleanly, err=%v len=%d", err, len(snap.Queue))
	}
}

func TestTestRulesCommandZeroSideEffects(t *testing.T) {
	tmp := t.TempDir()
	mgr, _ := NewCopybookManager(tmp, DefaultStrokeCatalog(), false)

	var out bytes.Buffer
	writer := NewIPCWriter(&out)
	cmdLine := `{"v":1,"type":"command","id":"event-rules:srelm-copybook:1734320001:9","payload":{"cmd":"test-rules","rule":{"id":"g1","title":"盲盒","enabled":true,"event":"gift","userFilter":{"enabled":false},"match":{"giftName":"心动盲盒","minQuantity":1},"action":{"type":"add","value":100,"allowNegative":false}},"input":{"uid":1001,"uname":"A","giftName":"爆出礼物","blindGiftName":"心动盲盒","quantity":2,"current":10}}}` + "\n"

	RunProtocolLoop(strings.NewReader(cmdLine), ProtocolLoopCallbacks{
		Manager: mgr,
		Writer:  writer,
	})

	snap := mgr.Snapshot()
	if len(snap.Queue) != 0 || snap.EventsReceived != 0 {
		t.Fatalf("test-rules must have zero side effects, got queue=%d events=%d", len(snap.Queue), snap.EventsReceived)
	}

	var resp map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &resp); err != nil {
		t.Fatalf("unmarshal test-rules resp: %v", err)
	}
	if resp["id"] != "event-rules:srelm-copybook:1734320001:9" {
		t.Fatalf("expected exact request id echoed, got %v", resp["id"])
	}
	payload := resp["payload"].(map[string]any)
	result := payload["result"].(map[string]any)
	if result["matched"] != true || int(result["valueAfter"].(float64)) != 210 {
		t.Fatalf("unexpected test-rules result: %+v", result)
	}
}
