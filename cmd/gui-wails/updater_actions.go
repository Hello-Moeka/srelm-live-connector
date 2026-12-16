package main

import (
	"context"
	"crypto/ed25519"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"lockchain-base/internal/events"
	"lockchain-base/internal/plugin"
	"lockchain-base/internal/updater"
)

// UpdateStateView 描述前端更新中心与插件页所需的完整版本与状态视图。
type UpdateStateView struct {
	Checking            bool                        `json:"checking"`
	CheckedAt           string                      `json:"checkedAt"`
	LastError           string                      `json:"lastError"`
	KeyConfigured       bool                        `json:"keyConfigured"`
	AutoCheckOnStartup  bool                        `json:"autoCheckOnStartup"`
	AllowFallbackMirror bool                        `json:"allowFallbackMirror"`
	Base                BaseUpdateView              `json:"base"`
	Plugins             map[string]PluginUpdateView `json:"plugins"`
	InstallablePlugins  []InstallablePluginView     `json:"installablePlugins"`
}

// BaseUpdateView 描述底座主程序更新状态。
type BaseUpdateView struct {
	CurrentVersion  string `json:"currentVersion"`
	LatestVersion   string `json:"latestVersion"`
	UpdateAvailable bool   `json:"updateAvailable"`
	Ignored         bool   `json:"ignored"`
	Writable        bool   `json:"writable"`
	ReadOnlyReason  string `json:"readOnlyReason"`
	Staged          bool   `json:"staged"`
	StagedVersion   string `json:"stagedVersion"`
	Changelog       string `json:"changelog"`
	Size            int64  `json:"size"`
	AssetID         string `json:"assetId"`
}

// PluginUpdateView 描述已安装插件的在线更新状态。
type PluginUpdateView struct {
	Name               string `json:"name"`
	DisplayName        string `json:"displayName"`
	CurrentVersion     string `json:"currentVersion"`
	LatestVersion      string `json:"latestVersion"`
	UpdateAvailable    bool   `json:"updateAvailable"`
	Compatible         bool   `json:"compatible"`
	RequiresBaseUpdate bool   `json:"requiresBaseUpdate"`
	MinBaseVersion     string `json:"minBaseVersion"`
	IncompatReason     string `json:"incompatReason"`
	Changelog          string `json:"changelog"`
	Size               int64  `json:"size"`
	AssetID            string `json:"assetId"`
	LicenseRequired    bool   `json:"licenseRequired"`
	PurchaseURL        string `json:"purchaseUrl"`
}

// InstallablePluginView 描述清单中尚未本地安装的官方插件。
type InstallablePluginView struct {
	Name               string `json:"name"`
	DisplayName        string `json:"displayName"`
	Version            string `json:"version"`
	Compatible         bool   `json:"compatible"`
	RequiresBaseUpdate bool   `json:"requiresBaseUpdate"`
	MinBaseVersion     string `json:"minBaseVersion"`
	IncompatReason     string `json:"incompatReason"`
	Changelog          string `json:"changelog"`
	Size               int64  `json:"size"`
	AssetID            string `json:"assetId"`
	LicenseRequired    bool   `json:"licenseRequired"`
	PurchaseURL        string `json:"purchaseUrl"`
}

// UpdateResumedNotice 在底座热重启恢复完成后推给前端展示提示。
type UpdateResumedNotice struct {
	FromVersion    string   `json:"fromVersion"`
	ToVersion      string   `json:"toVersion"`
	RestoredCount  int      `json:"restoredCount"`
	RestoredNames  []string `json:"restoredNames"`
	FailedMessages []string `json:"failedMessages"`
}

type updateManager struct {
	app       *App
	prefsPath string
	cacheDir  string

	opMu sync.Mutex // 串行化检查、下载、应用操作

	mu          sync.RWMutex
	prefs       updater.Prefs
	manifest    *updater.ManifestPayload
	stagedBase  *updater.StagedBaseUpdate
	checking    bool
	lastError   string
	publicKeys  map[string]ed25519.PublicKey
	keyErr      string
	baseURL     string
	channel     string
	httpClient  *http.Client
	launchFn    func(exePath string, args []string) error
	exitFn      func(code int)
	baseVersion string
}

