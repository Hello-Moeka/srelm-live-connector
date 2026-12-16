package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func buildMockLicensedPlugin(t *testing.T, pluginDir string) {
	t.Helper()
	srcDir := t.TempDir()
	mainGo := `package main

import (
	"bufio"
	"encoding/json"
	"os"
	"sync"
)

type envelope struct {
	V       int             ` + "`json:\"v\"`" + `
	Type    string          ` + "`json:\"type\"`" + `
	ID      string          ` + "`json:\"id\"`" + `
	Payload json.RawMessage ` + "`json:\"payload,omitempty\"`" + `
}

var outMu sync.Mutex

func writeMsg(v any) {
	b, _ := json.Marshal(v)
	outMu.Lock()
	os.Stdout.Write(append(b, '\n'))
	outMu.Unlock()
}

func main() {
	writeMsg(map[string]any{
		"v":       1,
		"type":    "ready",
		"id":      "r1",
		"payload": map[string]any{"plugin": "demo-licensed", "version": "1.0.0"},
	})
	state := map[string]any{
		"state":   "unlicensed",
		"message": "请先激活授权",
	}
	writeMsg(map[string]any{
		"v":       1,
		"type":    "action",
		"id":      "lic-init",
		"payload": map[string]any{"license": state},
	})

	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		var msg envelope
		if err := json.Unmarshal(sc.Bytes(), &msg); err != nil {
			continue
		}
		switch msg.Type {
		case "ping":
			writeMsg(map[string]any{"v": 1, "type": "pong", "id": msg.ID})
		case "shutdown":
			return
		case "command":
			var p struct {
				Cmd string ` + "`json:\"cmd\"`" + `
				Key string ` + "`json:\"key\"`" + `
			}
			_ = json.Unmarshal(msg.Payload, &p)
			switch p.Cmd {
			case "license-status":
				writeMsg(map[string]any{
					"v":       1,
					"type":    "action",
					"id":      msg.ID,
					"payload": map[string]any{"license": state},
				})
			case "license-activate":
				if p.Key == "BAD-KEY" {
					state = map[string]any{
						"state":   "unlicensed",
						"message": "激活码无效",
					}
					writeMsg(map[string]any{
						"v":       1,
						"type":    "action",
						"id":      msg.ID,
						"payload": map[string]any{"ok": false, "error": "激活码无效", "license": state},
					})
					continue
				}
				state = map[string]any{
					"state":             "active",
					"maskedKey":         "DEMO-****-1234",
					"activatedAt":       "2026-12-17T05:00:00Z",
					"unbindAvailableAt": "2027-01-16T05:00:00Z",
					"message":           "授权有效",
				}
				writeMsg(map[string]any{
					"v":       1,
					"type":    "action",
					"id":      msg.ID,
					"payload": map[string]any{"ok": true, "license": state},
				})
			case "license-unbind":
				state = map[string]any{
					"state":   "unlicensed",
					"message": "已解绑",
				}
				writeMsg(map[string]any{
					"v":       1,
					"type":    "action",
					"id":      msg.ID,
					"payload": map[string]any{"ok": true, "license": state},
				})
			case "push-revoked":
				state = map[string]any{
					"state":   "revoked",
					"message": "会话已被踢出",
				}
				writeMsg(map[string]any{
					"v":       1,
					"type":    "action",
					"id":      "lic-push",
					"payload": map[string]any{"count": 42, "license": state},
				})
			}
		}
	}
}
`
	if err := os.WriteFile(filepath.Join(srcDir, "go.mod"), []byte("module mocklicensed\n\ngo 1.26\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "main.go"), []byte(mainGo), 0644); err != nil {
		t.Fatal(err)
	}
	outExe := filepath.Join(pluginDir, "demo-licensed.exe")
	cmd := exec.Command("go", "build", "-trimpath", "-o", outExe, ".")
	cmd.Dir = srcDir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build mock licensed plugin: %v\n%s", err, out)
	}
}

