package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadRejectsLegacyConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	legacy := `{"pluginsDir":"plugins","enabled":{"Srelm锁链整蛊":true},"live":{"enabled":true,"room":"123"}}`
	if err := os.WriteFile(path, []byte(legacy), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("legacy config should be rejected")
	}
}

func TestDefaultUsesCurrentVersion(t *testing.T) {
	cfg := Default()
	if cfg.ConfigVersion != CurrentVersion {
		t.Fatalf("default configVersion = %d, want %d", cfg.ConfigVersion, CurrentVersion)
	}
	if cfg.Enabled == nil {
		t.Fatal("default enabled map is nil")
	}
}

func TestLoadAcceptsUTF8BOM(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	data := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"configVersion":2,"enabled":{},"live":{"enabled":false,"room":""}}`)...)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.ConfigVersion != CurrentVersion {
		t.Fatalf("configVersion = %d, want %d", loaded.ConfigVersion, CurrentVersion)
	}
}

func TestSaveWritesCurrentVersion(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	c := Config{Enabled: map[string]bool{"a": true}}
	if err := Save(path, c); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var decoded Config
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.ConfigVersion != CurrentVersion {
		t.Fatalf("saved ConfigVersion = %d, want %d", decoded.ConfigVersion, CurrentVersion)
	}
}

func TestSaveBacksUpOldFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	oldContent := `{"configVersion":2,"enabled":{},"live":{"enabled":false,"room":""}}`
	if err := os.WriteFile(path, []byte(oldContent), 0644); err != nil {
		t.Fatal(err)
	}
	next := Config{Enabled: map[string]bool{"Srelm锁链整蛊": false}}
	if err := Save(path, next); err != nil {
		t.Fatal(err)
	}
	bak, err := os.ReadFile(path + ".bak")
	if err != nil {
		t.Fatalf("backup missing: %v", err)
	}
	if string(bak) != oldContent {
		t.Fatalf("backup content = %q, want %q", bak, oldContent)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.ConfigVersion != CurrentVersion || loaded.Enabled["Srelm锁链整蛊"] {
		t.Fatalf("new config mismatch: %+v", loaded)
	}
}

func TestLoadRejectsFutureVersion(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	future := `{"configVersion":99,"enabled":{},"live":{}}`
	if err := os.WriteFile(path, []byte(future), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("want error for future configVersion")
	}
}

func TestLoadRejectsUnknownFields(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	data := `{"configVersion":2,"pluginsDir":"plugins","enabled":{},"live":{}}`
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("unknown config field should be rejected")
	}
}

func TestLoadRejectsTrailingJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	data := `{"configVersion":2,"enabled":{},"live":{}} {}`
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("trailing JSON should be rejected")
	}
}

func TestSaveWithoutExistingFileSkipsBackup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := Save(path, Default()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".bak"); !os.IsNotExist(err) {
		t.Fatalf("unexpected backup, stat err = %v", err)
	}
}

func TestQuarantineCorruptFileKeepsEvidence(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	corrupt := "{not-json"
	if err := os.WriteFile(path, []byte(corrupt), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("corrupt config should fail to load")
	}
	backup, err := QuarantineCorruptFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("original should be moved, stat err = %v", err)
	}
	b, err := os.ReadFile(backup)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != corrupt {
		t.Fatalf("quarantined content = %q, want %q", b, corrupt)
	}
	base := filepath.Base(backup)
	if len(base) < len("config.corrupt-.json") || base[:15] != "config.corrupt-" {
		t.Fatalf("quarantined name = %q, want config.corrupt-<time>.json", base)
	}
}

func TestQuarantineMissingFileReturnsError(t *testing.T) {
	dir := t.TempDir()
	if _, err := QuarantineCorruptFile(filepath.Join(dir, "config.json")); !os.IsNotExist(err) {
		t.Fatalf("want IsNotExist, got %v", err)
	}
}

func TestLoadRejectsOversizedFileBeforeDecode(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(maxConfigBytes + 1); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "大小上限") {
		t.Fatalf("oversized config error = %v", err)
	}
}