func newUpdateManager(app *App) *updateManager {
	prefsPath := filepath.Join(app.dataDir, updater.PrefsFilename)
	prefs, err := updater.LoadPrefs(prefsPath)
	if err != nil {
		app.appendLog("读取更新配置异常（已使用默认值）：" + err.Error())
	}
	keys, keyErr := updater.LoadTrustedPublicKeys()
	keyErrText := ""
	if keyErr != nil {
		keyErrText = keyErr.Error()
	}
	return &updateManager{
		app:         app,
		prefsPath:   prefsPath,
		cacheDir:    filepath.Join(app.dataDir, ".update-cache"),
		prefs:       prefs,
		publicKeys:  keys,
		keyErr:      keyErrText,
		baseURL:     updater.ResolveBaseURL(),
		channel:     updater.ResolveChannel(),
		exitFn:      os.Exit,
		baseVersion: appVersion,
	}
}

func (m *updateManager) autoCheckEnabled() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.prefs.AutoCheckOnStartup && len(m.publicKeys) > 0
}

func (m *updateManager) newClient() (*updater.Client, error) {
	m.mu.RLock()
	keys := m.publicKeys
	keyErr := m.keyErr
	allowFallback := m.prefs.AllowFallbackMirror
	baseURL := m.baseURL
	channel := m.channel
	httpClient := m.httpClient
	m.mu.RUnlock()

	if len(keys) == 0 {
		if keyErr == "" {
			keyErr = "未配置内置 Ed25519 更新验签公钥"
		}
		return nil, fmt.Errorf("%s", keyErr)
	}
	return updater.NewClient(updater.ClientOptions{
		BaseURL:       baseURL,
		AppID:         updater.DefaultAppID,
		Channel:       channel,
		PublicKeys:    keys,
		HTTPClient:    httpClient,
		AllowFallback: allowFallback,
		UserAgent:     fmt.Sprintf("Srelm-Live-Connector/%s", m.effectiveBaseVersion()),
	}), nil
}

func (m *updateManager) effectiveBaseVersion() string {
	m.mu.RLock()
	v := m.baseVersion
	m.mu.RUnlock()
	if strings.TrimSpace(v) == "" {
		return appVersion
	}
	return v
}

// GetUpdateState 返回当前更新检查与可用版本状态。
func (a *App) GetUpdateState() UpdateStateView {
	return a.buildUpdateStateView()
}

// CheckUpdates 手动或自动向在线更新服务检查新版本。
func (a *App) CheckUpdates(manual bool) (UpdateStateView, error) {
	return a.checkUpdatesInternal(manual)
}

func (a *App) checkUpdatesInternal(manual bool) (UpdateStateView, error) {
	if a.updateMgr == nil {
		return UpdateStateView{}, fmt.Errorf("更新器尚未初始化")
	}
	a.updateMgr.opMu.Lock()
	defer a.updateMgr.opMu.Unlock()

	client, err := a.updateMgr.newClient()
	if err != nil {
		a.updateMgr.mu.Lock()
		a.updateMgr.lastError = err.Error()
		a.updateMgr.mu.Unlock()
		view := a.buildUpdateStateView()
		a.emit("updater:state", view)
		if manual {
			return view, err
		}
		return view, nil
	}

	a.updateMgr.mu.Lock()
	a.updateMgr.checking = true
	a.updateMgr.lastError = ""
	etag := a.updateMgr.prefs.LastManifestETag
	lastGen := a.updateMgr.prefs.LastGeneratedAt
	if a.updateMgr.manifest == nil {
		etag = ""
	}
	a.updateMgr.mu.Unlock()
	a.emit("updater:state", a.buildUpdateStateView())

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	res, err := client.FetchManifest(ctx, etag, lastGen)

	a.updateMgr.mu.Lock()
	a.updateMgr.checking = false
	if err != nil {
		a.updateMgr.lastError = err.Error()
		a.updateMgr.mu.Unlock()
		if manual {
			a.appendLog("检查在线更新失败：" + err.Error())
		}
		view := a.buildUpdateStateView()
		a.emit("updater:state", view)
		return view, err
	}

	nowStr := time.Now().UTC().Format(time.RFC3339)
	a.updateMgr.prefs.LastCheckedAt = nowStr
	if !res.NotModified {
		payloadCopy := res.Payload
		a.updateMgr.manifest = &payloadCopy
		a.updateMgr.prefs.LastManifestETag = res.ETag
		a.updateMgr.prefs.LastGeneratedAt = res.Payload.GeneratedAt
	}
	prefsCopy := a.updateMgr.prefs
	prefsPath := a.updateMgr.prefsPath
	a.updateMgr.mu.Unlock()

	if saveErr := updater.SavePrefs(prefsPath, prefsCopy); saveErr != nil {
		a.appendLog("保存更新配置失败：" + saveErr.Error())
	}

	view := a.buildUpdateStateView()
	a.emit("updater:state", view)
	return view, nil
}

