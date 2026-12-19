package plugin

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// buildEchoPluginManifest builds the repository's echo plugin into an isolated
// plugin directory so process tests do not depend on a pre-existing binary.
func buildEchoPluginManifest(t *testing.T) Manifest {
	t.Helper()

	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	pluginDir := t.TempDir()
	binaryPath := filepath.Join(pluginDir, "echo-go.exe")
	build := exec.Command("go", "build", "-trimpath", "-o", binaryPath, ".")
	build.Dir = filepath.Join(root, "plugins", "_echo-go")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build echo plugin: %v\n%s", err, output)
	}

	manifestSource := filepath.Join(root, "plugins", "_echo-go", "plugin.json")
	manifestData, err := os.ReadFile(manifestSource)
	if err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(pluginDir, "plugin.json")
	if err := os.WriteFile(manifestPath, manifestData, 0644); err != nil {
		t.Fatal(err)
	}
	manifest, err := LoadManifest(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	return manifest
}
