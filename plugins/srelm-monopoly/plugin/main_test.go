package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newLocalRequest(method, target string, body io.Reader) *http.Request {
	req := httptest.NewRequest(method, "http://127.0.0.1:17890"+target, body)
	if (method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch || method == http.MethodDelete) &&
		!strings.HasPrefix(target, "/api/font") {
		req.Header.Set("Content-Type", "application/json")
	}
	return req
}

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

func TestFreshDirInitializesSplitFilesAndReadyState(t *testing.T) {
	dir := t.TempDir()
	store := newStateStore(dir)
	srv := newMonopolyServer(dir, store, nil)

	for _, name := range []string{configFileName, sessionFileName} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("expected %s to be initialized: %v", name, err)
		}
	}

	cfg, err := readMonopolyConfigFile(filepath.Join(dir, configFileName))
	if err != nil {
		t.Fatalf("readMonopolyConfigFile() error = %v", err)
	}
	if cfg.SchemaVersion != monopolySchemaVersion || cfg.Revision != 1 {
		t.Fatalf("config schema/rev = %d/%d, want 1/1", cfg.SchemaVersion, cfg.Revision)
	}

	sess, err := readMonopolySessionFile(filepath.Join(dir, sessionFileName))
	if err != nil {
		t.Fatalf("readMonopolySessionFile() error = %v", err)
	}
	if sess.SchemaVersion != monopolySchemaVersion || sess.Revision != 1 {
		t.Fatalf("session schema/rev = %d/%d, want 1/1", sess.SchemaVersion, sess.Revision)
	}

	req := newLocalRequest(http.MethodGet, "/api/state", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/state status = %d, want 200", rec.Code)
	}
	var body struct {
		Initialized bool      `json:"initialized"`
		State       GameState `json:"state"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode /api/state: %v", err)
	}
	if !body.Initialized {
		t.Fatal("GET /api/state initialized = false, want true")
	}
	if body.State.ConfigRevision != 1 || body.State.SessionRevision != 1 {
		t.Fatalf("revisions = %d/%d, want 1/1", body.State.ConfigRevision, body.State.SessionRevision)
	}
	temps, _ := filepath.Glob(filepath.Join(dir, "*.tmp-*"))
	if len(temps) != 0 {
		t.Fatalf("unexpected temp files left: %v", temps)
	}
}

func TestLegacyMonopolyStateMigratesIntoSplitFiles(t *testing.T) {
	dir := t.TempDir()
	legacy := map[string]any{
		"tiles": []map[string]any{
			{"id": "t1", "title": "起点", "actionType": "none", "isStart": true},
			{"id": "t2", "title": "唱歌", "actionType": "none"},
		},
		"players": []map[string]any{
			{"id": "p-100", "uid": 100, "name": "桃桃", "accentColor": "#ff4d8d", "position": 1, "rollsLeft": 3},
		},
		"selectedPlayerId": "p-100",
		"giftRules": []map[string]any{
			{"id": "r1", "matchType": "giftName", "giftName": "小花花", "rollsPerUnit": 2, "enabled": true},
		},
		"appearance": defaultAppearance(),
	}
	raw, _ := json.Marshal(legacy)
	if err := os.WriteFile(filepath.Join(dir, legacyStateFileName), raw, 0600); err != nil {
		t.Fatal(err)
	}

	var logs []string
	store := newStateStoreWithLogger(dir, func(level, msg string) {
		logs = append(logs, level+":"+msg)
	})
	st, ok := store.Snapshot()
	if !ok {
		t.Fatal("expected hasSaved = true after migration")
	}
	if len(st.Tiles) != 2 || len(st.Players) != 1 || st.Players[0].RollsLeft != 3 || len(st.GiftRules) != 1 {
		t.Fatalf("migrated state mismatch: %+v", st)
	}
	if _, err := os.Stat(filepath.Join(dir, legacyStateFileName+".migrated.bak")); err != nil {
		t.Fatalf("expected legacy backup file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, legacyStateFileName)); !os.IsNotExist(err) {
		t.Fatalf("expected original legacy file to be moved, stat err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, configFileName)); err != nil {
		t.Fatalf("expected migrated config file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, sessionFileName)); err != nil {
		t.Fatalf("expected migrated session file: %v", err)
	}
	if len(logs) == 0 || !strings.Contains(logs[0], "info:") {
		t.Fatalf("expected info log for migration, got %v", logs)
	}
}

func TestSingleFileCorruptionIsolationAndBackup(t *testing.T) {
	t.Run("corrupt config preserves session", func(t *testing.T) {
		dir := t.TempDir()
		store := newStateStore(dir)
		_, err := store.UpdateConfig(MonopolyConfig{
			Tiles:     []BoardTile{{ID: "t1", Title: "起点", ActionType: "none", IsStart: true}},
			GiftRules: []GiftRule{{ID: "r1", MatchType: "giftName", GiftName: "小花花", RollsPerUnit: 2, Enabled: true}},
		}, 1)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, _, err := store.ApplyGiftEvent(888, "观众A", "", "小花花", "", 3); err != nil {
			t.Fatal(err)
		}

		corruptRaw := `{"schemaVersion":1,"tiles":[`
		if err := os.WriteFile(filepath.Join(dir, configFileName), []byte(corruptRaw), 0600); err != nil {
			t.Fatal(err)
		}

		var logs []string
		reloaded := newStateStoreWithLogger(dir, func(level, msg string) {
			logs = append(logs, level+":"+msg)
		})
		st, _ := reloaded.Snapshot()
		if len(st.Tiles) != 0 {
			t.Fatalf("expected corrupt config reset to empty tiles, got %d", len(st.Tiles))
		}
		if len(st.Players) != 1 || st.Players[0].RollsLeft != 6 {
			t.Fatalf("expected session players preserved, got %+v", st.Players)
		}
		backups, _ := filepath.Glob(filepath.Join(dir, configFileName+".corrupt-*.bak"))
		if len(backups) != 1 {
			t.Fatalf("expected 1 config backup, got %v", backups)
		}
		bakData, _ := os.ReadFile(backups[0])
		if string(bakData) != corruptRaw {
			t.Fatalf("backup content mismatch: %q", string(bakData))
		}
		if len(logs) == 0 || !strings.HasPrefix(logs[0], "error:") {
			t.Fatalf("expected error log, got %v", logs)
		}
	})

	t.Run("corrupt session preserves config", func(t *testing.T) {
		dir := t.TempDir()
		store := newStateStore(dir)
		_, err := store.UpdateConfig(MonopolyConfig{
			Tiles: []BoardTile{
				{ID: "t1", Title: "起点", ActionType: "none", IsStart: true},
				{ID: "t2", Title: "唱歌", ActionType: "none"},
			},
			GiftRules: []GiftRule{{ID: "r1", MatchType: "giftName", GiftName: "小花花", RollsPerUnit: 2, Enabled: true}},
		}, 1)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, _, err := store.ApplyGiftEvent(888, "观众A", "", "小花花", "", 1); err != nil {
			t.Fatal(err)
		}

		corruptRaw := `{"schemaVersion":99,"players":[]}`
		if err := os.WriteFile(filepath.Join(dir, sessionFileName), []byte(corruptRaw), 0600); err != nil {
			t.Fatal(err)
		}

		var logs []string
		reloaded := newStateStoreWithLogger(dir, func(level, msg string) {
			logs = append(logs, level+":"+msg)
		})
		st, _ := reloaded.Snapshot()
		if len(st.Tiles) != 2 || len(st.GiftRules) != 1 {
			t.Fatalf("expected config preserved, got tiles=%d rules=%d", len(st.Tiles), len(st.GiftRules))
		}
		if len(st.Players) != 0 {
			t.Fatalf("expected corrupt session reset to 0 players, got %d", len(st.Players))
		}
		backups, _ := filepath.Glob(filepath.Join(dir, sessionFileName+".corrupt-*.bak"))
		if len(backups) != 1 {
			t.Fatalf("expected 1 session backup, got %v", backups)
		}
		if len(logs) == 0 || !strings.HasPrefix(logs[0], "error:") {
			t.Fatalf("expected error log, got %v", logs)
		}
	})
}

func TestConfigUpdateDoesNotOverwriteConcurrentGiftAndOptimisticLockRejectsStaleSession(t *testing.T) {
	dir := t.TempDir()
	store := newStateStore(dir)
	srv := newMonopolyServer(dir, store, nil)

	// 初始化 4 格棋盘与礼物规则
	initCfg := map[string]any{
		"senderId":           "control-1",
		"baseConfigRevision": 1,
		"config": map[string]any{
			"tiles": []map[string]any{
				{"id": "t1", "title": "起点", "actionType": "none"},
				{"id": "t2", "title": "格2", "actionType": "none"},
				{"id": "t3", "title": "格3", "actionType": "none"},
				{"id": "t4", "title": "格4", "actionType": "none"},
			},
			"giftRules": []map[string]any{
				{"id": "r1", "matchType": "giftName", "giftName": "小花花", "rollsPerUnit": 1, "enabled": true},
			},
			"appearance": defaultAppearance(),
		},
	}
	rawCfg, _ := json.Marshal(initCfg)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, newLocalRequest(http.MethodPost, "/api/config", bytes.NewReader(rawCfg)))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/config status = %d body=%s", rec.Code, rec.Body.String())
	}

	// 在配置更新后，观众送礼入场，且位置设在第 3 格（index 3）
	afterGift, changed, added, err := store.ApplyGiftEvent(9001, "老板", "", "小花花", "", 3)
	if err != nil || !changed || added != 3 {
		t.Fatalf("ApplyGiftEvent failed: changed=%v added=%d err=%v", changed, added, err)
	}
	staleSessionRev := afterGift.SessionRevision // 记录此时版本号

	// 手动将玩家位置移到最后一格（index 3）
	movedSess := MonopolySession{
		Players: []Player{
			{ID: "p-9001", UID: 9001, Name: "老板", AccentColor: "#ff4d8d", Position: 3, RollsLeft: 3},
		},
		SelectedPlayerId: afterGift.SelectedPlayerId,
	}
	latestAfterMove, err := store.UpdateSession(movedSess, staleSessionRev)
	if err != nil {
		t.Fatalf("UpdateSession() error = %v", err)
	}

	// 1) 前端用新 configRevision=2 更新配置为只有 2 格：不得丢掉玩家次数，且自动把位置钳制到 index 1
	shrinkCfg := map[string]any{
		"senderId":           "control-1",
		"baseConfigRevision": 2,
		"config": map[string]any{
			"tiles": []map[string]any{
				{"id": "t1", "title": "起点", "actionType": "none"},
				{"id": "t2", "title": "格2", "actionType": "none"},
			},
			"giftRules": []map[string]any{
				{"id": "r1", "matchType": "giftName", "giftName": "小花花", "rollsPerUnit": 1, "enabled": true},
			},
			"appearance": defaultAppearance(),
		},
	}
	rawShrink, _ := json.Marshal(shrinkCfg)
	recShrink := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recShrink, newLocalRequest(http.MethodPost, "/api/config", bytes.NewReader(rawShrink)))
	if recShrink.Code != http.StatusOK {
		t.Fatalf("POST /api/config shrink status = %d body=%s", recShrink.Code, recShrink.Body.String())
	}
	var shrinkResp struct {
		OK    bool      `json:"ok"`
		State GameState `json:"state"`
	}
	_ = json.Unmarshal(recShrink.Body.Bytes(), &shrinkResp)
	if len(shrinkResp.State.Players) != 1 || shrinkResp.State.Players[0].RollsLeft != 3 {
		t.Fatalf("config update lost player/rolls: %+v", shrinkResp.State.Players)
	}
	if shrinkResp.State.Players[0].Position != 1 {
		t.Fatalf("expected clamped player position 1, got %d", shrinkResp.State.Players[0].Position)
	}

	// 2) 使用过期的 baseSessionRevision 提交 /api/session 必须返回 409 Conflict
	staleSessBody, _ := json.Marshal(map[string]any{
		"senderId":            "control-1",
		"baseSessionRevision": staleSessionRev,
		"session": map[string]any{
			"players": []any{},
		},
	})
	recSessConflict := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recSessConflict, newLocalRequest(http.MethodPost, "/api/session", bytes.NewReader(staleSessBody)))
	if recSessConflict.Code != http.StatusConflict {
		t.Fatalf("stale /api/session status = %d, want 409", recSessConflict.Code)
	}

	// 3) 使用过期的 baseSessionRevision 提交 /api/roll 必须返回 409 Conflict
	staleRollBody, _ := json.Marshal(map[string]any{
		"senderId":            "control-1",
		"baseSessionRevision": staleSessionRev,
		"session": map[string]any{
			"players": []any{},
		},
		"rollEvent": map[string]any{"rollId": "r1"},
	})
	recRollConflict := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recRollConflict, newLocalRequest(http.MethodPost, "/api/roll", bytes.NewReader(staleRollBody)))
	if recRollConflict.Code != http.StatusConflict {
		t.Fatalf("stale /api/roll status = %d, want 409", recRollConflict.Code)
	}

	// 4) 使用最新 sessionRevision 提交 /api/roll 应成功
	currentSnapshot, _ := store.Snapshot()
	if currentSnapshot.SessionRevision <= latestAfterMove.SessionRevision {
		t.Fatalf("expected sessionRevision bumped after clamp")
	}
	validRollBody, _ := json.Marshal(map[string]any{
		"senderId":            "control-1",
		"baseSessionRevision": currentSnapshot.SessionRevision,
		"session": map[string]any{
			"players": []map[string]any{
				{"id": "p-9001", "uid": 9001, "name": "老板", "accentColor": "#ff4d8d", "position": 0, "rollsLeft": 2, "totalRolls": 1},
			},
		},
		"rollEvent": map[string]any{"rollId": "r2"},
	})
	recRollOK := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recRollOK, newLocalRequest(http.MethodPost, "/api/roll", bytes.NewReader(validRollBody)))
	if recRollOK.Code != http.StatusOK {
		t.Fatalf("valid /api/roll status = %d body=%s", recRollOK.Code, recRollOK.Body.String())
	}
}

func TestDeduplicationPersistsAcrossReload(t *testing.T) {
	dir := t.TempDir()
	store := newStateStore(dir)
	if !store.AcceptEvent("evt-persist-1") {
		t.Fatal("first AcceptEvent should succeed")
	}
	if store.AcceptEvent("evt-persist-1") {
		t.Fatal("duplicate AcceptEvent in same process should fail")
	}
	if err := store.Flush(); err != nil {
		t.Fatalf("Flush() error = %v", err)
	}

	reloaded := newStateStore(dir)
	if reloaded.AcceptEvent("evt-persist-1") {
		t.Fatal("duplicate AcceptEvent after reload should fail")
	}
	if !reloaded.AcceptEvent("evt-persist-2") {
		t.Fatal("new event id after reload should succeed")
	}
}

func TestFontUploadUsesAtomicWriteAndServesBytes(t *testing.T) {
	dir := t.TempDir()
	store := newStateStore(dir)
	srv := newMonopolyServer(dir, store, nil)

	fontBytes := []byte("FAKE-TTF-FONT-BINARY")
	req := newLocalRequest(http.MethodPost, "/api/font?name=myfont.woff2", bytes.NewReader(fontBytes))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/font status = %d body=%s", rec.Code, rec.Body.String())
	}

	getReq := newLocalRequest(http.MethodGet, "/api/font", nil)
	getRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET /api/font status = %d", getRec.Code)
	}
	if getRec.Header().Get("Content-Type") != "font/woff2" {
		t.Fatalf("Content-Type = %q, want font/woff2", getRec.Header().Get("Content-Type"))
	}
	if !bytes.Equal(getRec.Body.Bytes(), fontBytes) {
		t.Fatalf("served font bytes mismatch")
	}
	temps, _ := filepath.Glob(filepath.Join(dir, ".*tmp-*"))
	if len(temps) != 0 {
		t.Fatalf("unexpected temp files left: %v", temps)
	}
}

func TestLocalSecurityMiddlewareAndUploadedFontSanitization(t *testing.T) {
	dir := t.TempDir()
	store := newStateStore(dir)
	srv := newMonopolyServer(dir, store, nil)
	h := srv.Handler()

	// 1. CORS wildcard must not be returned
	getRec := httptest.NewRecorder()
	h.ServeHTTP(getRec, newLocalRequest(http.MethodGet, "/api/state", nil))
	if got := getRec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("unexpected Access-Control-Allow-Origin = %q", got)
	}

	// 2. Non-loopback Host rejected
	badHostReq := httptest.NewRequest(http.MethodGet, "http://evil.example.com/api/state", nil)
	badHostRec := httptest.NewRecorder()
	h.ServeHTTP(badHostRec, badHostReq)
	if badHostRec.Code != http.StatusForbidden {
		t.Fatalf("bad host status = %d, want 403", badHostRec.Code)
	}

	// 3. Cross-origin / cross-site headers rejected
	badOriginReq := newLocalRequest(http.MethodPost, "/api/config", strings.NewReader(`{}`))
	badOriginReq.Header.Set("Origin", "https://evil.example.com")
	badOriginRec := httptest.NewRecorder()
	h.ServeHTTP(badOriginRec, badOriginReq)
	if badOriginRec.Code != http.StatusForbidden {
		t.Fatalf("bad origin status = %d, want 403", badOriginRec.Code)
	}

	crossSiteReq := newLocalRequest(http.MethodGet, "/api/system-fonts", nil)
	crossSiteReq.Header.Set("Sec-Fetch-Site", "cross-site")
	crossSiteRec := httptest.NewRecorder()
	h.ServeHTTP(crossSiteRec, crossSiteReq)
	if crossSiteRec.Code != http.StatusForbidden {
		t.Fatalf("cross-site status = %d, want 403", crossSiteRec.Code)
	}

	// 4. text/plain POST rejected with 415
	plainReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:17890/api/state", strings.NewReader(`{}`))
	plainReq.Header.Set("Content-Type", "text/plain")
	plainRec := httptest.NewRecorder()
	h.ServeHTTP(plainRec, plainReq)
	if plainRec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("text/plain POST status = %d, want 415", plainRec.Code)
	}

	// 5. CSS injection via uploadedFontUrl is stripped
	app := defaultAppearance()
	app["uploadedFontUrl"] = `x"); } body { background: url(https://evil.test); }`
	saved, err := store.UpdateConfig(MonopolyConfig{Appearance: app}, 1)
	if err != nil {
		t.Fatalf("UpdateConfig failed: %v", err)
	}
	if got, _ := saved.Appearance["uploadedFontUrl"].(string); got != "" {
		t.Fatalf("malicious uploadedFontUrl = %q, want empty", got)
	}
	app["uploadedFontUrl"] = "/api/font?v=1734320000"
	savedValid, err := store.UpdateConfig(MonopolyConfig{Appearance: app}, saved.ConfigRevision)
	if err != nil {
		t.Fatalf("UpdateConfig valid font failed: %v", err)
	}
	if got, _ := savedValid.Appearance["uploadedFontUrl"].(string); got != "/api/font?v=1734320000" {
		t.Fatalf("valid uploadedFontUrl = %q, want /api/font?v=1734320000", got)
	}
}

func TestZeroBaseRevisionDoesNotBypassOptimisticLock(t *testing.T) {
	dir := t.TempDir()
	store := newStateStore(dir)
	srv := newMonopolyServer(dir, store, nil)

	// Zero baseConfigRevision on UpdateConfig should return ErrRevisionConflict
	if _, err := store.UpdateConfig(MonopolyConfig{}, 0); !errors.Is(err, ErrRevisionConflict) {
		t.Fatalf("UpdateConfig(baseRev=0) err = %v, want ErrRevisionConflict", err)
	}
	// Zero baseSessionRevision on UpdateSession should return ErrRevisionConflict
	if _, err := store.UpdateSession(MonopolySession{}, 0); !errors.Is(err, ErrRevisionConflict) {
		t.Fatalf("UpdateSession(baseRev=0) err = %v, want ErrRevisionConflict", err)
	}
	// POST /api/state without force=true and with base revisions = 0 must return 409 Conflict
	body, _ := json.Marshal(map[string]any{
		"senderId":            "stale-tab",
		"baseConfigRevision":  0,
		"baseSessionRevision": 0,
		"force":               false,
		"state":               map[string]any{"tiles": []any{}, "players": []any{}},
	})
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, newLocalRequest(http.MethodPost, "/api/state", bytes.NewReader(body)))
	if rec.Code != http.StatusConflict {
		t.Fatalf("POST /api/state non-force rev 0 status = %d, want 409", rec.Code)
	}
}

func TestEmptyTilesConfigUpdatePreservesPlayerPositions(t *testing.T) {
	dir := t.TempDir()
	store := newStateStore(dir)
	if _, err := store.UpdateSession(MonopolySession{
		Players: []Player{{ID: "p-1", UID: 1, Name: "测试", Position: 7, RollsLeft: 2}},
	}, 1); err != nil {
		t.Fatal(err)
	}
	saved, err := store.UpdateConfig(MonopolyConfig{Tiles: []BoardTile{}}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Players) != 1 || saved.Players[0].Position != 7 {
		t.Fatalf("expected Position=7 preserved on empty tiles, got %+v", saved.Players)
	}
}

func TestHalfMigratedLegacyRecoveryPreservesExistingConfig(t *testing.T) {
	dir := t.TempDir()
	// Simulate partial migration: config already migrated (custom tile), session missing, legacy present
	cfgBytes, _ := json.Marshal(MonopolyConfig{
		SchemaVersion: monopolySchemaVersion,
		Revision:      3,
		Tiles:         []BoardTile{{ID: "kept", Title: "已存在配置", ActionType: "none"}},
		GiftRules:     []GiftRule{},
		Appearance:    defaultAppearance(),
	})
	if err := os.WriteFile(filepath.Join(dir, configFileName), cfgBytes, 0600); err != nil {
		t.Fatal(err)
	}
	legacyBytes, _ := json.Marshal(map[string]any{
		"tiles": []map[string]any{{"id": "old", "title": "旧配置", "actionType": "none"}},
		"players": []map[string]any{
			{"id": "p-55", "uid": 55, "name": "旧玩家", "accentColor": "#ff4d8d", "position": 0, "rollsLeft": 4},
		},
	})
	if err := os.WriteFile(filepath.Join(dir, legacyStateFileName), legacyBytes, 0600); err != nil {
		t.Fatal(err)
	}

	store := newStateStore(dir)
	st, _ := store.Snapshot()
	if len(st.Tiles) != 1 || st.Tiles[0].ID != "kept" {
		t.Fatalf("existing config was overwritten: %+v", st.Tiles)
	}
	if len(st.Players) != 1 || st.Players[0].RollsLeft != 4 {
		t.Fatalf("missing session was not recovered from legacy: %+v", st.Players)
	}
}

func TestAvatarProxyStrictAllowlistAndRedirectBlock(t *testing.T) {
	proxy := newAvatarProxy()

	// *.bilibili.com is no longer allowed
	req := httptest.NewRequest(http.MethodGet, "/api/avatar?url=https%3A%2F%2Fspace.bilibili.com%2F1", nil)
	rec := httptest.NewRecorder()
	proxy.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("bilibili.com host status = %d, want 403", rec.Code)
	}

	// Non-standard port or userinfo rejected
	for _, raw := range []string{
		"https://user:pass@i0.hdslb.com/a.jpg",
		"https://i0.hdslb.com:8443/a.jpg",
	} {
		if _, ok := isAllowedAvatarURL(raw); ok {
			t.Fatalf("expected isAllowedAvatarURL(%q) = false", raw)
		}
	}

	// CheckRedirect blocks redirect to loopback/non-hdslb host
	redirectReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/internal", nil)
	err := proxy.client.CheckRedirect(redirectReq, []*http.Request{httptest.NewRequest(http.MethodGet, "https://i0.hdslb.com/a.jpg", nil)})
	if err == nil {
		t.Fatal("expected CheckRedirect to block redirect to 127.0.0.1")
	}
}

