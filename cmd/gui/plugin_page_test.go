package main

import (
	"os"
	"path/filepath"
	"testing"

	"lockchain-base/internal/plugin"
)

func TestSafePluginFileRejectsTraversal(t *testing.T) {
	root := t.TempDir()
	for _, path := range []string{"../config.json", "rules/../../config.json", filepath.Join(root, "absolute.json")} {
		if _, err := safePluginFileAt(root, path); err == nil {
			t.Fatalf("expected traversal rejection for %q", path)
		}
	}
	for _, path := range []string{"config.json", "data/rules.json"} {
		if _, err := safePluginFileAt(root, path); err != nil {
			t.Fatalf("valid plugin file %q rejected: %v", path, err)
		}
	}
}

func TestLoadPluginConfigMergesDefaultsAndUnknownFields(t *testing.T) {
	root := t.TempDir()
	m := plugin.Manifest{
		Name: "sample",
		Dir:  root,
		ConfigSchema: map[string]any{
			"properties": map[string]any{
				"mode": map[string]any{"type": "string", "default": "fullscreen"},
				"port": map[string]any{"type": "string", "default": "17880"},
			},
		},
	}
	path := pluginConfigPath(root, m)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"mode":"window","future":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	values := loadPluginConfig(root, m)
	if values["mode"] != "window" || values["port"] != "17880" || values["future"] != true {
		t.Fatalf("unexpected config merge: %#v", values)
	}
}

func TestFormatStatusValue(t *testing.T) {
	values := map[string]string{"true": "锁定", "false": "放行"}
	if got := formatStatusValue(true, values); got != "锁定" {
		t.Fatalf("want 锁定, got %q", got)
	}
	if got := formatStatusValue(false, values); got != "放行" {
		t.Fatalf("want 放行, got %q", got)
	}
	if got := formatStatusValue(nil, nil); got != "—" {
		t.Fatalf("want dash, got %q", got)
	}
}

func TestSubscriptionsAndSchemaOrder(t *testing.T) {
	if !subscribes([]string{"gift", "danmu"}, "gift") {
		t.Fatal("gift subscription not found")
	}
	if subscribes([]string{"gift"}, "guard") {
		t.Fatal("unexpected guard subscription")
	}
	fields := schemaFields(map[string]any{
		"properties": map[string]any{
			"z": map[string]any{"type": "string"},
			"a": map[string]any{"type": "string"},
		},
	})
	if len(fields) != 2 || fields[0].Key != "a" || fields[1].Key != "z" {
		t.Fatalf("schema fields not sorted: %#v", fields)
	}
}

func TestValidateConfigValue(t *testing.T) {
	tests := []struct {
		name     string
		value    any
		prop     map[string]any
		required bool
		wantErr  bool
	}{
		{name: "required text", value: "", prop: map[string]any{"type": "string"}, required: true, wantErr: true},
		{name: "optional empty text", value: "", prop: map[string]any{"type": "string"}},
		{name: "enum", value: "window", prop: map[string]any{"type": "string", "enum": []any{"window", "fullscreen"}}},
		{name: "bad enum", value: "browser", prop: map[string]any{"type": "string", "enum": []any{"window", "fullscreen"}}, wantErr: true},
		{name: "integer", value: 12, prop: map[string]any{"type": "integer", "minimum": 1.0, "maximum": 24.0}},
		{name: "too small", value: 0, prop: map[string]any{"type": "integer", "minimum": 1.0}, wantErr: true},
		{name: "fraction rejected", value: 1.5, prop: map[string]any{"type": "integer"}, wantErr: true},
		{name: "pattern", value: "17880", prop: map[string]any{"type": "string", "pattern": `^[0-9]+$`}},
		{name: "bad pattern", value: "port", prop: map[string]any{"type": "string", "pattern": `^[0-9]+$`}, wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validateConfigValue(test.value, test.prop, test.required)
			if (err != nil) != test.wantErr {
				t.Fatalf("validateConfigValue() error = %v, wantErr %v", err, test.wantErr)
			}
		})
	}
}

func TestSchemaRequiresAndNumberHelpers(t *testing.T) {
	schema := map[string]any{"required": []any{"mode", "unlockKey"}}
	if !schemaRequires(schema, "mode") || schemaRequires(schema, "targetTitle") {
		t.Fatal("required fields were not parsed correctly")
	}
	if got, ok := numberConstraint(map[string]any{"minimum": "12"}, "minimum"); !ok || got != 12 {
		t.Fatalf("numberConstraint() = %v, %v", got, ok)
	}
	if got := numberValue("42.5"); got != 42.5 {
		t.Fatalf("numberValue() = %v", got)
	}
}
