package plugin

import (
	"os"
	"path/filepath"
	"testing"
)

func writePluginDir(t *testing.T, root, name, version, extraFile, extraContent string) string {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"name":"` + name + `","version":"` + version + `","pluginApiVersion":1,"eventSchemaVersion":1,"entry":{"command":["run.exe"]}}`
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(manifest), 0644); err != nil {
		t.Fatal(err)
	}
	if extraFile != "" {
		p := filepath.Join(dir, filepath.FromSlash(extraFile))
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(extraContent), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestReplaceDirSuccess(t *testing.T) {
	root := t.TempDir()
	pluginsDir := filepath.Join(root, "plugins")
	// 已安装旧版本。
	writePluginDir(t, pluginsDir, "demo", "1.0.0", "old.txt", "old")
	// 新版本来源。
	srcRoot := t.TempDir()
	src := writePluginDir(t, srcRoot, "demo", "1.0.1", "new.txt", "new")

	m, err := ReplaceDir(src, pluginsDir)
	if err != nil {
		t.Fatal(err)
	}
	if m.Version != "1.0.1" {
		t.Fatalf("version = %q, want 1.0.1", m.Version)
	}
	if _, err := os.Stat(filepath.Join(pluginsDir, "demo", "new.txt")); err != nil {
		t.Fatalf("new file missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(pluginsDir, "demo", "old.txt")); !os.IsNotExist(err) {
		t.Fatalf("old file should be gone, stat err = %v", err)
	}
}

func TestReplaceDirKeepsOldOnBadManifest(t *testing.T) {
	root := t.TempDir()
	pluginsDir := filepath.Join(root, "plugins")
	writePluginDir(t, pluginsDir, "demo", "1.0.0", "keep.txt", "keep")

	badRoot := t.TempDir()
	badSrc := filepath.Join(badRoot, "demo")
	if err := os.MkdirAll(badSrc, 0755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(badSrc, "plugin.json"), []byte(`{"name":""}`), 0644)

	if _, err := ReplaceDir(badSrc, pluginsDir); err == nil {
		t.Fatal("want error for bad manifest")
	}
	b, err := os.ReadFile(filepath.Join(pluginsDir, "demo", "keep.txt"))
	if err != nil || string(b) != "keep" {
		t.Fatalf("old plugin was damaged: %v %q", err, b)
	}
}

func TestReplaceDirRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	pluginsDir := filepath.Join(root, "plugins")
	writePluginDir(t, pluginsDir, "demo", "1.0.0", "keep.txt", "keep")

	srcRoot := t.TempDir()
	src := writePluginDir(t, srcRoot, "demo", "1.0.1", "", "")
	// 在来源里放一个指向外部的符号链接（Windows 下可能需要权限，失败则跳过）。
	target := filepath.Join(t.TempDir(), "outside.txt")
	os.WriteFile(target, []byte("secret"), 0644)
	if err := os.Symlink(target, filepath.Join(src, "link.txt")); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}

	if _, err := ReplaceDir(src, pluginsDir); err == nil {
		t.Fatal("symlink source should be rejected")
	}
	if _, err := os.Stat(filepath.Join(pluginsDir, "demo", "keep.txt")); err != nil {
		t.Fatalf("old plugin was damaged: %v", err)
	}
}

func TestReplaceZipSuccessAndFailureKeepsOld(t *testing.T) {
	root := t.TempDir()
	pluginsDir := filepath.Join(root, "plugins")
	writePluginDir(t, pluginsDir, "sample", "1.0.0", "old.txt", "old")

	zipPath := filepath.Join(root, "new.zip")
	writeTestZip(t, zipPath, map[string]string{
		"sample/plugin.json": `{"name":"sample","version":"1.0.1","pluginApiVersion":1,"eventSchemaVersion":1,"entry":{"command":["run.exe"]}}`,
		"sample/new.txt":     "new",
	})
	m, err := ReplaceZip(zipPath, pluginsDir)
	if err != nil {
		t.Fatal(err)
	}
	if m.Version != "1.0.1" {
		t.Fatalf("version = %q", m.Version)
	}

	badZip := filepath.Join(root, "bad.zip")
	writeTestZip(t, badZip, map[string]string{
		"sample/plugin.json": `{"name":"","version":"x","entry":{"command":[]}}`,
	})
	if _, err := ReplaceZip(badZip, pluginsDir); err == nil {
		t.Fatal("bad zip should fail")
	}
	if _, err := os.Stat(filepath.Join(pluginsDir, "sample", "new.txt")); err != nil {
		t.Fatalf("old (replaced) plugin was damaged: %v", err)
	}
}

func TestReplaceZipRejectsTraversalKeepsOld(t *testing.T) {
	root := t.TempDir()
	pluginsDir := filepath.Join(root, "plugins")
	writePluginDir(t, pluginsDir, "sample", "1.0.0", "keep.txt", "keep")

	zipPath := filepath.Join(root, "evil.zip")
	writeTestZip(t, zipPath, map[string]string{
		"sample/plugin.json": minimalManifest("sample"),
		"../evil.txt":        "no",
	})
	if _, err := ReplaceZip(zipPath, pluginsDir); err == nil {
		t.Fatal("traversal zip should fail")
	}
	if _, err := os.Stat(filepath.Join(pluginsDir, "sample", "keep.txt")); err != nil {
		t.Fatalf("old plugin was damaged: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "evil.txt")); !os.IsNotExist(err) {
		t.Fatalf("traversal file was written, err = %v", err)
	}
}

func TestReplaceRequiresExisting(t *testing.T) {
	pluginsDir := filepath.Join(t.TempDir(), "plugins")
	src := writePluginDir(t, t.TempDir(), "ghost", "1.0.0", "", "")
	if _, err := ReplaceDir(src, pluginsDir); err == nil {
		t.Fatal("replace of missing plugin should fail")
	}
}
