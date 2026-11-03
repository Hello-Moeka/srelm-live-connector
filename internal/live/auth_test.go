package live

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type memorySessionStore struct {
	mu      sync.Mutex
	session StoredSession
	saves   int
	deletes int
}

func (s *memorySessionStore) Save(session StoredSession) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.session = session
	s.saves++
	return nil
}

func (s *memorySessionStore) Load() (StoredSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.session.Cookies) == 0 {
		return StoredSession{}, ErrSessionNotFound
	}
	return s.session, nil
}

func (s *memorySessionStore) Delete() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.session = StoredSession{}
	s.deletes++
	return nil
}

func TestQrLoginAndAuthStateRedaction(t *testing.T) {
	polls := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/qr/generate":
			_, _ = w.Write([]byte(`{"code":0,"data":{"url":"https://example.test/login","qrcode_key":"secret-qr-key"}}`))
		case "/qr/poll":
			if r.URL.Query().Get("qrcode_key") != "secret-qr-key" {
				t.Errorf("missing or wrong qrcode key")
			}
			polls++
			if polls == 1 {
				_, _ = w.Write([]byte(`{"code":0,"data":{"code":86101,"message":"waiting"}}`))
				return
			}
			http.SetCookie(w, &http.Cookie{
				Name:     "SESSDATA",
				Value:    "secret-sessdata",
				Path:     "/",
				HttpOnly: true,
			})
			_, _ = w.Write([]byte(`{"code":0,"data":{"code":0,"message":"ok","url":"https://passport.bilibili.com/crossDomain?DedeUserID=42&SESSDATA=secret-sessdata"}}`))
		case "/nav":
			cookie, err := r.Cookie("SESSDATA")
			if err != nil || cookie.Value != "secret-sessdata" {
				t.Errorf("nav did not receive login cookie")
			}
			_, _ = w.Write([]byte(`{"code":0,"data":{"isLogin":true,"mid":42,"uname":"测试用户","wbi_img":{"img_url":"https://x/0123456789abcdef0123456789abcdef.png","sub_url":"https://x/fedcba9876543210fedcba9876543210.png"}}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	store := &memorySessionStore{}
	manager, err := NewAuthManager(AuthOptions{
		HTTPClient: server.Client(),
		Store:      store,
		Endpoints: AuthEndpoints{
			QrGenerate: server.URL + "/qr/generate",
			QrPoll:     server.URL + "/qr/poll",
			Nav:        server.URL + "/nav",
		},
		Getenv: func(string) string { return "" },
	})
	if err != nil {
		t.Fatal(err)
	}

	started, err := manager.StartQrLogin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if started.Phase != QrPhaseWaitingScan {
		t.Fatalf("start phase = %s", started.Phase)
	}
	if !strings.HasPrefix(started.QrImage, "data:image/png;base64,") {
		t.Fatal("QR image data URL missing")
	}
	waiting, err := manager.PollQrLogin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if waiting.Phase != QrPhaseWaitingScan {
		t.Fatalf("waiting phase = %s", waiting.Phase)
	}
	success, err := manager.PollQrLogin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if success.Phase != QrPhaseSuccess || success.Uname != "测试用户" || success.UID != 42 {
		t.Fatalf("unexpected success view: %+v", success)
	}
	if success.QrImage != "" {
		t.Fatal("successful login retained QR image")
	}
	if store.saves != 1 {
		t.Fatalf("session saves = %d, want 1", store.saves)
	}

	encoded, err := json.Marshal(success)
	if err != nil {
		t.Fatal(err)
	}
	text := string(encoded)
	for _, forbidden := range []string{"SESSDATA", "bili_jct", "qrcode_key", "refresh_token", "secret-sessdata", "secret-qr-key"} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("AuthView leaked %q: %s", forbidden, text)
		}
	}
}

func TestQrLoginExpiresAndInvalidatesOldPoll(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/generate":
			_, _ = w.Write([]byte(`{"code":0,"data":{"url":"https://example.test/login","qrcode_key":"old-key"}}`))
		case "/poll":
			_, _ = w.Write([]byte(`{"code":0,"data":{"code":86038}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	manager, err := NewAuthManager(AuthOptions{
		Store: &memorySessionStore{},
		Endpoints: AuthEndpoints{
			QrGenerate: server.URL + "/generate",
			QrPoll:     server.URL + "/poll",
			Nav:        server.URL + "/nav",
		},
		Getenv: func(string) string { return "" },
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.StartQrLogin(context.Background()); err != nil {
		t.Fatal(err)
	}
	expired, err := manager.PollQrLogin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if expired.Phase != QrPhaseExpired {
		t.Fatalf("phase = %s", expired.Phase)
	}
	manager.mu.RLock()
	key := manager.pollKey
	manager.mu.RUnlock()
	if key != "" {
		t.Fatal("expired login retained polling key")
	}
}

func TestEnvironmentFallbackReadOnly(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/nav" {
			http.NotFound(w, r)
			return
		}
		if cookie, err := r.Cookie("SESSDATA"); err != nil || cookie.Value != "env-sessdata" {
			t.Errorf("env cookie missing")
		}
		_, _ = w.Write([]byte(`{"code":0,"data":{"isLogin":true,"mid":7,"uname":"EnvUser"}}`))
	}))
	defer server.Close()
	store := &memorySessionStore{}
	manager, err := NewAuthManager(AuthOptions{
		HTTPClient: server.Client(),
		Store:      store,
		Endpoints: AuthEndpoints{
			QrGenerate: server.URL + "/generate",
			QrPoll:     server.URL + "/poll",
			Nav:        server.URL + "/nav",
		},
		Getenv: func(key string) string {
			if key == "BILI_SESSDATA" {
				return "env-sessdata"
			}
			return ""
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	view := manager.Restore(context.Background())
	if view.Phase != QrPhaseSuccess || view.UID != 7 {
		t.Fatalf("environment restore failed: %+v", view)
	}
	if store.saves != 0 {
		t.Fatalf("environment fallback wrote session %d times", store.saves)
	}
	if _, err := manager.Logout(); err != nil {
		t.Fatal(err)
	}
	if store.saves != 0 {
		t.Fatal("logout wrote environment fallback to disk")
	}
}

func TestLogoutClearsSession(t *testing.T) {
	store := &memorySessionStore{
		session: StoredSession{
			Version: 1,
			Cookies: []SessionCookie{{Host: "api.bilibili.com", Name: "SESSDATA", Value: "secret"}},
			Uname:   "User",
			UID:     1,
		},
	}
	manager, err := NewAuthManager(AuthOptions{
		Store: store,
		Endpoints: AuthEndpoints{
			QrGenerate: "https://example.test/generate",
			QrPoll:     "https://example.test/poll",
			Nav:        "https://example.test/nav",
		},
		Getenv: func(string) string { return "" },
		Now:    func() time.Time { return time.Unix(100, 0) },
	})
	if err != nil {
		t.Fatal(err)
	}
	view, err := manager.Logout()
	if err != nil {
		t.Fatal(err)
	}
	if view.Phase != QrPhaseIdle || view.Uname != "" || view.UID != 0 {
		t.Fatalf("logout did not clear view: %+v", view)
	}
	if store.deletes != 1 {
		t.Fatalf("deletes = %d, want 1", store.deletes)
	}
	if cookies := manager.CookiesForURLs([]string{"https://api.bilibili.com/"}); len(cookies) != 0 {
		t.Fatal("logout retained in-memory cookies")
	}
}
