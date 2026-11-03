package main

import (
	"os"
	"path/filepath"
	"testing"

	"lockchain-base/internal/plugin"
)

func TestResolvePluginsDir(t *testing.T) {
	base := t.TempDir()
	if got := resolvePluginsDir(base); got != filepath.Join(base, "plugins") {
		t.Fatalf("plugins directory resolved to %q", got)
	}
}

func TestIsRootDir(t *testing.T) {
	tmp := t.TempDir()
	vol := filepath.VolumeName(tmp)
	root := vol + string(os.PathSeparator)
	if !isRootDir(root) {
		t.Fatalf("root %q should be detected", root)
	}
	if isRootDir(filepath.Join(tmp, "plugins")) {
		t.Fatal("normal plugins dir should not be root")
	}
}

func TestFilterCurrentContractMatchesGUI(t *testing.T) {
	current := plugin.Manifest{Name: "ok", PluginApiVersion: 1, EventSchemaVersion: 1}
	legacy := plugin.Manifest{Name: "legacy"}
	badSchema := plugin.Manifest{Name: "schema", PluginApiVersion: 1, EventSchemaVersion: 2}
	badAPI := plugin.Manifest{Name: "bad-api", PluginApiVersion: 999}

	got := filterCurrentContract([]plugin.Manifest{current, legacy, badSchema, badAPI})
	if len(got) != 1 {
		t.Fatalf("current contract count = %d, want 1", len(got))
	}
	if got[0].Name != "ok" {
		t.Fatalf("current contract = %v, want [ok]", got)
	}
}
