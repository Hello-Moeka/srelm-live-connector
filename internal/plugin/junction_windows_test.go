//go:build windows

package plugin

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestJunctionRejectedAcrossPluginOperations(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(root, "outside")
	if err := os.MkdirAll(outside, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "evil.exe"), []byte("stub"), 0644); err != nil {
		t.Fatal(err)
	}

	pluginDir := filepath.Join(root, "demo")
	if err := os.MkdirAll(pluginDir, 0755); err != nil {
		t.Fatal(err)
	}
	junction := filepath.Join(pluginDir, "bin")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", junction, outside).CombinedOutput(); err != nil {
		t.Fatalf("mklink /J failed: %v\n%s", err, out)
	}
	defer os.Remove(junction)

	m := Manifest{
		Name:               "demo",
		Version:            "1.0.0",
		PluginApiVersion:   1,
		EventSchemaVersion: 1,
		Dir:                pluginDir,
		Subscribe:          []string{},
		Entry:              Entry{Command: []string{"bin/evil.exe"}},
	}
	if _, _, err := validateEntryPaths(m); err == nil {
		t.Fatal("validateEntryPaths must reject NTFS junction in command path")
	}

	mWork := Manifest{
		Name:               "demo",
		Version:            "1.0.0",
		PluginApiVersion:   1,
		EventSchemaVersion: 1,
		Dir:                pluginDir,
		Subscribe:          []string{},
		Entry:              Entry{Command: []string{"ok.exe"}, Workdir: "bin"},
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "ok.exe"), []byte("stub"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := validateEntryPaths(mWork); err == nil {
		t.Fatal("validateEntryPaths must reject NTFS junction in workdir")
	}

	// ReplaceDir must also reject a directory containing a junction.
	pluginsDir := filepath.Join(root, "plugins")
	writePluginDir(t, pluginsDir, "demo", "1.0.0", "keep.txt", "keep")
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(`{"name":"demo","version":"1.0.1","pluginApiVersion":1,"eventSchemaVersion":1,"subscribe":[],"entry":{"command":["ok.exe"]}}`), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReplaceDir(pluginDir, pluginsDir); err == nil {
		t.Fatal("ReplaceDir must reject NTFS junction")
	}
}

func TestImportAndReplaceRejectForbiddenRuntimeFiles(t *testing.T) {
	root := t.TempDir()
	pluginsDir := filepath.Join(root, "plugins")
	dirtyZip := filepath.Join(root, "dirty.zip")
	writeTestZip(t, dirtyZip, map[string]string{
		"sample/plugin.json": `{"name":"sample","version":"1.0.0","pluginApiVersion":1,"eventSchemaVersion":1,"subscribe":[],"entry":{"command":["run.exe"]}}`,
		"sample/run.exe":     "stub",
		"sample/config.json": `{"secret":"1"}`,
	})
	if _, err := ImportZip(dirtyZip, pluginsDir); err == nil {
		t.Fatal("ImportZip must reject package containing config.json")
	}
	if _, err := StageZipFor(dirtyZip, pluginsDir, "sample"); err == nil {
		t.Fatal("StageZipFor must reject package containing config.json")
	}
}
