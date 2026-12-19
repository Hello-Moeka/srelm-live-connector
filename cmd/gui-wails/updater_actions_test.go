package main

import (
	"archive/zip"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"lockchain-base/internal/appdirs"
	"lockchain-base/internal/config"
	"lockchain-base/internal/events"
	"lockchain-base/internal/plugin"
	"lockchain-base/internal/updater"
)

func buildEchoPluginBytes(t *testing.T) []byte {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(t.TempDir(), "echo-plugin.exe")
	cmd := exec.Command("go", "build", "-trimpath", "-o", outPath, ".")
	cmd.Dir = filepath.Join(root, "plugins", "_echo-go")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build echo plugin failed: %v\n%s", err, out)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func makeSignedPluginZip(t *testing.T, name, version string, exeBytes []byte) ([]byte, int64, string) {
	t.Helper()
	zipPath := filepath.Join(t.TempDir(), name+"-"+version+".zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)

	manifestJSON := `{"name":"` + name + `","displayName":"` + name + `","version":"` + version + `","pluginApiVersion":1,"eventSchemaVersion":1,"subscribe":[],"entry":{"command":["echo-plugin.exe"]}}`
	w1, _ := zw.Create(name + "/plugin.json")
	_, _ = w1.Write([]byte(manifestJSON))
	w2, _ := zw.Create(name + "/echo-plugin.exe")
	_, _ = w2.Write(exeBytes)
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	return raw, int64(len(raw)), hex.EncodeToString(sum[:])
}

func makeSignedBaseZip(t *testing.T, exeContent string) ([]byte, int64, string) {
	t.Helper()
	zipPath := filepath.Join(t.TempDir(), "base.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w1, _ := zw.Create("SrelmB站玩法连接器/" + appName + ".exe")
	_, _ = w1.Write([]byte(exeContent))
	w2, _ := zw.Create("SrelmB站玩法连接器/README.md")
	_, _ = w2.Write([]byte("UPDATED-README"))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	return raw, int64(len(raw)), hex.EncodeToString(sum[:])
}

func newTestAppWithDir(t *testing.T, baseDir string) *App {
	t.Helper()
	dirs := appdirs.New(baseDir)
	if err := dirs.Ensure(); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(baseDir, "plugins"), 0755); err != nil {
		t.Fatal(err)
	}
	app := &App{
		baseDir:         baseDir,
		dataDir:         dirs.DataDir(),
		cfgPath:         dirs.ConfigPath(),
		cfg:             config.Default(),
		manifests:       map[string]plugin.Manifest{},
		runnings:        map[string]*plugin.Running{},
		lastError:       map[string]string{},
		states:          map[string]map[string]any{},
		restartCounts:   map[string]int{},
		pending:         map[string]pendingRequest{},
		pluginInstances: map[string]uint64{},
		dispatchQueue:   make(chan events.Event, 64),
		dispatchStop:    make(chan struct{}),
		dispatchDone:    make(chan struct{}),
	}
	app.updateMgr = newUpdateManager(app)
	return app
}

func startMockUpdateServer(
	t *testing.T,
	priv ed25519.PrivateKey,
	payload updater.ManifestPayload,
	assets map[string][]byte,
) *httptest.Server {
	t.Helper()
	rawPayload, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	sig := ed25519.Sign(priv, rawPayload)
	envBytes, _ := json.Marshal(updater.Envelope{
		KeyID:           "test-key",
		PayloadBase64:   base64.StdEncoding.EncodeToString(rawPayload),
		SignatureBase64: base64.StdEncoding.EncodeToString(sig),
	})

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/apps/srelm/manifest.json":
			w.Header().Set("ETag", `"test-etag"`)
			_, _ = w.Write(envBytes)
		case "/v1/challenge":
			asset := r.URL.Query().Get("asset")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"challengeId": "chg-" + asset,
				"app":         "srelm",
				"asset":       asset,
				"channel":     "stable",
				"nonce":       "testnonce",
				"difficulty":  8,
				"expiresAt":   1999999999,
			})
		case "/v1/ticket":
			var req struct {
				Asset string `json:"asset"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"downloadUrl": "/v1/download?asset=" + req.Asset,
				"expiresIn":   60,
				"maxUses":     3,
			})
		case "/v1/download":
			asset := r.URL.Query().Get("asset")
			b, ok := assets[asset]
			if !ok {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write(b)
		default:
			http.NotFound(w, r)
		}
	}))
}

func TestOnlineHotUpdateKeepsRunningPluginAndData(t *testing.T) {
	baseDir := t.TempDir()
	app := newTestAppWithDir(t, baseDir)
	exeBytes := buildEchoPluginBytes(t)

	// 先在本地安装“1.0”旧版（验证两段版本号兼容），并启动它以及写入 plugin-data
	pluginName := "leaf-demo"
	localDir := filepath.Join(app.pluginsDir(), pluginName)
	if err := os.MkdirAll(localDir, 0755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(localDir, "plugin.json"), []byte(`{"name":"leaf-demo","displayName":"叶子示例","version":"1.0","pluginApiVersion":1,"eventSchemaVersion":1,"subscribe":[],"entry":{"command":["echo-plugin.exe"]}}`), 0644)
	_ = os.WriteFile(filepath.Join(localDir, "echo-plugin.exe"), exeBytes, 0755)

	dataFile := filepath.Join(app.pluginDataDir(pluginName), "save.json")
	_ = os.MkdirAll(filepath.Dir(dataFile), 0755)
	_ = os.WriteFile(dataFile, []byte(`{"coins":99}`), 0644)

	if err := app.refreshPluginManifests(); err != nil {
		t.Fatal(err)
	}
	if _, err := app.StartPlugin(pluginName); err != nil {
		t.Fatalf("StartPlugin failed: %v", err)
	}
	t.Cleanup(func() {
		_, _ = app.StopAllPlugins()
	})

	sv, err := updater.ParseSemVer(appVersion, false)
	if err != nil {
		t.Fatalf("parse appVersion failed: %v", err)
	}
	nextBaseVer := fmt.Sprintf("%d.%d.%d", sv.Major, sv.Minor, sv.Patch+1)
	nextBaseAssetID := "base:" + nextBaseVer

	// 准备远程新版本 1.0.1 + 一个未安装插件 extra-demo + 一个需要更高底座的 blocked-demo
	zip101, size101, sha101 := makeSignedPluginZip(t, pluginName, "1.0.1", exeBytes)
	zipExtra, sizeExtra, shaExtra := makeSignedPluginZip(t, "extra-demo", "1.0.0", exeBytes)
	baseZip, baseSize, baseSha := makeSignedBaseZip(t, "NEW-BASE-EXE")

	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	payload := updater.ManifestPayload{
		SchemaVersion: 1,
		AppID:         "srelm",
		DisplayName:   "Srelm",
		AppType:       updater.AppTypeDesktopModular,
		Channel:       "stable",
		GeneratedAt:   "2026-12-15T10:00:00Z",
		Base: &updater.BaseRelease{
			Version:            nextBaseVer,
			PluginAPIVersion:   1,
			EventSchemaVersion: 1,
			AssetID:            nextBaseAssetID,
			Filename:           "srelm-base-v" + nextBaseVer + ".zip",
			Size:               baseSize,
			SHA256:             baseSha,
			Changelog:          "在线更新测试版本",
		},
		Plugins: map[string]updater.PluginRelease{
			pluginName: {
				DisplayName:        "叶子示例",
				Version:            "1.0.1",
				PluginAPIVersion:   1,
				EventSchemaVersion: 1,
				MinBaseVersion:     appVersion,
				AssetID:            "plugin:leaf-demo:1.0.1",
				Filename:           "leaf-demo-v1.0.1.zip",
				Size:               size101,
				SHA256:             sha101,
			},
			"extra-demo": {
				DisplayName:        "扩展插件",
				Version:            "1.0.0",
				PluginAPIVersion:   1,
				EventSchemaVersion: 1,
				MinBaseVersion:     appVersion,
				AssetID:            "plugin:extra-demo:1.0.0",
				Filename:           "extra-demo-v1.0.0.zip",
				Size:               sizeExtra,
				SHA256:             shaExtra,
			},
			"blocked-demo": {
				DisplayName:        "需新底座插件",
				Version:            "2.0.0",
				PluginAPIVersion:   1,
				EventSchemaVersion: 1,
				MinBaseVersion:     nextBaseVer,
				AssetID:            "plugin:blocked:2.0.0",
				Filename:           "blocked-v2.0.0.zip",
				Size:               123,
				SHA256:             strings.Repeat("c", 64),
			},
		},
	}

	srv := startMockUpdateServer(t, priv, payload, map[string][]byte{
		"plugin:leaf-demo:1.0.1":  zip101,
		"plugin:extra-demo:1.0.0": zipExtra,
		nextBaseAssetID:           baseZip,
	})
	defer srv.Close()

	app.updateMgr.mu.Lock()
	app.updateMgr.baseURL = srv.URL
	app.updateMgr.publicKeys = map[string]ed25519.PublicKey{"test-key": pub}
	app.updateMgr.httpClient = srv.Client()
	app.updateMgr.mu.Unlock()

	view, err := app.CheckUpdates(true)
	if err != nil {
		t.Fatalf("CheckUpdates failed: %v", err)
	}
	if !view.Base.UpdateAvailable || !view.Plugins[pluginName].UpdateAvailable || !view.Plugins[pluginName].Compatible {
		t.Fatalf("unexpected update view: %+v", view)
	}
	if len(view.InstallablePlugins) != 2 {
		t.Fatalf("expected 2 installable plugins, got %d", len(view.InstallablePlugins))
	}
	var blockedFound bool
	for _, item := range view.InstallablePlugins {
		if item.Name == "blocked-demo" {
			blockedFound = true
			if item.Compatible || !item.RequiresBaseUpdate {
				t.Fatalf("blocked-demo should require base update: %+v", item)
			}
		}
	}
	if !blockedFound {
		t.Fatal("blocked-demo missing from installablePlugins")
	}

	// 1. 热更新运行中的 leaf-demo：必须自动停旧→替换→重拉起，且保留 plugin-data
	snap, err := app.UpdatePluginOnline(pluginName)
	if err != nil {
		t.Fatalf("UpdatePluginOnline failed: %v", err)
	}
	var updatedItem *PluginView
	for i := range snap.Plugins {
		if snap.Plugins[i].Name == pluginName {
			updatedItem = &snap.Plugins[i]
			break
		}
	}
	if updatedItem == nil || updatedItem.Version != "1.0.1" || !updatedItem.Running {
		t.Fatalf("expected plugin running at 1.0.1 after hot update, got %+v", updatedItem)
	}
	savedData, err := os.ReadFile(dataFile)
	if err != nil || string(savedData) != `{"coins":99}` {
		t.Fatalf("plugin-data was lost: %v %q", err, savedData)
	}

	// 2. 在线安装未安装的 extra-demo
	if _, err := app.InstallPluginOnline("extra-demo"); err != nil {
		t.Fatalf("InstallPluginOnline failed: %v", err)
	}
	if _, err := app.installedPluginManifest("extra-demo"); err != nil {
		t.Fatalf("extra-demo not installed: %v", err)
	}

	// 3. 测试偏好保存不污染 config.json
	if _, err := app.SetUpdatePrefs(false, false); err != nil {
		t.Fatal(err)
	}
	if _, err := config.Load(app.cfgPath); err != nil {
		// config.json 若尚未落盘则忽略 NotExist，若存在必须严格可解析
		if !os.IsNotExist(err) {
			t.Fatalf("config.json polluted: %v", err)
		}
	}

	// 4. 底座下载 + 原地重启应用 + 新进程恢复运行中插件
	_ = os.WriteFile(filepath.Join(baseDir, appName+".exe"), []byte("OLD-BASE-EXE"), 0644)
	stateView, err := app.DownloadBaseUpdate()
	if err != nil {
		t.Fatalf("DownloadBaseUpdate failed: %v", err)
	}
	if !stateView.Base.Staged || stateView.Base.StagedVersion != nextBaseVer {
		t.Fatalf("base should be staged, got %+v", stateView.Base)
	}

	var relaunched bool
	app.updateMgr.mu.Lock()
	app.updateMgr.launchFn = func(exePath string, args []string) error {
		relaunched = true
		return nil
	}
	app.updateMgr.exitFn = nil
	app.updateMgr.mu.Unlock()

	if err := app.ApplyBaseUpdateAndRestart(); err != nil {
		t.Fatalf("ApplyBaseUpdateAndRestart failed: %v", err)
	}
	if !relaunched {
		t.Fatal("expected new base exe launch")
	}
	newExeBytes, _ := os.ReadFile(filepath.Join(baseDir, appName+".exe"))
	if string(newExeBytes) != "NEW-BASE-EXE" {
		t.Fatalf("base exe not replaced: %q", newExeBytes)
	}

	// 模拟新进程启动后的恢复逻辑：应自动把重启前运行中的 leaf-demo 重新拉起
	newApp := newTestAppWithDir(t, baseDir)
	newApp.afterUpdate = true
	if err := newApp.refreshPluginManifests(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = newApp.StopAllPlugins()
	})
	newApp.handlePostUpdateStartup()
	if !newApp.pluginRunning(pluginName) {
		t.Fatalf("expected %s to auto-resume after base update restart", pluginName)
	}
}

func TestBuildUpdateStateViewExposesPluginLicenseMetadata(t *testing.T) {
	baseDir := t.TempDir()
	app := newTestAppWithDir(t, baseDir)

	localDir := filepath.Join(app.pluginsDir(), "installed-licensed")
	if err := os.MkdirAll(localDir, 0755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(localDir, "plugin.json"), []byte(`{"name":"installed-licensed","displayName":"已装授权插件","version":"1.0.0","pluginApiVersion":1,"eventSchemaVersion":1,"minBaseVersion":"1.3.0","license":{"required":true,"purchaseUrl":"https://example.com/buy"},"subscribe":[],"entry":{"command":["run.exe"]}}`), 0644)
	if err := app.refreshPluginManifests(); err != nil {
		t.Fatalf("refreshPluginManifests failed: %v", err)
	}

	app.updateMgr.mu.Lock()
	app.updateMgr.manifest = &updater.ManifestPayload{
		SchemaVersion: 1,
		AppID:         updater.DefaultAppID,
		DisplayName:   "Srelm",
		AppType:       updater.AppTypeDesktopModular,
		Channel:       "stable",
		GeneratedAt:   "2026-12-17T05:00:00Z",
		Plugins: map[string]updater.PluginRelease{
			"installed-licensed": {
				DisplayName:        "已装授权插件",
				Version:            "1.0.1",
				PluginAPIVersion:   1,
				EventSchemaVersion: 1,
				MinBaseVersion:     "1.3.0",
				AssetID:            "plugin:installed-licensed:1.0.1",
				Filename:           "installed-licensed-v1.0.1.zip",
				Size:               512,
				SHA256:             strings.Repeat("a", 64),
				LicenseRequired:    true,
				PurchaseURL:        " https://example.com/buy-v2 ",
			},
			"remote-licensed": {
				DisplayName:        "未装授权插件",
				Version:            "1.0.0",
				PluginAPIVersion:   1,
				EventSchemaVersion: 1,
				MinBaseVersion:     "1.3.0",
				AssetID:            "plugin:remote-licensed:1.0.0",
				Filename:           "remote-licensed-v1.0.0.zip",
				Size:               256,
				SHA256:             strings.Repeat("b", 64),
				LicenseRequired:    true,
				PurchaseURL:        "https://example.com/buy-remote",
			},
			"remote-free": {
				DisplayName:        "未装免费插件",
				Version:            "1.0.0",
				PluginAPIVersion:   1,
				EventSchemaVersion: 1,
				AssetID:            "plugin:remote-free:1.0.0",
				Filename:           "remote-free-v1.0.0.zip",
				Size:               128,
				SHA256:             strings.Repeat("c", 64),
			},
		},
	}
	app.updateMgr.mu.Unlock()

	view := app.GetUpdateState()
	if view.Base.CurrentVersion != appVersion {
		t.Fatalf("Base.CurrentVersion = %q, want %s", view.Base.CurrentVersion, appVersion)
	}
	upd := view.Plugins["installed-licensed"]
	if !upd.LicenseRequired || upd.PurchaseURL != "https://example.com/buy-v2" || !upd.Compatible {
		t.Fatalf("unexpected PluginUpdateView: %+v", upd)
	}
	var foundLicensed, foundFree bool
	for _, item := range view.InstallablePlugins {
		switch item.Name {
		case "remote-licensed":
			foundLicensed = true
			if !item.LicenseRequired || item.PurchaseURL != "https://example.com/buy-remote" || !item.Compatible {
				t.Fatalf("unexpected remote-licensed view: %+v", item)
			}
		case "remote-free":
			foundFree = true
			if item.LicenseRequired || item.PurchaseURL != "" {
				t.Fatalf("unexpected remote-free license fields: %+v", item)
			}
		}
	}
	if !foundLicensed || !foundFree {
		t.Fatalf("missing installable plugins: licensed=%v free=%v", foundLicensed, foundFree)
	}
}

func TestOnlineBatchSequentialHotUpdateMultiplePlugins(t *testing.T) {
	baseDir := t.TempDir()
	app := newTestAppWithDir(t, baseDir)
	exeBytes := buildEchoPluginBytes(t)

	// 插件 A：运行中；插件 B：已安装但停用；两者均携带各自的 plugin-data 存档
	installLocal := func(name, version, saveJSON string) string {
		dir := filepath.Join(app.pluginsDir(), name)
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		manifest := fmt.Sprintf(`{"name":%q,"displayName":%q,"version":%q,"pluginApiVersion":1,"eventSchemaVersion":1,"subscribe":[],"entry":{"command":["echo-plugin.exe"]}}`, name, name, version)
		if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(manifest), 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "echo-plugin.exe"), exeBytes, 0755); err != nil {
			t.Fatal(err)
		}
		dataPath := filepath.Join(app.pluginDataDir(name), "save.json")
		if err := os.MkdirAll(filepath.Dir(dataPath), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dataPath, []byte(saveJSON), 0644); err != nil {
			t.Fatal(err)
		}
		return dataPath
	}

	dataPathA := installLocal("batch-alpha", "1.0.0", `{"slot":"alpha"}`)
	dataPathB := installLocal("batch-beta", "1.0.0", `{"slot":"beta"}`)

	if err := app.refreshPluginManifests(); err != nil {
		t.Fatal(err)
	}
	if _, err := app.SetPluginEnabled("batch-beta", false); err != nil {
		t.Fatal(err)
	}
	if _, err := app.StartPlugin("batch-alpha"); err != nil {
		t.Fatalf("StartPlugin batch-alpha failed: %v", err)
	}
	t.Cleanup(func() {
		_, _ = app.StopAllPlugins()
	})

	zipA, sizeA, shaA := makeSignedPluginZip(t, "batch-alpha", "1.0.1", exeBytes)
	zipB, sizeB, shaB := makeSignedPluginZip(t, "batch-beta", "1.0.2", exeBytes)

	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	payload := updater.ManifestPayload{
		SchemaVersion: 1,
		AppID:         updater.DefaultAppID,
		DisplayName:   "Srelm",
		AppType:       updater.AppTypeDesktopModular,
		Channel:       "stable",
		GeneratedAt:   "2026-12-19T01:00:00Z",
		Plugins: map[string]updater.PluginRelease{
			"batch-alpha": {
				DisplayName:        "batch-alpha",
				Version:            "1.0.1",
				PluginAPIVersion:   1,
				EventSchemaVersion: 1,
				MinBaseVersion:     appVersion,
				AssetID:            "plugin:batch-alpha:1.0.1",
				Filename:           "batch-alpha-v1.0.1.zip",
				Size:               sizeA,
				SHA256:             shaA,
			},
			"batch-beta": {
				DisplayName:        "batch-beta",
				Version:            "1.0.2",
				PluginAPIVersion:   1,
				EventSchemaVersion: 1,
				MinBaseVersion:     appVersion,
				AssetID:            "plugin:batch-beta:1.0.2",
				Filename:           "batch-beta-v1.0.2.zip",
				Size:               sizeB,
				SHA256:             shaB,
			},
		},
	}

	srv := startMockUpdateServer(t, priv, payload, map[string][]byte{
		"plugin:batch-alpha:1.0.1": zipA,
		"plugin:batch-beta:1.0.2":  zipB,
	})
	defer srv.Close()

	app.updateMgr.mu.Lock()
	app.updateMgr.baseURL = srv.URL
	app.updateMgr.publicKeys = map[string]ed25519.PublicKey{"test-key": pub}
	app.updateMgr.httpClient = srv.Client()
	app.updateMgr.mu.Unlock()

	view, err := app.CheckUpdates(true)
	if err != nil {
		t.Fatalf("CheckUpdates failed: %v", err)
	}
	if !view.Plugins["batch-alpha"].UpdateAvailable || !view.Plugins["batch-beta"].UpdateAvailable {
		t.Fatalf("expected both plugins updatable, got %+v", view.Plugins)
	}

	if _, err := app.UpdatePluginOnline("batch-alpha"); err != nil {
		t.Fatalf("UpdatePluginOnline batch-alpha failed: %v", err)
	}
	snap, err := app.UpdatePluginOnline("batch-beta")
	if err != nil {
		t.Fatalf("UpdatePluginOnline batch-beta failed: %v", err)
	}

	var itemA, itemB *PluginView
	for i := range snap.Plugins {
		switch snap.Plugins[i].Name {
		case "batch-alpha":
			itemA = &snap.Plugins[i]
		case "batch-beta":
			itemB = &snap.Plugins[i]
		}
	}
	if itemA == nil || itemA.Version != "1.0.1" || !itemA.Running {
		t.Fatalf("batch-alpha should be running at 1.0.1, got %+v", itemA)
	}
	if itemB == nil || itemB.Version != "1.0.2" || itemB.Enabled || itemB.Running {
		t.Fatalf("batch-beta should remain disabled/stopped at 1.0.2, got %+v", itemB)
	}

	rawA, errA := os.ReadFile(dataPathA)
	rawB, errB := os.ReadFile(dataPathB)
	if errA != nil || string(rawA) != `{"slot":"alpha"}` {
		t.Fatalf("batch-alpha data lost: %v %q", errA, rawA)
	}
	if errB != nil || string(rawB) != `{"slot":"beta"}` {
		t.Fatalf("batch-beta data lost: %v %q", errB, rawB)
	}

	afterView := app.GetUpdateState()
	if afterView.Plugins["batch-alpha"].UpdateAvailable || afterView.Plugins["batch-beta"].UpdateAvailable {
		t.Fatalf("expected UpdateAvailable=false for both plugins after batch update, got %+v", afterView.Plugins)
	}
}

func startDualChannelMockServer(
	t *testing.T,
	priv ed25519.PrivateKey,
	stablePayload *updater.ManifestPayload,
	betaPayload *updater.ManifestPayload,
	assets map[string][]byte,
) *httptest.Server {
	t.Helper()
	sign := func(p *updater.ManifestPayload) []byte {
		if p == nil {
			return nil
		}
		raw, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		sig := ed25519.Sign(priv, raw)
		out, _ := json.Marshal(updater.Envelope{
			KeyID:           "test-key",
			PayloadBase64:   base64.StdEncoding.EncodeToString(raw),
			SignatureBase64: base64.StdEncoding.EncodeToString(sig),
		})
		return out
	}
	stableBytes := sign(stablePayload)
	betaBytes := sign(betaPayload)

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/apps/srelm/manifest.json":
			if stableBytes == nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("ETag", `"stable-etag"`)
			_, _ = w.Write(stableBytes)
		case "/v1/apps/srelm/channels/beta/manifest.json":
			if betaBytes == nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("ETag", `"beta-etag"`)
			_, _ = w.Write(betaBytes)
		case "/v1/challenge":
			asset := r.URL.Query().Get("asset")
			ch := r.URL.Query().Get("channel")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"challengeId": "chg-" + ch + "-" + asset,
				"app":         "srelm",
				"asset":       asset,
				"channel":     ch,
				"nonce":       "testnonce",
				"difficulty":  8,
				"expiresAt":   1999999999,
			})
		case "/v1/ticket":
			var req struct {
				Asset string `json:"asset"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"downloadUrl": "/v1/download?asset=" + req.Asset,
				"expiresIn":   60,
				"maxUses":     3,
			})
		case "/v1/download":
			asset := r.URL.Query().Get("asset")
			b, ok := assets[asset]
			if !ok {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write(b)
		default:
			http.NotFound(w, r)
		}
	}))
}

