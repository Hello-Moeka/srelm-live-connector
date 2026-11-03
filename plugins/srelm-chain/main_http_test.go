package main

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func useTestToken(t *testing.T, token string) {
	t.Helper()
	saved := configSnapshot()
	t.Cleanup(func() { applyPluginConfig(saved) })
	c := saved
	c.OverlayToken = token
	applyPluginConfig(c)
}

func TestOverlayHandlersRejectBadMethodAndToken(t *testing.T) {
	useTestToken(t, "test-token-123")
	for path, handler := range map[string]http.HandlerFunc{
		"/overlay": overlayHandler,
		"/state":   stateHandler,
		"/windows": windowsHandler,
	} {
		rec := httptest.NewRecorder()
		handler(rec, httptest.NewRequest(http.MethodPost, path+"?token=test-token-123", nil))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s POST status = %d, want 405", path, rec.Code)
		}
		rec = httptest.NewRecorder()
		handler(rec, httptest.NewRequest(http.MethodGet, path+"?token=wrong", nil))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s wrong token status = %d, want 403", path, rec.Code)
		}
	}
}

func TestStateHandlerServesWithValidToken(t *testing.T) {
	useTestToken(t, "test-token-123")
	current := configSnapshot()
	current.Mode = "window"
	applyPluginConfig(current)
	rec := httptest.NewRecorder()
	stateHandler(rec, httptest.NewRequest(http.MethodGet, "/state?token=test-token-123", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("state status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("state cache control = %q, want no-store", got)
	}
	var state map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&state); err != nil {
		t.Fatalf("decode state: %v", err)
	}
	if got := state["mode"]; got != "window" {
		t.Fatalf("state mode = %v, want window", got)
	}
}

func TestListenOverlaySkipsOccupiedPort(t *testing.T) {
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	startPort := occupied.Addr().(*net.TCPAddr).Port
	if startPort < 1024 || startPort >= 65535 {
		t.Skipf("ephemeral test port %d is outside test range", startPort)
	}

	listener, actualPort, err := listenOverlay(startPort)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	if actualPort <= startPort {
		t.Fatalf("actual port = %d, want a port after occupied %d", actualPort, startPort)
	}
}

func TestBrowserSourceURLUsesRuntimeConfig(t *testing.T) {
	useTestToken(t, "token with space")
	current := configSnapshot()
	current.OverlayPort = "19123"
	applyPluginConfig(current)
	got := browserSourceURL()
	want := "http://127.0.0.1:19123/overlay?token=token+with+space"
	if got != want {
		t.Fatalf("browserSourceURL = %q, want %q", got, want)
	}
}
