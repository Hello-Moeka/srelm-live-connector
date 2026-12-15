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

func TestLoadManifestSupportsOptionalMinBaseVersionAndRejectsUnknownFields(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "plugin.json")

	// Valid minBaseVersion
	if err := os.WriteFile(p, []byte(`{"name":"demo","version":"1.0.0","pluginApiVersion":1,"eventSchemaVersion":1,"minBaseVersion":"1.2.12","entry":{"command":["run.exe"]},"subscribe":[]}`), 0644); err != nil {
		t.Fatal(err)
	}
	m, err := LoadManifest(p)
	if err != nil {
		t.Fatalf("valid minBaseVersion rejected: %v", err)
	}
	if m.MinBaseVersion != "1.2.12" {
		t.Fatalf("MinBaseVersion = %q, want 1.2.12", m.MinBaseVersion)
	}

	// ValidateMinBaseVersion behavior
	if err := ValidateMinBaseVersion(m, "1.2.12"); err != nil {
		t.Fatalf("equal base version should pass: %v", err)
	}
	if err := ValidateMinBaseVersion(m, "1.2.13"); err != nil {
		t.Fatalf("newer base version should pass: %v", err)
	}
	if err := ValidateMinBaseVersion(m, "1.2.11"); err == nil {
		t.Fatal("older base version should be rejected")
	}
	if err := ValidateMinBaseVersion(Manifest{Name: "no-min"}, "1.0.0"); err != nil {
		t.Fatalf("empty minBaseVersion should pass: %v", err)
	}

	// Invalid minBaseVersion format
	if err := os.WriteFile(p, []byte(`{"name":"demo","version":"1.0.0","pluginApiVersion":1,"eventSchemaVersion":1,"minBaseVersion":"not-a-ver","entry":{"command":["run.exe"]},"subscribe":[]}`), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadManifest(p); err == nil {
		t.Fatal("invalid minBaseVersion format should be rejected")
	}

	// Legacy removed / unknown fields must still be rejected
	for _, raw := range []string{
		`{"name":"demo","version":"1.0.0","pluginApiVersion":1,"eventSchemaVersion":1,"sourceDir":"demo","entry":{"command":["run.exe"]},"subscribe":[]}`,
		`{"name":"demo","version":"1.0.0","pluginApiVersion":1,"eventSchemaVersion":1,"customTopField":true,"entry":{"command":["run.exe"]},"subscribe":[]}`,
	} {
		if err := os.WriteFile(p, []byte(raw), 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadManifest(p); err == nil {
			t.Fatalf("unknown/removed field should be rejected: %s", raw)
		}
	}
}