func TestDualChannelSilentBetaAndFallbackOn404(t *testing.T) {
	baseDir := t.TempDir()
	app := newTestAppWithDir(t, baseDir)
	exeBytes := buildEchoPluginBytes(t)

	pluginName := "chan-demo"
	localDir := filepath.Join(app.pluginsDir(), pluginName)
	_ = os.MkdirAll(localDir, 0755)
	_ = os.WriteFile(filepath.Join(localDir, "plugin.json"), []byte(`{"name":"chan-demo","displayName":"通道示例","version":"1.0.9","pluginApiVersion":1,"eventSchemaVersion":1,"subscribe":[],"entry":{"command":["echo-plugin.exe"]}}`), 0644)
	_ = os.WriteFile(filepath.Join(localDir, "echo-plugin.exe"), exeBytes, 0755)
	if err := app.refreshPluginManifests(); err != nil {
		t.Fatal(err)
	}

	zip110, size110, sha110 := makeSignedPluginZip(t, pluginName, "1.1.0", exeBytes)
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)

	stablePayload := &updater.ManifestPayload{
		SchemaVersion: 1,
		AppID:         "srelm",
		DisplayName:   "Srelm",
		AppType:       updater.AppTypeDesktopModular,
		Channel:       updater.ChannelStable,
		GeneratedAt:   "2026-12-19T10:00:00Z",
		Plugins: map[string]updater.PluginRelease{
			pluginName: {
				DisplayName:        "通道示例",
				Version:            "1.0.9",
				PluginAPIVersion:   1,
				EventSchemaVersion: 1,
				AssetID:            "plugin:chan-demo:1.0.9",
				Filename:           "chan-demo-v1.0.9-plugin.zip",
				Size:               size110,
				SHA256:             sha110,
				Stability:          updater.StabilityStable,
			},
		},
	}

	// 1. 远端尚无 beta 清单 (404) -> 切 beta 平滑回退 stable 不报错
	srv404 := startDualChannelMockServer(t, priv, stablePayload, nil, nil)
	defer srv404.Close()
	app.updateMgr.mu.Lock()
	app.updateMgr.baseURL = srv404.URL
	app.updateMgr.publicKeys = map[string]ed25519.PublicKey{"test-key": pub}
	app.updateMgr.httpClient = srv404.Client()
	app.updateMgr.mu.Unlock()

	view404, err := app.SetUpdateChannel(updater.ChannelBeta)
	if err != nil {
		t.Fatalf("SetUpdateChannel(beta) on 404 should fallback gracefully, got: %v", err)
	}
	if view404.Channel != updater.ChannelBeta || view404.Plugins[pluginName].UpdateAvailable {
		t.Fatalf("unexpected fallback view: %+v", view404)
	}

	// 2. 远端出现 beta 1.1.0，但生成时间早于 stable (验证跨通道防回滚隔离)
	betaPayload := &updater.ManifestPayload{
		SchemaVersion: 1,
		AppID:         "srelm",
		DisplayName:   "Srelm",
		AppType:       updater.AppTypeDesktopModular,
		Channel:       updater.ChannelBeta,
		GeneratedAt:   "2026-12-19T09:00:00Z",
		Plugins: map[string]updater.PluginRelease{
			pluginName: {
				DisplayName:        "通道示例",
				Version:            "1.1.0",
				PluginAPIVersion:   1,
				EventSchemaVersion: 1,
				AssetID:            "plugin:chan-demo:1.1.0",
				Filename:           "chan-demo-v1.1.0-plugin.zip",
				Size:               size110,
				SHA256:             sha110,
				Stability:          updater.StabilityBeta,
			},
		},
	}
	srv := startDualChannelMockServer(t, priv, stablePayload, betaPayload, map[string][]byte{
		"plugin:chan-demo:1.1.0": zip110,
	})
	defer srv.Close()
	app.updateMgr.mu.Lock()
	app.updateMgr.baseURL = srv.URL
	app.updateMgr.httpClient = srv.Client()
	app.updateMgr.mu.Unlock()

	betaView, err := app.CheckUpdates(true)
	if err != nil {
		t.Fatalf("CheckUpdates in beta failed: %v", err)
	}
	plView := betaView.Plugins[pluginName]
	if !plView.UpdateAvailable || plView.LatestVersion != "1.1.0" || plView.LatestStability != updater.StabilityBeta {
		t.Fatalf("expected beta plugin 1.1.0 available, got %+v", plView)
	}
	if hasActionableStartupUpdate(betaView) {
		t.Fatal("beta channel must remain silent and never trigger startup prompt (Option B)")
	}

	// 手动更新至 beta 1.1.0 应成功，并且更新后标注 CurrentIsBeta=true
	if _, err := app.UpdatePluginOnline(pluginName); err != nil {
		t.Fatalf("manual beta update failed: %v", err)
	}
	afterBeta := app.GetUpdateState()
	if !afterBeta.Plugins[pluginName].CurrentIsBeta {
		t.Fatalf("expected CurrentIsBeta=true after installing beta 1.1.0, got %+v", afterBeta.Plugins[pluginName])
	}

	// 即使 beta 通道下存在更新的 stable 底座版，选项 B 也要求静默不弹自动更新提示
	silentStableCheck := UpdateStateView{
		Channel: updater.ChannelBeta,
		Base: BaseUpdateView{
			CurrentVersion:  "1.3.4",
			LatestVersion:   "1.3.5",
			LatestStability: updater.StabilityStable,
			UpdateAvailable: true,
		},
	}
	if hasActionableStartupUpdate(silentStableCheck) {
		t.Fatal("Option B requires beta channel to stay silent even for regular stable updates")
	}

	// 切回 stable 通道则正常拦截任何 beta 更新
	if _, err := app.SetUpdateChannel(updater.ChannelStable); err != nil {
		t.Fatalf("switch back to stable failed: %v", err)
	}
	stableView := app.GetUpdateState()
	if stableView.Channel != updater.ChannelStable || stableView.Plugins[pluginName].UpdateAvailable {
		t.Fatalf("stable channel must not offer downgrade or beta updates: %+v", stableView.Plugins[pluginName])
	}
}

