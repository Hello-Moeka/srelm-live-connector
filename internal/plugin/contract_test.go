package plugin

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidateContract(t *testing.T) {
	current := Manifest{Name: "demo", PluginApiVersion: 1, EventSchemaVersion: 1}
	if err := ValidateContract(current, 1, 1); err != nil {
		t.Fatalf("current manifest rejected: %v", err)
	}
	if err := ValidateContract(current, 2, 1); err == nil {
		t.Fatal("mismatched api version should be rejected")
	}
	if err := ValidateContract(current, 1, 2); err == nil {
		t.Fatal("mismatched event schema should be rejected")
	}
}

func TestLoadManifestRejectsRemovedVersionFields(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "plugin.json")
	os.WriteFile(p, []byte(`{"name":"demo","version":"1.0.0","pluginApiVersion":1,"eventSchemaVersion":1,"minBaseVersion":"1.2.1","entry":{"command":["run.exe"]}}`), 0644)
	if _, err := LoadManifest(p); err == nil {
		t.Fatal("minBaseVersion should be rejected as an unknown field")
	}
}
