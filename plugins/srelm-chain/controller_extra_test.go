package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNormalizeRejectsSameUnlockAndEmergencyKey(t *testing.T) {
	for _, keys := range [][2]string{
		{"Space", "Space"},
		{"Space", "space"},
		{"F12", "F12"},
		{"MouseLeft", "mouse left"},
	} {
		c := pluginConfig{
			Mode: "fullscreen", UnlockKey: keys[0], EmergencyKey: keys[1],
			OverlayPort: "17880", OverlayToken: "srelm-chain",
		}
		if _, err := normalizePluginConfig(c); err == nil {
			t.Fatalf("unlock=%q emergency=%q must be rejected", keys[0], keys[1])
		}
	}
}

func TestNormalizePortRangeMatchesDocs(t *testing.T) {
	base := pluginConfig{
		Mode: "fullscreen", UnlockKey: "Space", EmergencyKey: "F12",
		OverlayToken: "srelm-chain",
	}
	for _, port := range []string{"1024", "17880", "65535"} {
		base.OverlayPort = port
		if _, err := normalizePluginConfig(base); err != nil {
			t.Fatalf("port %s must be accepted: %v", port, err)
		}
	}
	for _, port := range []string{"0", "1", "80", "1023", "65536", "70000", "abc"} {
		base.OverlayPort = port
		if _, err := normalizePluginConfig(base); err == nil {
			t.Fatalf("port %s must be rejected", port)
		}
	}
}

func TestRandomOverlayTokensAreUnique(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 16; i++ {
		token := newRandomOverlayToken()
		if token == "" || token == "srelm-chain" {
			t.Fatalf("generated token %q must be unique per install", token)
		}
		if seen[token] {
			t.Fatal("duplicate random token")
		}
		seen[token] = true
	}
}

func TestLoadFallbackRecoversCorruptConfig(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SRELM_PLUGIN_DATA_DIR", dir)
	broken := `{"mode": "fullscreen", "unlockKey":`
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(broken), 0600); err != nil {
		t.Fatal(err)
	}
	c, fallback, err := loadPluginConfigOrFallback()
	if err == nil {
		t.Fatal("corrupt config must return the parse error")
	}
	if !fallback {
		t.Fatal("corrupt config must report usedFallback=true")
	}
	if c.Mode != "fullscreen" || c.UnlockKey != "Space" {
		t.Fatalf("fallback config not defaults: %+v", c)
	}
	backups, _ := filepath.Glob(filepath.Join(dir, "config.json.corrupt-*.bak"))
	if len(backups) != 1 {
		t.Fatalf("broken config backups = %v, want exactly one", backups)
	}
	kept, err := os.ReadFile(backups[0])
	if err != nil || string(kept) != broken {
		t.Fatal("backup must preserve the broken bytes")
	}
}

func TestLoadFallbackKeepsRecoverableOverlayToken(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SRELM_PLUGIN_DATA_DIR", dir)
	broken := `{"overlayToken":"stable-token","mode":"fullscreen","unlockKey":`
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(broken), 0600); err != nil {
		t.Fatal(err)
	}
	c, fallback, err := loadPluginConfigOrFallback()
	if err == nil || !fallback {
		t.Fatalf("corrupt config result = fallback:%v err:%v", fallback, err)
	}
	if c.OverlayToken != "stable-token" {
		t.Fatalf("recovered token = %q, want stable-token", c.OverlayToken)
	}
}

func TestLoadFallbackFirstRunPersistsRandomToken(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SRELM_PLUGIN_DATA_DIR", dir)
	c, fallback, err := loadPluginConfigOrFallback()
	if err != nil {
		t.Fatalf("first run must not fail: %v", err)
	}
	if fallback {
		t.Fatal("missing file is first run, not a fallback")
	}
	if c.OverlayToken == "" || c.OverlayToken == "srelm-chain" {
		t.Fatalf("first run must persist a random token, got %q", c.OverlayToken)
	}
	again, err := readPluginConfig(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatalf("persisted config unreadable: %v", err)
	}
	if again.OverlayToken != c.OverlayToken {
		t.Fatal("persisted token differs from the applied one")
	}
}

func TestWriteStatusUsesDataDir(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SRELM_PLUGIN_DATA_DIR", dir)
	if err := writeStatus("17880"); err != nil {
		t.Fatalf("writeStatus: %v", err)
	}
	info, err := os.Stat(filepath.Join(dir, "status.json"))
	if err != nil {
		t.Fatalf("status.json not in data dir: %v", err)
	}
	if info.Size() == 0 {
		t.Fatal("status.json is empty")
	}
}