func TestYankedForceRollbackPreservesConfigAndData(t *testing.T) {
	baseDir := t.TempDir()
	app := newTestAppWithDir(t, baseDir)
	exeBytes := buildEchoPluginBytes(t)

	// 预置用户 config.json 与 session.dat
	userCfgPath := filepath.Join(baseDir, "config.json")
	userCfgBytes := []byte("{\"configVersion\":2,\"live\":{\"room\":\"123456\"}}\n")
	_ = os.WriteFile(userCfgPath, userCfgBytes, 0644)
	sessionPath := filepath.Join(baseDir, "session.dat")
	sessionBytes := []byte("KEEP-SESSION-SECRET")
	_ = os.WriteFile(sessionPath, sessionBytes, 0644)

	// 安装已撤回版本的插件 1.1.0，并写入插件配置与存档
	pluginName := "yank-demo"
	localDir := filepath.Join(app.pluginsDir(), pluginName)
	_ = os.MkdirAll(localDir, 0755)
	_ = os.WriteFile(filepath.Join(localDir, "plugin.json"), []byte(`{"name":"yank-demo","displayName":"撤回示例","version":"1.1.0","pluginApiVersion":1,"eventSchemaVersion":1,"subscribe":[],"entry":{"command":["echo-plugin.exe"]}}`), 0644)
	_ = os.WriteFile(filepath.Join(localDir, "echo-plugin.exe"), exeBytes, 0755)

	plDataDir := app.pluginDataDir(pluginName)
	_ = os.MkdirAll(plDataDir, 0755)
	plCfgPath := filepath.Join(plDataDir, "config.json")
	plCfgBytes := []byte(`{"port":18888,"theme":"dark"}`)
	_ = os.WriteFile(plCfgPath, plCfgBytes, 0644)
	if err := app.refreshPluginManifests(); err != nil {
		t.Fatal(err)
	}

	zip109, size109, sha109 := makeSignedPluginZip(t, pluginName, "1.0.9", exeBytes)
	baseZip133, baseSize133, baseSha133 := makeSignedBaseZip(t, "STABLE-BASE-133")
	prevBaseVer := "1.0.0"
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)

	// 同时将当前底座版本和插件 1.1.0 标记为 yanked
	stablePayload := &updater.ManifestPayload{
		SchemaVersion: 1,
		AppID:         "srelm",
		DisplayName:   "Srelm",
		AppType:       updater.AppTypeDesktopModular,
		Channel:       updater.ChannelStable,
		GeneratedAt:   "2026-12-19T12:00:00Z",
		Base: &updater.BaseRelease{
			Version:            prevBaseVer,
			PluginAPIVersion:   1,
			EventSchemaVersion: 1,
			AssetID:            "base:" + prevBaseVer,
			Filename:           "srelm-base-v" + prevBaseVer + ".zip",
			Size:               baseSize133,
			SHA256:             baseSha133,
			Stability:          updater.StabilityStable,
			YankedVersions:     []string{appVersion},
		},
		Plugins: map[string]updater.PluginRelease{
			pluginName: {
				DisplayName:        "撤回示例",
				Version:            "1.0.9",
				PluginAPIVersion:   1,
				EventSchemaVersion: 1,
				AssetID:            "plugin:yank-demo:1.0.9",
				Filename:           "yank-demo-v1.0.9-plugin.zip",
				Size:               size109,
				SHA256:             sha109,
				Stability:          updater.StabilityStable,
				YankedVersions:     []string{"1.1.0"},
			},
		},
	}

	srv := startDualChannelMockServer(t, priv, stablePayload, nil, map[string][]byte{
		"plugin:yank-demo:1.0.9": zip109,
		"base:" + prevBaseVer:    baseZip133,
	})
	defer srv.Close()

	app.updateMgr.mu.Lock()
	app.updateMgr.baseURL = srv.URL
	app.updateMgr.publicKeys = map[string]ed25519.PublicKey{"test-key": pub}
	app.updateMgr.httpClient = srv.Client()
	app.updateMgr.mu.Unlock()

	view, err := app.CheckUpdates(true)
	if err != nil {
		t.Fatalf("CheckUpdates failed: %v", err)
	}
	if !view.ForceRollbackRequired || !view.Base.RollbackRequired || !view.Plugins[pluginName].RollbackRequired {
		t.Fatalf("expected ForceRollbackRequired for both base and plugin, got %+v", view)
	}
	if !hasActionableStartupUpdate(view) {
		t.Fatal("force rollback MUST trigger startup prompt")
	}

	// 已撤回底座禁止被用户忽略
	if _, err := app.IgnoreBaseUpdate(prevBaseVer); err == nil {
		t.Fatal("yanked base rollback must NOT be ignorable")
	}

	// 即使手动处于 beta 通道，命中 yankedVersions 也必须触发强制回退
	viewBeta := view
	viewBeta.Channel = updater.ChannelBeta
	if !hasActionableStartupUpdate(viewBeta) {
		t.Fatal("force rollback MUST trigger startup prompt even on beta channel")
	}

	// 执行插件回退 1.1.0 -> 1.0.9，验证插件配置文件原封不动
	snap, err := app.UpdatePluginOnline(pluginName)
	if err != nil {
		t.Fatalf("plugin yanked rollback failed: %v", err)
	}
	found := false
	for _, p := range snap.Plugins {
		if p.Name == pluginName && p.Version == "1.0.9" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected plugin rolled back to 1.0.9, got %+v", snap.Plugins)
	}
	gotPlCfg, err := os.ReadFile(plCfgPath)
	if err != nil || string(gotPlCfg) != string(plCfgBytes) {
		t.Fatalf("plugin config.json MUST be preserved after rollback: err=%v got=%q", err, gotPlCfg)
	}

	// 执行底座回退下载与暂存，验证用户 config.json 和 session.dat 原封不动
	dlView, err := app.DownloadBaseUpdate()
	if err != nil {
		t.Fatalf("base yanked rollback download failed: %v", err)
	}
	if !dlView.Base.Staged || dlView.Base.StagedVersion != prevBaseVer {
		t.Fatalf("expected base rollback staged at %s, got %+v", prevBaseVer, dlView.Base)
	}
	app.updateMgr.mu.RLock()
	staged := app.updateMgr.stagedBase
	isRb := app.updateMgr.stagedBaseRollback
	app.updateMgr.mu.RUnlock()
	if staged == nil || !isRb {
		t.Fatalf("expected stagedBaseRollback=true")
	}
	if _, err := os.Stat(filepath.Join(staged.Dir, "config.json")); !os.IsNotExist(err) {
		t.Fatal("staged base rollback must never contain config.json")
	}
	gotUserCfg, _ := os.ReadFile(userCfgPath)
	gotSess, _ := os.ReadFile(sessionPath)
	if string(gotUserCfg) != string(userCfgBytes) || string(gotSess) != string(sessionBytes) {
		t.Fatal("base config.json or session.dat must not be touched during rollback staging")
	}
}
