package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"lockchain-base/internal/plugin"
)

func TestValidatePluginUpdateVersion(t *testing.T) {
	tests := []struct {
		name    string
		current string
		target  string
		wantErr bool
	}{
		{name: "upgrade", current: "1.1.3", target: "1.1.4"},
		{name: "legacy two-segment upgrade", current: "1.0", target: "1.0.1"},
		{name: "same version", current: "1.1.4", target: "1.1.4", wantErr: true},
		{name: "legacy same version", current: "1.0", target: "1.0.0", wantErr: true},
		{name: "downgrade", current: "1.2.0", target: "1.1.9", wantErr: true},
		{name: "invalid current", current: "dev", target: "1.1.4", wantErr: true},
		{name: "invalid target", current: "1.1.3", target: "latest", wantErr: true},
		{name: "two-segment target rejected", current: "1.0", target: "1.1", wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validatePluginUpdateVersion(test.current, test.target)
			if test.wantErr && err == nil {
				t.Fatal("expected version validation error")
			}
			if !test.wantErr && err != nil {
				t.Fatalf("unexpected version validation error: %v", err)
			}
		})
	}
}

func TestPluginUpdateDialogUsesWailsWindowsResult(t *testing.T) {
	if !pluginUpdateDialogConfirmed("Yes") {
		t.Fatal("Wails Windows Yes result must confirm the update")
	}
	for _, result := range []string{"No", "Cancel", "", "更新", "是"} {
		if pluginUpdateDialogConfirmed(result) {
			t.Fatalf("non-Yes result %q must not confirm the update", result)
		}
	}
}

func TestParseLaunchFlags(t *testing.T) {
	pid, after := parseLaunchFlags([]string{"--after-update", "--wait-pid", "4242"})
	if pid != 4242 || !after {
		t.Fatalf("got pid=%d after=%v", pid, after)
	}
	pid, after = parseLaunchFlags([]string{"--wait-pid=9001"})
	if pid != 9001 || after {
		t.Fatalf("got pid=%d after=%v", pid, after)
	}
	pid, after = parseLaunchFlags([]string{"--unknown", "--wait-pid", "invalid"})
	if pid != 0 || after {
		t.Fatalf("expected zero/false, got pid=%d after=%v", pid, after)
	}
}

func TestValidatePluginCompatibilityForBaseEnforcesMinBaseVersion(t *testing.T) {
	app := NewApp()
	okManifest := plugin.Manifest{
		Name:               "demo",
		Version:            "1.0.0",
		PluginApiVersion:   1,
		EventSchemaVersion: 1,
		MinBaseVersion:     appVersion,
	}
	if err := app.validatePluginCompatibilityForBase(okManifest); err != nil {
		t.Fatalf("expected matching minBaseVersion to pass, got %v", err)
	}

	noMinManifest := okManifest
	noMinManifest.MinBaseVersion = ""
	if err := app.validatePluginCompatibilityForBase(noMinManifest); err != nil {
		t.Fatalf("expected empty minBaseVersion to pass, got %v", err)
	}

	futureManifest := okManifest
	futureManifest.MinBaseVersion = "99.0.0"
	err := app.validatePluginCompatibilityForBase(futureManifest)
	if err == nil || !strings.Contains(err.Error(), "请先升级底座") {
		t.Fatalf("expected minBaseVersion rejection, got %v", err)
	}

	// Verify InspectZipManifest + validatePluginCompatibilityForBase blocks incompatible zip before import
	zipPath := filepath.Join(t.TempDir(), "future-plugin.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("demo/plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(`{"name":"demo","version":"1.0.0","pluginApiVersion":1,"eventSchemaVersion":1,"minBaseVersion":"99.0.0","entry":{"command":["demo.exe"]},"subscribe":[]}`))
	_ = zw.Close()
	_ = f.Close()

	inspected, err := plugin.InspectZipManifest(zipPath)
	if err != nil {
		t.Fatalf("InspectZipManifest failed: %v", err)
	}
	if err := app.validatePluginCompatibilityForBase(inspected); err == nil {
		t.Fatal("expected future minBaseVersion zip to be blocked")
	}
}
