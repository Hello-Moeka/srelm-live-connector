package plugin

import (
	"errors"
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
	manifest := `{"name":"` + name + `","version":"` + version + `","pluginApiVersion":1,"eventSchemaVersion":1,"subscribe":[],"entry":{"command":["run.exe"]}}`
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(manifest), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "run.exe"), []byte("stub"), 0644); err != nil {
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
		"sample/plugin.json": `{"name":"sample","version":"1.0.1","pluginApiVersion":1,"eventSchemaVersion":1,"subscribe":[],"entry":{"command":["run.exe"]}}`,
		"sample/run.exe":     "stub",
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

func TestInspectZipManifestReadsPackageVersionWithoutInstalling(t *testing.T) {
	zipPath := filepath.Join(t.TempDir(), "update.zip")
	writeTestZip(t, zipPath, map[string]string{
		"sample/plugin.json": `{"name":"sample","version":"1.2.3","pluginApiVersion":1,"eventSchemaVersion":1,"subscribe":[],"entry":{"command":["run.exe"]}}`,
		"sample/run.exe":     "new",
	})
	manifest, err := InspectZipManifest(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Name != "sample" || manifest.Version != "1.2.3" {
		t.Fatalf("inspected manifest = %s %s", manifest.Name, manifest.Version)
	}
}

func TestSwapPluginDirRestoresOldWhenFinalManifestCheckFails(t *testing.T) {
	root := t.TempDir()
	pluginsDir := filepath.Join(root, "plugins")
	writePluginDir(t, pluginsDir, "demo", "1.0.0", "old.txt", "old")

	tempDir, err := os.MkdirTemp(pluginsDir, ".plugin-replace-test-")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tempDir, "plugin.json"), []byte(minimalManifest("demo")), 0644); err != nil {
		t.Fatal(err)
	}

	_, err = swapPluginDirWithLoader(pluginsDir, "demo", tempDir, func(string) (Manifest, error) {
		return Manifest{}, errors.New("forced final read failure")
	})
	if err == nil {
		t.Fatal("expected final manifest read failure")
	}
	installed, loadErr := LoadManifest(filepath.Join(pluginsDir, "demo", "plugin.json"))
	if loadErr != nil {
		t.Fatalf("old plugin was not restored: %v", loadErr)
	}
	if installed.Version != "1.0.0" {
		t.Fatalf("restored version = %s, want 1.0.0", installed.Version)
	}
}

func TestDiscoverAllRestoresBackupWhenDestinationIsMissing(t *testing.T) {
	root := t.TempDir()
	pluginsDir := filepath.Join(root, "plugins")
	backupDir := filepath.Join(pluginsDir, ".plugin-backup-interrupted")
	if err := os.MkdirAll(backupDir, 0755); err != nil {
		t.Fatal(err)
	}
	oldManifest := `{"name":"demo","version":"1.0.0","pluginApiVersion":1,"eventSchemaVersion":1,"subscribe":[],"entry":{"command":["run.exe"]}}`
	if err := os.WriteFile(filepath.Join(backupDir, "plugin.json"), []byte(oldManifest), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(backupDir, "old.txt"), []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	replaceDir := filepath.Join(pluginsDir, ".plugin-replace-interrupted")
	if err := os.MkdirAll(replaceDir, 0755); err != nil {
		t.Fatal(err)
	}

	manifests, errs := DiscoverAll(pluginsDir)
	if len(errs) != 0 {
		t.Fatalf("recovery errors: %v", errs)
	}
	if len(manifests) != 1 || manifests[0].Name != "demo" || manifests[0].Version != "1.0.0" {
		t.Fatalf("recovered manifests = %+v", manifests)
	}
	if _, err := os.Stat(filepath.Join(pluginsDir, "demo", "old.txt")); err != nil {
		t.Fatalf("restored backup content missing: %v", err)
	}
	if _, err := os.Stat(backupDir); !os.IsNotExist(err) {
		t.Fatalf("backup should be moved back, stat err = %v", err)
	}
	if _, err := os.Stat(replaceDir); !os.IsNotExist(err) {
		t.Fatalf("replacement staging dir should be removed, stat err = %v", err)
	}
}

func TestDiscoverAllRemovesEmptyBackupHolder(t *testing.T) {
	pluginsDir := filepath.Join(t.TempDir(), "plugins")
	emptyBackup := filepath.Join(pluginsDir, ".plugin-backup-empty")
	if err := os.MkdirAll(emptyBackup, 0755); err != nil {
		t.Fatal(err)
	}

	_, errs := DiscoverAll(pluginsDir)
	if len(errs) != 0 {
		t.Fatalf("empty backup cleanup errors: %v", errs)
	}
	if _, err := os.Stat(emptyBackup); !os.IsNotExist(err) {
		t.Fatalf("empty backup holder should be removed, stat err = %v", err)
	}
}

func TestDiscoverAllKeepsValidDestinationAndCleansBackup(t *testing.T) {
	root := t.TempDir()
	pluginsDir := filepath.Join(root, "plugins")
	writePluginDir(t, pluginsDir, "demo", "1.0.1", "new.txt", "new")
	backupDir := filepath.Join(pluginsDir, ".plugin-backup-stale")
	if err := os.MkdirAll(backupDir, 0755); err != nil {
		t.Fatal(err)
	}
	oldManifest := `{"name":"demo","version":"1.0.0","pluginApiVersion":1,"eventSchemaVersion":1,"subscribe":[],"entry":{"command":["run.exe"]}}`
	if err := os.WriteFile(filepath.Join(backupDir, "plugin.json"), []byte(oldManifest), 0644); err != nil {
		t.Fatal(err)
	}

	manifests, errs := DiscoverAll(pluginsDir)
	if len(errs) != 0 {
		t.Fatalf("recovery errors: %v", errs)
	}
	if len(manifests) != 1 || manifests[0].Version != "1.0.1" {
		t.Fatalf("installed manifests = %+v", manifests)
	}
	if _, err := os.Stat(backupDir); !os.IsNotExist(err) {
		t.Fatalf("stale backup should be removed, stat err = %v", err)
	}
}

func TestDiscoverAllRestoresBackupWhenDestinationIsInvalid(t *testing.T) {
	root := t.TempDir()
	pluginsDir := filepath.Join(root, "plugins")
	dest := filepath.Join(pluginsDir, "demo")
	if err := os.MkdirAll(dest, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dest, "plugin.json"), []byte("{broken"), 0644); err != nil {
		t.Fatal(err)
	}
	backupDir := filepath.Join(pluginsDir, ".plugin-backup-recover-invalid")
	if err := os.MkdirAll(backupDir, 0755); err != nil {
		t.Fatal(err)
	}
	oldManifest := `{"name":"demo","version":"1.0.0","pluginApiVersion":1,"eventSchemaVersion":1,"subscribe":[],"entry":{"command":["run.exe"]}}`
	if err := os.WriteFile(filepath.Join(backupDir, "plugin.json"), []byte(oldManifest), 0644); err != nil {
		t.Fatal(err)
	}

	manifests, errs := DiscoverAll(pluginsDir)
	if len(errs) != 0 {
		t.Fatalf("recovery errors: %v", errs)
	}
	if len(manifests) != 1 || manifests[0].Name != "demo" || manifests[0].Version != "1.0.0" {
		t.Fatalf("recovered manifests = %+v", manifests)
	}
	if _, err := os.Stat(backupDir); !os.IsNotExist(err) {
		t.Fatalf("backup should be restored, stat err = %v", err)
	}
}