func TestSSECloseAllTerminatesActiveClientsFast(t *testing.T) {
	dir := t.TempDir()
	store := newStateStore(dir)
	srv := newMonopolyServer(dir, store, nil)

	httpSrv := httptest.NewServer(srv.Handler())
	defer httpSrv.Close()

	req, _ := http.NewRequest(http.MethodGet, httpSrv.URL+"/api/events", nil)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	resp, err := httpSrv.Client().Do(req.WithContext(ctx))
	if err != nil {
		t.Fatalf("connect SSE: %v", err)
	}
	defer resp.Body.Close()

	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		close(done)
	}()

	time.Sleep(30 * time.Millisecond)
	srv.hub.CloseAll()

	select {
	case <-done:
	case <-time.After(400 * time.Millisecond):
		t.Fatal("SSE client did not terminate promptly after CloseAll()")
	}
}

func TestSavePluginBrowserPortPreservesFieldsAndGuardsCorrupt(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")

	if err := savePluginBrowserPort(cfgPath, 80); err == nil {
		t.Fatal("expected error for invalid port 80")
	}

	if err := savePluginBrowserPort(cfgPath, 17891); err != nil {
		t.Fatalf("create config failed: %v", err)
	}
	loaded := loadPluginConfig(cfgPath)
	if loaded.parsedPort() != 17891 || !loaded.shouldAutoOpen() {
		t.Fatalf("unexpected loaded config: %+v", loaded)
	}

	// Preserve autoOpenControl=false and unrelated keys
	if err := os.WriteFile(cfgPath, []byte(`{"browserPort":"17890","autoOpenControl":false,"extra":"keep"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := savePluginBrowserPort(cfgPath, 17895); err != nil {
		t.Fatalf("update config failed: %v", err)
	}
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatal(err)
	}
	if obj["browserPort"] != "17895" || obj["autoOpenControl"] != false || obj["extra"] != "keep" {
		t.Fatalf("fields mismatch after save: %+v", obj)
	}

	// Do not overwrite corrupt JSON
	corrupt := []byte(`{"browserPort":`)
	if err := os.WriteFile(cfgPath, corrupt, 0600); err != nil {
		t.Fatal(err)
	}
	if err := savePluginBrowserPort(cfgPath, 17896); err == nil {
		t.Fatal("expected error on corrupt config")
	}
	after, _ := os.ReadFile(cfgPath)
	if string(after) != string(corrupt) {
		t.Fatalf("corrupt config overwritten: %q", string(after))
	}
}
