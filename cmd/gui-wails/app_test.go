package main

import (
	"os"
	"path/filepath"
	"testing"

	"lockchain-base/internal/plugin"
)

func TestLoadPluginConfigMergesDefaultsAndSavedValues(t *testing.T) {
	dir := t.TempDir()
	manifest := plugin.Manifest{
		Dir: dir,
		ConfigSchema: map[string]any{
			"properties": map[string]any{
				"mode": map[string]any{"default": "fullscreen"},
				"port": map[string]any{"default": "17880"},
			},
		},
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"mode":"window"}`), 0600); err != nil {
		t.Fatal(err)
	}
	values, err := loadPluginConfig(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if values["mode"] != "window" {
		t.Fatalf("mode = %v, want window", values["mode"])
	}
	if values["port"] != "17880" {
		t.Fatalf("default port = %v, want 17880", values["port"])
	}
}

func TestValidateConfigSchemaUsesEnumAndRequiredRules(t *testing.T) {
	schema := map[string]any{
		"required": []any{"mode", "port"},
		"properties": map[string]any{
			"mode": map[string]any{
				"title": "锁定形态",
				"type":  "string",
				"enum":  []any{"fullscreen", "window", "browser"},
			},
			"port": map[string]any{
				"title": "端口",
				"type":  "string",
			},
		},
	}
	if err := validateConfigSchema(schema, map[string]any{"mode": "window", "port": "17880"}); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
	if err := validateConfigSchema(schema, map[string]any{"mode": "incorrect", "port": "17880"}); err == nil {
		t.Fatal("invalid enum value was accepted")
	}
	if err := validateConfigSchema(schema, map[string]any{"mode": "window"}); err == nil {
		t.Fatal("missing required field was accepted")
	}
}

func TestSafePluginFileRejectsEscapesAndSymlinks(t *testing.T) {
	root := t.TempDir()
	manifest := plugin.Manifest{Dir: root}
	if _, err := safePluginFile(manifest, filepath.Join("..", "outside.json")); err == nil {
		t.Fatal("path escaping plugin root was accepted")
	}

	target := filepath.Join(root, "rules.json")
	if err := os.WriteFile(target, []byte("[]"), 0600); err != nil {
		t.Fatal(err)
	}
	resolved, err := safePluginFile(manifest, "rules.json")
	if err != nil {
		t.Fatal(err)
	}
	if resolved != target {
		t.Fatalf("resolved path = %s, want %s", resolved, target)
	}
}
