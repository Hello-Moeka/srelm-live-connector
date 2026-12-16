package plugin

import (
	"archive/zip"
	"fmt"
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
		"sample/run.exe":     "stub",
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

func TestZipImportLimits(t *testing.T) {
	tooMany := make([]*zip.File, maxPluginImportFiles+1)
	for index := range tooMany {
		tooMany[index] = &zip.File{
			FileHeader: zip.FileHeader{Name: fmt.Sprintf("file-%d.bin", index)},
		}
	}
	if err := validateZipImport(tooMany); err == nil {
		t.Fatal("too many files were accepted")
	}

	tooLarge := []*zip.File{{
		FileHeader: zip.FileHeader{
			Name:               "large.bin",
			UncompressedSize64: uint64(maxPluginImportBytes) + 1,
		},
	}}
	if err := validateZipImport(tooLarge); err == nil {
		t.Fatal("oversized uncompressed file was accepted")
	}
}

func minimalManifest(name string) string {
	return `{"name":"` + name + `","version":"0.1.0","pluginApiVersion":1,"eventSchemaVersion":1,"subscribe":[],"entry":{"command":["run.exe"]}}`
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

func TestExtractZipFileLimitedEnforcesActualBytes(t *testing.T) {
	root := t.TempDir()
	zipPath := filepath.Join(root, "sample.zip")
	payload := "0123456789ABCDEFGHIJ" // 20 bytes
	writeTestZip(t, zipPath, map[string]string{"sample/plugin.json": minimalManifest("sample"), "sample/big.bin": payload})

	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()

	var target *zip.File
	for _, f := range zr.File {
		if f.Name == "sample/big.bin" {
			target = f
		}
	}
	if target == nil {
		t.Fatal("big.bin not found in test zip")
	}

	// 头字段声明很小，但实际 20 字节 > 4 字节预算：必须按实际字节拒绝。
	var remaining int64 = 4
	out := filepath.Join(root, "out.bin")
	if err := extractZipFileLimited(target, out, &remaining); err == nil {
		t.Fatal("oversized actual content should be rejected")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("partial file should be removed, stat err = %v", err)
	}

	// 预算充足时成功并扣减。
	remaining = 64
	if err := extractZipFileLimited(target, out, &remaining); err != nil {
		t.Fatal(err)
	}
	if remaining != 64-int64(len(payload)) {
		t.Fatalf("remaining = %d, want %d", remaining, 64-len(payload))
	}
}

func TestImportRejectsSourceDir(t *testing.T) {
	root := t.TempDir()
	zipPath := filepath.Join(root, "sample.zip")
	writeTestZip(t, zipPath, map[string]string{
		"srcdir/plugin.json": `{"name":"sample","sourceDir":"srcdir","version":"0.1.0","pluginApiVersion":1,"eventSchemaVersion":1,"subscribe":[],"entry":{"command":["run.exe"]}}`,
		"srcdir/run.exe":     "stub",
	})

	pluginsDir := filepath.Join(root, "plugins")
	if _, err := ImportZip(zipPath, pluginsDir); err == nil {
		t.Fatal("sourceDir manifest should be rejected")
	}
}

func TestValidatePluginsDirRejectsRoot(t *testing.T) {
	tmp := t.TempDir()
	vol := filepath.VolumeName(tmp)
	root := vol + string(os.PathSeparator)
	if _, err := validatePluginsDir(root); err == nil {
		t.Fatalf("filesystem root %q should be rejected", root)
	}
	if _, err := validatePluginsDir(""); err == nil {
		t.Fatal("empty plugins dir should be rejected")
	}
	if _, err := validatePluginsDir(filepath.Join(tmp, "plugins")); err != nil {
		t.Fatalf("normal plugins dir rejected: %v", err)
	}
}

func TestImportZipRejectsAbsoluteEntry(t *testing.T) {
	root := t.TempDir()
	zipPath := filepath.Join(root, "evil.zip")
	writeTestZip(t, zipPath, map[string]string{
		"sample/plugin.json": `{"name":"sample","version":"0.1.0","pluginApiVersion":1,"eventSchemaVersion":1,"subscribe":[],"entry":{"command":["C:\\Windows\\evil.exe"]}}`,
	})

	pluginsDir := filepath.Join(root, "plugins")
	if _, err := ImportZip(zipPath, pluginsDir); err == nil {
		t.Fatal("absolute entry command should be rejected")
	}
	if _, err := os.Stat(filepath.Join(pluginsDir, "sample")); !os.IsNotExist(err) {
		t.Fatalf("rejected plugin should not be installed, stat err = %v", err)
	}
}
