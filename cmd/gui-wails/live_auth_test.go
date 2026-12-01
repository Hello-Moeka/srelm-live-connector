package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"lockchain-base/internal/config"
	"lockchain-base/internal/live"
	"lockchain-base/internal/plugin"
)

type testSessionStore struct {
	mu      sync.Mutex
	session live.StoredSession
	deletes int
}

func (s *testSessionStore) Save(session live.StoredSession) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.session = session
	return nil
}

func (s *testSessionStore) Load() (live.StoredSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.session.Cookies) == 0 {
		return live.StoredSession{}, live.ErrSessionNotFound
	}
	return s.session, nil
}

func (s *testSessionStore) Delete() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.session = live.StoredSession{}
	s.deletes++
	return nil
}

func (s *testSessionStore) deleteCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.deletes
}

func TestLiveViewRedaction(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"data":{"isLogin":true,"mid":42,"uname":"Tester"}}`))
	}))
	defer server.Close()

	store := &testSessionStore{}
	manager, err := live.NewAuthManager(live.AuthOptions{
		HTTPClient: server.Client(),
		Store:      store,
		Endpoints: live.AuthEndpoints{
			QrGenerate: server.URL + "/generate",
			QrPoll:     server.URL + "/poll",
			Nav:        server.URL + "/nav",
		},
		Getenv: func(key string) string {
			if key == "BILI_SESSDATA" {
				return "must-not-leak"
			}
			return ""
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if view := manager.Restore(context.Background()); view.Phase != live.QrPhaseSuccess {
		t.Fatalf("restore phase = %s", view.Phase)
	}

	app := NewApp()
	app.auth = manager
	snapshot, err := app.GetSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Auth.Phase != live.QrPhaseSuccess || !snapshot.Live.CredentialConfigured {
		t.Fatalf("unexpected snapshot auth state: %+v", snapshot.Auth)
	}
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	text := string(encoded)
	for _, forbidden := range []string{
		"must-not-leak",
		"SESSDATA",
		"qrcode_key",
		"bili_jct",
		"refresh_token",
	} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("snapshot leaked %q", forbidden)
		}
	}
}

func TestRestoreBilibiliSessionReleasesLifecycleLockBeforeAutoConnect(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"data":{"isLogin":true,"mid":42,"uname":"Tester"}}`))
	}))
	defer server.Close()

	manager, err := live.NewAuthManager(live.AuthOptions{
		HTTPClient: server.Client(),
		Store:      &testSessionStore{},
		Endpoints: live.AuthEndpoints{
			QrGenerate: server.URL + "/generate",
			QrPoll:     server.URL + "/poll",
			Nav:        server.URL + "/nav",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Live.Enabled = true
	cfg.Live.Room = "invalid-room"
	app := &App{
		auth:          manager,
		cfg:           cfg,
		manifests:     map[string]plugin.Manifest{},
		runnings:      map[string]*plugin.Running{},
		lastError:     map[string]string{},
		states:        map[string]map[string]any{},
		restartCounts: map[string]int{},
	}

	done := make(chan error, 1)
	go func() {
		_, restoreErr := app.RestoreBilibiliSession()
		done <- restoreErr
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("restore returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("RestoreBilibiliSession deadlocked while auto-connecting")
	}
}

func TestLogoutStopsLiveSession(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"data":{"isLogin":true,"mid":42,"uname":"Tester"}}`))
	}))
	defer server.Close()

	store := &testSessionStore{
		session: live.StoredSession{
			Version: 1,
			Cookies: []live.SessionCookie{{
				Host:  "api.bilibili.com",
				Name:  "SESSDATA",
				Value: "secret-cookie",
			}},
		},
	}
	manager, err := live.NewAuthManager(live.AuthOptions{
		HTTPClient: server.Client(),
		Store:      store,
		Endpoints: live.AuthEndpoints{
			QrGenerate: server.URL + "/generate",
			QrPoll:     server.URL + "/poll",
			Nav:        server.URL + "/nav",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if view := manager.Restore(context.Background()); view.Phase != live.QrPhaseSuccess {
		t.Fatalf("restore phase = %s", view.Phase)
	}
	if len(manager.CookiesForURLs([]string{"https://api.bilibili.com/"})) == 0 {
		t.Fatal("restore did not populate cookies")
	}

	supervisor, err := live.NewSupervisor(live.SupervisorOptions{})
	if err != nil {
		t.Fatal(err)
	}
	app := &App{
		auth:           manager,
		liveGeneration: 3,
		liveSupervisor: supervisor,
		liveStatus: live.ConnectionStatus{
			State:        live.ConnectionAuthenticated,
			Room:         "123",
			StatusDetail: "弹幕连接已认证",
		},
	}

	view, err := app.LogoutBilibili()
	if err != nil {
		t.Fatal(err)
	}
	if view.Phase != live.QrPhaseIdle || view.Uname != "" || view.UID != 0 {
		t.Fatalf("logout view = %+v", view)
	}
	if app.liveSupervisor != nil || app.liveGeneration != 4 {
		t.Fatalf(
			"live session not stopped: supervisor=%v generation=%d",
			app.liveSupervisor,
			app.liveGeneration,
		)
	}
	if store.deleteCount() == 0 {
		t.Fatal("logout did not delete the stored session")
	}
	if cookies := manager.CookiesForURLs([]string{"https://api.bilibili.com/"}); len(cookies) != 0 {
		t.Fatalf("logout left cookies in memory: %+v", cookies)
	}
}

func TestLiveDiagnosticsRedaction(t *testing.T) {
	raw := "wss://secret.example/sub?token=secret-token SESSDATA=secret-cookie " +
		"bili_jct=secret-csrf qrcode_key=secret-qr key=secret-key"
	redacted := safeConnectionText(raw, 240)
	for _, forbidden := range []string{
		"secret.example",
		"secret-token",
		"secret-cookie",
		"secret-csrf",
		"secret-qr",
		"secret-key",
	} {
		if strings.Contains(redacted, forbidden) {
			t.Fatalf("redaction leaked %q: %s", forbidden, redacted)
		}
	}
	if !strings.Contains(redacted, "[REDACTED]") &&
		!strings.Contains(redacted, "[链接已隐藏]") {
		t.Fatalf("redaction marker missing: %s", redacted)
	}

	app := &App{
		liveStatus: live.ConnectionStatus{
			State:         live.ConnectionError,
			Room:          "123",
			LastErrorCode: "token=secret-token",
			StatusDetail:  raw,
			Terminal:      true,
			LastEventKind: "gift",
			LastEventAt:   "2026-11-03T08:00:00Z",
		},
	}
	payload, err := json.Marshal(app.liveConnectionView())
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{
		"secret.example",
		"secret-token",
		"secret-cookie",
		"secret-csrf",
		"secret-qr",
		"secret-key",
	} {
		if strings.Contains(string(payload), forbidden) {
			t.Fatalf("live diagnostics leaked %q: %s", forbidden, payload)
		}
	}
}
