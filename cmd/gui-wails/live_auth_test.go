package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"lockchain-base/internal/live"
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