func TestLicenseActionIsolationAndStaleInstanceGuard(t *testing.T) {
	app := &App{
		pluginInstances: map[string]uint64{"demo": 2},
		states:          map[string]map[string]any{"demo": {}},
		licenseStates:   map[string]PluginLicenseStatus{},
	}

	// Fill 64 normal status keys first.
	fields := map[string]any{}
	for i := 0; i < maxPluginStateKeys; i++ {
		fields[fmt.Sprintf("k%02d", i)] = i
	}
	app.states["demo"] = fields

	// Stale instance push must be ignored for both states and licenseStates.
	app.onPluginActionForInstance("demo", 1, "stale-1", []byte(`{"license":{"state":"active","maskedKey":"OLD"},"k00":999}`))
	if _, ok := app.licenseStates["demo"]; ok {
		t.Fatalf("stale instance overwrote licenseStates: %+v", app.licenseStates["demo"])
	}
	if app.states["demo"]["k00"] != 0 {
		t.Fatalf("stale instance overwrote states: %v", app.states["demo"]["k00"])
	}

	// Current instance push updates licenseStates without touching status.fields or consuming 64-key quota.
	app.onPluginActionForInstance("demo", 2, "live-1", []byte(`{"k00":77,"license":{"state":"active","maskedKey":"XXXX-1234","message":"ok"}}`))
	if got := app.licenseStates["demo"]; got.State != "active" || got.MaskedKey != "XXXX-1234" {
		t.Fatalf("unexpected licenseState: %+v", got)
	}
	if _, leaked := app.states["demo"]["license"]; leaked {
		t.Fatal("license field leaked into status.fields states map")
	}
	if len(app.states["demo"]) != maxPluginStateKeys || app.states["demo"]["k00"] != float64(77) {
		t.Fatalf("status.fields interfered: len=%d k00=%v", len(app.states["demo"]), app.states["demo"]["k00"])
	}
}

