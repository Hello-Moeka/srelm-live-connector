//go:build windows

package live

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestSessionStoreDPAPIAndCorruption(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.dat")
	store := NewSessionStore(path)
	session := StoredSession{
		Version: 1,
		Cookies: []SessionCookie{{
			Host:  "api.bilibili.com",
			Name:  "SESSDATA",
			Value: "plain-cookie-must-not-appear",
		}},
		Uname: "Tester",
		UID:   123,
	}
	if err := store.Save(session); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("plain-cookie-must-not-appear")) {
		t.Fatal("session file contains plaintext cookie")
	}
	loaded, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.UID != 123 || loaded.Cookies[0].Value != "plain-cookie-must-not-appear" {
		t.Fatalf("loaded session mismatch: %+v", loaded)
	}

	if err := os.WriteFile(path, []byte("not-a-session"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load(); err == nil {
		t.Fatal("corrupt session was accepted")
	}
	quarantined, err := store.QuarantineCorrupt()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(quarantined); err != nil {
		t.Fatalf("quarantined session missing: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("corrupt session still at original path: %v", err)
	}
	if err := store.Delete(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("session file still exists after delete")
	}
}

func TestDefaultSessionStoreUsesProgramDirectory(t *testing.T) {
	store, err := DefaultSessionStore()
	if err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(filepath.Dir(exe), "session.dat")
	if store.Path != want {
		t.Fatalf("DefaultSessionStore path = %q, want %q", store.Path, want)
	}
}

func TestAuthRestoreQuarantinesCorruptSession(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.dat")
	if err := os.WriteFile(path, []byte("corrupt-session"), 0600); err != nil {
		t.Fatal(err)
	}
	manager, err := NewAuthManager(AuthOptions{
		Store:  NewSessionStore(path),
		Getenv: func(string) string { return "" },
	})
	if err != nil {
		t.Fatal(err)
	}
	view := manager.Restore(t.Context())
	if view.Phase != QrPhaseIdle {
		t.Fatalf("restore phase = %s, want idle", view.Phase)
	}
	matches, err := filepath.Glob(filepath.Join(filepath.Dir(path), "session.corrupt-*.dat"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("quarantine files = %v, want one", matches)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("corrupt session still at original path: %v", err)
	}
}
