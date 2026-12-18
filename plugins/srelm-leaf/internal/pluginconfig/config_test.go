package pluginconfig

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDefaultsAndPortParsing(t *testing.T) {
	dir := t.TempDir()
	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("unexpected error on missing file: %v", err)
	}
	if cfg.BrowserPort != DefaultBrowserPort {
		t.Fatalf("expected default port %d, got %d", DefaultBrowserPort, cfg.BrowserPort)
	}

	// UTF-8 BOM + string port
	bom := []byte{0xEF, 0xBB, 0xBF}
	body := append(bom, []byte(`{"browserPort":"18900"}`)...)
	if err := os.WriteFile(filepath.Join(dir, FileName), body, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err = Load(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.BrowserPort != 18900 {
		t.Fatalf("expected 18900, got %d", cfg.BrowserPort)
	}

	// Out of range port
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(`{"browserPort":80}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir); err == nil {
		t.Fatalf("expected range error for port 80")
	}
}

func TestSaveBrowserPortPreservesFieldsAndGuardsCorrupt(t *testing.T) {
	dir := t.TempDir()

	// Invalid port rejected
	if err := SaveBrowserPort(dir, 80); err == nil {
		t.Fatal("expected SaveBrowserPort(80) error")
	}

	// Creates new config cleanly
	if err := SaveBrowserPort(dir, 17883); err != nil {
		t.Fatalf("SaveBrowserPort create error = %v", err)
	}
	cfg, err := Load(dir)
	if err != nil || cfg.BrowserPort != 17883 {
		t.Fatalf("Load after create = %+v, err=%v", cfg, err)
	}

	// Preserves existing unrelated fields
	customRaw := []byte(`{"browserPort":"17882","customFlag":true,"nested":{"k":"v"}}`)
	if err := os.WriteFile(filepath.Join(dir, FileName), customRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SaveBrowserPort(dir, 17901); err != nil {
		t.Fatalf("SaveBrowserPort update error = %v", err)
	}
	updatedBytes, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(updatedBytes, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["browserPort"] != "17901" || decoded["customFlag"] != true {
		t.Fatalf("unexpected preserved fields: %+v", decoded)
	}

	// Refuses to overwrite corrupt config.json
	corruptRaw := []byte(`{"browserPort":`)
	if err := os.WriteFile(filepath.Join(dir, FileName), corruptRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SaveBrowserPort(dir, 17902); err == nil {
		t.Fatal("expected SaveBrowserPort to refuse overwriting corrupt config")
	}
	afterCorrupt, _ := os.ReadFile(filepath.Join(dir, FileName))
	if string(afterCorrupt) != string(corruptRaw) {
		t.Fatalf("corrupt config was overwritten: %q", string(afterCorrupt))
	}
}

func TestEnsureBrowserTokenPersistenceAndPortFallbackPreservation(t *testing.T) {
	dir := t.TempDir()

	// 1. First call generates a high-entropy URL-safe token and writes config.json
	tok1, err := EnsureBrowserToken(dir)
	if err != nil {
		t.Fatalf("EnsureBrowserToken first error = %v", err)
	}
	if len(tok1) < 16 {
		t.Fatalf("expected token length >= 16, got %q", tok1)
	}

	// 2. Subsequent call reuses identical token across restart
	tok2, err := EnsureBrowserToken(dir)
	if err != nil {
		t.Fatalf("EnsureBrowserToken second error = %v", err)
	}
	if tok2 != tok1 {
		t.Fatalf("expected persisted token %q, got %q", tok1, tok2)
	}

	// 3. Port fallback SaveBrowserPort must preserve browserToken
	if err := SaveBrowserPort(dir, 17920); err != nil {
		t.Fatalf("SaveBrowserPort error = %v", err)
	}
	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("Load after SaveBrowserPort error = %v", err)
	}
	if cfg.BrowserPort != 17920 || cfg.BrowserToken != tok1 {
		t.Fatalf("expected port=17920 and preserved token=%q, got %+v", tok1, cfg)
	}
}
