package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStateStoreGiftRuleAndFaceProxy(t *testing.T) {
	dir := t.TempDir()
	store := newStateStore(dir)

	initPayload, _ := json.Marshal(map[string]any{
		"tiles": []map[string]any{
			{"id": "t1", "title": "起点", "actionType": "none", "isStart": true},
			{"id": "t2", "title": "唱歌", "actionType": "none"},
		},
		"players":    []any{},
		"giftRules":  []map[string]any{{"id": "r1", "matchType": "blindGiftName", "giftName": "心动盲盒", "rollsPerUnit": 2, "enabled": true}},
		"appearance": defaultAppearance(),
	})
	if _, err := store.SetStateRaw(initPayload); err != nil {
		t.Fatalf("SetStateRaw() error = %v", err)
	}

	next, changed, added, err := store.ApplyGiftEvent(
		10450385,
		"桃桃摩卡",
		"http://i0.hdslb.com/bfs/face/mocha.jpg",
		"爱心抱枕",
		"心动盲盒",
		2,
	)
	if err != nil {
		t.Fatalf("ApplyGiftEvent() error = %v", err)
	}
	if !changed || added != 4 {
		t.Fatalf("changed=%v added=%d, want true / 4", changed, added)
	}
	if len(next.Players) != 1 {
		t.Fatalf("players len = %d, want 1", len(next.Players))
	}
	gotPlayer := next.Players[0]
	if gotPlayer.RollsLeft != 4 {
		t.Fatalf("RollsLeft = %d, want 4", gotPlayer.RollsLeft)
	}
	wantPrefix := "/api/avatar?url=https%3A%2F%2Fi0.hdslb.com%2Fbfs%2Fface%2Fmocha.jpg"
	if gotPlayer.AvatarUrl != wantPrefix {
		t.Fatalf("AvatarUrl = %q, want %q", gotPlayer.AvatarUrl, wantPrefix)
	}

	// 弹幕更新同一用户头像与昵称
	refreshed, rChanged, err := store.RefreshPlayerIdentity(10450385, "桃桃摩卡S", "https://i1.hdslb.com/bfs/face/mocha-v2.jpg")
	if err != nil || !rChanged {
		t.Fatalf("RefreshPlayerIdentity() changed=%v err=%v", rChanged, err)
	}
	if refreshed.Players[0].Name != "桃桃摩卡S" || !strings.Contains(refreshed.Players[0].AvatarUrl, "mocha-v2.jpg") {
		t.Fatalf("unexpected refreshed player: %+v", refreshed.Players[0])
	}
}

func TestAvatarProxyAllowlistRejectsUntrustedHosts(t *testing.T) {
	proxy := newAvatarProxy()

	req := httptest.NewRequest(http.MethodGet, "/api/avatar?url=http%3A%2F%2F127.0.0.1%3A8080%2Fsecret", nil)
	rec := httptest.NewRecorder()
	proxy.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("untrusted host status = %d, want 403", rec.Code)
	}

	req2 := httptest.NewRequest(http.MethodGet, "/api/avatar?url=javascript%3Aalert(1)", nil)
	rec2 := httptest.NewRecorder()
	proxy.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusForbidden {
		t.Fatalf("javascript url status = %d, want 403", rec2.Code)
	}
}

func TestDeduperRejectsDuplicateWithinWindow(t *testing.T) {
	d := newEventDeduper()
	if !d.Accept("bili-1") {
		t.Fatal("first accept failed")
	}
	if d.Accept("bili-1") {
		t.Fatal("duplicate event id should be rejected")
	}
	if !d.Accept("bili-2") {
		t.Fatal("distinct event id failed")
	}
}

