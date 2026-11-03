package plugin

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"lockchain-base/internal/events"
	"lockchain-base/internal/ipc"
)

func TestRunningDispatchesActionWithMessageID(t *testing.T) {
	m, err := LoadManifest("../../plugins/_echo-go/plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	running, err := Start(m)
	if err != nil {
		t.Fatal(err)
	}
	defer running.Stop()

	got := make(chan string, 1)
	running.OnAction = func(_ string, messageID string, payload []byte) {
		var value map[string]any
		if json.Unmarshal(payload, &value) == nil && value["action"] == "echo" {
			got <- messageID
		}
	}
	event := events.NewSim("danmu", "process-test", "hello")
	if err := running.SendEvent(event); err != nil {
		t.Fatal(err)
	}
	select {
	case messageID := <-got:
		if messageID == "" {
			t.Fatal("expected non-empty IPC message id")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for plugin action")
	}
}

func TestRunningSendEventPreservesMinimalNormalizedPayload(t *testing.T) {
	reader, writer := io.Pipe()
	running := &Running{Stdin: writer}
	event := events.Event{
		SchemaVersion: events.SchemaVersion,
		ID:            "gift-test",
		Kind:          "gift",
		Source:        "bilibili",
		TS:            "2026-11-03T00:00:00Z",
		Room:          "123456",
		User:          &events.User{UID: 10001, Uname: "测试用户"},
		Data: map[string]any{
			"giftName":  "小心心",
			"quantity":  1.0,
			"unitPrice": 1.0,
		},
	}
	if err := events.Validate(event); err != nil {
		t.Fatal(err)
	}
	go func() {
		if err := running.SendEvent(event); err != nil {
			t.Errorf("SendEvent() error = %v", err)
		}
		_ = writer.Close()
	}()

	scanner := bufio.NewScanner(reader)
	if !scanner.Scan() {
		t.Fatalf("no IPC event written: %v", scanner.Err())
	}
	message, err := ipc.DecodeLine(scanner.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if message.Type != "event" {
		t.Fatalf("message type = %q, want event", message.Type)
	}
	var got events.Event
	if err := json.Unmarshal(message.Payload, &got); err != nil {
		t.Fatal(err)
	}
	if got.Kind != "gift" || got.Data["giftName"] != "小心心" {
		t.Fatalf("unexpected event payload: %+v", got)
	}
	if got.SchemaVersion != events.SchemaVersion {
		t.Fatalf("schemaVersion = %d", got.SchemaVersion)
	}
	if got.User == nil || got.User.UID != 10001 || got.User.Uname != "测试用户" {
		t.Fatalf("user payload = %#v", got.User)
	}
	if _, exists := got.Data["raw"]; exists {
		t.Fatal("raw packet crossed the plugin boundary")
	}
	if _, exists := got.Data["uid"]; exists {
		t.Fatal("uid must use the standard user field")
	}
	if _, exists := got.Data["uname"]; exists {
		t.Fatal("uname must use the standard user field")
	}
	if _, exists := got.Data["price"]; exists {
		t.Fatal("legacy price must not cross the plugin boundary")
	}
	if _, exists := got.Data["num"]; exists {
		t.Fatal("legacy num must not cross the plugin boundary")
	}
}

func TestRunningSerializesConcurrentCommands(t *testing.T) {
	reader, writer := io.Pipe()
	running := &Running{Stdin: writer}

	const count = 64
	var wait sync.WaitGroup
	wait.Add(count)
	for index := 0; index < count; index++ {
		go func() {
			defer wait.Done()
			if err := running.SendCommand("reload-config"); err != nil {
				t.Errorf("SendCommand() error = %v", err)
			}
		}()
	}
	go func() {
		wait.Wait()
		_ = writer.Close()
	}()

	scanner := bufio.NewScanner(reader)
	lines := 0
	for scanner.Scan() {
		if _, err := ipc.DecodeLine(scanner.Bytes()); err != nil {
			t.Fatalf("concurrent write produced invalid line: %v", err)
		}
		lines++
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if lines != count {
		t.Fatalf("decoded %d commands, want %d", lines, count)
	}
}

func TestResolveEntryCommandFromPluginSubdirectory(t *testing.T) {
	dir := t.TempDir()
	subdir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(subdir, 0755); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(subdir, "plugin.exe")
	if err := os.WriteFile(entry, []byte("stub"), 0644); err != nil {
		t.Fatal(err)
	}

	m := Manifest{Dir: dir, Entry: Entry{Command: []string{filepath.Join("bin", "plugin.exe")}}}
	got := resolveEntryCommand(m)
	if !filepath.IsAbs(got) {
		t.Fatalf("resolved command is not absolute: %q", got)
	}
	if got != entry {
		t.Fatalf("resolved command = %q, want %q", got, entry)
	}
}

func TestResolveWorkdirFromPluginRoot(t *testing.T) {
	dir := t.TempDir()
	m := Manifest{Dir: dir, Entry: Entry{Command: []string{"plugin.exe"}, Workdir: "runtime"}}
	want := filepath.Join(dir, "runtime")
	if got := resolveWorkdir(m); got != want {
		t.Fatalf("resolved workdir = %q, want %q", got, want)
	}
}
