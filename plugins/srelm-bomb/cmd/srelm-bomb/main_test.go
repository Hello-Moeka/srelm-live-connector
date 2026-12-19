package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"srelm-bomb/internal/ipc"
)

func TestManifestAndOnboardingStrictValidation(t *testing.T) {
	root := filepath.Join("..", "..")
	manifestBytes, err := os.ReadFile(filepath.Join(root, "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Name               string `json:"name"`
		DisplayName        string `json:"displayName"`
		Version            string `json:"version"`
		PluginApiVersion   int    `json:"pluginApiVersion"`
		EventSchemaVersion int    `json:"eventSchemaVersion"`
		Entry              struct {
			Command []string `json:"command"`
		} `json:"entry"`
		Subscribe           []string        `json:"subscribe"`
		Permissions         json.RawMessage `json:"permissions"`
		ConfigSchema        json.RawMessage `json:"configSchema"`
		ConfigReloadCommand string          `json:"configReloadCommand"`
		Actions             []struct {
			ID          string `json:"id"`
			Label       string `json:"label"`
			Description string `json:"description"`
			Confirm     bool   `json:"confirm"`
		} `json:"actions"`
		Status struct {
			Fields []struct {
				Key    string            `json:"key"`
				Label  string            `json:"label"`
				Values map[string]string `json:"values"`
			} `json:"fields"`
		} `json:"status"`
	}
	dec := json.NewDecoder(bytes.NewReader(manifestBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		t.Fatalf("plugin.json strict decode failed: %v", err)
	}
	if m.Name != pluginName || m.Version != pluginVersion || m.PluginApiVersion != 1 || m.EventSchemaVersion != 1 {
		t.Fatalf("unexpected manifest header: %+v", m)
	}
	if len(m.Entry.Command) == 0 || m.Entry.Command[0] != "数字炸弹.exe" {
		t.Fatalf("unexpected entry command: %+v", m.Entry.Command)
	}

	onbBytes, err := os.ReadFile(filepath.Join(root, "onboarding.json"))
	if err != nil {
		t.Fatal(err)
	}
	var ob struct {
		Version int    `json:"version"`
		Badge   string `json:"badge"`
		Title   string `json:"title"`
		Steps   []struct {
			ID            string `json:"id"`
			TargetID      string `json:"targetId"`
			Tab           string `json:"tab"`
			Title         string `json:"title"`
			Content       string `json:"content"`
			Tip           string `json:"tip"`
			PreferredSide string `json:"preferredSide"`
		} `json:"steps"`
	}
	dec2 := json.NewDecoder(bytes.NewReader(onbBytes))
	dec2.DisallowUnknownFields()
	if err := dec2.Decode(&ob); err != nil {
		t.Fatalf("onboarding.json strict decode failed: %v", err)
	}
	seen := map[string]bool{}
	for _, step := range ob.Steps {
		if seen[step.ID] {
			t.Fatalf("duplicate onboarding step id: %s", step.ID)
		}
		seen[step.ID] = true
	}
}

func TestPluginIPCLifecycleAndStatusBounds(t *testing.T) {
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	dataDir := t.TempDir()

	done := make(chan error, 1)
	go func() {
		done <- runPlugin(inR, outW, dataDir, 0, "")
		_ = outW.Close()
	}()

	msgs := make(chan ipc.Message, 32)
	go func() {
		_ = ipc.ScanLinesRecovering(outR, func(m ipc.Message) error {
			msgs <- m
			return nil
		}, nil)
		close(msgs)
	}()

	waitMsg := func(wantType, wantID string) ipc.Message {
		deadline := time.After(4 * time.Second)
		for {
			select {
			case m, ok := <-msgs:
				if !ok {
					t.Fatalf("stdout closed before receiving type=%s id=%s", wantType, wantID)
				}
				if m.Type == wantType && (wantID == "" || m.ID == wantID) {
					return m
				}
			case <-deadline:
				t.Fatalf("timed out waiting for type=%s id=%s", wantType, wantID)
			}
		}
	}

	ready := waitMsg("ready", "r1")
	if !strings.Contains(string(ready.Payload), pluginName) {
		t.Fatalf("unexpected ready payload: %s", ready.Payload)
	}

	stMsg := waitMsg("action", "status-init")
	if len(stMsg.Payload) >= 64*1024 {
		t.Fatalf("status payload too large: %d", len(stMsg.Payload))
	}
	var stMap map[string]any
	if err := json.Unmarshal(stMsg.Payload, &stMap); err != nil {
		t.Fatal(err)
	}
	if len(stMap) > 64 {
		t.Fatalf("status key count %d exceeds 64", len(stMap))
	}

	_, _ = io.WriteString(inW, "{bad json line\n")
	_, _ = io.WriteString(inW, `{"v":1,"type":"ping","id":"p-42"}`+"\n")
	pong := waitMsg("pong", "p-42")
	if pong.ID != "p-42" {
		t.Fatalf("pong id mismatch: %+v", pong)
	}

	_, _ = io.WriteString(inW, `{"v":1,"type":"command","id":"start-signup","payload":{"cmd":"start-signup"}}`+"\n")
	_ = waitMsg("action", "start-signup")
	_, _ = io.WriteString(inW, `{"v":1,"type":"event","id":"ev-1","payload":{"schemaVersion":1,"id":"d-1","kind":"danmu","source":"sim","ts":"2026-12-20T00:00:00Z","futureTop":true,"user":{"uid":777,"uname":"小明","futureU":1},"data":{"text":"加入","futureD":"ok"}}}`+"\n")
	time.Sleep(250 * time.Millisecond)

	_, _ = io.WriteString(inW, `{"v":1,"type":"shutdown","id":"bye"}`+"\n")
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("runPlugin returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("shutdown exceeded 2s grace window")
	}
}

func TestBuildInviteURL(t *testing.T) {
	if got := buildInviteURL("wss://bomb.app.srelm.cn/ws", "ab12cd"); got != "https://bomb.app.srelm.cn/?room=AB12CD" {
		t.Fatalf("unexpected invite url: %s", got)
	}
	if got := buildInviteURL("ws://127.0.0.1:18082/ws", "xy34zz"); got != "http://127.0.0.1:18082/?room=XY34ZZ" {
		t.Fatalf("unexpected local invite url: %s", got)
	}
	if got := buildInviteURL("wss://bomb.app.srelm.cn/ws", ""); got != "" {
		t.Fatalf("expected empty invite url for empty code, got %s", got)
	}
}
