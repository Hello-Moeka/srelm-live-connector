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
	if err := store.Delete(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("session file still exists after delete")
	}
}
