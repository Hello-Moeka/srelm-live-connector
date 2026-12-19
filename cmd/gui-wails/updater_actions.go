package main

import (
	"context"
	"crypto/ed25519"
	"errors"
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
	Checking              bool                        `json:"checking"`
	CheckedAt             string                      `json:"checkedAt"`
	LastError             string                      `json:"lastError"`
	KeyConfigured         bool                        `json:"keyConfigured"`
	AutoCheckOnStartup    bool                        `json:"autoCheckOnStartup"`
	AllowFallbackMirror   bool                        `json:"allowFallbackMirror"`
	Channel               string                      `json:"channel"`
	ForceRollbackRequired bool                        `json:"forceRollbackRequired"`
	Base                  BaseUpdateView              `json:"base"`
	Plugins               map[string]PluginUpdateView `json:"plugins"`
	InstallablePlugins    []InstallablePluginView     `json:"installablePlugins"`
}

// BaseUpdateView 描述底座主程序更新状态。
type BaseUpdateView struct {
	CurrentVersion        string `json:"currentVersion"`
	LatestVersion         string `json:"latestVersion"`
	LatestStability       string `json:"latestStability"`
	CurrentIsBeta         bool   `json:"currentIsBeta"`
	CurrentYanked         bool   `json:"currentYanked"`
	RollbackRequired      bool   `json:"rollbackRequired"`
	RollbackTargetVersion string `json:"rollbackTargetVersion"`
	UpdateAvailable       bool   `json:"updateAvailable"`
	Ignored               bool   `json:"ignored"`
	Writable              bool   `json:"writable"`
	ReadOnlyReason        string `json:"readOnlyReason"`
	Staged                bool   `json:"staged"`
	StagedVersion         string `json:"stagedVersion"`
	Changelog             string `json:"changelog"`
	Size                  int64  `json:"size"`
	AssetID               string `json:"assetId"`
}

// PluginUpdateView 描述已安装插件的在线更新状态。
type PluginUpdateView struct {
	Name                  string `json:"name"`
	DisplayName           string `json:"displayName"`
	CurrentVersion        string `json:"currentVersion"`
	LatestVersion         string `json:"latestVersion"`
	LatestStability       string `json:"latestStability"`
	CurrentIsBeta         bool   `json:"currentIsBeta"`
	CurrentYanked         bool   `json:"currentYanked"`
	RollbackRequired      bool   `json:"rollbackRequired"`
	RollbackTargetVersion string `json:"rollbackTargetVersion"`
	UpdateAvailable       bool   `json:"updateAvailable"`
	Compatible            bool   `json:"compatible"`
	RequiresBaseUpdate    bool   `json:"requiresBaseUpdate"`
	MinBaseVersion        string `json:"minBaseVersion"`
	IncompatReason        string `json:"incompatReason"`
	Changelog             string `json:"changelog"`
	Size                  int64  `json:"size"`
	AssetID               string `json:"assetId"`
	LicenseRequired       bool   `json:"licenseRequired"`
	PurchaseURL           string `json:"purchaseUrl"`
	ConsoleURL            string `json:"consoleUrl"`
}

// InstallablePluginView 描述清单中尚未本地安装的官方插件。
type InstallablePluginView struct {
	Name               string `json:"name"`
	DisplayName        string `json:"displayName"`
	Version            string `json:"version"`
	Stability          string `json:"stability"`
	Compatible         bool   `json:"compatible"`
	RequiresBaseUpdate bool   `json:"requiresBaseUpdate"`
	MinBaseVersion     string `json:"minBaseVersion"`
	IncompatReason     string `json:"incompatReason"`
	Changelog          string `json:"changelog"`
	Size               int64  `json:"size"`
	AssetID            string `json:"assetId"`
	LicenseRequired    bool   `json:"licenseRequired"`
	PurchaseURL        string `json:"purchaseUrl"`
	ConsoleURL         string `json:"consoleUrl"`
}

// UpdateResumedNotice 在底座热重启或管理员重启恢复完成后推给前端展示提示。
type UpdateResumedNotice struct {
	Reason         string   `json:"reason,omitempty"`
	FromVersion    string   `json:"fromVersion"`
	ToVersion      string   `json:"toVersion"`
	Rollback       bool     `json:"rollback"`
	RestoredCount  int      `json:"restoredCount"`
	RestoredNames  []string `json:"restoredNames"`
	FailedMessages []string `json:"failedMessages"`
}

