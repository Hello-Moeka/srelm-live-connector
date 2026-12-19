package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"srelm-bomb/internal/game"
)

func newTestServer(t *testing.T, mode string) (*Server, *game.Engine, string) {
	t.Helper()
	eng := game.NewEngine(game.DefaultSettings())

	srv, err := New(Options{
		Port:        0,
		Version:     "1.0.0",
		Mode:        mode,
		AccessToken: "test-token-0123456789abcdef",
		GetSnapshot: eng.Snapshot,
		OnAction: func(actionType string, payload json.RawMessage) (game.StateSnapshot, error) {
			if actionType == "start_signup" {
				return eng.StartSignup(), nil
			}
			return eng.Snapshot(), nil
		},
		OnDebugDanmu: func(ev game.DanmuEvent) game.StateSnapshot {
			return eng.HandleDanmu("local", ev).Snapshot
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	addr, err := srv.Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.Close(ctx)
	})
	return srv, eng, "http://" + addr
}

func TestHTTPAuthSecurityAndDebugEndpointGating(t *testing.T) {
	srv, _, base := newTestServer(t, "plugin")

	// Missing token -> 401
	resp, err := http.Get(base + "/api/state")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("missing token status = %d, want 401", resp.StatusCode)
	}

	// Explicit token -> 200 + HttpOnly cookie
	resp, err = http.Get(base + "/api/state?token=" + srv.WriteToken())
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("valid token status = %d, want 200", resp.StatusCode)
	}
	cookies := resp.Cookies()
	if len(cookies) == 0 || !cookies[0].HttpOnly {
		t.Fatalf("expected HttpOnly session cookie, got %+v", cookies)
	}

	// Cookie-only POST must be rejected (403)
	req, _ := http.NewRequest(http.MethodPost, base+"/api/action", bytes.NewReader([]byte(`{"actionType":"start_signup"}`)))
	req.AddCookie(cookies[0])
	req.Header.Set("Content-Type", "application/json")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("cookie-only POST status = %d, want 403", resp.StatusCode)
	}

	// Explicit X-Srelm-Token POST succeeds
	req, _ = http.NewRequest(http.MethodPost, base+"/api/action", bytes.NewReader([]byte(`{"actionType":"start_signup"}`)))
	req.Header.Set("X-Srelm-Token", srv.WriteToken())
	req.Header.Set("Content-Type", "application/json")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("explicit token POST status = %d, want 200", resp.StatusCode)
	}

	// Plugin mode MUST disable /api/debug/danmu
	req, _ = http.NewRequest(http.MethodPost, base+"/api/debug/danmu", bytes.NewReader([]byte(`{"text":"1"}`)))
	req.Header.Set("X-Srelm-Token", srv.WriteToken())
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("plugin debug endpoint status = %d, want 404", resp.StatusCode)
	}

	// Forbidden Host header -> 403
	req, _ = http.NewRequest(http.MethodGet, base+"/api/health", nil)
	req.Host = "evil.example.com"
	req.Header.Set("X-Srelm-Token", srv.WriteToken())
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("evil Host status = %d, want 403", resp.StatusCode)
	}

	// Cross-origin port -> 403
	req, _ = http.NewRequest(http.MethodGet, base+"/api/state", nil)
	req.Header.Set("X-Srelm-Token", srv.WriteToken())
	req.Header.Set("Origin", "http://127.0.0.1:9999")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-port Origin status = %d, want 403", resp.StatusCode)
	}
}

func TestSSEReplayWithLastEventID(t *testing.T) {
	srv, eng, base := newTestServer(t, "test")

	srv.BroadcastState(eng.StartSignup())
	srv.BroadcastState(eng.StopSignup())

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/events?token="+srv.WriteToken(), nil)
	req.Header.Set("Last-Event-ID", srv.bootID+":1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	reader := bufio.NewReader(resp.Body)
	var buf strings.Builder
	for i := 0; i < 12; i++ {
		line, rerr := reader.ReadString('\n')
		buf.WriteString(line)
		if strings.Contains(buf.String(), ":2") && strings.Contains(buf.String(), `"phase":"idle"`) {
			return
		}
		if rerr != nil {
			break
		}
	}
	t.Fatalf("expected replayed event seq 2, got:\n%s", buf.String())
}