// SetUpdatePrefs 保存自动检查更新与 GitHub 备用源回退偏好。
func (a *App) SetUpdatePrefs(autoCheck bool, allowFallback bool) (UpdateStateView, error) {
	if a.updateMgr == nil {
		return UpdateStateView{}, fmt.Errorf("更新器尚未初始化")
	}
	a.updateMgr.mu.Lock()
	next := a.updateMgr.prefs
	next.AutoCheckOnStartup = autoCheck
	next.AllowFallbackMirror = allowFallback
	prefsPath := a.updateMgr.prefsPath
	a.updateMgr.prefs = next
	a.updateMgr.mu.Unlock()

	if err := updater.SavePrefs(prefsPath, next); err != nil {
		return a.buildUpdateStateView(), fmt.Errorf("保存更新设置失败：%w", err)
	}
	view := a.buildUpdateStateView()
	a.emit("updater:state", view)
	return view, nil
}

// IgnoreBaseUpdate 忽略指定底座版本提醒（传入空字符串可取消忽略）。
func (a *App) IgnoreBaseUpdate(version string) (UpdateStateView, error) {
	if a.updateMgr == nil {
		return UpdateStateView{}, fmt.Errorf("更新器尚未初始化")
	}
	a.updateMgr.mu.Lock()
	next := a.updateMgr.prefs
	next.IgnoredBaseVersion = strings.TrimSpace(version)
	prefsPath := a.updateMgr.prefsPath
	a.updateMgr.prefs = next
	a.updateMgr.mu.Unlock()

	if err := updater.SavePrefs(prefsPath, next); err != nil {
		return a.buildUpdateStateView(), fmt.Errorf("保存忽略版本设置失败：%w", err)
	}
	view := a.buildUpdateStateView()
	a.emit("updater:state", view)
	return view, nil
}

