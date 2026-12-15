package pluginconfig

import (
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
