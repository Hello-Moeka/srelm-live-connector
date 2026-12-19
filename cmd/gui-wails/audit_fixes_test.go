package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lockchain-base/internal/plugin"
	"lockchain-base/internal/updater"
)

func TestWritePluginConfigRecoversFromCorruptJSONAndRejectsSecretSentinel(t *testing.T) {
	app := newTestAppWithDir(t, t.TempDir())
	manifest := plugin.Manifest{
		Name:    "cfg-demo",
		Version: "1.0.0",
		ConfigSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"count": map[string]any{"type": "integer", "default": float64(1)},
				"token": map[string]any{"type": "string", "x-secret": true, "default": ""},
			},
			"required": []any{"count"},
		},
	}
	app.mu.Lock()
	app.manifests[manifest.Name] = manifest
	app.mu.Unlock()

	dataDir := app.pluginDataDir(manifest.Name)
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(dataDir, "config.json")
	if err := os.WriteFile(cfgPath, []byte("{corrupt json"), 0600); err != nil {
		t.Fatal(err)
	}

	// 若用户提交脱敏占位符，因原文件已损坏不可还原旧密钥，必须拒绝并保留备份。
	err := app.writePluginConfig(manifest, dataDir, map[string]any{
		"count": float64(2),
		"token": secretConfigSentinel,
	})
	if err == nil || !strings.Contains(err.Error(), "token") {
		t.Fatalf("expected secret sentinel rejection on corrupt recovery, got %v", err)
	}
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	var backupCount int
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "config.json.corrupt-") && strings.HasSuffix(entry.Name(), ".bak") {
			backupCount++
		}
	}
	if backupCount != 1 {
		t.Fatalf("expected 1 corrupt backup, got %d (%v)", backupCount, entries)
	}

	// 重新写回损坏文件，验证正常填写新值后可以自愈覆盖并成功加载。
	if err := os.WriteFile(cfgPath, []byte("{corrupt again"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := app.writePluginConfig(manifest, dataDir, map[string]any{
		"count": float64(5),
		"token": "new-secret",
	}); err != nil {
		t.Fatalf("expected recovery save to succeed, got %v", err)
	}
	loaded, err := loadPluginConfigAt(manifest, dataDir)
	if err != nil {
		t.Fatalf("loadPluginConfigAt failed after recovery: %v", err)
	}
	if loaded["count"] != float64(5) || loaded["token"] != "new-secret" {
		t.Fatalf("unexpected recovered config: %+v", loaded)
	}
}

func TestRunPluginActionWaitsForReplyAndDoesNotPolluteStateWithError(t *testing.T) {
	app := newTestAppWithDir(t, t.TempDir())
	pluginName := "action-demo"
	pluginDir := filepath.Join(app.pluginsDir(), pluginName)
	if err := os.MkdirAll(pluginDir, 0755); err != nil {
		t.Fatal(err)
	}
	exePath := filepath.Join(pluginDir, "action-plugin.exe")
	writeGoActionStub(t, exePath)
	manifestJSON := `{"name":"action-demo","displayName":"动作测试","version":"1.0.0","pluginApiVersion":1,"eventSchemaVersion":1,"subscribe":[],"actions":[{"id":"fail-action","label":"失败动作"},{"id":"ok-action","label":"成功动作"}],"entry":{"command":["action-plugin.exe"]}}`
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(manifestJSON), 0644); err != nil {
		t.Fatal(err)
	}
	if err := app.refreshPluginManifests(); err != nil {
		t.Fatal(err)
	}
	if _, err := app.StartPlugin(pluginName); err != nil {
		t.Fatalf("StartPlugin failed: %v", err)
	}
	t.Cleanup(func() {
		_, _ = app.StopAllPlugins()
	})

	_, err := app.RunPluginAction(pluginName, "fail-action")
	if err == nil || !strings.Contains(err.Error(), "bad count") {
		t.Fatalf("expected plugin action error 'bad count', got %v", err)
	}
	app.mu.RLock()
	st := cloneMap(app.states[pluginName])
	app.mu.RUnlock()
	if _, hasErr := st["error"]; hasErr {
		t.Fatalf("state must not contain 'error' key, got %+v", st)
	}

	if _, err := app.RunPluginAction(pluginName, "ok-action"); err != nil {
		t.Fatalf("expected ok-action to succeed, got %v", err)
	}
	app.mu.RLock()
	st = cloneMap(app.states[pluginName])
	app.mu.RUnlock()
	if st["count"] != float64(42) {
		t.Fatalf("expected state count=42 merged from action reply, got %+v", st)
	}
	if _, hasErr := st["error"]; hasErr {
		t.Fatalf("state must not contain 'error' key, got %+v", st)
	}
}

