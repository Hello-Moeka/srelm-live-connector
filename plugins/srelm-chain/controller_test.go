package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestNormalizePluginConfig(t *testing.T) {
	c, err := normalizePluginConfig(pluginConfig{
		Mode:         "window",
		UnlockKey:    "e",
		EmergencyKey: "F11",
		OverlayPort:  "19001",
		OverlayToken: "local-token",
		TargetTitle:  "Game",
	})
	if err != nil {
		t.Fatal(err)
	}
	if c.Mode != "window" || c.OverlayPort != "19001" || c.TargetTitle != "Game" {
		t.Fatalf("unexpected config: %+v", c)
	}
}

func TestReadPluginConfigAppliesDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"mode":"browser","overlayPort":"19002"}`), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := readPluginConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.UnlockKey != "Space" || c.EmergencyKey != "F12" ||
		c.OverlayToken == "" || c.OverlayToken == "srelm-chain" {
		t.Fatalf("defaults not applied: %+v", c)
	}
}

func TestNormalizePluginConfigRejectsInvalidValues(t *testing.T) {
	for _, c := range []pluginConfig{
		{Mode: "unknown", UnlockKey: "Space", EmergencyKey: "F12", OverlayPort: "17880", OverlayToken: "srelm-chain"},
		{Mode: "fullscreen", UnlockKey: "Space", EmergencyKey: "F12", OverlayPort: "70000", OverlayToken: "srelm-chain"},
		{Mode: "fullscreen", UnlockKey: "NoSuchKey", EmergencyKey: "F12", OverlayPort: "17880", OverlayToken: "srelm-chain"},
	} {
		if _, err := normalizePluginConfig(c); err == nil {
			t.Fatalf("expected error for %+v", c)
		}
	}
}

func TestOnlyFullscreenModeCapturesInput(t *testing.T) {
	for _, mode := range []string{"window", "browser"} {
		if captureInputForMode(mode) {
			t.Fatalf("%s mode must pass keyboard and mouse input through", mode)
		}
	}
	if !captureInputForMode("fullscreen") {
		t.Fatal("fullscreen mode must capture keyboard and mouse input")
	}
}

func TestRoundHookActivation(t *testing.T) {
	if hooksActiveForRound(false, false) {
		t.Fatal("idle round must not activate hooks")
	}
	if hooksActiveForRound(true, true) {
		t.Fatal("emergency-hidden round must not activate hooks")
	}
	if !hooksActiveForRound(true, false) {
		t.Fatal("visible locked round must activate hook handling")
	}
}

func TestSavePluginConfigMergesOnlyFallbackPort(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	saved := configSnapshot()
	t.Cleanup(func() { applyPluginConfig(saved) })

	current := pluginConfig{
		Mode:         "window",
		UnlockKey:    "Space",
		EmergencyKey: "F12",
		OverlayPort:  "17880",
		OverlayToken: "stable-token",
		TargetTitle:  "old target",
	}
	applyPluginConfig(current)
	initial, err := json.Marshal(current)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, initial, 0600); err != nil {
		t.Fatal(err)
	}

	concurrent := current
	concurrent.TargetTitle = "new target from settings"
	updated, err := json.Marshal(concurrent)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, updated, 0600); err != nil {
		t.Fatal(err)
	}

	stale := current
	stale.OverlayPort = "18080"
	applyPluginConfig(stale)
	if err := savePluginConfig(path, stale); err != nil {
		t.Fatalf("save fallback port: %v", err)
	}

	got, err := readPluginConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.OverlayPort != "18080" {
		t.Fatalf("saved port = %q, want 18080", got.OverlayPort)
	}
	if got.TargetTitle != concurrent.TargetTitle {
		t.Fatalf("concurrent target was overwritten: %q", got.TargetTitle)
	}
	temps, _ := filepath.Glob(filepath.Join(dir, ".config.json.tmp-*"))
	if len(temps) != 0 {
		t.Fatalf("atomic config write left temporary files: %v", temps)
	}
}
