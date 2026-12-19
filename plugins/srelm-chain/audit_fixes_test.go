package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"srelm-chain/internal/events"
	"srelm-chain/internal/ipc"
)

func TestHookEmergencyNotStarvedWhenUnlockQueueIsFull(t *testing.T) {
	// 清空可能残留的信号
	for {
		select {
		case <-hookUnlockCh:
		default:
			goto drainedUnlock
		}
	}
drainedUnlock:
	for {
		select {
		case <-hookEmergencyCh:
		default:
			goto drainedEmergency
		}
	}
drainedEmergency:

	// 塞满 64 槽位减数队列
	for i := 0; i < cap(hookUnlockCh); i++ {
		dispatchHookAction(hookActionUnlock)
	}
	if len(hookUnlockCh) != cap(hookUnlockCh) {
		t.Fatalf("unlock queue = %d, want %d", len(hookUnlockCh), cap(hookUnlockCh))
	}

	hookEmergencyPending.Store(true)
	hooksOn.Store(false)
	dispatchHookAction(hookActionEmergency)

	// 即使减数队列已满，急停单槽位信号通道仍必须成功入队。
	select {
	case <-hookEmergencyCh:
		hookEmergencyPending.Store(false)
	case <-time.After(time.Second):
		t.Fatal("emergency signal was dropped when unlock queue was full")
	}

	// 清理填满的解锁队列
	for {
		select {
		case <-hookUnlockCh:
		default:
			return
		}
	}
}

func TestRuntimeStateCorruptRenameDoesNotAccumulateBackups(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "runtime-state.json")
	if err := os.WriteFile(path, []byte("{broken json"), 0600); err != nil {
		t.Fatal(err)
	}

	if _, err := configureRuntimeState(path); err == nil {
		t.Fatal("expected error loading corrupt runtime state")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expected corrupt runtime-state.json to be moved away, stat err=%v", err)
	}
	// 第二次启动不应再生成新的 .corrupt-*.bak
	if _, err := configureRuntimeState(path); err != nil {
		t.Fatalf("second startup after rename should succeed cleanly, got %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var backups int
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "runtime-state.json.corrupt-") && strings.HasSuffix(e.Name(), ".bak") {
			backups++
		}
	}
	if backups != 1 {
		t.Fatalf("expected exactly 1 backup across repeated restarts, got %d", backups)
	}
}

func TestValidateIncomingEventToleratesFutureSourceAndUnknownFields(t *testing.T) {
	raw := `{
		"schemaVersion": 1,
		"id": "ev-future-source-1",
		"kind": "danmu",
		"source": "future-platform",
		"ts": "2026-12-20T00:00:00Z",
		"futureTopLevel": {"nested": true},
		"user": {"uid": 1001, "uname": "测试观众", "futureUserField": "ok"},
		"data": {"text": "你好", "futureDataField": 123}
	}`
	var e events.Event
	if err := json.Unmarshal([]byte(raw), &e); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if err := validateIncomingEvent(e); err != nil {
		t.Fatalf("expected tolerant validation for future source and unknown fields, got %v", err)
	}
}

func TestChainCommandToleratesUnknownFields(t *testing.T) {
	var cmd pluginCommand
	raw := `{"cmd":"set-count","value":5,"futureCmdKey":"ignored"}`
	if err := json.Unmarshal([]byte(raw), &cmd); err != nil {
		t.Fatalf("unmarshal command failed: %v", err)
	}
	if cmd.Cmd != "set-count" || cmd.Value == nil || *cmd.Value != 5 {
		t.Fatalf("unexpected command: %+v", cmd)
	}
}

func TestOverlayPageAllowsCookieOnlyEventSource(t *testing.T) {
	if strings.Contains(pageHTML, "!window.EventSource || !token") {
		t.Fatal("pageHTML must not disable EventSource when opened with cookie only")
	}
	if !strings.Contains(pageHTML, `credentials: "same-origin"`) {
		t.Fatal("pollState must send same-origin credentials")
	}
}

func TestChainVersionAndManifestConsistency(t *testing.T) {
	rawPlugin, err := os.ReadFile("plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(rawPlugin, &m); err != nil {
		t.Fatal(err)
	}
	if m.Version != pluginVersion {
		t.Fatalf("plugin.json version %q != pluginVersion %q", m.Version, pluginVersion)
	}
	rawManifest, err := os.ReadFile("app.manifest")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawManifest), `version="`+pluginVersion+`.0"`) {
		t.Fatalf("app.manifest missing version %s.0", pluginVersion)
	}
}

func TestChainOnboardingStrictJSON(t *testing.T) {
	raw, err := os.ReadFile("onboarding.json")
	if err != nil {
		t.Fatal(err)
	}
	var guide struct {
		Version int    `json:"version"`
		Badge   string `json:"badge,omitempty"`
		Title   string `json:"title,omitempty"`
		Steps   []struct {
			ID            string `json:"id"`
			TargetID      string `json:"targetId"`
			Tab           string `json:"tab,omitempty"`
			Title         string `json:"title"`
			Content       string `json:"content"`
			Tip           string `json:"tip,omitempty"`
			PreferredSide string `json:"preferredSide,omitempty"`
		} `json:"steps"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&guide); err != nil {
		t.Fatalf("onboarding.json failed strict decode: %v", err)
	}
	if guide.Version != 1 || len(guide.Steps) == 0 {
		t.Fatalf("unexpected onboarding.json: %+v", guide)
	}
}

func TestChainIPCExactMaxLineWithCRLFAndOversizedRecovery(t *testing.T) {
	prefix := `{"v":1,"type":"ping","id":"ok-max","payload":{"pad":"`
	suffix := `"}}`
	exactLen := ipc.MaxLineBytes
	padLen := exactLen - len(prefix) - len(suffix)
	exactLine := prefix + strings.Repeat("a", padLen) + suffix
	if len(exactLine) != exactLen {
		t.Fatalf("exactLine len = %d, want %d", len(exactLine), exactLen)
	}
	oversized := prefix + strings.Repeat("b", padLen+1) + suffix
	stream := exactLine + "\r\n" + oversized + "\r\n" + `{"v":1,"type":"ping","id":"after-big"}` + "\r\n"

	var ids []string
	var badCount int
	err := ipc.ScanLinesRecovering(strings.NewReader(stream), func(m ipc.Message) error {
		ids = append(ids, m.ID)
		return nil
	}, func(_ []byte, _ error) {
		badCount++
	})
	if err != nil {
		t.Fatalf("ScanLinesRecovering failed: %v", err)
	}
	if badCount != 1 {
		t.Fatalf("badCount = %d, want 1", badCount)
	}
	if len(ids) != 2 || ids[0] != "ok-max" || ids[1] != "after-big" {
		t.Fatalf("unexpected ids = %v", ids)
	}
}
