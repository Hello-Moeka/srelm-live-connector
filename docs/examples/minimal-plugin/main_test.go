package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestMinimalPluginToleratesFutureBaseFieldsAndDedup(t *testing.T) {
	var out bytes.Buffer
	p := newPlugin(&out, "")
	p.announce = false

	input := strings.Join([]string{
		`{"v":1,"type":"hello","id":"h1","payload":{"base":"1.3.0","protocol":1,"extraCap":true}}`,
		`not-valid-json`,
		`{"v":1,"type":"event","id":"ev-1","futureMsgField":1,"payload":{"schemaVersion":1,"id":"bili-1","kind":"gift","source":"bilibili","ts":"2026-12-15T12:00:00Z","futureTop":"x","user":{"uid":1001,"uname":"观众","face":"https://i0.hdslb.com/bfs/face/u.jpg","medal":{"level":9}},"data":{"giftName":"小花花","quantity":2,"unitPrice":0.1,"extra":"ok"}}}`,
		`{"v":1,"type":"event","id":"ev-1-dup","payload":{"schemaVersion":1,"id":"bili-1","kind":"gift","source":"bilibili","ts":"2026-12-15T12:00:00Z","data":{"giftName":"小花花","quantity":2,"unitPrice":0.1}}}`,
		`{"v":1,"type":"ping","id":"ping-1"}`,
		`{"v":1,"type":"shutdown","id":"bye"}`,
	}, "\n") + "\n"

	if err := p.runLoop(strings.NewReader(input)); err != nil {
		t.Fatalf("runLoop failed: %v", err)
	}
	if p.count != 2 {
		t.Fatalf("count = %d, want 2 (gift quantity 2 applied once)", p.count)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	var gotAction, gotPong bool
	for _, line := range lines {
		var m message
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("invalid output json %q: %v", line, err)
		}
		if m.Type == "action" && m.ID == "ev-1" {
			gotAction = true
		}
		if m.Type == "pong" && m.ID == "ping-1" {
			gotPong = true
		}
	}
	if !gotAction || !gotPong {
		t.Fatalf("missing expected frames: action=%v pong=%v output=%s", gotAction, gotPong, out.String())
	}
}

func TestMinimalPluginCorruptConfigQuarantineAndConcurrentSend(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(cfgPath, []byte("{corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	p := newPlugin(&out, dir)
	if err := p.loadConfig(); err == nil || !strings.Contains(err.Error(), "corrupt-") {
		t.Fatalf("expected corrupt config backup error, got %v", err)
	}
	if _, statErr := os.Stat(cfgPath); !os.IsNotExist(statErr) {
		t.Fatalf("corrupt config.json should have been renamed aside, err=%v", statErr)
	}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				_ = p.log("info", "concurrent")
			}
		}()
	}
	wg.Wait()
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var m message
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("concurrent send produced corrupt JSON line %q: %v", line, err)
		}
	}
}
