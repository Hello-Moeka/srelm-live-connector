package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHTTPServerEndpoints(t *testing.T) {
	tmp := t.TempDir()
	cat := DefaultStrokeCatalog()
	mgr, _ := NewCopybookManager(tmp, cat, false)
	srv, err := startCopybookServer(18910, tmp, mgr, cat, nil)
	if err != nil {
		t.Fatalf("startCopybookServer: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		_ = srv.Shutdown(ctx)
		cancel()
	}()

	// 1. Stroke lookup API
	req := httptest.NewRequest(http.MethodGet, "/api/strokes?char=%E6%B0%B4", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for stroke lookup, got %d", rec.Code)
	}
	var strokeResp struct {
		Strokes []string `json:"strokes"`
		Medians [][][]float64 `json:"medians"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &strokeResp); err != nil || len(strokeResp.Strokes) != 4 {
		t.Fatalf("expected 4 strokes for '水', got %+v (err=%v)", strokeResp, err)
	}

	// 2. Manual card + complete char
	manualBody := []byte(`{"uname":"测试主播","text":"水，火"}`)
	req2 := httptest.NewRequest(http.MethodPost, "/api/card/manual", bytes.NewReader(manualBody))
	rec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("manual card failed: %d %s", rec2.Code, rec2.Body.String())
	}

	snap := mgr.Snapshot()
	if len(snap.Queue) != 1 || len(snap.Queue[0].Chars) != 3 {
		t.Fatalf("expected 1 manual card with 3 chars, got %+v", snap.Queue)
	}
	cardID := snap.Queue[0].ID

	compBody, _ := json.Marshal(map[string]any{
		"cardId":    cardID,
		"charIndex": 0,
		"strokes":   []InkStroke{{Points: []InkPoint{{X: 500, Y: 100, W: 24}}}},
	})
	req3 := httptest.NewRequest(http.MethodPost, "/api/char/complete", bytes.NewReader(compBody))
	rec3 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("complete char failed: %d %s", rec3.Code, rec3.Body.String())
	}
	snap = mgr.Snapshot()
	if snap.ActiveCharIndex != 2 {
		t.Fatalf("expected ActiveCharIndex to skip punct to 2, got %d", snap.ActiveCharIndex)
	}

	// 3. Verify external Origin is rejected with 403 while local Origin is allowed
	reqExt := httptest.NewRequest(http.MethodPost, "/api/queue/clear", bytes.NewReader([]byte(`{}`)))
	reqExt.Header.Set("Origin", "https://evil.example.com")
	recExt := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recExt, reqExt)
	if recExt.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for untrusted origin, got %d", recExt.Code)
	}

	reqLocal := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	reqLocal.Header.Set("Origin", "http://wails.localhost")
	recLocal := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recLocal, reqLocal)
	if recLocal.Code != http.StatusOK || recLocal.Header().Get("Access-Control-Allow-Origin") != "http://wails.localhost" {
		t.Fatalf("expected 200 + reflected local origin, got %d / %q", recLocal.Code, recLocal.Header().Get("Access-Control-Allow-Origin"))
	}

	// 4. Verify Snapshot deep copy isolation
	snapCopy := mgr.Snapshot()
	if len(snapCopy.Queue) > 0 && len(snapCopy.Queue[0].Chars[0].InkStrokes) > 0 {
		snapCopy.Queue[0].Chars[0].InkStrokes[0].Points[0].X = 9999
		snapFresh := mgr.Snapshot()
		if snapFresh.Queue[0].Chars[0].InkStrokes[0].Points[0].X == 9999 {
			t.Fatal("Snapshot leaked shared InkStrokes slice")
		}
	}

	// 5. Verify default JudgeMode locked to stroke & ObsOrientation defaults to landscape
	if snap.Settings.JudgeMode != "stroke" || snap.Settings.ObsOrientation != "landscape" {
		t.Fatalf("unexpected default settings: %+v", snap.Settings)
	}
}
