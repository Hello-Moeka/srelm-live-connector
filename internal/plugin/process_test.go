package plugin

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"lockchain-base/internal/events"
	"lockchain-base/internal/ipc"
)

func TestRunningDispatchesActionWithMessageID(t *testing.T) {
	m := buildEchoPluginManifest(t)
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

func TestPongIDMustMatchPendingPing(t *testing.T) {
	running := &Running{
		hbPending:     true,
		hbPendingID:   "ping-new",
		lastHeartbeat: time.Now().Add(-time.Second),
	}
	before := running.lastHeartbeat

	running.notePong("ping-old")
	if !running.hbPending || running.hbAcked != 0 {
		t.Fatalf("stale pong acknowledged pending ping: pending=%v acked=%d", running.hbPending, running.hbAcked)
	}

	running.notePong("ping-new")
	if running.hbPending || running.hbPendingID != "" || running.hbAcked != 1 {
		t.Fatalf("matching pong was not accepted: pending=%v id=%q acked=%d", running.hbPending, running.hbPendingID, running.hbAcked)
	}
	if !running.lastHeartbeat.After(before) {
		t.Fatal("matching pong did not refresh heartbeat time")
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

func TestEnqueueEventPreservesOrderWithoutBlockingCaller(t *testing.T) {
	reader, writer := io.Pipe()
	running := NewDetached(writer, Options{
		QueueSize:      8,
		EnqueueTimeout: time.Second,
		WriteTimeout:   2 * time.Second,
	})
	defer running.Stop()

	started := time.Now()
	if err := running.EnqueueEvent(map[string]string{"id": "first"}); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(started); elapsed > 200*time.Millisecond {
		t.Fatalf("first event enqueue blocked for %s", elapsed)
	}
	if err := running.EnqueueEvent(map[string]string{"id": "second"}); err != nil {
		t.Fatal(err)
	}

	scanner := bufio.NewScanner(reader)
	got := make([]string, 0, 2)
	for len(got) < 2 && scanner.Scan() {
		message, err := ipc.DecodeLine(scanner.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		var payload map[string]string
		if err := json.Unmarshal(message.Payload, &payload); err != nil {
			t.Fatal(err)
		}
		got = append(got, payload["id"])
	}
	if len(got) != 2 || got[0] != "first" || got[1] != "second" {
		t.Fatalf("event order = %v, want [first second]", got)
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	_ = writer.Close()
}

func TestEnqueueEventQueueFullIsExplicit(t *testing.T) {
	gate := newGateWriteCloser()
	running := NewDetached(gate, Options{
		QueueSize:         1,
		EnqueueTimeout:    100 * time.Millisecond,
		WriteTimeout:      2 * time.Second,
		HeartbeatInterval: time.Hour,
		HeartbeatTimeout:  time.Hour,
	})
	defer running.Stop()

	if err := running.EnqueueEvent(map[string]string{"id": "first"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-gate.started:
	case <-time.After(time.Second):
		t.Fatal("first dispatch did not start")
	}
	if err := running.EnqueueEvent(map[string]string{"id": "second"}); err != nil {
		t.Fatal(err)
	}
	if err := running.EnqueueEvent(map[string]string{"id": "third"}); !errors.Is(err, ErrQueueFull) {
		t.Fatalf("queue full error = %v, want ErrQueueFull", err)
	}
	close(gate.release)
}

const oversizedOutputHelperEnv = "LOCKCHAIN_TEST_OVERSIZED_OUTPUT"

func TestHelperOversizedOutput(t *testing.T) {
	if os.Getenv(oversizedOutputHelperEnv) == "" {
		t.Skip("仅供超长 stdout 回归测试")
	}
	fmt.Fprintln(os.Stdout, `{"v":1,"type":"ready","id":"ready-1","payload":{"plugin":"oversized","version":"0.0.1"}}`)
	fmt.Fprintln(os.Stdout, strings.Repeat("x", ipc.MaxLineBytes+1))
	time.Sleep(30 * time.Second)
}

func TestOversizedPluginOutputTerminatesAndFiresExit(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	exit := make(chan error, 1)
	manifest := Manifest{
		Name:  "oversized-output",
		Dir:   filepath.Dir(exe),
		Entry: Entry{Command: []string{filepath.Base(exe), "-test.run=TestHelperOversizedOutput"}},
	}
	running, err := StartWithOptions(
		manifest,
		Options{
			QueueSize:         8,
			EnqueueTimeout:    time.Second,
			WriteTimeout:      time.Second,
			HeartbeatInterval: time.Second,
			HeartbeatTimeout:  3 * time.Second,
			ExtraEnv:          map[string]string{oversizedOutputHelperEnv: "1"},
			OnExit: func(_ string, err error) {
				exit <- err
			},
		},
		nil,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer running.Stop()

	select {
	case err := <-exit:
		if err == nil {
			t.Fatal("oversized output exit error is nil")
		}
		if !strings.Contains(err.Error(), "输出") && !strings.Contains(err.Error(), "token too long") {
			t.Fatalf("exit error = %v, want output read failure", err)
		}
	case <-time.After(8 * time.Second):
		t.Fatal("oversized output left plugin running")
	}
	select {
	case <-running.done:
	case <-time.After(time.Second):
		t.Fatal("plugin done channel did not close")
	}
	if !running.Crashed() {
		t.Fatal("oversized output was not marked as crashed")
	}
}

func TestRepeatedStopIsBoundedWhenDoneNeverCloses(t *testing.T) {
	running := &Running{
		stopping: true,
		done:     make(chan struct{}),
	}
	started := time.Now()
	running.Stop()
	if elapsed := time.Since(started); elapsed > 3*time.Second {
		t.Fatalf("repeated Stop blocked for %s", elapsed)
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