func TestValidatePluginEventToleratesFutureFieldsAndRejectsInvalid(t *testing.T) {
	dir := t.TempDir()
	store := newStateStore(dir)
	initPayload, _ := json.Marshal(map[string]any{
		"tiles": []map[string]any{
			{"id": "t1", "title": "起点", "actionType": "none", "isStart": true},
		},
		"players":    []any{},
		"giftRules":  []map[string]any{{"id": "r1", "matchType": "giftName", "giftName": "小花花", "rollsPerUnit": 1, "enabled": true}},
		"appearance": defaultAppearance(),
	})
	if _, err := store.SetStateRaw(initPayload); err != nil {
		t.Fatalf("SetStateRaw() error = %v", err)
	}

	futureGiftJSON := `{
		"schemaVersion": 1,
		"id": "bili-future-1",
		"kind": "gift",
		"source": "bilibili",
		"ts": "2026-12-15T12:00:00Z",
		"futureEnvelopeField": {"nested": true},
		"user": {
			"uid": 10450385,
			"uname": "桃桃摩卡",
			"face": "https://i0.hdslb.com/bfs/face/mocha.jpg",
			"medal": {"level": 18}
		},
		"data": {
			"giftName": "小花花",
			"quantity": 3,
			"unitPrice": 0.1,
			"comboId": "c-99",
			"extraData": [1, 2, 3]
		}
	}`
	var ev pluginEvent
	if err := json.Unmarshal([]byte(futureGiftJSON), &ev); err != nil {
		t.Fatalf("unmarshal future gift: %v", err)
	}
	if err := validatePluginEvent(ev); err != nil {
		t.Fatalf("validatePluginEvent rejected future fields: %v", err)
	}
	qty, err := parseGiftQuantity(ev.Data)
	if err != nil || qty != 3 {
		t.Fatalf("parseGiftQuantity = %d, err=%v", qty, err)
	}
	next, changed, added, err := store.ApplyGiftEvent(ev.User.UID, ev.User.Uname, ev.User.Face, "小花花", "", qty)
	if err != nil || !changed || added != 3 || len(next.Players) != 1 || next.Players[0].RollsLeft != 3 {
		t.Fatalf("ApplyGiftEvent failed: changed=%v added=%d err=%v state=%+v", changed, added, err, next)
	}

	// Reject bad schemaVersion, empty id, missing/non-integer/out-of-range quantity
	badPayloads := []string{
		`{"schemaVersion":2,"id":"b-1","kind":"gift","source":"sim","ts":"2026-12-15T12:00:00Z","data":{"giftName":"小花花","quantity":1}}`,
		`{"schemaVersion":1,"id":"   ","kind":"gift","source":"sim","ts":"2026-12-15T12:00:00Z","data":{"giftName":"小花花","quantity":1}}`,
		`{"schemaVersion":1,"id":"b-2","kind":"gift","source":"sim","ts":"2026-12-15T12:00:00Z","data":{"giftName":"小花花","quantity":0}}`,
		`{"schemaVersion":1,"id":"b-3","kind":"gift","source":"sim","ts":"2026-12-15T12:00:00Z","data":{"giftName":"小花花","quantity":-2}}`,
		`{"schemaVersion":1,"id":"b-4","kind":"gift","source":"sim","ts":"2026-12-15T12:00:00Z","data":{"giftName":"小花花","quantity":1.5}}`,
		`{"schemaVersion":1,"id":"b-5","kind":"gift","source":"sim","ts":"2026-12-15T12:00:00Z","data":{"giftName":"小花花","quantity":2147483648}}`,
		`{"schemaVersion":1,"id":"b-6","kind":"gift","source":"sim","ts":"2026-12-15T12:00:00Z","data":{"giftName":"小花花"}}`,
	}
	for _, raw := range badPayloads {
		var bad pluginEvent
		if err := json.Unmarshal([]byte(raw), &bad); err != nil {
			t.Fatalf("unmarshal bad payload: %v", err)
		}
		if err := validatePluginEvent(bad); err == nil {
			t.Fatalf("expected validatePluginEvent error for %s", raw)
		}
	}
}