func TestRestartAsAdminResamplesRunningPluginsAfterUACAndRespectsUpdateOpMu(t *testing.T) {
	app := newTestAppWithDir(t, t.TempDir())
	app.isElevatedFn = func() bool { return false }

	exeBytes := buildEchoPluginBytes(t)
	pluginName := "late-started"
	dir := filepath.Join(app.pluginsDir(), pluginName)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(`{"name":"late-started","displayName":"延迟启动","version":"1.0.0","pluginApiVersion":1,"eventSchemaVersion":1,"subscribe":[],"entry":{"command":["echo-plugin.exe"]}}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "echo-plugin.exe"), exeBytes, 0755); err != nil {
		t.Fatal(err)
	}
	if err := app.refreshPluginManifests(); err != nil {
		t.Fatal(err)
	}

	// 验证 RestartAsAdmin 与 updateMgr.opMu 互斥：先占用 opMu 时 RestartAsAdmin 会阻塞等待。
	app.updateMgr.opMu.Lock()
	done := make(chan error, 1)
	enteredUAC := make(chan struct{}, 1)
	app.launchAdminFn = func(string, []string) error {
		enteredUAC <- struct{}{}
		// 模拟 UAC 弹窗等待期间有新插件启动。
		if _, err := app.StartPlugin(pluginName); err != nil {
			return err
		}
		return nil
	}
	exitCh := make(chan int, 1)
	app.adminExitFn = func(code int) {
		exitCh <- code
	}

	go func() {
		done <- app.RestartAsAdmin()
	}()
	select {
	case <-enteredUAC:
		t.Fatal("RestartAsAdmin must wait for updateMgr.opMu before invoking UAC launcher")
	case <-time.After(120 * time.Millisecond):
	}
	app.updateMgr.opMu.Unlock()

	if err := <-done; err != nil {
		t.Fatalf("RestartAsAdmin failed: %v", err)
	}
	select {
	case code := <-exitCh:
		if code != 0 {
			t.Fatalf("exit code = %d, want 0", code)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for exitFn")
	}

	resumePath := filepath.Join(app.dataDir, updater.ResumeFilename)
	state, exists, err := updater.LoadResumeState(resumePath)
	if err != nil || !exists {
		t.Fatalf("expected resume state to exist, exists=%v err=%v", exists, err)
	}
	found := false
	for _, n := range state.RunningPlugins {
		if n == pluginName {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected resampled plugin %q in resume state, got %+v", pluginName, state.RunningPlugins)
	}
	if app.pluginRunning(pluginName) {
		t.Fatalf("expected resampled plugin %q to be stopped before exit", pluginName)
	}
}

func TestInstallPluginOnlineRejectsMismatchedManifestIdentity(t *testing.T) {
	app := newTestAppWithDir(t, t.TempDir())
	exeBytes := buildEchoPluginBytes(t)
	badZip, badSize, badSha := makeSignedPluginZip(t, "wrong-name", "1.0.0", exeBytes)
	badVerZip, badVerSize, badVerSha := makeSignedPluginZip(t, "want-plugin", "9.9.9", exeBytes)

	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	payload := updater.ManifestPayload{
		SchemaVersion: 1,
		AppID:         "srelm",
		DisplayName:   "Srelm",
		AppType:       updater.AppTypeDesktopModular,
		Channel:       "stable",
		GeneratedAt:   "2026-12-15T10:00:00Z",
		Plugins: map[string]updater.PluginRelease{
			"bad-name-plugin": {
				DisplayName:        "名称不符",
				Version:            "1.0.0",
				PluginAPIVersion:   1,
				EventSchemaVersion: 1,
				MinBaseVersion:     appVersion,
				AssetID:            "plugin:bad-name:1.0.0",
				Filename:           "bad-name.zip",
				Size:               badSize,
				SHA256:             badSha,
			},
			"want-plugin": {
				DisplayName:        "版本不符",
				Version:            "1.0.0",
				PluginAPIVersion:   1,
				EventSchemaVersion: 1,
				MinBaseVersion:     appVersion,
				AssetID:            "plugin:bad-ver:1.0.0",
				Filename:           "bad-ver.zip",
				Size:               badVerSize,
				SHA256:             badVerSha,
			},
		},
	}

	srv := startMockUpdateServer(t, priv, payload, map[string][]byte{
		"plugin:bad-name:1.0.0": badZip,
		"plugin:bad-ver:1.0.0":  badVerZip,
	})
	defer srv.Close()

	app.updateMgr.mu.Lock()
	app.updateMgr.baseURL = srv.URL
	app.updateMgr.publicKeys = map[string]ed25519.PublicKey{"test-key": pub}
	app.updateMgr.httpClient = srv.Client()
	app.updateMgr.mu.Unlock()

	if _, err := app.CheckUpdates(true); err != nil {
		t.Fatalf("CheckUpdates failed: %v", err)
	}
	if _, err := app.InstallPluginOnline("bad-name-plugin"); err == nil || !strings.Contains(err.Error(), "不一致") {
		t.Fatalf("expected manifest name mismatch error, got %v", err)
	}
	if _, err := app.InstallPluginOnline("want-plugin"); err == nil || !strings.Contains(err.Error(), "不一致") {
		t.Fatalf("expected manifest version mismatch error, got %v", err)
	}
}

func writeGoActionStub(t *testing.T, outPath string) {
	t.Helper()
	srcDir := t.TempDir()
	const stubSrc = `package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
)

type msg struct {
	V       int             ` + "`json:\"v\"`" + `
	Type    string          ` + "`json:\"type\"`" + `
	ID      string          ` + "`json:\"id,omitempty\"`" + `
	Payload json.RawMessage ` + "`json:\"payload,omitempty\"`" + `
}

func writeMsg(m msg) {
	b, _ := json.Marshal(m)
	fmt.Fprintln(os.Stdout, string(b))
}

func main() {
	sc := bufio.NewScanner(os.Stdin)
	for sc.Scan() {
		var m msg
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			continue
		}
		switch m.Type {
		case "hello":
			writeMsg(msg{
				V:       1,
				Type:    "ready",
				ID:      m.ID,
				Payload: json.RawMessage(` + "`{\"name\":\"action-demo\",\"version\":\"1.0.0\",\"pluginApiVersion\":1,\"eventSchemaVersion\":1,\"subscribe\":[]}`" + `),
			})
		case "ping":
			writeMsg(msg{V: 1, Type: "pong", ID: m.ID})
		case "command":
			var cmd struct {
				Cmd string ` + "`json:\"cmd\"`" + `
			}
			_ = json.Unmarshal(m.Payload, &cmd)
			switch cmd.Cmd {
			case "fail-action":
				writeMsg(msg{V: 1, Type: "action", ID: m.ID, Payload: json.RawMessage(` + "`{\"error\":\"bad count\"}`" + `)})
			case "ok-action":
				writeMsg(msg{V: 1, Type: "action", ID: m.ID, Payload: json.RawMessage(` + "`{\"count\":42}`" + `)})
			}
		case "shutdown":
			return
		}
	}
}
`
	if err := os.WriteFile(filepath.Join(srcDir, "main.go"), []byte(stubSrc), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "go.mod"), []byte("module action-stub\n\ngo 1.24\n"), 0644); err != nil {
		t.Fatal(err)
	}
	buildCmd := exec.Command("go", "build", "-o", outPath, ".")
	buildCmd.Dir = srcDir
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("build action stub failed: %v\n%s", err, out)
	}
}
