package main

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestPluginProcessContract(t *testing.T) {
	cmd := exec.Command("go", "run", ".", "--port", "17982")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start plugin process: %v", err)
	}
	defer func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	}()

	reader := bufio.NewReader(stdout)

	readFrame := func(timeout time.Duration) (map[string]any, error) {
		ch := make(chan string, 1)
		errCh := make(chan error, 1)
		go func() {
			line, err := reader.ReadString('\n')
			if err != nil {
				errCh <- err
				return
			}
			ch <- line
		}()
		select {
		case line := <-ch:
			var m map[string]any
			if err := json.Unmarshal([]byte(strings.TrimSpace(line)), &m); err != nil {
				return nil, err
			}
			return m, nil
		case err := <-errCh:
			return nil, err
		case <-time.After(timeout):
			return nil, io.ErrNoProgress
		}
	}

	// 1. Expect ready within 5s
	f1, err := readFrame(10 * time.Second)
	if err != nil {
		t.Fatalf("read ready: %v", err)
	}
	if f1["type"] != "ready" {
		t.Fatalf("expected ready frame, got %+v", f1)
	}

	// Consume initial status action frame
	f2, err := readFrame(3 * time.Second)
	if err != nil || f2["type"] != "action" {
		t.Fatalf("expected initial status action, got %+v err=%v", f2, err)
	}

	// 2. Send hello + ping -> expect pong with matching id
	_, _ = io.WriteString(stdin, `{"v":1,"type":"hello","id":"hello-1","payload":{"base":"1.2.8","protocol":1}}`+"\n")
	_, _ = io.WriteString(stdin, `{"v":1,"type":"ping","id":"ping-42"}`+"\n")

	f3, err := readFrame(3 * time.Second)
	if err != nil || f3["type"] != "pong" || f3["id"] != "ping-42" {
		t.Fatalf("expected pong ping-42, got %+v err=%v", f3, err)
	}

	// 3. Send gift event -> expect status action update
	_, _ = io.WriteString(stdin, `{"v":1,"type":"event","id":"ev-frame-1","payload":{"schemaVersion":1,"id":"bili-100","kind":"gift","source":"bilibili","ts":"2026-12-14T00:00:00Z","user":{"uid":1,"uname":"观众甲"},"data":{"giftName":"警告","quantity":1,"unitPrice":10}}}`+"\n")
	f4, err := readFrame(3 * time.Second)
	if err != nil || f4["type"] != "action" {
		t.Fatalf("expected status action after event, got %+v err=%v", f4, err)
	}

	// Verify HTTP server is serving
	resp, err := http.Get("http://127.0.0.1:17982/api/health")
	if err != nil {
		t.Fatalf("HTTP health check failed: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on health, got %d", resp.StatusCode)
	}

	// 4. Send reload-config command -> expect action with matching id
	_, _ = io.WriteString(stdin, `{"v":1,"type":"command","id":"reload-config","payload":{"cmd":"reload-config"}}`+"\n")
	f5, err := readFrame(3 * time.Second)
	if err != nil || f5["type"] != "action" || f5["id"] != "reload-config" {
		t.Fatalf("expected reload-config action, got %+v err=%v", f5, err)
	}

	// 5. Send shutdown -> expect clean exit within 2s
	_, _ = io.WriteString(stdin, `{"v":1,"type":"shutdown","id":"bye"}`+"\n")
	waitCh := make(chan error, 1)
	go func() { waitCh <- cmd.Wait() }()
	select {
	case err := <-waitCh:
		if err != nil {
			t.Fatalf("plugin exited with error: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("plugin did not exit promptly after shutdown")
	}
}
