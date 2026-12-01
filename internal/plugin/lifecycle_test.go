package plugin

import (
	"os"
	"path/filepath"
	"testing"
)

func manifestWithCleanup(name string, cleanups []string) Manifest {
	items := make([]any, 0, len(cleanups))
	for _, c := range cleanups {
		items = append(items, c)
	}
	return Manifest{
		Name:      name,
		Version:   "1.0.0",
		Lifecycle: map[string]any{"uninstallCleanup": items},
	}
}

func TestUninstallRemovesPluginAndDataDirs(t *testing.T) {
	root := t.TempDir()
	pluginsDir := filepath.Join(root, "plugins")
	dataBase := filepath.Join(root, "plugin-data")
	pluginDir := filepath.Join(pluginsDir, "demo")
	dataDir := filepath.Join(dataBase, "demo")
	for _, dir := range []string{
		pluginDir,
		filepath.Join(pluginDir, "cache"),
		dataDir,
		filepath.Join(dataDir, "logs"),
	} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(minimalManifest("demo")), 0644)
	os.WriteFile(filepath.Join(pluginDir, "cache", "a.tmp"), []byte("x"), 0644)
	os.WriteFile(filepath.Join(dataDir, "logs", "app.log"), []byte("y"), 0644)
	os.WriteFile(filepath.Join(dataDir, "keep.db"), []byte("z"), 0644)

	m := manifestWithCleanup("demo", []string{"cache", "logs/app.log"})
	if err := Uninstall(pluginsDir, dataDir, m); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(pluginDir); !os.IsNotExist(err) {
		t.Fatalf("plugin dir still exists: %v", err)
	}
	if _, err := os.Stat(dataDir); !os.IsNotExist(err) {
		t.Fatalf("data dir still exists: %v", err)
	}
}

func TestUninstallAcceptsDirectDataDir(t *testing.T) {
	root := t.TempDir()
	pluginsDir := filepath.Join(root, "plugins")
	dataDir := filepath.Join(root, "plugin-data", "demo")
	os.MkdirAll(filepath.Join(pluginsDir, "demo"), 0755)
	os.MkdirAll(dataDir, 0755)
	os.WriteFile(filepath.Join(pluginsDir, "demo", "plugin.json"), []byte(minimalManifest("demo")), 0644)

	m := Manifest{Name: "demo", Version: "1.0.0"}
	if err := Uninstall(pluginsDir, dataDir, m); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(pluginsDir, "demo")); !os.IsNotExist(err) {
		t.Fatalf("plugin dir still exists: %v", err)
	}
}

func TestUninstallRejectsTraversal(t *testing.T) {
	root := t.TempDir()
	pluginsDir := filepath.Join(root, "plugins")
	dataBase := filepath.Join(root, "plugin-data")
	pluginDir := filepath.Join(pluginsDir, "demo")
	os.MkdirAll(pluginDir, 0755)
	os.MkdirAll(filepath.Join(dataBase, "demo"), 0755)
	os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(minimalManifest("demo")), 0644)
	sentinel := filepath.Join(root, "sentinel.txt")
	os.WriteFile(sentinel, []byte("do-not-delete"), 0644)

	for _, evil := range []string{"../sentinel.txt", "..\\sentinel.txt", "/abs/path", "a/../../sentinel.txt"} {
		m := manifestWithCleanup("demo", []string{evil})
		if err := Uninstall(pluginsDir, filepath.Join(dataBase, "demo"), m); err == nil {
			t.Fatalf("traversal %q should be rejected", evil)
		}
	}
	if b, _ := os.ReadFile(sentinel); string(b) != "do-not-delete" {
		t.Fatal("sentinel was modified")
	}
	if _, err := os.Stat(pluginDir); err != nil {
		t.Fatalf("plugin dir should remain after rejected uninstall: %v", err)
	}
}

func TestUninstallRejectsBadLifecycleType(t *testing.T) {
	root := t.TempDir()
	m := Manifest{Name: "demo", Lifecycle: map[string]any{"uninstallCleanup": "not-a-list"}}
	if err := Uninstall(filepath.Join(root, "plugins"), filepath.Join(root, "plugin-data", "demo"), m); err == nil {
		t.Fatal("bad lifecycle type should fail")
	}
}

func TestUninstallRequiresDirectPluginDataDirectory(t *testing.T) {
	root := t.TempDir()
	pluginsDir := filepath.Join(root, "plugins")
	dataBase := filepath.Join(root, "plugin-data")
	os.MkdirAll(filepath.Join(pluginsDir, "demo"), 0755)
	os.MkdirAll(filepath.Join(dataBase, "demo"), 0755)
	os.WriteFile(filepath.Join(pluginsDir, "demo", "plugin.json"), []byte(minimalManifest("demo")), 0644)

	m := Manifest{Name: "demo", Version: "1.0.0"}
	if err := Uninstall(pluginsDir, dataBase, m); err == nil {
		t.Fatal("plugin data parent directory should be rejected")
	}
	if _, err := os.Stat(filepath.Join(dataBase, "demo")); err != nil {
		t.Fatalf("plugin data should remain after rejected uninstall: %v", err)
	}
}

func TestUninstallRejectsPluginDataReservedName(t *testing.T) {
	root := t.TempDir()
	dataBase := filepath.Join(root, "plugin-data")
	os.MkdirAll(filepath.Join(dataBase, "other"), 0755)
	m := Manifest{Name: "plugin-data", Version: "1.0.0"}
	if err := Uninstall(filepath.Join(root, "plugins"), dataBase, m); err == nil {
		t.Fatal("reserved plugin-data name should be rejected")
	}
	if _, err := os.Stat(filepath.Join(dataBase, "other")); err != nil {
		t.Fatalf("unrelated plugin data was modified: %v", err)
	}
}
