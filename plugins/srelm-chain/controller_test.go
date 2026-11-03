package main

import (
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
