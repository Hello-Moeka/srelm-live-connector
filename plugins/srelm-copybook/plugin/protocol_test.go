package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"
)

func TestProtocolLifecyclePingShutdownAndBadLines(t *testing.T) {
	var out bytes.Buffer
	writer := NewIPCWriter(&out)
	if err := writer.SendReady(); err != nil {
		t.Fatalf("SendReady: %v", err)
	}

	oversized := strings.Repeat("a", maxIPCLineBytes+100)
	input := strings.Join([]string{
		`{"v":1,"type":"hello","id":"h1","payload":{"base":"1.2.14","protocol":1,"futureHello":true}}`,
		oversized,
		`{not valid json`,
		`{"v":1,"type":"ping","id":"ping-99"}`,
		`{"v":1,"type":"shutdown","id":"bye-1"}`,
	}, "\n") + "\n"

	var shutdownCalled atomic.Bool
	RunProtocolLoop(strings.NewReader(input), ProtocolLoopCallbacks{
		Writer: writer,
		OnShutdownSignal: func() {
			shutdownCalled.Store(true)
		},
	})

	if !shutdownCalled.Load() {
		t.Fatal("expected shutdown callback to be triggered")
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	var gotReady, gotPong bool
	for _, line := range lines {
		var msg map[string]any
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			t.Fatalf("output line invalid json: %q (%v)", line, err)
		}
		if msg["type"] == "ready" {
			gotReady = true
		}
		if msg["type"] == "pong" && msg["id"] == "ping-99" {
			gotPong = true
		}
	}
	if !gotReady {
		t.Fatal("missing ready output")
	}
	if !gotPong {
		t.Fatal("missing pong with id=ping-99")
	}
}

func TestProtocolEOFGacefulShutdown(t *testing.T) {
	var shutdownCalled atomic.Bool
	RunProtocolLoop(strings.NewReader(""), ProtocolLoopCallbacks{
		OnShutdownSignal: func() {
			shutdownCalled.Store(true)
		},
	})
	if !shutdownCalled.Load() {
		t.Fatal("expected EOF to trigger shutdown callback")
	}
}
