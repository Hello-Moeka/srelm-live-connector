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
