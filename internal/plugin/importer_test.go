package plugin

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestImportDirIllegalManifest(t *testing.T) {
	src := t.TempDir()
	os.WriteFile(filepath.Join(src, "plugin.json"), []byte(`{"name":""}`), 0644)
	_, err := ImportDir(src, t.TempDir())
	if err == nil {
		t.Fatal("want error")
	}
}

func TestPermissionsGate(t *testing.T) {
	m := Manifest{Name: "x", Permissions: map[string]bool{}}
	if err := CheckPermissions(m, true, false, false); err == nil {
		t.Fatal("want keyboardMouse error")
	}
	m.Permissions["keyboardMouse"] = true
	if err := CheckPermissions(m, true, false, false); err != nil {
		t.Fatal(err)
	}
}

func TestImportZipNestedRoot(t *testing.T) {
	root := t.TempDir()
	zipPath := filepath.Join(root, "sample.zip")
	writeTestZip(t, zipPath, map[string]string{
		"sample/plugin.json": minimalManifest("sample"),
		"sample/readme.txt":  "hello",
	})

	pluginsDir := filepath.Join(root, "plugins")
	m, err := ImportZip(zipPath, pluginsDir)
	if err != nil {
		t.Fatal(err)
	}
	if m.Name != "sample" {
		t.Fatalf("imported name = %q", m.Name)
	}
	if _, err := os.Stat(filepath.Join(pluginsDir, "sample", "readme.txt")); err != nil {
		t.Fatalf("nested plugin content missing: %v", err)
	}
}

func TestImportZipTopLevelRoot(t *testing.T) {
	root := t.TempDir()
	zipPath := filepath.Join(root, "sample.zip")
	writeTestZip(t, zipPath, map[string]string{
		"plugin.json": minimalManifest("sample"),
		"run.exe":     "",
	})

	pluginsDir := filepath.Join(root, "plugins")
	if _, err := ImportZip(zipPath, pluginsDir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(pluginsDir, "sample", "run.exe")); err != nil {
		t.Fatalf("top-level plugin content missing: %v", err)
	}
}

func TestImportZipRejectsFilesOutsidePluginRoot(t *testing.T) {
	root := t.TempDir()
	zipPath := filepath.Join(root, "sample.zip")
	writeTestZip(t, zipPath, map[string]string{
		"sample/plugin.json": minimalManifest("sample"),
		"other/plugin.txt":   "must not be extracted",
	})

	pluginsDir := filepath.Join(root, "plugins")
	if _, err := ImportZip(zipPath, pluginsDir); err == nil {
		t.Fatal("expected zip root validation error")
	}
	if _, err := os.Stat(filepath.Join(pluginsDir, "other")); !os.IsNotExist(err) {
		t.Fatalf("outside file was extracted, stat error = %v", err)
	}
}

func minimalManifest(name string) string {
	return `{"name":"` + name + `","version":"0.1.0","entry":{"command":["run.exe"]}}`
}

func writeTestZip(t *testing.T, target string, entries map[string]string) {
	t.Helper()
	file, err := os.Create(target)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	for name, content := range entries {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}