func TestLicenseCommandGuardsAndEndToEndRoundTrip(t *testing.T) {
	baseDir := t.TempDir()
	app := newTestAppWithDir(t, baseDir)

	// 1. Free plugin without license declaration.
	freeDir := filepath.Join(app.pluginsDir(), "free-plugin")
	if err := os.MkdirAll(freeDir, 0755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(freeDir, "plugin.json"), []byte(`{"name":"free-plugin","version":"1.0.0","pluginApiVersion":1,"eventSchemaVersion":1,"subscribe":[],"entry":{"command":["run.exe"]}}`), 0644)

	// 2. Plugin with license.required=false.
	optDir := filepath.Join(app.pluginsDir(), "optional-license")
	if err := os.MkdirAll(optDir, 0755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(optDir, "plugin.json"), []byte(`{"name":"optional-license","version":"1.0.0","pluginApiVersion":1,"eventSchemaVersion":1,"license":{"required":false},"subscribe":[],"entry":{"command":["run.exe"]}}`), 0644)

	// 3. Licensed plugin with runnable mock binary.
	licDir := filepath.Join(app.pluginsDir(), "demo-licensed")
	if err := os.MkdirAll(licDir, 0755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(licDir, "plugin.json"), []byte(`{
		"name":"demo-licensed",
		"displayName":"授权示例",
		"version":"1.0.0",
		"pluginApiVersion":1,
		"eventSchemaVersion":1,
		"minBaseVersion":"1.3.0",
		"license":{"required":true,"purchaseUrl":"https://example.com/buy","consoleUrl":"https://example.com/console"},
		"subscribe":[],
		"entry":{"command":["demo-licensed.exe"]}
	}`), 0644)
	buildMockLicensedPlugin(t, licDir)

	if err := app.refreshPluginManifests(); err != nil {
		t.Fatalf("refreshPluginManifests failed: %v", err)
	}

	// Guards before starting.
	if _, err := app.GetPluginLicenseStatus("missing-plugin"); err == nil {
		t.Fatal("expected error for missing plugin")
	}
	if _, err := app.GetPluginLicenseStatus("free-plugin"); err == nil || !strings.Contains(err.Error(), "未声明授权校验") {
		t.Fatalf("expected license-required guard error for free-plugin, got %v", err)
	}
	if _, err := app.ActivatePluginLicense("optional-license", "KEY-1"); err == nil || !strings.Contains(err.Error(), "未声明授权校验") {
		t.Fatalf("expected license-required guard error for optional-license, got %v", err)
	}
	if _, err := app.GetPluginLicenseStatus("demo-licensed"); err == nil || !strings.Contains(err.Error(), "尚未运行") {
		t.Fatalf("expected not-running error before start, got %v", err)
	}
	if _, err := app.ActivatePluginLicense("demo-licensed", "   "); err == nil || !strings.Contains(err.Error(), "请输入激活码") {
		t.Fatalf("expected empty key validation error, got %v", err)
	}

	if _, err := app.StartPlugin("demo-licensed"); err != nil {
		t.Fatalf("StartPlugin failed: %v", err)
	}
	t.Cleanup(func() {
		_, _ = app.StopAllPlugins()
	})

	// Wait briefly for initial unsolicited license push to settle.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		app.mu.RLock()
		st, ok := app.licenseStates["demo-licensed"]
		app.mu.RUnlock()
		if ok && st.State == "unlicensed" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	snap := app.snapshot()
	var foundView *PluginView
	for i := range snap.Plugins {
		if snap.Plugins[i].Name == "demo-licensed" {
			foundView = &snap.Plugins[i]
			break
		}
	}
	if foundView == nil || foundView.License == nil || !foundView.License.Required {
		t.Fatalf("snapshot missing license metadata: %+v", foundView)
	}
	if foundView.LicenseState == nil || foundView.LicenseState.State != "unlicensed" {
		t.Fatalf("snapshot missing initial licenseState: %+v", foundView.LicenseState)
	}

	detail, err := app.GetPluginDetail("demo-licensed")
	if err != nil {
		t.Fatalf("GetPluginDetail failed: %v", err)
	}
	if detail.Plugin.License == nil || detail.Plugin.License.PurchaseURL != "https://example.com/buy" || detail.Plugin.LicenseState == nil {
		t.Fatalf("PluginDetail missing license info: %+v", detail.Plugin)
	}

	// Query status via stdio command.
	status, err := app.GetPluginLicenseStatus("demo-licensed")
	if err != nil || status.State != "unlicensed" {
		t.Fatalf("GetPluginLicenseStatus = (%+v, %v), want unlicensed", status, err)
	}

	// Invalid key returns plugin error AND updates license snapshot.
	badStatus, err := app.ActivatePluginLicense("demo-licensed", "BAD-KEY")
	if err == nil || !strings.Contains(err.Error(), "激活码无效") || badStatus.State != "unlicensed" {
		t.Fatalf("ActivatePluginLicense(BAD-KEY) = (%+v, %v)", badStatus, err)
	}

	// Valid key activates and never leaks plaintext key into logs.
	secretKey := "SECRET-PLAINTEXT-KEY-9876"
	actStatus, err := app.ActivatePluginLicense("demo-licensed", secretKey)
	if err != nil {
		t.Fatalf("ActivatePluginLicense failed: %v", err)
	}
	if actStatus.State != "active" || actStatus.MaskedKey != "DEMO-****-1234" || actStatus.UnbindAvailableAt == "" {
		t.Fatalf("unexpected active status: %+v", actStatus)
	}
	for _, line := range app.logSnapshot() {
		if strings.Contains(line, secretKey) {
			t.Fatalf("plaintext activation key leaked in app logs: %s", line)
		}
	}

	// Unsolicited push containing both normal state and license snapshot updates both independently.
	app.mu.RLock()
	running := app.runnings["demo-licensed"]
	app.mu.RUnlock()
	if err := running.SendCommand("push-revoked"); err != nil {
		t.Fatalf("SendCommand(push-revoked) failed: %v", err)
	}
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		app.mu.RLock()
		lic := app.licenseStates["demo-licensed"]
		cnt := app.states["demo-licensed"]["count"]
		_, leaked := app.states["demo-licensed"]["license"]
		app.mu.RUnlock()
		if lic.State == "revoked" && cnt == float64(42) && !leaked {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	app.mu.RLock()
	lic := app.licenseStates["demo-licensed"]
	cnt := app.states["demo-licensed"]["count"]
	_, leaked := app.states["demo-licensed"]["license"]
	app.mu.RUnlock()
	if lic.State != "revoked" || cnt != float64(42) || leaked {
		t.Fatalf("mixed action push mismatch: lic=%+v cnt=%v leaked=%v", lic, cnt, leaked)
	}

	// Unbind returns unlicensed.
	unbindStatus, err := app.UnbindPluginLicense("demo-licensed")
	if err != nil || unbindStatus.State != "unlicensed" {
		t.Fatalf("UnbindPluginLicense = (%+v, %v)", unbindStatus, err)
	}

	// Stopping clears live licenseState.
	_, _ = app.StopPlugin("demo-licensed")
	app.mu.RLock()
	_, stillPresent := app.licenseStates["demo-licensed"]
	app.mu.RUnlock()
	if stillPresent {
		t.Fatal("licenseStates should be cleared when plugin stops")
	}
}