// UpdatePluginOnline 下载、预解压并在不断播的情况下热更新单个已安装插件。
func (a *App) UpdatePluginOnline(name string) (Snapshot, error) {
	if a.updateMgr == nil {
		return a.snapshot(), fmt.Errorf("更新器尚未初始化")
	}
	if a.closing.Load() {
		return a.snapshot(), fmt.Errorf("应用正在关闭")
	}
	a.updateMgr.opMu.Lock()
	defer a.updateMgr.opMu.Unlock()

	current, err := a.installedPluginManifest(name)
	if err != nil {
		return a.snapshot(), fmt.Errorf("读取当前插件失败：%w", err)
	}
	release, err := a.requireRemotePlugin(name)
	if err != nil {
		return a.snapshot(), err
	}
	if err := validatePluginUpdateVersion(current.Version, release.Version); err != nil {
		return a.snapshot(), err
	}
	compat := evaluatePluginCompatibility(release, a.updateMgr.effectiveBaseVersion())
	if !compat.Compatible {
		return a.snapshot(), fmt.Errorf("%s", compat.IncompatReason)
	}

	client, err := a.updateMgr.newClient()
	if err != nil {
		return a.snapshot(), err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	zipPath, source, err := client.DownloadAsset(
		ctx,
		release.AssetSpec(name),
		a.updateMgr.effectiveBaseVersion(),
		a.updateMgr.cacheDir,
		func(ev updater.ProgressEvent) {
			a.emit("updater:progress", ev)
		},
	)
	if err != nil {
		return a.snapshot(), fmt.Errorf("下载插件 %s 更新包失败：%w", name, err)
	}

	a.emit("updater:progress", updater.ProgressEvent{
		Target:  name,
		Stage:   "staging",
		Source:  source,
		Message: "正在预解压并校验插件更新包",
		Percent: 100,
	})
	staged, err := plugin.StageZipFor(zipPath, a.pluginsDir(), name)
	if err != nil {
		return a.snapshot(), fmt.Errorf("校验插件更新包失败：%w", err)
	}
	defer staged.Cleanup()

	if staged.Manifest.Version != release.Version {
		return a.snapshot(), fmt.Errorf("压缩包内版本 (%s) 与签名清单 (%s) 不一致", staged.Manifest.Version, release.Version)
	}
	if err := a.validatePluginCompatibilityForBase(staged.Manifest); err != nil {
		return a.snapshot(), fmt.Errorf("插件更新包契约校验失败：%w", err)
	}

	a.emit("updater:progress", updater.ProgressEvent{
		Target:  name,
		Stage:   "switching",
		Source:  source,
		Message: "正在执行秒级热切换",
		Percent: 100,
	})

	a.lifecycleMu.Lock()
	defer a.lifecycleMu.Unlock()
	if a.closing.Load() {
		return a.snapshot(), fmt.Errorf("应用正在关闭")
	}

	// 持 lifecycleMu 后二次复核本地版本与兼容性，防止下载窗口期发生本地更新/卸载造成 TOCTOU 降级。
	latestInstalled, err := a.installedPluginManifest(name)
	if err != nil {
		return a.snapshot(), fmt.Errorf("提交前复核当前插件失败：%w", err)
	}
	if err := validatePluginUpdateVersion(latestInstalled.Version, staged.Manifest.Version); err != nil {
		return a.snapshot(), err
	}
	current = latestInstalled

	wasRunning := a.pluginRunning(name)
	if wasRunning {
		a.stopPluginNoLock(name)
	}

	installed, err := plugin.CommitStagedPlugin(a.pluginsDir(), staged)
	if err != nil {
		if wasRunning {
			_ = a.startPluginNoLock(name)
		}
		snap := a.snapshot()
		a.emit("app:snapshot", snap)
		return snap, fmt.Errorf("热替换插件失败（已保留旧版本）：%w", err)
	}

	refreshErr := a.refreshPluginManifests()
	a.stopPluginsWithoutManifestNoLock()

	var restartErr error
	a.mu.RLock()
	cfgEnabled := plugin.IsEnabled(installed, a.cfg.Enabled)
	a.mu.RUnlock()
	if wasRunning && cfgEnabled {
		restartErr = a.startPluginNoLock(name)
	}

	snap := a.snapshot()
	a.emit("app:snapshot", snap)
	a.emit("updater:state", a.buildUpdateStateView())
	a.emit("updater:progress", updater.ProgressEvent{
		Target:  name,
		Stage:   "done",
		Source:  source,
		Message: fmt.Sprintf("已更新至 v%s", installed.Version),
		Percent: 100,
	})

	if refreshErr != nil {
		return snap, fmt.Errorf("插件已更新至 v%s，但重新扫描失败：%w", installed.Version, refreshErr)
	}
	if restartErr != nil {
		a.appendLog(fmt.Sprintf("插件 %s 已更新至 v%s，但自动重启失败：%v", name, installed.Version, restartErr))
		return snap, fmt.Errorf("插件已更新至 v%s，但自动重启失败：%w", installed.Version, restartErr)
	}
	if wasRunning {
		a.appendLog(fmt.Sprintf("已在线热更新插件 %s：%s -> %s（已自动恢复运行）", name, current.Version, installed.Version))
	} else {
		a.appendLog(fmt.Sprintf("已在线更新插件 %s：%s -> %s", name, current.Version, installed.Version))
	}
	return snap, nil
}

// InstallPluginOnline 在线下载并安装清单中尚未本地安装的官方插件。
func (a *App) InstallPluginOnline(name string) (Snapshot, error) {
	if a.updateMgr == nil {
		return a.snapshot(), fmt.Errorf("更新器尚未初始化")
	}
	if a.closing.Load() {
		return a.snapshot(), fmt.Errorf("应用正在关闭")
	}
	a.updateMgr.opMu.Lock()
	defer a.updateMgr.opMu.Unlock()

	a.mu.RLock()
	_, alreadyExists := a.manifests[name]
	a.mu.RUnlock()
	if alreadyExists {
		return a.snapshot(), fmt.Errorf("插件 %s 已安装，请使用热更新", name)
	}

	release, err := a.requireRemotePlugin(name)
	if err != nil {
		return a.snapshot(), err
	}
	compat := evaluatePluginCompatibility(release, a.updateMgr.effectiveBaseVersion())
	if !compat.Compatible {
		return a.snapshot(), fmt.Errorf("%s", compat.IncompatReason)
	}

	client, err := a.updateMgr.newClient()
	if err != nil {
		return a.snapshot(), err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	zipPath, source, err := client.DownloadAsset(
		ctx,
		release.AssetSpec(name),
		a.updateMgr.effectiveBaseVersion(),
		a.updateMgr.cacheDir,
		func(ev updater.ProgressEvent) {
			a.emit("updater:progress", ev)
		},
	)
	if err != nil {
		return a.snapshot(), fmt.Errorf("下载插件 %s 安装包失败：%w", name, err)
	}

	a.emit("updater:progress", updater.ProgressEvent{
		Target:  name,
		Stage:   "installing",
		Source:  source,
		Message: "正在导入插件",
		Percent: 100,
	})

	target, inspectErr := plugin.InspectZipManifest(zipPath)
	if inspectErr != nil {
		return a.snapshot(), fmt.Errorf("读取插件安装包清单失败：%w", inspectErr)
	}
	if compatErr := a.validatePluginCompatibilityForBase(target); compatErr != nil {
		return a.snapshot(), fmt.Errorf("插件安装包校验失败：%w", compatErr)
	}
	a.lifecycleMu.Lock()
	if a.closing.Load() {
		a.lifecycleMu.Unlock()
		return a.snapshot(), fmt.Errorf("应用正在关闭")
	}
	manifest, err := plugin.ImportZip(zipPath, a.pluginsDir())
	a.lifecycleMu.Unlock()
	if err != nil {
		return a.snapshot(), fmt.Errorf("导入插件 %s 失败：%w", name, err)
	}
	snap, importErr := a.finishPluginImport(manifest)
	a.emit("updater:state", a.buildUpdateStateView())
	a.emit("updater:progress", updater.ProgressEvent{
		Target:  name,
		Stage:   "done",
		Source:  source,
		Message: fmt.Sprintf("已安装 v%s", manifest.Version),
		Percent: 100,
	})
	return snap, importErr
}

// DownloadBaseUpdate 下载并暂存底座主程序更新包。
func (a *App) DownloadBaseUpdate() (UpdateStateView, error) {
	if a.updateMgr == nil {
		return UpdateStateView{}, fmt.Errorf("更新器尚未初始化")
	}
	a.updateMgr.opMu.Lock()
	defer a.updateMgr.opMu.Unlock()

	if err := updater.CheckDirWritable(a.baseDir); err != nil {
		return a.buildUpdateStateView(), err
	}

	a.updateMgr.mu.RLock()
	manifest := a.updateMgr.manifest
	existingStaged := a.updateMgr.stagedBase
	a.updateMgr.mu.RUnlock()

	if manifest == nil || manifest.Base == nil {
		return a.buildUpdateStateView(), fmt.Errorf("当前没有可用的底座清单信息，请先检查更新")
	}
	baseRel := *manifest.Base
	cmp, err := updater.CompareVersionStrings(a.updateMgr.effectiveBaseVersion(), baseRel.Version, true)
	if err != nil {
		return a.buildUpdateStateView(), err
	}
	if cmp >= 0 {
		return a.buildUpdateStateView(), fmt.Errorf("当前底座 v%s 已是最新版本", a.updateMgr.effectiveBaseVersion())
	}

	if existingStaged != nil && existingStaged.Version == baseRel.Version {
		if _, statErr := os.Stat(existingStaged.ExePath); statErr == nil {
			return a.buildUpdateStateView(), nil
		}
	}

	client, err := a.updateMgr.newClient()
	if err != nil {
		return a.buildUpdateStateView(), err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	zipPath, source, err := client.DownloadAsset(
		ctx,
		baseRel.AssetSpec(),
		a.updateMgr.effectiveBaseVersion(),
		a.updateMgr.cacheDir,
		func(ev updater.ProgressEvent) {
			a.emit("updater:progress", ev)
		},
	)
	if err != nil {
		return a.buildUpdateStateView(), fmt.Errorf("下载底座更新失败：%w", err)
	}

	a.emit("updater:progress", updater.ProgressEvent{
		Target:  "base",
		Stage:   "staging",
		Source:  source,
		Message: "正在解压校验底座更新包",
		Percent: 100,
	})
	staged, err := updater.StageBaseZip(zipPath, a.baseDir, appName+".exe", baseRel.Version)
	if err != nil {
		return a.buildUpdateStateView(), fmt.Errorf("暂存底座更新失败：%w", err)
	}

	a.updateMgr.mu.Lock()
	if a.updateMgr.stagedBase != nil && a.updateMgr.stagedBase.Dir != staged.Dir {
		a.updateMgr.stagedBase.Cleanup()
	}
	a.updateMgr.stagedBase = &staged
	a.updateMgr.mu.Unlock()

	a.appendLog(fmt.Sprintf("底座 v%s 已下载校验就绪（来源：%s），可随时重启生效", baseRel.Version, source))
	view := a.buildUpdateStateView()
	a.emit("updater:state", view)
	a.emit("updater:progress", updater.ProgressEvent{
		Target:  "base",
		Stage:   "ready",
		Source:  source,
		Message: fmt.Sprintf("v%s 已就绪，可重启生效", baseRel.Version),
		Percent: 100,
	})
	return view, nil
}

// ApplyBaseUpdateAndRestart 执行底座主程序原地替换并重启，自动恢复运行中插件。
func (a *App) ApplyBaseUpdateAndRestart() error {
	if a.updateMgr == nil {
		return fmt.Errorf("更新器尚未初始化")
	}
	a.updateMgr.opMu.Lock()
	defer a.updateMgr.opMu.Unlock()

	a.updateMgr.mu.RLock()
	staged := a.updateMgr.stagedBase
	launchFn := a.updateMgr.launchFn
	exitFn := a.updateMgr.exitFn
	fromVer := a.updateMgr.effectiveBaseVersion()
	a.updateMgr.mu.RUnlock()

	if staged == nil {
		return fmt.Errorf("尚未下载底座更新包")
	}
	if _, err := os.Stat(staged.ExePath); err != nil {
		return fmt.Errorf("暂存底座更新文件已失效，请重新下载：%w", err)
	}

	// 记录当前正在运行的插件，供新进程启动后自动恢复。
	a.lifecycleMu.Lock()
	a.mu.RLock()
	runningNames := make([]string, 0, len(a.runnings))
	for name, r := range a.runnings {
		if r != nil && !r.Crashed() {
			runningNames = append(runningNames, name)
		}
	}
	a.mu.RUnlock()
	sort.Strings(runningNames)

	resumePath := filepath.Join(a.dataDir, updater.ResumeFilename)
	if err := updater.SaveResumeState(resumePath, updater.ResumeState{
		FromVersion:    fromVer,
		ToVersion:      staged.Version,
		RunningPlugins: runningNames,
	}); err != nil {
		a.lifecycleMu.Unlock()
		return fmt.Errorf("保存插件恢复清单失败：%w", err)
	}

	// 进入实际替换阶段前先置 closing，阻止并发直播建连/插件启停，
	// 并先停止事件分发器与系统托盘，释放单实例锁冲突窗口，最后再拉起新进程。
	a.closing.Store(true)
	a.liveLifecycleMu.Lock()
	a.stopLive()
	a.liveLifecycleMu.Unlock()
	a.stopEventDispatcher()
	a.stopTray()
	a.stopAllPluginsForUpdateNoLock(runningNames)
	a.lifecycleMu.Unlock()

	if err := updater.ApplyStagedBaseAndLaunch(a.baseDir, appName+".exe", *staged, os.Getpid(), launchFn); err != nil {
		_ = updater.RemoveResumeState(resumePath)
		a.closing.Store(false)
		a.startEventDispatcher()
		if trayErr := a.startTray(); trayErr != nil {
			a.appendLog("恢复系统托盘失败：" + trayErr.Error())
		}
		return err
	}

	a.updateMgr.mu.Lock()
	a.updateMgr.stagedBase = nil
	a.updateMgr.mu.Unlock()

	a.quitting.Store(true)

	if exitFn != nil {
		go func() {
			time.Sleep(80 * time.Millisecond)
			exitFn(0)
		}()
	}
	return nil
}

func (a *App) stopAllPluginsForUpdateNoLock(names []string) {
	if len(names) == 0 {
		return
	}
	var wg sync.WaitGroup
	for _, name := range names {
		wg.Add(1)
		go func(n string) {
			defer wg.Done()
			a.stopPluginNoLock(n)
		}(name)
	}
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		a.appendLog("更新重启前停止部分插件超时，已继续替换")
	}
}

func (a *App) handlePostUpdateStartup() {
	updater.CleanupAfterUpdate(a.baseDir, appName+".exe")

	resumePath := filepath.Join(a.dataDir, updater.ResumeFilename)
	state, exists, err := updater.LoadResumeState(resumePath)
	if !exists {
		return
	}
	_ = updater.RemoveResumeState(resumePath)
	if err != nil {
		a.appendLog("读取更新恢复清单失败：" + err.Error())
		return
	}

	var restored []string
	var failed []string
	if len(state.RunningPlugins) > 0 {
		a.lifecycleMu.Lock()
		for _, name := range state.RunningPlugins {
			a.mu.RLock()
			manifest, ok := a.manifests[name]
			enabled := ok && plugin.IsEnabled(manifest, a.cfg.Enabled)
			a.mu.RUnlock()
			if !ok || !enabled {
				continue
			}
			if startErr := a.startPluginNoLock(name); startErr != nil {
				failed = append(failed, fmt.Sprintf("%s：%v", name, startErr))
			} else {
				restored = append(restored, name)
			}
		}
		a.lifecycleMu.Unlock()
	}

	if state.ToVersion != "" {
		a.appendLog(fmt.Sprintf(
			"底座已完成在线更新：v%s -> v%s（自动恢复 %d 个运行中插件）",
			state.FromVersion,
			state.ToVersion,
			len(restored),
		))
	}
	a.emitSnapshot()
	a.emit("updater:resumed", UpdateResumedNotice{
		FromVersion:    state.FromVersion,
		ToVersion:      state.ToVersion,
		RestoredCount:  len(restored),
		RestoredNames:  restored,
		FailedMessages: failed,
	})
}

func (a *App) requireRemotePlugin(name string) (updater.PluginRelease, error) {
	a.updateMgr.mu.RLock()
	manifest := a.updateMgr.manifest
	a.updateMgr.mu.RUnlock()
	if manifest == nil {
		return updater.PluginRelease{}, fmt.Errorf("尚未获取在线更新清单，请先检查更新")
	}
	rel, ok := manifest.Plugins[name]
	if !ok {
		return updater.PluginRelease{}, fmt.Errorf("在线更新清单中未找到插件 %s", name)
	}
	return rel, nil
}

func (a *App) buildUpdateStateView() UpdateStateView {
	if a.updateMgr == nil {
		return UpdateStateView{
			Base: BaseUpdateView{
				CurrentVersion: appVersion,
			},
			Plugins:            map[string]PluginUpdateView{},
			InstallablePlugins: []InstallablePluginView{},
		}
	}

	a.updateMgr.mu.RLock()
	checking := a.updateMgr.checking
	lastError := a.updateMgr.lastError
	prefs := a.updateMgr.prefs
	manifest := a.updateMgr.manifest
	stagedBase := a.updateMgr.stagedBase
	keyConfigured := len(a.updateMgr.publicKeys) > 0
	baseVer := a.updateMgr.baseVersion
	if strings.TrimSpace(baseVer) == "" {
		baseVer = appVersion
	}
	a.updateMgr.mu.RUnlock()

	a.mu.RLock()
	installed := make(map[string]plugin.Manifest, len(a.manifests))
	for name, m := range a.manifests {
		installed[name] = m
	}
	a.mu.RUnlock()

	writableErr := updater.CheckDirWritable(a.baseDir)
	readOnlyReason := ""
	if writableErr != nil {
		readOnlyReason = writableErr.Error()
	}

	baseView := BaseUpdateView{
		CurrentVersion: baseVer,
		Writable:       writableErr == nil,
		ReadOnlyReason: readOnlyReason,
	}
	if stagedBase != nil {
		if _, err := os.Stat(stagedBase.ExePath); err == nil {
			baseView.Staged = true
			baseView.StagedVersion = stagedBase.Version
		}
	}
	if manifest != nil && manifest.Base != nil {
		b := manifest.Base
		baseView.LatestVersion = b.Version
		baseView.Changelog = b.Changelog
		baseView.Size = b.Size
		baseView.AssetID = b.AssetID
		if cmp, err := updater.CompareVersionStrings(baseVer, b.Version, true); err == nil && cmp < 0 {
			baseView.UpdateAvailable = true
			baseView.Ignored = strings.TrimSpace(prefs.IgnoredBaseVersion) == b.Version
		}
	}

	pluginViews := make(map[string]PluginUpdateView, len(installed))
	installable := make([]InstallablePluginView, 0)

	if manifest != nil {
		for name, local := range installed {
			rel, ok := manifest.Plugins[name]
			if !ok {
				continue
			}
			compat := evaluatePluginCompatibility(rel, baseVer)
			available := false
			if cmp, err := updater.CompareVersionStrings(local.Version, rel.Version, true); err == nil && cmp < 0 {
				available = true
			}
			pluginViews[name] = PluginUpdateView{
				Name:               name,
				DisplayName:        firstNonEmptyString(rel.DisplayName, local.Label()),
				CurrentVersion:     local.Version,
				LatestVersion:      rel.Version,
				UpdateAvailable:    available,
				Compatible:         compat.Compatible,
				RequiresBaseUpdate: compat.RequiresBaseUpdate,
				MinBaseVersion:     rel.MinBaseVersion,
				IncompatReason:     compat.IncompatReason,
				Changelog:          rel.Changelog,
				Size:               rel.Size,
				AssetID:            rel.AssetID,
				LicenseRequired:    rel.LicenseRequired,
				PurchaseURL:        strings.TrimSpace(rel.PurchaseURL),
			}
		}

		remoteNames := make([]string, 0, len(manifest.Plugins))
		for name := range manifest.Plugins {
			if _, exists := installed[name]; !exists {
				remoteNames = append(remoteNames, name)
			}
		}
		sort.Strings(remoteNames)
		for _, name := range remoteNames {
			rel := manifest.Plugins[name]
			compat := evaluatePluginCompatibility(rel, baseVer)
			installable = append(installable, InstallablePluginView{
				Name:               name,
				DisplayName:        firstNonEmptyString(rel.DisplayName, name),
				Version:            rel.Version,
				Compatible:         compat.Compatible,
				RequiresBaseUpdate: compat.RequiresBaseUpdate,
				MinBaseVersion:     rel.MinBaseVersion,
				IncompatReason:     compat.IncompatReason,
				Changelog:          rel.Changelog,
				Size:               rel.Size,
				AssetID:            rel.AssetID,
				LicenseRequired:    rel.LicenseRequired,
				PurchaseURL:        strings.TrimSpace(rel.PurchaseURL),
			})
		}
	}

	return UpdateStateView{
		Checking:            checking,
		CheckedAt:           prefs.LastCheckedAt,
		LastError:           lastError,
		KeyConfigured:       keyConfigured,
		AutoCheckOnStartup:  prefs.AutoCheckOnStartup,
		AllowFallbackMirror: prefs.AllowFallbackMirror,
		Base:                baseView,
		Plugins:             pluginViews,
		InstallablePlugins:  installable,
	}
}

type pluginCompatibility struct {
	Compatible         bool
	RequiresBaseUpdate bool
	IncompatReason     string
}

func evaluatePluginCompatibility(rel updater.PluginRelease, baseVersion string) pluginCompatibility {
	if rel.PluginAPIVersion != pluginAPIVersion {
		return pluginCompatibility{
			IncompatReason: fmt.Sprintf("不兼容当前插件接口 (需 v%d，当前 v%d)", rel.PluginAPIVersion, pluginAPIVersion),
		}
	}
	if rel.EventSchemaVersion != events.SchemaVersion {
		return pluginCompatibility{
			IncompatReason: fmt.Sprintf("不兼容当前事件协议 (需 v%d，当前 v%d)", rel.EventSchemaVersion, events.SchemaVersion),
		}
	}
	if strings.TrimSpace(rel.MinBaseVersion) != "" {
		cmp, err := updater.CompareVersionStrings(baseVersion, rel.MinBaseVersion, true)
		if err != nil {
			return pluginCompatibility{
				IncompatReason: fmt.Sprintf("最低底座版本 %q 无法解析", rel.MinBaseVersion),
			}
		}
		if cmp < 0 {
			return pluginCompatibility{
				RequiresBaseUpdate: true,
				IncompatReason:     fmt.Sprintf("需先将底座升级至 v%s", rel.MinBaseVersion),
			}
		}
	}
	return pluginCompatibility{Compatible: true}
}

func hasActionableStartupUpdate(view UpdateStateView) bool {
	if view.Base.UpdateAvailable && !view.Base.Ignored {
		return true
	}
	for _, pl := range view.Plugins {
		if pl.UpdateAvailable {
			return true
		}
	}
	return false
}

func firstNonEmptyString(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