type updateManager struct {
	app       *App
	prefsPath string
	cacheDir  string

	opMu      sync.Mutex // 串行化检查、下载、应用操作
	prefsIoMu sync.Mutex // 串行化 updater.json 原子落盘，防止后台检查与偏好修改 Lost Update

	mu                 sync.RWMutex
	prefs              updater.Prefs
	manifest           *updater.ManifestPayload
	stableManifest     *updater.ManifestPayload
	stagedBase         *updater.StagedBaseUpdate
	stagedBaseRollback bool
	checking           bool
	lastError          string
	publicKeys         map[string]ed25519.PublicKey
	keyErr             string
	baseURL            string
	channel            string
	httpClient         *http.Client
	launchFn           func(exePath string, args []string) error
	exitFn             func(code int)
	baseVersion        string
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
	channel := prefs.EffectiveChannel()
	if strings.TrimSpace(prefs.Channel) == "" {
		channel = updater.ResolveChannel()
		prefs.Channel = channel
	}
	return &updateManager{
		app:         app,
		prefsPath:   prefsPath,
		cacheDir:    filepath.Join(app.dataDir, ".update-cache"),
		prefs:       prefs,
		publicKeys:  keys,
		keyErr:      keyErrText,
		baseURL:     updater.ResolveBaseURL(),
		channel:     channel,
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
	channel := m.channel
	m.mu.RUnlock()
	return m.newClientForChannel(channel)
}

func (m *updateManager) newClientForChannel(channel string) (*updater.Client, error) {
	m.mu.RLock()
	keys := m.publicKeys
	keyErr := m.keyErr
	allowFallback := m.prefs.AllowFallbackMirror
	baseURL := m.baseURL
	httpClient := m.httpClient
	m.mu.RUnlock()

	normCh, err := updater.NormalizeChannel(channel)
	if err != nil {
		return nil, err
	}
	if len(keys) == 0 {
		if keyErr == "" {
			keyErr = "未配置内置 Ed25519 更新验签公钥"
		}
		return nil, fmt.Errorf("%s", keyErr)
	}
	return updater.NewClient(updater.ClientOptions{
		BaseURL:       baseURL,
		AppID:         updater.DefaultAppID,
		Channel:       normCh,
		PublicKeys:    keys,
		HTTPClient:    httpClient,
		AllowFallback: allowFallback,
		UserAgent:     fmt.Sprintf("Srelm-Live-Connector/%s", m.effectiveBaseVersion()),
	}), nil
}

func (m *updateManager) savePrefsSnapshot() error {
	m.prefsIoMu.Lock()
	defer m.prefsIoMu.Unlock()
	m.mu.RLock()
	prefsCopy := m.prefs.Clone()
	prefsPath := m.prefsPath
	m.mu.RUnlock()
	return updater.SavePrefs(prefsPath, prefsCopy)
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
	return a.checkUpdatesLocked(manual)
}

func (a *App) checkUpdatesLocked(manual bool) (UpdateStateView, error) {
	a.updateMgr.mu.RLock()
	channel := a.updateMgr.channel
	a.updateMgr.mu.RUnlock()
	normCh, chErr := updater.NormalizeChannel(channel)
	if chErr != nil {
		normCh = updater.ChannelStable
	}

	client, err := a.updateMgr.newClientForChannel(normCh)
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
	syncState := a.updateMgr.prefs.GetChannelState(normCh)
	etag := syncState.ETag
	lastGen := syncState.LastGeneratedAt
	if a.updateMgr.manifest == nil || a.updateMgr.manifest.Channel != normCh {
		etag = ""
	}
	a.updateMgr.mu.Unlock()
	a.emit("updater:state", a.buildUpdateStateView())

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	res, err := client.FetchManifest(ctx, etag, lastGen)
	fetchedChannel := normCh

	// 若用户切到 beta 通道而远端尚未签发过 beta 清单 (HTTP 404)，平滑回退拉取 stable 清单作为基线。
	if normCh == updater.ChannelBeta && errors.Is(err, updater.ErrManifestNotFound) {
		stableClient, sErr := a.updateMgr.newClientForChannel(updater.ChannelStable)
		if sErr == nil {
			a.updateMgr.mu.RLock()
			stableState := a.updateMgr.prefs.GetChannelState(updater.ChannelStable)
			stableETag := stableState.ETag
			if a.updateMgr.stableManifest == nil {
				stableETag = ""
			}
			a.updateMgr.mu.RUnlock()
			res, err = stableClient.FetchManifest(ctx, stableETag, stableState.LastGeneratedAt)
			fetchedChannel = updater.ChannelStable
		}
	}

	a.updateMgr.mu.Lock()
	if err != nil {
		a.updateMgr.checking = false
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
		if fetchedChannel == updater.ChannelStable {
			stableCopy := res.Payload
			a.updateMgr.stableManifest = &stableCopy
		}
		a.updateMgr.prefs.SetChannelState(fetchedChannel, res.ETag, res.Payload.GeneratedAt)
	} else if fetchedChannel == updater.ChannelStable && a.updateMgr.stableManifest != nil {
		stableCopy := *a.updateMgr.stableManifest
		a.updateMgr.manifest = &stableCopy
	}
	activeManifest := a.updateMgr.manifest
	a.updateMgr.mu.Unlock()

	// beta 通道下若本地底座或任一插件命中撤回列表，且当前 beta 清单顶层为其他测试版，
	// 自动额外拉取并验签 stable 清单，用于精确锁定并下载上一可用稳定回退版本。
	if normCh == updater.ChannelBeta && fetchedChannel == updater.ChannelBeta && a.needsStableFallbackManifest(activeManifest) {
		if stableClient, sErr := a.updateMgr.newClientForChannel(updater.ChannelStable); sErr == nil {
			a.updateMgr.mu.RLock()
			stableState := a.updateMgr.prefs.GetChannelState(updater.ChannelStable)
			stableETag := stableState.ETag
			if a.updateMgr.stableManifest == nil {
				stableETag = ""
			}
			a.updateMgr.mu.RUnlock()
			sRes, sFetchErr := stableClient.FetchManifest(ctx, stableETag, stableState.LastGeneratedAt)
			if sFetchErr == nil {
				a.updateMgr.mu.Lock()
				if !sRes.NotModified {
					stableCopy := sRes.Payload
					a.updateMgr.stableManifest = &stableCopy
					a.updateMgr.prefs.SetChannelState(updater.ChannelStable, sRes.ETag, sRes.Payload.GeneratedAt)
				}
				a.updateMgr.mu.Unlock()
			} else if manual {
				a.appendLog("拉取稳定版回退清单失败：" + sFetchErr.Error())
			}
		}
	}

	a.updateMgr.mu.Lock()
	a.updateMgr.checking = false
	a.updateMgr.mu.Unlock()

	if saveErr := a.updateMgr.savePrefsSnapshot(); saveErr != nil {
		a.appendLog("保存更新配置失败：" + saveErr.Error())
	}

	view := a.buildUpdateStateView()
	a.emit("updater:state", view)
	// 在线清单刷新后同步广播主状态快照，使已安装插件卡片实时获取最新 displayName / purchaseUrl / consoleUrl
	a.emitSnapshot()
	return view, nil
}

// lookupOnlinePluginRelease 从已验签的在线清单读取指定插件的运营发布条目（当前通道清单优先，稳定版清单兜底）。
func (a *App) lookupOnlinePluginRelease(name string) (updater.PluginRelease, bool) {
	if a == nil || a.updateMgr == nil || strings.TrimSpace(name) == "" {
		return updater.PluginRelease{}, false
	}
	a.updateMgr.mu.RLock()
	defer a.updateMgr.mu.RUnlock()
	if a.updateMgr.manifest != nil {
		if rel, ok := a.updateMgr.manifest.Plugins[name]; ok {
			return rel, true
		}
	}
	if a.updateMgr.stableManifest != nil {
		if rel, ok := a.updateMgr.stableManifest.Plugins[name]; ok {
			return rel, true
		}
	}
	return updater.PluginRelease{}, false
}

// mergeOnlinePluginMeta 按「在线已验签清单优先 > 本地 plugin.json 兜底」合并展示名与授权外链，不修改原清单对象。
func (a *App) mergeOnlinePluginMeta(name, localDisplayName string, localLicense *plugin.LicenseConfig) (string, *plugin.LicenseConfig) {
	displayName := localDisplayName
	lic := cloneLicenseConfig(localLicense)
	rel, ok := a.lookupOnlinePluginRelease(name)
	if !ok {
		return displayName, lic
	}
	if strings.TrimSpace(rel.DisplayName) != "" {
		displayName = strings.TrimSpace(rel.DisplayName)
	}
	if lic != nil || rel.LicenseRequired {
		if lic == nil {
			lic = &plugin.LicenseConfig{}
		}
		lic.Required = lic.Required || rel.LicenseRequired
		if strings.TrimSpace(rel.PurchaseURL) != "" {
			lic.PurchaseURL = strings.TrimSpace(rel.PurchaseURL)
		}
		if strings.TrimSpace(rel.ConsoleURL) != "" {
			lic.ConsoleURL = strings.TrimSpace(rel.ConsoleURL)
		}
	}
	return displayName, lic
}

func (a *App) needsStableFallbackManifest(manifest *updater.ManifestPayload) bool {
	if manifest == nil {
		return false
	}
	baseVer := a.updateMgr.effectiveBaseVersion()
	if manifest.Base != nil && manifest.Base.IsVersionYanked(baseVer) && manifest.Base.IsBeta() {
		return true
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	for name, local := range a.manifests {
		if rel, ok := manifest.Plugins[name]; ok && rel.IsVersionYanked(local.Version) && rel.IsBeta() {
			return true
		}
	}
	return false
}

// SetUpdateChannel 切换更新通道（stable / beta），持久化并立即刷新清单。
func (a *App) SetUpdateChannel(channel string) (UpdateStateView, error) {
	if a.updateMgr == nil {
		return UpdateStateView{}, fmt.Errorf("更新器尚未初始化")
	}
	normCh, err := updater.NormalizeChannel(channel)
	if err != nil {
		return a.buildUpdateStateView(), err
	}

	a.updateMgr.opMu.Lock()
	defer a.updateMgr.opMu.Unlock()

	a.updateMgr.mu.Lock()
	changed := a.updateMgr.channel != normCh
	a.updateMgr.channel = normCh
	next := a.updateMgr.prefs.Clone()
	next.Channel = normCh
	a.updateMgr.prefs = next
	var oldStaged *updater.StagedBaseUpdate
	if changed {
		a.updateMgr.manifest = nil
		if normCh == updater.ChannelStable {
			a.updateMgr.stableManifest = nil
		}
		if a.updateMgr.stagedBase != nil && !a.updateMgr.stagedBaseRollback {
			oldStaged = a.updateMgr.stagedBase
			a.updateMgr.stagedBase = nil
		}
	}
	a.updateMgr.mu.Unlock()

	if oldStaged != nil {
		oldStaged.Cleanup()
	}

	if err := a.updateMgr.savePrefsSnapshot(); err != nil {
		return a.buildUpdateStateView(), fmt.Errorf("保存更新通道失败：%w", err)
	}
	if changed {
		label := "稳定通道"
		if normCh == updater.ChannelBeta {
			label = "测试通道（Beta，静默不弹窗）"
		}
		a.appendLog("已切换在线更新通道为：" + label)
	}
	return a.checkUpdatesLocked(true)
}

// SetUpdatePrefs 保存自动检查更新与 GitHub 备用源回退偏好。
func (a *App) SetUpdatePrefs(autoCheck bool, allowFallback bool) (UpdateStateView, error) {
	if a.updateMgr == nil {
		return UpdateStateView{}, fmt.Errorf("更新器尚未初始化")
	}
	a.updateMgr.mu.Lock()
	next := a.updateMgr.prefs.Clone()
	next.AutoCheckOnStartup = autoCheck
	next.AllowFallbackMirror = allowFallback
	a.updateMgr.prefs = next
	a.updateMgr.mu.Unlock()

	if err := a.updateMgr.savePrefsSnapshot(); err != nil {
		return a.buildUpdateStateView(), fmt.Errorf("保存更新设置失败：%w", err)
	}
	view := a.buildUpdateStateView()
	a.emit("updater:state", view)
	return view, nil
}

// IgnoreBaseUpdate 忽略指定底座版本提醒（传入空字符串可取消忽略）；已撤回版本禁止忽略。
func (a *App) IgnoreBaseUpdate(version string) (UpdateStateView, error) {
	if a.updateMgr == nil {
		return UpdateStateView{}, fmt.Errorf("更新器尚未初始化")
	}
	trimmed := strings.TrimSpace(version)
	if trimmed != "" {
		currentView := a.buildUpdateStateView()
		if currentView.Base.RollbackRequired {
			return currentView, fmt.Errorf("当前底座版本已被撤回，必须回退至稳定版，不可忽略")
		}
	}
	a.updateMgr.mu.Lock()
	next := a.updateMgr.prefs.Clone()
	next.IgnoredBaseVersion = trimmed
	a.updateMgr.prefs = next
	a.updateMgr.mu.Unlock()

	if err := a.updateMgr.savePrefsSnapshot(); err != nil {
		return a.buildUpdateStateView(), fmt.Errorf("保存忽略版本设置失败：%w", err)
	}
	view := a.buildUpdateStateView()
	a.emit("updater:state", view)
	return view, nil
}

// UpdatePluginOnline 下载、预解压并在不断播的情况下热更新（或强制回退已撤回版本）单个已安装插件。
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
	release, targetChannel, isRollback, err := a.resolvePluginDownloadTarget(name, current.Version)
	if err != nil {
		return a.snapshot(), err
	}
	if isRollback {
		if cmp, cErr := updater.CompareVersionStrings(current.Version, release.Version, true); cErr == nil && cmp == 0 {
			return a.snapshot(), fmt.Errorf("目标回退版本 %s 与当前版本相同", release.Version)
		}
	} else {
		if err := validatePluginUpdateVersion(current.Version, release.Version); err != nil {
			return a.snapshot(), err
		}
	}
	compat := evaluatePluginCompatibility(release, a.updateMgr.effectiveBaseVersion())
	if !compat.Compatible {
		return a.snapshot(), fmt.Errorf("%s", compat.IncompatReason)
	}

	client, err := a.updateMgr.newClientForChannel(targetChannel)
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
	if isRollback {
		if _, _, stillRollback, rErr := a.resolvePluginDownloadTarget(name, latestInstalled.Version); rErr != nil || !stillRollback {
			return a.snapshot(), fmt.Errorf("插件版本状态已变更，无法继续回退")
		}
		if cmp, cErr := updater.CompareVersionStrings(latestInstalled.Version, staged.Manifest.Version, true); cErr == nil && cmp == 0 {
			return a.snapshot(), fmt.Errorf("目标回退版本 %s 与当前版本相同", staged.Manifest.Version)
		}
	} else {
		if err := validatePluginUpdateVersion(latestInstalled.Version, staged.Manifest.Version); err != nil {
			return a.snapshot(), err
		}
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
		Message: fmt.Sprintf("已切换至 v%s", installed.Version),
		Percent: 100,
	})

	if refreshErr != nil {
		return snap, fmt.Errorf("插件已切换至 v%s，但重新扫描失败：%w", installed.Version, refreshErr)
	}
	if restartErr != nil {
		a.appendLog(fmt.Sprintf("插件 %s 已切换至 v%s，但自动重启失败：%v", name, installed.Version, restartErr))
		return snap, fmt.Errorf("插件已切换至 v%s，但自动重启失败：%w", installed.Version, restartErr)
	}
	if isRollback {
		a.appendLog(fmt.Sprintf("已将已撤回插件 %s 从 %s 回退至稳定版 %s（本地配置与数据已完整保留）", name, current.Version, installed.Version))
	} else if wasRunning {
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
	a.updateMgr.mu.RLock()
	ch := a.updateMgr.channel
	manifestCh := updater.ChannelStable
	if a.updateMgr.manifest != nil {
		manifestCh = a.updateMgr.manifest.Channel
	}
	a.updateMgr.mu.RUnlock()
	if ch == updater.ChannelStable && release.IsBeta() {
		return a.snapshot(), fmt.Errorf("稳定通道不允许安装测试版插件 %s v%s", name, release.Version)
	}
	compat := evaluatePluginCompatibility(release, a.updateMgr.effectiveBaseVersion())
	if !compat.Compatible {
		return a.snapshot(), fmt.Errorf("%s", compat.IncompatReason)
	}

	client, err := a.updateMgr.newClientForChannel(manifestCh)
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
	if target.Name != name {
		return a.snapshot(), fmt.Errorf("插件安装包属于 %s，与目标插件 %s 不一致", target.Name, name)
	}
	if target.Version != release.Version {
		return a.snapshot(), fmt.Errorf("插件安装包版本 %s 与签名清单版本 %s 不一致", target.Version, release.Version)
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
	if err != nil {
		a.lifecycleMu.Unlock()
		return a.snapshot(), fmt.Errorf("导入插件 %s 失败：%w", name, err)
	}
	snap, importErr := a.finishPluginImportNoLock(manifest)
	a.lifecycleMu.Unlock()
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

// DownloadBaseUpdate 下载并暂存底座主程序更新包（或已撤回版本的稳定版回退包）。
func (a *App) DownloadBaseUpdate() (UpdateStateView, error) {
	if a.updateMgr == nil {
		return UpdateStateView{}, fmt.Errorf("更新器尚未初始化")
	}
	a.updateMgr.opMu.Lock()
	defer a.updateMgr.opMu.Unlock()

	if err := updater.CheckDirWritable(a.baseDir); err != nil {
		return a.buildUpdateStateView(), err
	}

	baseRel, targetChannel, isRollback, err := a.resolveBaseDownloadTarget()
	if err != nil {
		return a.buildUpdateStateView(), err
	}

	a.updateMgr.mu.RLock()
	existingStaged := a.updateMgr.stagedBase
	a.updateMgr.mu.RUnlock()

	baseVer := a.updateMgr.effectiveBaseVersion()
	cmp, err := updater.CompareVersionStrings(baseVer, baseRel.Version, true)
	if err != nil {
		return a.buildUpdateStateView(), err
	}
	if isRollback {
		if cmp == 0 {
			return a.buildUpdateStateView(), fmt.Errorf("目标回退版本 v%s 与当前版本相同", baseRel.Version)
		}
	} else if cmp >= 0 {
		return a.buildUpdateStateView(), fmt.Errorf("当前底座 v%s 已是最新版本", baseVer)
	}

	if existingStaged != nil && existingStaged.Version == baseRel.Version {
		if _, statErr := os.Stat(existingStaged.ExePath); statErr == nil {
			a.updateMgr.mu.Lock()
			a.updateMgr.stagedBaseRollback = isRollback
			a.updateMgr.mu.Unlock()
			return a.buildUpdateStateView(), nil
		}
	}

	client, err := a.updateMgr.newClientForChannel(targetChannel)
	if err != nil {
		return a.buildUpdateStateView(), err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	zipPath, source, err := client.DownloadAsset(
		ctx,
		baseRel.AssetSpec(),
		baseVer,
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
	a.updateMgr.stagedBaseRollback = isRollback
	a.updateMgr.mu.Unlock()

	if isRollback {
		a.appendLog(fmt.Sprintf("稳定回退版底座 v%s 已下载校验就绪（来源：%s），重启后生效且保留全部本地配置", baseRel.Version, source))
	} else {
		a.appendLog(fmt.Sprintf("底座 v%s 已下载校验就绪（来源：%s），可随时重启生效", baseRel.Version, source))
	}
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
	isRollback := a.updateMgr.stagedBaseRollback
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
		Rollback:       isRollback,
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
		if len(runningNames) > 0 {
			a.restorePluginsAfterFailedBaseUpdate(runningNames)
		}
		a.emit("app:snapshot", a.snapshot())
		return err
	}

	a.updateMgr.mu.Lock()
	a.updateMgr.stagedBase = nil
	a.updateMgr.stagedBaseRollback = false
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

func (a *App) restorePluginsAfterFailedBaseUpdate(names []string) {
	a.lifecycleMu.Lock()
	defer a.lifecycleMu.Unlock()
	if a.closing.Load() {
		return
	}
	for _, name := range names {
		a.mu.RLock()
		manifest, exists := a.manifests[name]
		enabled := exists && plugin.IsEnabled(manifest, a.cfg.Enabled)
		a.mu.RUnlock()
		if !enabled {
			continue
		}
		if err := a.startPluginNoLock(name); err != nil {
			a.appendLog(fmt.Sprintf("底座更新回滚后自动恢复插件「%s」失败：%v", name, err))
		}
	}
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

	if state.Reason == "elevation" {
		a.appendLog(fmt.Sprintf("底座已切换为管理员身份运行（自动恢复 %d 个运行中插件）", len(restored)))
	} else if state.ToVersion != "" {
		if state.Rollback {
			a.appendLog(fmt.Sprintf(
				"底座已从已撤回版本 v%s 安全回退至稳定版 v%s（配置与插件数据已完整保留，自动恢复 %d 个运行中插件）",
				state.FromVersion,
				state.ToVersion,
				len(restored),
			))
		} else {
			a.appendLog(fmt.Sprintf(
				"底座已完成在线更新：v%s -> v%s（自动恢复 %d 个运行中插件）",
				state.FromVersion,
				state.ToVersion,
				len(restored),
			))
		}
	}
	a.emitSnapshot()
	notice := UpdateResumedNotice{
		Reason:         state.Reason,
		FromVersion:    state.FromVersion,
		ToVersion:      state.ToVersion,
		Rollback:       state.Rollback,
		RestoredCount:  len(restored),
		RestoredNames:  restored,
		FailedMessages: failed,
	}
	a.startupPromptMu.Lock()
	ready := a.frontendReady.Load()
	if !ready {
		copyNotice := notice
		a.pendingResumedNotice = &copyNotice
	}
	a.startupPromptMu.Unlock()
	if ready && !a.closing.Load() {
		a.emit("updater:resumed", notice)
	}
}

func (a *App) resolveBaseDownloadTarget() (updater.BaseRelease, string, bool, error) {
	a.updateMgr.mu.RLock()
	manifest := a.updateMgr.manifest
	stableManifest := a.updateMgr.stableManifest
	channel := a.updateMgr.channel
	baseVer := a.updateMgr.baseVersion
	if strings.TrimSpace(baseVer) == "" {
		baseVer = appVersion
	}
	a.updateMgr.mu.RUnlock()

	if manifest == nil && stableManifest == nil {
		return updater.BaseRelease{}, "", false, fmt.Errorf("当前没有可用的底座清单信息，请先检查更新")
	}

	yanked := (manifest != nil && manifest.Base.IsVersionYanked(baseVer)) ||
		(stableManifest != nil && stableManifest.Base.IsVersionYanked(baseVer))

	if yanked {
		if manifest != nil && manifest.Base != nil && !manifest.Base.IsBeta() && !manifest.Base.IsVersionYanked(manifest.Base.Version) {
			return *manifest.Base, manifest.Channel, true, nil
		}
		if stableManifest != nil && stableManifest.Base != nil && !stableManifest.Base.IsBeta() && !stableManifest.Base.IsVersionYanked(stableManifest.Base.Version) {
			return *stableManifest.Base, updater.ChannelStable, true, nil
		}
		return updater.BaseRelease{}, "", false, fmt.Errorf("当前底座版本 v%s 已被撤回，但暂未找到可用的稳定回退版本", baseVer)
	}

	if manifest == nil || manifest.Base == nil {
		return updater.BaseRelease{}, "", false, fmt.Errorf("当前没有可用的底座清单信息，请先检查更新")
	}
	if channel == updater.ChannelStable && manifest.Base.IsBeta() {
		return updater.BaseRelease{}, "", false, fmt.Errorf("稳定通道不允许更新至测试版底座 v%s", manifest.Base.Version)
	}
	targetCh := manifest.Channel
	if targetCh == "" {
		targetCh = channel
	}
	return *manifest.Base, targetCh, false, nil
}

func (a *App) resolvePluginDownloadTarget(name, currentVersion string) (updater.PluginRelease, string, bool, error) {
	a.updateMgr.mu.RLock()
	manifest := a.updateMgr.manifest
	stableManifest := a.updateMgr.stableManifest
	channel := a.updateMgr.channel
	a.updateMgr.mu.RUnlock()

	if manifest == nil && stableManifest == nil {
		return updater.PluginRelease{}, "", false, fmt.Errorf("尚未获取在线更新清单，请先检查更新")
	}

	var curRel updater.PluginRelease
	var hasCur bool
	var curManifestCh string
	if manifest != nil {
		curRel, hasCur = manifest.Plugins[name]
		curManifestCh = manifest.Channel
	}
	var stableRel updater.PluginRelease
	var hasStable bool
	if stableManifest != nil {
		stableRel, hasStable = stableManifest.Plugins[name]
	}

	yanked := (hasCur && curRel.IsVersionYanked(currentVersion)) ||
		(hasStable && stableRel.IsVersionYanked(currentVersion))
	if yanked {
		if hasCur && !curRel.IsBeta() && !curRel.IsVersionYanked(curRel.Version) {
			return curRel, curManifestCh, true, nil
		}
		if hasStable && !stableRel.IsBeta() && !stableRel.IsVersionYanked(stableRel.Version) {
			return stableRel, updater.ChannelStable, true, nil
		}
		return updater.PluginRelease{}, "", false, fmt.Errorf("插件 %s 当前版本 v%s 已被撤回，但暂未找到可用的稳定回退版本", name, currentVersion)
	}

	if !hasCur {
		return updater.PluginRelease{}, "", false, fmt.Errorf("在线更新清单中未找到插件 %s", name)
	}
	if channel == updater.ChannelStable && curRel.IsBeta() {
		return updater.PluginRelease{}, "", false, fmt.Errorf("稳定通道不允许更新至测试版插件 %s v%s", name, curRel.Version)
	}
	if curManifestCh == "" {
		curManifestCh = channel
	}
	return curRel, curManifestCh, false, nil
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
			Channel: updater.ChannelStable,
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
	channel := a.updateMgr.channel
	manifest := a.updateMgr.manifest
	stableManifest := a.updateMgr.stableManifest
	stagedBase := a.updateMgr.stagedBase
	keyConfigured := len(a.updateMgr.publicKeys) > 0
	baseVer := a.updateMgr.baseVersion
	if strings.TrimSpace(baseVer) == "" {
		baseVer = appVersion
	}
	a.updateMgr.mu.RUnlock()

	if normCh, err := updater.NormalizeChannel(channel); err == nil {
		channel = normCh
	} else {
		channel = updater.ChannelStable
	}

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

	baseYanked := (manifest != nil && manifest.Base.IsVersionYanked(baseVer)) ||
		(stableManifest != nil && stableManifest.Base.IsVersionYanked(baseVer))
	if baseYanked {
		baseView.CurrentYanked = true
		var rollbackTarget *updater.BaseRelease
		if manifest != nil && manifest.Base != nil && !manifest.Base.IsBeta() && !manifest.Base.IsVersionYanked(manifest.Base.Version) {
			rollbackTarget = manifest.Base
		} else if stableManifest != nil && stableManifest.Base != nil && !stableManifest.Base.IsBeta() && !stableManifest.Base.IsVersionYanked(stableManifest.Base.Version) {
			rollbackTarget = stableManifest.Base
		}
		if rollbackTarget != nil {
			baseView.RollbackRequired = true
			baseView.RollbackTargetVersion = rollbackTarget.Version
			baseView.LatestVersion = rollbackTarget.Version
			baseView.LatestStability = updater.StabilityStable
			baseView.Changelog = rollbackTarget.Changelog
			baseView.Size = rollbackTarget.Size
			baseView.AssetID = rollbackTarget.AssetID
			baseView.UpdateAvailable = true
			baseView.Ignored = false
		}
	} else if manifest != nil && manifest.Base != nil {
		b := manifest.Base
		if !(channel == updater.ChannelStable && b.IsBeta()) {
			baseView.LatestVersion = b.Version
			baseView.LatestStability = b.EffectiveStability()
			baseView.Changelog = b.Changelog
			baseView.Size = b.Size
			baseView.AssetID = b.AssetID
			if cmp, err := updater.CompareVersionStrings(baseVer, b.Version, true); err == nil {
				if cmp < 0 {
					baseView.UpdateAvailable = true
					baseView.Ignored = strings.TrimSpace(prefs.IgnoredBaseVersion) == b.Version
				} else if cmp == 0 && b.IsBeta() {
					baseView.CurrentIsBeta = true
				}
			}
		}
	}

	pluginViews := make(map[string]PluginUpdateView, len(installed))
	installable := make([]InstallablePluginView, 0)
	forceRollback := baseView.RollbackRequired

	if manifest != nil || stableManifest != nil {
		for name, local := range installed {
			var rel updater.PluginRelease
			var hasCur bool
			if manifest != nil {
				rel, hasCur = manifest.Plugins[name]
			}
			var stableRel updater.PluginRelease
			var hasStable bool
			if stableManifest != nil {
				stableRel, hasStable = stableManifest.Plugins[name]
			}
			if !hasCur && !hasStable {
				continue
			}

			yanked := (hasCur && rel.IsVersionYanked(local.Version)) ||
				(hasStable && stableRel.IsVersionYanked(local.Version))
			if yanked {
				var target updater.PluginRelease
				foundTarget := false
				if hasCur && !rel.IsBeta() && !rel.IsVersionYanked(rel.Version) {
					target = rel
					foundTarget = true
				} else if hasStable && !stableRel.IsBeta() && !stableRel.IsVersionYanked(stableRel.Version) {
					target = stableRel
					foundTarget = true
				}
				if foundTarget {
					compat := evaluatePluginCompatibility(target, baseVer)
					forceRollback = true
					pluginViews[name] = PluginUpdateView{
						Name:                  name,
						DisplayName:           firstNonEmptyString(target.DisplayName, local.Label()),
						CurrentVersion:        local.Version,
						LatestVersion:         target.Version,
						LatestStability:       updater.StabilityStable,
						CurrentYanked:         true,
						RollbackRequired:      true,
						RollbackTargetVersion: target.Version,
						UpdateAvailable:       true,
						Compatible:            compat.Compatible,
						RequiresBaseUpdate:    compat.RequiresBaseUpdate,
						MinBaseVersion:        target.MinBaseVersion,
						IncompatReason:        compat.IncompatReason,
						Changelog:             target.Changelog,
						Size:                  target.Size,
						AssetID:               target.AssetID,
						LicenseRequired:       target.LicenseRequired,
						PurchaseURL:           strings.TrimSpace(target.PurchaseURL),
						ConsoleURL:            strings.TrimSpace(target.ConsoleURL),
					}
					continue
				}
				pluginViews[name] = PluginUpdateView{
					Name:           name,
					DisplayName:    local.Label(),
					CurrentVersion: local.Version,
					CurrentYanked:  true,
					IncompatReason: fmt.Sprintf("当前版本 v%s 已被撤回，暂未找到可用的稳定回退版本", local.Version),
				}
				continue
			}

			if !hasCur {
				continue
			}
			if channel == updater.ChannelStable && rel.IsBeta() {
				continue
			}
			compat := evaluatePluginCompatibility(rel, baseVer)
			available := false
			currentIsBeta := false
			if cmp, err := updater.CompareVersionStrings(local.Version, rel.Version, true); err == nil {
				if cmp < 0 {
					available = true
				} else if cmp == 0 && rel.IsBeta() {
					currentIsBeta = true
				}
			}
			pluginViews[name] = PluginUpdateView{
				Name:               name,
				DisplayName:        firstNonEmptyString(rel.DisplayName, local.Label()),
				CurrentVersion:     local.Version,
				LatestVersion:      rel.Version,
				LatestStability:    rel.EffectiveStability(),
				CurrentIsBeta:      currentIsBeta,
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
				ConsoleURL:         strings.TrimSpace(rel.ConsoleURL),
			}
		}

		if manifest != nil {
			remoteNames := make([]string, 0, len(manifest.Plugins))
			for name := range manifest.Plugins {
				if _, exists := installed[name]; !exists {
					if channel == updater.ChannelStable && manifest.Plugins[name].IsBeta() {
						continue
					}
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
					Stability:          rel.EffectiveStability(),
					Compatible:         compat.Compatible,
					RequiresBaseUpdate: compat.RequiresBaseUpdate,
					MinBaseVersion:     rel.MinBaseVersion,
					IncompatReason:     compat.IncompatReason,
					Changelog:          rel.Changelog,
					Size:               rel.Size,
					AssetID:            rel.AssetID,
					LicenseRequired:    rel.LicenseRequired,
					PurchaseURL:        strings.TrimSpace(rel.PurchaseURL),
					ConsoleURL:         strings.TrimSpace(rel.ConsoleURL),
				})
			}
		}
	}

	return UpdateStateView{
		Checking:              checking,
		CheckedAt:             prefs.LastCheckedAt,
		LastError:             lastError,
		KeyConfigured:         keyConfigured,
		AutoCheckOnStartup:    prefs.AutoCheckOnStartup,
		AllowFallbackMirror:   prefs.AllowFallbackMirror,
		Channel:               channel,
		ForceRollbackRequired: forceRollback,
		Base:                  baseView,
		Plugins:               pluginViews,
		InstallablePlugins:    installable,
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
	if view.ForceRollbackRequired {
		return true
	}
	if view.Channel == updater.ChannelBeta {
		return false
	}
	if view.Base.UpdateAvailable && !view.Base.Ignored && view.Base.LatestStability != updater.StabilityBeta {
		return true
	}
	for _, pl := range view.Plugins {
		if pl.UpdateAvailable && pl.LatestStability != updater.StabilityBeta {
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