func TestStageZipForAndCommitStagedPlugin(t *testing.T) {
	root := t.TempDir()
	pluginsDir := filepath.Join(root, "plugins")
	writePluginDir(t, pluginsDir, "demo", "1.0.0", "old.txt", "old")

	zipPath := filepath.Join(root, "demo-v1.0.1.zip")
	writeTestZip(t, zipPath, map[string]string{
		"demo/plugin.json": `{"name":"demo","version":"1.0.1","pluginApiVersion":1,"eventSchemaVersion":1,"subscribe":[],"entry":{"command":["run.exe"]}}`,
		"demo/run.exe":     "stub",
		"demo/new.txt":     "new",
	})

	staged, err := StageZipFor(zipPath, pluginsDir, "demo")
	if err != nil {
		t.Fatalf("StageZipFor failed: %v", err)
	}
	defer staged.Cleanup()

	// 预解压阶段旧插件目录应保持完好
	if _, err := os.Stat(filepath.Join(pluginsDir, "demo", "old.txt")); err != nil {
		t.Fatalf("old plugin touched during staging: %v", err)
	}

	installed, err := CommitStagedPlugin(pluginsDir, staged)
	if err != nil {
		t.Fatalf("CommitStagedPlugin failed: %v", err)
	}
	if installed.Version != "1.0.1" {
		t.Fatalf("version = %q, want 1.0.1", installed.Version)
	}
	if _, err := os.Stat(filepath.Join(pluginsDir, "demo", "new.txt")); err != nil {
		t.Fatalf("new file missing after commit: %v", err)
	}
	if _, err := os.Stat(filepath.Join(pluginsDir, "demo", "old.txt")); !os.IsNotExist(err) {
		t.Fatalf("old file should be removed, stat err=%v", err)
	}

	// 名称不一致必须拒绝且不污染现有插件
	if _, err := StageZipFor(zipPath, pluginsDir, "other"); err == nil {
		t.Fatal("mismatched expectedName must fail")
	}
}

func TestRecoverPluginTransactionsSkipsActiveStagedDir(t *testing.T) {
	root := t.TempDir()
	pluginsDir := filepath.Join(root, "plugins")
	writePluginDir(t, pluginsDir, "demo", "1.0.0", "old.txt", "old")

	zipPath := filepath.Join(root, "demo-v1.0.2.zip")
	writeTestZip(t, zipPath, map[string]string{
		"demo/plugin.json": `{"name":"demo","version":"1.0.2","pluginApiVersion":1,"eventSchemaVersion":1,"subscribe":[],"entry":{"command":["run.exe"]}}`,
		"demo/run.exe":     "stub",
		"demo/new.txt":     "new",
	})

	staged, err := StageZipFor(zipPath, pluginsDir, "demo")
	if err != nil {
		t.Fatalf("StageZipFor failed: %v", err)
	}
	defer staged.Cleanup()

	// 并发发现或刷新触发 recoverPluginTransactions 时，不得误删正在暂存中的目录
	if errs := recoverPluginTransactions(pluginsDir); len(errs) != 0 {
		t.Fatalf("recoverPluginTransactions errors: %v", errs)
	}
	if _, err := os.Stat(staged.Dir); err != nil {
		t.Fatalf("active staged dir was deleted by recoverPluginTransactions: %v", err)
	}

	installed, err := CommitStagedPlugin(pluginsDir, staged)
	if err != nil {
		t.Fatalf("CommitStagedPlugin after recover failed: %v", err)
	}
	if installed.Version != "1.0.2" {
		t.Fatalf("version = %q, want 1.0.2", installed.Version)
	}
}
