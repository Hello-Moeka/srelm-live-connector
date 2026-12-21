package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"srelm-leaf-v2/internal/bridge"
	"srelm-leaf-v2/internal/storage"
)

func TestPendingEventsSurviveRestartAndAck(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	srv1, err := New(Options{Port: 0, AccessToken: "tok-test-1234567890", Store: store})
	if err != nil {
		t.Fatal(err)
	}
	srv1.BroadcastLeafEvent(bridge.LeafEvent{
		ID:       "offline-gift-1",
		Kind:     "gift",
		Price:    12.5,
		GiftName: "小心心",
		UserName: "老板",
		UID:      42,
	})
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_ = srv1.Close(ctx)

	// Reopen server on same store without any SSE client connected beforehand.
	store2, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	srv2, err := New(Options{Port: 0, AccessToken: "tok-test-1234567890", Store: store2})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		c2, cancel2 := context.WithTimeout(context.Background(), time.Second)
		defer cancel2()
		_ = srv2.Close(c2)
	}()

	ch, replay, ok := srv2.subscribeClient(0, false)
	if !ok {
		t.Fatal("subscribeClient failed")
	}
	defer srv2.removeClient(ch)
	found := false
	for _, frame := range replay {
		if strings.Contains(string(frame), "offline-gift-1") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected offline-gift-1 to replay after restart, got %d frames", len(replay))
	}

	// Simulate frontend saving seenEventIds -> server should prune pending-events.json
	body, _ := json.Marshal(map[string]any{
		"baseRevision": 0,
		"clientId":     "test-client",
		"interactive":  true,
		"save": map[string]any{
			"version":      3,
			"gold":         "10",
			"seenEventIds": []string{"offline-gift-1"},
		},
	})
	req, _ := http.NewRequest(http.MethodPut, "http://127.0.0.1/api/state", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Srelm-Token", "tok-test-1234567890")
	rec := newTestResponseRecorder()
	srv2.handlePutState(rec, req)
	if rec.code != http.StatusOK {
		t.Fatalf("handlePutState status = %d, body=%s", rec.code, rec.buf.String())
	}
	srv2.FlushPendingEvents()
	remaining, err := store2.LoadPendingEvents(time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 0 {
		t.Fatalf("expected acknowledged event to be pruned, got %+v", remaining)
	}
}

type testResponseRecorder struct {
	header http.Header
	code   int
	buf    bytes.Buffer
}

func newTestResponseRecorder() *testResponseRecorder {
	return &testResponseRecorder{header: make(http.Header), code: http.StatusOK}
}

func (r *testResponseRecorder) Header() http.Header         { return r.header }
func (r *testResponseRecorder) WriteHeader(statusCode int)  { r.code = statusCode }
func (r *testResponseRecorder) Write(p []byte) (int, error) { return r.buf.Write(p) }
