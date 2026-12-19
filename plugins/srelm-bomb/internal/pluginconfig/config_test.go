package pluginconfig

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSaveBrowserPortPreservesOtherFields(t *testing.T) {
	dir := t.TempDir()
	initial := map[string]any{
		"browserPort":  "17884",
		"hostName":     "测试主播",
		"joinKeywords": "来,冲",
		"customExtra":  "keep-me",
	}
	raw, _ := json.Marshal(initial)
	if err := os.WriteFile(filepath.Join(dir, FileName), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SaveBrowserPort(dir, 17999); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BrowserPort != 17999 || cfg.HostName != "测试主播" || cfg.JoinKeywords != "来,冲" {
		t.Fatalf("unexpected cfg after SaveBrowserPort: %+v", cfg)
	}
	if cfg.ServerURL != DefaultServerURL {
		t.Fatalf("expected default ServerURL %q, got %q", DefaultServerURL, cfg.ServerURL)
	}
	savedRaw, _ := os.ReadFile(filepath.Join(dir, FileName))
	if !strings.Contains(string(savedRaw), "keep-me") {
		t.Fatalf("unrelated field lost: %s", savedRaw)
	}
}

func TestEnsureBrowserTokenPersistsAndCorruptRecovery(t *testing.T) {
	dir := t.TempDir()
	t1, err := EnsureBrowserToken(dir)
	if err != nil || !IsValidBrowserToken(t1) {
		t.Fatalf("EnsureBrowserToken failed: %q %v", t1, err)
	}
	t2, err := EnsureBrowserToken(dir)
	if err != nil || t1 != t2 {
		t.Fatalf("expected persistent token %q, got %q (%v)", t1, t2, err)
	}

	if err := os.WriteFile(filepath.Join(dir, FileName), []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(dir)
	if err == nil || cfg.BrowserPort != DefaultBrowserPort {
		t.Fatalf("expected fallback default with error, got %+v err=%v", cfg, err)
	}
	entries, _ := os.ReadDir(dir)
	hasBak := false
	for _, e := range entries {
		if strings.Contains(e.Name(), ".corrupt-") && strings.HasSuffix(e.Name(), ".bak") {
			hasBak = true
		}
	}
	if !hasBak {
		t.Fatal("expected .corrupt-*.bak file")
	}
}
