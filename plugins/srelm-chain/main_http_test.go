package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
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
		"/events":  stateEventsHandler,
	} {
		rec := httptest.NewRecorder()
		handler(rec, httptest.NewRequest(http.MethodPost, path+"?token=test-token-123", nil))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s POST status = %d, want 405", path, rec.Code)
		}
		rec = httptest.NewRecorder()
		handler(rec, httptest.NewRequest(http.MethodGet, path+"?token=wrong", nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s wrong token status = %d, want 401", path, rec.Code)
		}
		rec = httptest.NewRecorder()
		handler(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s missing token status = %d, want 401", path, rec.Code)
		}
	}
}

func TestOverlaySetsLongLivedCookieAndAcceptsHeaderOrCookie(t *testing.T) {
	useTestToken(t, "test-token-cookie-123456")

	recOverlay := httptest.NewRecorder()
	overlayHandler(recOverlay, httptest.NewRequest(http.MethodGet, "/overlay?token=test-token-cookie-123456", nil))
	if recOverlay.Code != http.StatusOK {
		t.Fatalf("overlay status = %d, want 200", recOverlay.Code)
	}
	cookies := recOverlay.Result().Cookies()
	wantCookieName := chainSessionCookieName(configSnapshot().OverlayPort)
	if len(cookies) == 0 || cookies[0].Name != wantCookieName || cookies[0].MaxAge != chainTokenCookieMaxAge {
		t.Fatalf("expected 30d %s cookie, got %+v", wantCookieName, cookies)
	}
	if cookies[0].Value == "test-token-cookie-123456" {
		t.Fatal("session cookie must not expose raw overlayToken")
	}

	// /assets/ rejects unauthenticated requests and accepts cookie
	recAssetUnauth := httptest.NewRecorder()
	overlayAssetHandler(recAssetUnauth, httptest.NewRequest(http.MethodGet, "/assets/chain-generated-seamless-strip-v2.png", nil))
	if recAssetUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated /assets/ status = %d, want 401", recAssetUnauth.Code)
	}
	reqAsset := httptest.NewRequest(http.MethodGet, "/assets/chain-generated-seamless-strip-v2.png", nil)
	reqAsset.AddCookie(cookies[0])
	recAsset := httptest.NewRecorder()
	overlayAssetHandler(recAsset, reqAsset)
	if recAsset.Code != http.StatusOK {
		t.Fatalf("authenticated /assets/ status = %d, want 200", recAsset.Code)
	}

	// /state works with session cookie alone
	reqCookie := httptest.NewRequest(http.MethodGet, "/state", nil)
	reqCookie.AddCookie(cookies[0])
	recCookie := httptest.NewRecorder()
	stateHandler(recCookie, reqCookie)
	if recCookie.Code != http.StatusOK {
		t.Fatalf("state with cookie status = %d, want 200", recCookie.Code)
	}

	// /state works with X-Srelm-Token header
	reqHdr := httptest.NewRequest(http.MethodGet, "/state", nil)
	reqHdr.Header.Set("X-Srelm-Token", "test-token-cookie-123456")
	recHdr := httptest.NewRecorder()
	stateHandler(recHdr, reqHdr)
	if recHdr.Code != http.StatusOK {
		t.Fatalf("state with X-Srelm-Token status = %d, want 200", recHdr.Code)
	}
}

func TestLiveStateHubKeepsSubscriberOrder(t *testing.T) {
	hub := newLiveStateHub(4)
	defer hub.close()
	updates, cancel, ok := hub.subscribe()
	if !ok {
		t.Fatal("subscribe failed")
	}
	defer cancel()
	for _, payload := range []string{"one", "two", "three"} {
		hub.publish([]byte(payload))
	}
	for _, want := range []string{"one", "two", "three"} {
		select {
		case got := <-updates:
			if string(got) != want {
				t.Fatalf("hub order = %q, want %q", got, want)
			}
		case <-time.After(time.Second):
			t.Fatalf("timed out waiting for %q", want)
		}
	}
}

func TestLiveStateHubDisconnectsSlowSubscriber(t *testing.T) {
	hub := newLiveStateHub(1)
	updates, cancel, ok := hub.subscribe()
	if !ok {
		t.Fatal("subscribe failed")
	}
	defer cancel()
	hub.publish([]byte("first"))
	hub.publish([]byte("second"))
	if got := <-updates; string(got) != "first" {
		t.Fatalf("first queued payload = %q", got)
	}
	if _, open := <-updates; open {
		t.Fatal("slow subscriber channel must close so EventSource reconnects")
	}
}

func TestStateEventsStreamSendsInitialState(t *testing.T) {
	useTestToken(t, "test-token-123")
	hub := newLiveStateHub(8)
	defer hub.close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	request := httptest.NewRequest(http.MethodGet, "/events?token=test-token-123", nil).WithContext(ctx)
	recorder := httptest.NewRecorder()
	serveStateEvents(recorder, request, hub)
	if recorder.Code != http.StatusOK {
		t.Fatalf("SSE status = %d, want 200", recorder.Code)
	}
	if got := recorder.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/event-stream") {
		t.Fatalf("SSE content type = %q", got)
	}
	if got := recorder.Header().Get("Cache-Control"); !strings.Contains(got, "no-store") {
		t.Fatalf("SSE cache control = %q", got)
	}
	payload := ""
	for _, line := range strings.Split(recorder.Body.String(), "\n") {
		if strings.HasPrefix(line, "data: ") {
			payload = strings.TrimPrefix(line, "data: ")
			break
		}
	}
	if payload == "" {
		t.Fatal("SSE stream did not include an initial state event")
	}
	var initial browserStateSnapshot
	if err := json.Unmarshal([]byte(payload), &initial); err != nil {
		t.Fatalf("decode initial SSE state: %v", err)
	}
	if initial.Mode == "" {
		t.Fatal("initial SSE state must include the current mode")
	}
	if initial.Session == "" {
		t.Fatal("initial SSE state must include a process session for revision resets")
	}
	hub.mu.Lock()
	subscribers := len(hub.subscribers)
	hub.mu.Unlock()
	if subscribers != 0 {
		t.Fatalf("SSE disconnect left %d subscribers registered", subscribers)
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

func TestLocalOverlayMiddlewareRejectsBadHostAndCrossSite(t *testing.T) {
	useTestToken(t, "test-token-123")
	mux := http.NewServeMux()
	mux.HandleFunc("/state", stateHandler)
	handler := localOverlayMiddleware(mux)

	reqBadHost := httptest.NewRequest(http.MethodGet, "http://evil.example:17880/state?token=test-token-123", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, reqBadHost)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("bad host status = %d, want 403", rec.Code)
	}

	reqCrossSite := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:17880/state?token=test-token-123", nil)
	reqCrossSite.Header.Set("Sec-Fetch-Site", "cross-site")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, reqCrossSite)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-site status = %d, want 403", rec.Code)
	}

	reqOK := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:17880/state?token=test-token-123", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, reqOK)
	if rec.Code != http.StatusOK {
		t.Fatalf("valid local request status = %d, want 200", rec.Code)
	}
}
