package main

import (
	"os"
	"path/filepath"
	"testing"

	"lockchain-base/internal/plugin"
)

func TestPluginDetailLoadsOnboardingAndDegradesOnInvalid(t *testing.T) {
	newAppWithPlugin := func(t *testing.T, onboardingJSON string) *App {
		t.Helper()
		dir := t.TempDir()
		pluginDir := filepath.Join(dir, "plugins", "demo")
		dataDir := filepath.Join(dir, "plugin-data")
		if err := os.MkdirAll(pluginDir, 0755); err != nil {
			t.Fatal(err)
		}
		if onboardingJSON != "" {
			if err := os.WriteFile(filepath.Join(pluginDir, "onboarding.json"), []byte(onboardingJSON), 0644); err != nil {
				t.Fatal(err)
			}
		}
		return &App{
			baseDir: dir,
			dataDir: dataDir,
			manifests: map[string]plugin.Manifest{
				"demo": {
					Name:               "demo",
					Version:            "1.0.0",
					PluginApiVersion:   1,
					EventSchemaVersion: 1,
					Dir:                pluginDir,
				},
			},
			runnings: map[string]*plugin.Running{
				"demo": {},
			},
			states:        map[string]map[string]any{"demo": {}},
			restartCounts: map[string]int{},
		}
	}

	t.Run("valid onboarding attached", func(t *testing.T) {
		app := newAppWithPlugin(t, `{
  "version": 1,
  "badge": "演示引导",
  "title": "演示",
  "steps": [
    {
      "id": "intro",
      "targetId": "plugin-detail-tabs",
      "tab": "overview",
      "title": "欢迎",
      "content": "这是演示步骤"
    }
  ]
}`)
		detail, err := app.pluginDetail("demo")
		if err != nil {
			t.Fatalf("pluginDetail failed: %v", err)
		}
		if detail.Onboarding == nil {
			t.Fatal("expected detail.Onboarding to be populated")
		}
		if len(detail.Onboarding.Steps) != 1 || detail.Onboarding.Steps[0].ID != "intro" {
			t.Fatalf("unexpected onboarding steps: %+v", detail.Onboarding.Steps)
		}
	})

	t.Run("missing onboarding returns nil", func(t *testing.T) {
		app := newAppWithPlugin(t, "")
		detail, err := app.pluginDetail("demo")
		if err != nil {
			t.Fatalf("pluginDetail failed: %v", err)
		}
		if detail.Onboarding != nil {
			t.Fatalf("expected nil onboarding, got %+v", detail.Onboarding)
		}
	})

	t.Run("invalid onboarding degrades gracefully", func(t *testing.T) {
		app := newAppWithPlugin(t, `{"version":99,"steps":[]}`)
		detail, err := app.pluginDetail("demo")
		if err != nil {
			t.Fatalf("pluginDetail should not fail on invalid onboarding: %v", err)
		}
		if detail.Onboarding != nil {
			t.Fatalf("expected nil onboarding on invalid json, got %+v", detail.Onboarding)
		}
		if len(app.logSnapshot()) == 0 {
			t.Fatal("expected warning log when onboarding.json is invalid")
		}
	})
}
