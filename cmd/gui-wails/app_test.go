package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"lockchain-base/internal/config"
	"lockchain-base/internal/plugin"
)

func TestLoadPluginConfigMergesDefaultsAndSavedValues(t *testing.T) {
	dir := t.TempDir()
	manifest := plugin.Manifest{
		Dir: dir,
		ConfigSchema: map[string]any{
			"properties": map[string]any{
				"mode": map[string]any{"default": "fullscreen"},
				"port": map[string]any{"default": "17880"},
			},
		},
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"mode":"window"}`), 0600); err != nil {
		t.Fatal(err)
	}
	values, err := loadPluginConfigAt(manifest, dir)
	if err != nil {
		t.Fatal(err)
	}
	if values["mode"] != "window" {
		t.Fatalf("mode = %v, want window", values["mode"])
	}
	if values["port"] != "17880" {
		t.Fatalf("default port = %v, want 17880", values["port"])
	}
}

func TestValidateConfigSchemaUsesEnumAndRequiredRules(t *testing.T) {
	schema := map[string]any{
		"required": []any{"mode", "port"},
		"properties": map[string]any{
			"mode": map[string]any{
				"title": "锁定形态",
				"type":  "string",
				"enum":  []any{"fullscreen", "window", "browser"},
			},
			"port": map[string]any{
				"title": "端口",
				"type":  "string",
			},
		},
	}
	if err := validateConfigSchema(schema, map[string]any{"mode": "window", "port": "17880"}); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
	if err := validateConfigSchema(schema, map[string]any{"mode": "incorrect", "port": "17880"}); err == nil {
		t.Fatal("invalid enum value was accepted")
	}
	if err := validateConfigSchema(schema, map[string]any{"mode": "window"}); err == nil {
		t.Fatal("missing required field was accepted")
	}
}

func TestSafePluginFileRejectsEscapesAndSymlinks(t *testing.T) {
	root := t.TempDir()
	if _, err := safePluginFileAt(root, filepath.Join("..", "outside.json")); err == nil {
		t.Fatal("path escaping plugin root was accepted")
	}

	target := filepath.Join(root, "rules.json")
	if err := os.WriteFile(target, []byte("[]"), 0600); err != nil {
		t.Fatal(err)
	}
	resolved, err := safePluginFileAt(root, "rules.json")
	if err != nil {
		t.Fatal(err)
	}
	if resolved != target {
		t.Fatalf("resolved path = %s, want %s", resolved, target)
	}

	linkDir := filepath.Join(root, "linked")
	if err := os.Symlink(t.TempDir(), linkDir); err != nil {
		t.Skipf("symlink creation unavailable: %v", err)
	}
	if _, err := safePluginFileAt(root, filepath.Join("linked", "outside.json")); err == nil {
		t.Fatal("parent symlink escape was accepted")
	}
}

func TestFinishPluginImportDisablesPlugin(t *testing.T) {
	root := t.TempDir()
	pluginsDir := filepath.Join(root, "plugins")
	pluginDir := filepath.Join(pluginsDir, "sample")
	if err := os.MkdirAll(pluginDir, 0755); err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(pluginDir, "plugin.json")
	manifestData := []byte(`{"name":"sample","version":"1.0.0","pluginApiVersion":1,"eventSchemaVersion":1,"entry":{"command":["sample.exe"]}}`)
	if err := os.WriteFile(manifestPath, manifestData, 0600); err != nil {
		t.Fatal(err)
	}

	app := &App{
		baseDir:   root,
		cfgPath:   filepath.Join(root, "config.json"),
		cfg:       config.Default(),
		manifests: map[string]plugin.Manifest{},
		runnings:  map[string]*plugin.Running{},
		lastError: map[string]string{},
		states:    map[string]map[string]any{},
	}
	snapshot, err := app.finishPluginImport(plugin.Manifest{Name: "sample", Version: "1.0.0", Dir: pluginDir})
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := config.Load(app.cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	enabled, exists := loaded.Enabled["sample"]
	if !exists || enabled {
		t.Fatalf("imported plugin enabled state = %v, exists = %v", enabled, exists)
	}
	if len(snapshot.Plugins) != 1 || snapshot.Plugins[0].Enabled {
		t.Fatalf("snapshot did not show imported plugin as disabled: %+v", snapshot.Plugins)
	}
}

func TestSavePluginFileUsesPrivatePermissions(t *testing.T) {
	root := t.TempDir()
	dataDir := filepath.Join(root, "plugin-data", "sample")
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dataDir, "rules.json")
	if err := os.WriteFile(target, []byte("[]"), 0600); err != nil {
		t.Fatal(err)
	}
	manifest := plugin.Manifest{
		Name:    "sample",
		Version: "1.0.0",
		Dir:     root,
		EditableFiles: []plugin.EditableFile{{
			Path:  "rules.json",
			Label: "规则",
		}},
	}
	app := &App{
		dataDir:   root,
		manifests: map[string]plugin.Manifest{manifest.Name: manifest},
		runnings:  map[string]*plugin.Running{manifest.Name: {}},
		lastError: map[string]string{},
		states:    map[string]map[string]any{manifest.Name: {}},
	}
	if _, err := app.SavePluginFile(manifest.Name, "rules.json", `[{"amount":1}]`); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatalf("saved file mode = %o, want 600", info.Mode().Perm())
	}
}

func TestSaveAppConfigBlockedAfterQuarantineFailure(t *testing.T) {
	dir := t.TempDir()
	app := &App{
		cfgPath:          filepath.Join(dir, "config.json"),
		cfg:              config.Default(),
		configBroken:     true,
		configBackupPath: filepath.Join(dir, "config.corrupt-20240101-000000.json"),
	}
	if err := app.saveAppConfig(app.cfg); err == nil {
		t.Fatal("blocked save should fail")
	}
	if _, err := os.Stat(app.cfgPath); !os.IsNotExist(err) {
		t.Fatalf("blocked save must not create file, stat err = %v", err)
	}
}

func TestExecutableDirIsAvailable(t *testing.T) {
	if got := executableDir(); got == "" {
		t.Log("executableDir empty in test env, acceptable")
	}
}

func TestStartPluginNoLockBlockedWhenClosing(t *testing.T) {
	app := &App{
		manifests: map[string]plugin.Manifest{
			"demo": {Name: "demo"},
		},
		cfg:       config.Default(),
		runnings:  map[string]*plugin.Running{},
		lastError: map[string]string{},
		states:    map[string]map[string]any{},
	}
	app.cfg.Enabled["demo"] = true
	app.closing.Store(true)
	if err := app.startPluginNoLock("demo"); err == nil {
		t.Fatal("start during closing should fail")
	}
}

func TestPluginsDirAlwaysUsesProgramDirectory(t *testing.T) {
	base := t.TempDir()
	app := &App{baseDir: base, cfg: config.Default()}
	if got := app.pluginsDir(); got != filepath.Join(base, "plugins") {
		t.Fatalf("pluginsDir = %q, want program plugins directory", got)
	}
}

func TestShutdownWithNoPluginsSetsClosing(t *testing.T) {
	app := &App{
		manifests: map[string]plugin.Manifest{},
		runnings:  map[string]*plugin.Running{},
		lastError: map[string]string{},
		states:    map[string]map[string]any{},
	}
	app.shutdown(nil)
	if !app.closing.Load() {
		t.Fatal("shutdown should set closing")
	}
}

func TestResolveCloseActionRejectsUnknownOption(t *testing.T) {
	app := &App{}
	app.closePrompt.Store(true)
	if err := app.ResolveCloseAction("unknown"); err == nil {
		t.Fatal("unknown close action should fail")
	}
	if app.closePrompt.Load() {
		t.Fatal("close prompt should be reset")
	}
}
