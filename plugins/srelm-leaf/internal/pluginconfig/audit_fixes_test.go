package pluginconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCorruptConfigIsQuarantinedAndSelfHeals(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, FileName)
	if err := os.WriteFile(cfgPath, []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(dir)
	if err == nil || !strings.Contains(err.Error(), "corrupt-") {
		t.Fatalf("expected corrupt backup error, got cfg=%+v err=%v", cfg, err)
	}
	if cfg.BrowserPort != DefaultBrowserPort {
		t.Fatalf("expected default port %d, got %d", DefaultBrowserPort, cfg.BrowserPort)
	}
	if _, statErr := os.Stat(cfgPath); !os.IsNotExist(statErr) {
		t.Fatalf("corrupt config.json should have been renamed aside, err=%v", statErr)
	}

	// 隔离后 EnsureBrowserToken 和 SaveBrowserPort 可正常写入新配置
	tok, err := EnsureBrowserToken(dir)
	if err != nil || len(tok) < 16 {
		t.Fatalf("EnsureBrowserToken after quarantine failed: tok=%q err=%v", tok, err)
	}
	if err := SaveBrowserPort(dir, 18000); err != nil {
		t.Fatalf("SaveBrowserPort after quarantine failed: %v", err)
	}
	reloaded, err := Load(dir)
	if err != nil {
		t.Fatalf("Load after recovery failed: %v", err)
	}
	if reloaded.BrowserPort != 18000 || reloaded.BrowserToken != tok {
		t.Fatalf("unexpected reloaded config: %+v", reloaded)
	}
}
