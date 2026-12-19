package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"lockchain-base/internal/appdirs"
	"lockchain-base/internal/config"
	"lockchain-base/internal/events"
	"lockchain-base/internal/live"
	"lockchain-base/internal/plugin"
)

const (
	appName          = "SrelmB站玩法连接器"
	pluginAPIVersion = plugin.CurrentPluginAPIVersion
	maxLogRows       = 500
)

var appVersion = "1.4.2"

type App struct {
	ctxMu sync.RWMutex
	ctx   context.Context

	baseDir string
	dataDir string
	cfgPath string
	auth    *live.AuthManager

	mu            sync.RWMutex
	cfg           config.Config
	manifests     map[string]plugin.Manifest
	runnings      map[string]*plugin.Running
	lastError     map[string]string
	states        map[string]map[string]any
	licenseStates map[string]PluginLicenseStatus
	restartCounts map[string]int
	manifestErr   string

	logMu sync.Mutex
	logs  []string

	pendingMu sync.Mutex
	pending   map[string]pendingRequest
	reqSeq    atomic.Uint64

	lifecycleMu       sync.Mutex
	configMu          sync.Mutex
	pluginDataLocksMu sync.Mutex
	pluginDataLocks   map[string]*sync.Mutex
	pluginInstanceSeq uint64
	pluginInstances   map[string]uint64
	closing           atomic.Bool
	quitting          atomic.Bool
	closePrompt       atomic.Bool
	frontendReady     atomic.Bool

	configBroken     bool
	configBackupPath string

	trayMu     sync.Mutex
	trayStop   func()
	trayActive atomic.Bool

	liveLifecycleMu sync.Mutex
	liveMu          sync.RWMutex
	liveGeneration  uint64
	liveSupervisor  *live.Supervisor
	avatarResolver  *live.AvatarResolver
	liveStatus      live.ConnectionStatus
	liveEvents      []LiveEventView
	liveDeduper     liveEventDeduper

	dispatchQueue  chan events.Event
	dispatchStop   chan struct{}
	dispatchDone   chan struct{}
	dispatchMu     sync.Mutex
	dispatchActive atomic.Bool

	afterUpdate          bool
	restartingAdmin      atomic.Bool
	isElevatedFn         func() bool
	launchAdminFn        func(exePath string, args []string) error
	adminExitFn          func(code int)
	updateMgr            *updateManager
	startupPromptMu      sync.Mutex
	pendingStartupPrompt *UpdateStateView
	pendingResumedNotice *UpdateResumedNotice
}

func (a *App) lockPluginData(name string) func() {
	a.pluginDataLocksMu.Lock()
	if a.pluginDataLocks == nil {
		a.pluginDataLocks = map[string]*sync.Mutex{}
	}
	mu := a.pluginDataLocks[name]
	if mu == nil {
		mu = &sync.Mutex{}
		a.pluginDataLocks[name] = mu
	}
	a.pluginDataLocksMu.Unlock()
	mu.Lock()
	return mu.Unlock
}

type pendingRequest struct {
	pluginName string
	ch         chan map[string]any
}

type AppInfo struct {
	Name       string `json:"name"`
	Version    string `json:"version"`
	IsElevated bool   `json:"isElevated"`
}

type LiveView struct {
	Enabled              bool            `json:"enabled"`
	Room                 string          `json:"room"`
	CredentialConfigured bool            `json:"credentialConfigured"`
	Status               string          `json:"status"`
	ConnectionState      string          `json:"connectionState"`
	RealRoom             int64           `json:"realRoom"`
	AnchorUID            int64           `json:"anchorUid"`
	LastConnectedAt      string          `json:"lastConnectedAt"`
	LastErrorCode        string          `json:"lastErrorCode"`
	StatusDetail         string          `json:"statusDetail"`
	Popularity           uint32          `json:"popularity"`
	ReconnectCount       int             `json:"reconnectCount"`
	Terminal             bool            `json:"terminal"`
	LastEventKind        string          `json:"lastEventKind"`
	LastEventAt          string          `json:"lastEventAt"`
	Events               []LiveEventView `json:"events"`
}

type PluginLicenseStatus struct {
	State             string `json:"state"`
	MaskedKey         string `json:"maskedKey,omitempty"`
	ActivatedAt       string `json:"activatedAt,omitempty"`
	UnbindAvailableAt string `json:"unbindAvailableAt,omitempty"`
	Message           string `json:"message,omitempty"`
}

type PluginView struct {
	Name           string                 `json:"name"`
	DisplayName    string                 `json:"displayName"`
	Version        string                 `json:"version"`
	Enabled        bool                   `json:"enabled"`
	Running        bool                   `json:"running"`
	Crashed        bool                   `json:"crashed"`
	Status         string                 `json:"status"`
	LastError      string                 `json:"lastError"`
	Subscribe      []string               `json:"subscribe"`
	Permissions    map[string]bool        `json:"permissions,omitempty"`
	MinBaseVersion string                 `json:"minBaseVersion,omitempty"`
	License        *plugin.LicenseConfig  `json:"license,omitempty"`
	LicenseState   *PluginLicenseStatus   `json:"licenseState,omitempty"`
	ConfigSchema   map[string]any         `json:"configSchema"`
	Actions        []plugin.Action        `json:"actions"`
	StatusFields   []plugin.StatusField   `json:"statusFields"`
	EditableFiles  []plugin.EditableFile  `json:"editableFiles"`
	State          map[string]any         `json:"state"`
	Stats          PluginRuntimeStats     `json:"stats"`
}

type PluginRuntimeStats struct {
	EventsSent        uint64  `json:"eventsSent"`
	EventsDropped     uint64  `json:"eventsDropped"`
	QueueDepth        int     `json:"queueDepth"`
	QueueCapacity     int     `json:"queueCapacity"`
	AvgWriteLatencyMs float64 `json:"avgWriteLatencyMs"`
	LastHeartbeatAt   string  `json:"lastHeartbeatAt"`
	HeartbeatFailures uint64  `json:"heartbeatFailures"`
	HeartbeatsSent    uint64  `json:"heartbeatsSent"`
	HeartbeatsAcked   uint64  `json:"heartbeatsAcked"`
	RestartCount      int     `json:"restartCount"`
}

type Snapshot struct {
	App        AppInfo       `json:"app"`
	PluginsDir string        `json:"pluginsDir"`
	Auth       live.AuthView `json:"auth"`
	Live       LiveView      `json:"live"`
	Plugins    []PluginView  `json:"plugins"`
	Logs       []string      `json:"logs"`
}

type PluginFileView struct {
	Path          string `json:"path"`
	Label         string `json:"label"`
	Description   string `json:"description"`
	ReloadCommand string `json:"reloadCommand"`
	Content       string `json:"content"`
	Error         string `json:"error"`
}

type PluginDetail struct {
	Plugin     PluginView              `json:"plugin"`
	Config     map[string]any          `json:"config"`
	Files      []PluginFileView        `json:"files"`
	ConfigErr  string                  `json:"configError"`
	EventRules *EventRuleEditorView    `json:"eventRules,omitempty"`
	Onboarding *plugin.OnboardingGuide `json:"onboarding,omitempty"`
}

type SimulationResult struct {
	Message  string   `json:"message"`
	Targets  []string `json:"targets"`
	Snapshot Snapshot `json:"snapshot"`
}

type SimulatorRequest struct {
	Kind          string  `json:"kind"`
	Text          string  `json:"text,omitempty"`
	UID           int64   `json:"uid,omitempty"`
	Uname         string  `json:"uname,omitempty"`
	Face          string  `json:"face,omitempty"`
	GiftName      string  `json:"giftName,omitempty"`
	BlindGiftName string  `json:"blindGiftName,omitempty"`
	Quantity      int64   `json:"quantity,omitempty"`
	UnitPrice     float64 `json:"unitPrice,omitempty"`
	GuardLevel    int     `json:"guardLevel,omitempty"`
	Amount        float64 `json:"amount,omitempty"`
	InteractType  int     `json:"interactType,omitempty"`
}

func NewApp() *App {
	baseDir, baseErr := applicationDir()
	dirs := appdirs.New(baseDir)
	dirErr := dirs.Ensure()
	cfgPath := dirs.ConfigPath()
	a := &App{
		baseDir:         baseDir,
		dataDir:         dirs.DataDir(),
		cfgPath:         cfgPath,
		manifests:       map[string]plugin.Manifest{},
		runnings:        map[string]*plugin.Running{},
		avatarResolver:  live.NewAvatarResolver(live.AvatarResolverOptions{}),
		lastError:       map[string]string{},
		states:          map[string]map[string]any{},
		licenseStates:   map[string]PluginLicenseStatus{},
		restartCounts:   map[string]int{},
		pending:         map[string]pendingRequest{},
		pluginInstances: map[string]uint64{},
		dispatchQueue:   make(chan events.Event, 256),
		dispatchStop:    make(chan struct{}),
		dispatchDone:    make(chan struct{}),
		liveStatus: live.ConnectionStatus{
			State:        live.ConnectionIdle,
			StatusDetail: "尚未连接",
		},
	}
	if baseErr != nil {
		a.appendLog("工作目录检测失败：" + baseErr.Error())
	}
	if dirErr != nil {
		a.appendLog("程序数据目录初始化失败：" + dirErr.Error())
	}

	cfg, err := config.Load(a.cfgPath)
	cfgLoaded := err == nil
	switch {
	case err == nil:
	case os.IsNotExist(err):
		cfg = config.Default()
	default:
		quarantined, qErr := config.QuarantineCorruptFile(a.cfgPath)
		if qErr == nil {
			a.configBackupPath = quarantined
			a.appendLog("配置文件已损坏，已隔离为 " + quarantined + "，已使用默认值，请检查隔离文件后重新配置")
		} else {
			a.configBroken = true
			a.configBackupPath = a.cfgPath
			a.appendLog("配置文件已损坏且隔离失败，已使用默认值并暂停自动保存以保护数据：" + qErr.Error())
		}
		cfg = config.Default()
	}
	if !cfgLoaded {
		if saveErr := a.saveAppConfig(cfg); saveErr != nil {
			a.appendLog("便携配置保存失败：" + saveErr.Error())
		}
	}
	a.cfg = cfg
	auth, authErr := live.NewAuthManager(live.AuthOptions{
		Store: live.NewSessionStore(dirs.SessionPath()),
	})
	if authErr != nil {
		a.appendLog("B站登录组件初始化失败：" + authErr.Error())
	} else {
		a.auth = auth
	}
	if err := a.refreshPluginManifests(); err != nil {
		a.appendLog("插件信息加载失败：" + err.Error())
	}
	a.isElevatedFn = isProcessElevated
	a.launchAdminFn = launchElevatedSelf
	a.adminExitFn = os.Exit
	a.updateMgr = newUpdateManager(a)
	return a
}

func (a *App) startup(ctx context.Context) {
	a.ctxMu.Lock()
	a.ctx = ctx
	a.ctxMu.Unlock()
	if a.isElevated() {
		a.appendLog(appName + " 已启动（管理员权限）")
	} else {
		a.appendLog(appName + " 已启动（普通权限）")
	}
	a.startEventDispatcher()
	if err := a.startTray(); err != nil {
		a.appendLog("托盘初始化失败：" + err.Error())
	}
	if a.auth != nil {
		go func() {
			a.auth.Restore(ctx)
			a.emitSnapshot()
			a.autoConnectSavedLive()
		}()
	}
	if a.updateMgr != nil {
		go a.handlePostUpdateStartup()
		if a.updateMgr.autoCheckEnabled() {
			go func() {
				time.Sleep(2 * time.Second)
				if a.closing.Load() {
					return
				}
				view, err := a.checkUpdatesInternal(false)
				if err != nil || a.closing.Load() || !hasActionableStartupUpdate(view) {
					return
				}
				a.startupPromptMu.Lock()
				ready := a.frontendReady.Load()
				if !ready {
					copyView := view
					a.pendingStartupPrompt = &copyView
				}
				a.startupPromptMu.Unlock()
				if ready && !a.closing.Load() {
					a.emit("updater:startup-prompt", view)
				}
			}()
		}
	}
}

func (a *App) shutdown(context.Context) {
	a.closing.Store(true)
	a.stopTray()
	a.liveLifecycleMu.Lock()
	a.stopLive()
	a.liveLifecycleMu.Unlock()
	a.stopEventDispatcher()
	a.lifecycleMu.Lock()
	defer a.lifecycleMu.Unlock()
	a.mu.RLock()
	names := make([]string, 0, len(a.runnings))
	for name := range a.runnings {
		names = append(names, name)
	}
	a.mu.RUnlock()
	if len(names) == 0 {
		return
	}
	sort.Strings(names)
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
	case <-time.After(20 * time.Second):
		a.appendLog("退出超时：部分插件停止超时，已继续退出")
	}
}

func (a *App) onBeforeClose(ctx context.Context) bool {
	if a.quitting.Load() || !a.frontendReady.Load() {
		return false
	}
	trayAvailable := a.trayActive.Load() && IsSystemTrayAlive()
	if !a.closePrompt.CompareAndSwap(false, true) {
		a.emit("app:close-request", map[string]any{"trayAvailable": trayAvailable})
		return true
	}
	a.emit("app:close-request", map[string]any{"trayAvailable": trayAvailable})
	return true
}

// ResolveCloseAction 由应用内关闭弹窗调用。Windows 原生 MessageDialog
// 只能稳定返回“是/否”，无法表达三个业务选项，因此关闭流程由前端弹窗决定。
func (a *App) ResolveCloseAction(action string) error {
	a.closePrompt.Store(false)
	switch strings.TrimSpace(strings.ToLower(action)) {
	case "exit":
		a.quitting.Store(true)
		runtime.Quit(a.ctxOrBackground())
		return nil
	case "minimize":
		trayAvailable := a.trayActive.Load() && IsSystemTrayAlive()
		if !trayAvailable {
			return fmt.Errorf("系统托盘当前不可用")
		}
		runtime.WindowHide(a.ctxOrBackground())
		a.appendLog("窗口已最小化到托盘")
		return nil
	case "cancel":
		return nil
	default:
		return fmt.Errorf("未知的关闭选项：%s", action)
	}
}

func (a *App) showWindow() {
	a.ctxMu.RLock()
	ctx := a.ctx
	a.ctxMu.RUnlock()
	if ctx == nil {
		return
	}
	runtime.WindowShow(ctx)
	runtime.WindowUnminimise(ctx)
}

func (a *App) quitFromTray() {
	a.quitting.Store(true)
	runtime.Quit(a.ctxOrBackground())
}

func (a *App) startTray() error {
	stop, err := startSystemTray(
		a.showWindow,
		func() {
			go func() {
				_, _ = a.StopAllPlugins()
			}()
		},
		a.quitFromTray,
	)
	if err != nil {
		return err
	}
	a.trayMu.Lock()
	a.trayStop = stop
	a.trayMu.Unlock()
	a.trayActive.Store(true)
	return nil
}

func (a *App) stopTray() {
	a.trayMu.Lock()
	stop := a.trayStop
	a.trayStop = nil
	a.trayMu.Unlock()
	a.trayActive.Store(false)
	if stop != nil {
		stop()
	}
}

func (a *App) GetSnapshot() (Snapshot, error) {
	a.startupPromptMu.Lock()
	a.frontendReady.Store(true)
	pendingPrompt := a.pendingStartupPrompt
	a.pendingStartupPrompt = nil
	pendingResumed := a.pendingResumedNotice
	a.pendingResumedNotice = nil
	a.startupPromptMu.Unlock()
	if pendingResumed != nil && !a.closing.Load() {
		go func(notice UpdateResumedNotice) {
			time.Sleep(100 * time.Millisecond)
			if !a.closing.Load() {
				a.emit("updater:resumed", notice)
			}
		}(*pendingResumed)
	}
	if pendingPrompt != nil && !a.closing.Load() {
		go func(view UpdateStateView) {
			time.Sleep(100 * time.Millisecond)
			if !a.closing.Load() {
				a.emit("updater:startup-prompt", view)
			}
		}(*pendingPrompt)
	}
	return a.snapshot(), nil
}

func (a *App) RefreshPlugins() (Snapshot, error) {
	a.lifecycleMu.Lock()
	defer a.lifecycleMu.Unlock()

	refreshErr := a.refreshPluginManifests()
	a.stopPluginsWithoutManifestNoLock()
	snap := a.snapshot()
	a.emit("app:snapshot", snap)
	if refreshErr != nil {
		return snap, fmt.Errorf("刷新插件列表失败：%w", refreshErr)
	}
	return snap, nil
}

func (a *App) SaveLiveConnection(room string, enabled bool) (Snapshot, error) {
	room, err := normalizeLiveRoom(room, !enabled)
	if err != nil {
		return a.snapshot(), err
	}

	if err := a.updateAppConfig(func(next *config.Config) error {
		next.Live.Room = room
		next.Live.Enabled = enabled
		return nil
	}); err != nil {
		return a.snapshot(), fmt.Errorf("保存直播连接失败：%w", err)
	}
	if enabled {
		a.appendLog("默认直播间已保存，下次启动将自动连接")
	} else {
		a.appendLog("默认直播间已保存，自动连接未启用")
	}
	snap := a.snapshot()
	a.emit("app:snapshot", snap)
	return snap, nil
}

func (a *App) ClearLogs() Snapshot {
	a.logMu.Lock()
	a.logs = nil
	a.logMu.Unlock()
	snap := a.snapshot()
	a.emit("app:snapshot", snap)
	return snap
}

func (a *App) snapshot() Snapshot {
	a.mu.RLock()
	cfg := cloneConfig(a.cfg)
	manifests := make(map[string]plugin.Manifest, len(a.manifests))
	for name, manifest := range a.manifests {
		manifests[name] = manifest
	}
	runnings := make(map[string]*plugin.Running, len(a.runnings))
	for name, running := range a.runnings {
		runnings[name] = running
	}
	lastErrors := make(map[string]string, len(a.lastError))
	for name, message := range a.lastError {
		lastErrors[name] = message
	}
	states := make(map[string]map[string]any, len(a.states))
	for name, state := range a.states {
		states[name] = cloneMap(state)
	}
	licenseStates := make(map[string]PluginLicenseStatus, len(a.licenseStates))
	for name, lic := range a.licenseStates {
		licenseStates[name] = lic
	}
	restartCounts := make(map[string]int, len(a.restartCounts))
	for name, count := range a.restartCounts {
		restartCounts[name] = count
	}
	a.mu.RUnlock()

	names := make([]string, 0, len(manifests))
	for name := range manifests {
		names = append(names, name)
	}
	sort.Strings(names)
	plugins := make([]PluginView, 0, len(names))
	for _, name := range names {
		manifest := manifests[name]
		running, exists := runnings[name]
		isRunning := exists && running != nil && !running.Crashed()
		crashed := exists && running != nil && running.Crashed()
		enabled := plugin.IsEnabled(manifest, cfg.Enabled)
		status := "待启动"
		switch {
		case !enabled:
			status = "已停用"
		case isRunning:
			status = "运行中"
		case lastErrors[name] != "":
			status = "异常退出"
		case crashed:
			status = "异常退出"
		}
		stats := PluginRuntimeStats{RestartCount: restartCounts[name]}
		if isRunning {
			runtimeStats := running.Stats()
			stats.EventsSent = runtimeStats.EventsSent
			stats.EventsDropped = runtimeStats.EventsDropped
			stats.QueueDepth = runtimeStats.QueueDepth
			stats.QueueCapacity = runtimeStats.QueueCapacity
			stats.AvgWriteLatencyMs = float64(runtimeStats.AverageWriteLatency.Microseconds()) / 1000
			if !runtimeStats.LastHeartbeatAt.IsZero() {
				stats.LastHeartbeatAt = runtimeStats.LastHeartbeatAt.UTC().Format(time.RFC3339)
			}
			stats.HeartbeatFailures = runtimeStats.HeartbeatFailures
			stats.HeartbeatsSent = runtimeStats.HeartbeatsSent
			stats.HeartbeatsAcked = runtimeStats.HeartbeatsAcked
		}
		perms := cloneBoolMap(manifest.Permissions)
		var licState *PluginLicenseStatus
		if lic, ok := licenseStates[name]; ok {
			licCopy := lic
			licState = &licCopy
		}
		displayName, mergedLicense := a.mergeOnlinePluginMeta(manifest.Name, manifest.Label(), manifest.License)
		plugins = append(plugins, PluginView{
			Name:           manifest.Name,
			DisplayName:    displayName,
			Version:        manifest.Version,
			Enabled:        enabled,
			Running:        isRunning,
			Crashed:        crashed,
			Status:         status,
			LastError:      lastErrors[name],
			Subscribe:      append([]string(nil), manifest.Subscribe...),
			Permissions:    perms,
			MinBaseVersion: manifest.MinBaseVersion,
			License:        mergedLicense,
			LicenseState:   licState,
			ConfigSchema:   manifest.ConfigSchema,
			Actions:        append([]plugin.Action(nil), manifest.Actions...),
			StatusFields:   append([]plugin.StatusField(nil), manifest.Status.Fields...),
			EditableFiles:  append([]plugin.EditableFile(nil), manifest.EditableFiles...),
			State:          cloneMap(states[name]),
			Stats:          stats,
		})
	}

	authView := live.AuthView{
		Phase:   live.QrPhaseExpired,
		Message: "登录组件未初始化",
	}
	if a.auth != nil {
		authView = a.auth.AuthStatus()
	}
	connection := a.liveConnectionView()
	liveView := LiveView{
		Enabled:              cfg.Live.Enabled,
		Room:                 cfg.Live.Room,
		CredentialConfigured: authView.Phase == live.QrPhaseSuccess,
		ConnectionState:      connection.State,
		RealRoom:             connection.RealRoom,
		AnchorUID:            connection.AnchorUID,
		LastConnectedAt:      connection.LastConnectedAt,
		LastErrorCode:        connection.LastErrorCode,
		StatusDetail:         connection.StatusDetail,
		Popularity:           connection.Popularity,
		ReconnectCount:       connection.ReconnectCount,
		Terminal:             connection.Terminal,
		LastEventKind:        connection.LastEventKind,
		LastEventAt:          connection.LastEventAt,
		Events:               connection.Events,
	}
	liveView.Status = liveViewStatus(liveView)

	return Snapshot{
		App:        AppInfo{Name: appName, Version: appVersion, IsElevated: a.isElevated()},
		PluginsDir: a.pluginsDirLabel(),
		Auth:       authView,
		Live:       liveView,
		Plugins:    plugins,
		Logs:       a.logSnapshot(),
	}
}

func liveViewStatus(view LiveView) string {
	if !view.CredentialConfigured {
		return "B站账号未登录"
	}
	switch view.ConnectionState {
	case string(live.ConnectionConnecting):
		return "正在连接直播间"
	case string(live.ConnectionAuthenticated):
		if view.RealRoom > 0 {
			return fmt.Sprintf("直播连接已认证 · 房间 %d", view.RealRoom)
		}
		return "直播连接已认证"
	case string(live.ConnectionReconnecting):
		return "直播连接中断，正在重连"
	case string(live.ConnectionError):
		if view.LastErrorCode != "" {
			return view.StatusDetail + "（" + view.LastErrorCode + "）"
		}
		return view.StatusDetail
	case string(live.ConnectionDisconnected):
		return "直播连接已断开"
	}
	switch {
	case strings.TrimSpace(view.Room) == "":
		return "尚未配置直播间"
	case view.Enabled:
		return "下次启动时将自动连接该直播间"
	default:
		return "已保存直播间，自动连接未启用"
	}
}

func (a *App) effectiveBaseVersion() string {
	if a.updateMgr != nil {
		if v := strings.TrimSpace(a.updateMgr.effectiveBaseVersion()); v != "" {
			return v
		}
	}
	return appVersion
}

func (a *App) validatePluginCompatibilityForBase(manifest plugin.Manifest) error {
	if err := plugin.ValidateContract(manifest, pluginAPIVersion, events.SchemaVersion); err != nil {
		return err
	}
	return plugin.ValidateMinBaseVersion(manifest, a.effectiveBaseVersion())
}

func (a *App) refreshPluginManifests() error {
	manifests, errs := plugin.DiscoverAll(a.pluginsDir())
	sort.Slice(manifests, func(i, j int) bool { return manifests[i].Name < manifests[j].Name })
	next := make(map[string]plugin.Manifest, len(manifests))
	for _, manifest := range manifests {
		if err := a.validatePluginCompatibilityForBase(manifest); err != nil {
			errs = append(errs, err)
			continue
		}
		next[manifest.Name] = manifest
	}

	errorText := make([]string, 0, len(errs))
	for _, err := range errs {
		errorText = append(errorText, err.Error())
	}
	currentError := strings.Join(errorText, "\n")

	a.mu.Lock()
	previousError := a.manifestErr
	a.manifests = next
	a.manifestErr = currentError
	a.mu.Unlock()

	if currentError != "" && currentError != previousError {
		a.appendLog("插件信息读取异常：" + strings.Join(errorText, "；"))
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errorText, "；"))
	}
	return nil
}

// stopPluginsWithoutManifestNoLock 停止发现失败或契约不兼容后不再出现在
// manifests 中的运行插件。调用方必须持有 lifecycleMu。
func (a *App) stopPluginsWithoutManifestNoLock() {
	a.mu.RLock()
	names := make([]string, 0, len(a.runnings))
	for name := range a.runnings {
		if _, exists := a.manifests[name]; !exists {
			names = append(names, name)
		}
	}
	a.mu.RUnlock()
	sort.Strings(names)
	for _, name := range names {
		a.stopPluginNoLock(name)
	}
}

func (a *App) pluginsDir() string {
	return filepath.Join(a.baseDir, "plugins")
}

func (a *App) pluginDataDir(name string) string {
	return appdirs.New(a.dataDir).PluginDataDir(name)
}

func (a *App) pluginsDirLabel() string {
	dir := a.pluginsDir()
	if rel, err := filepath.Rel(a.baseDir, dir); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(rel)
	}
	return dir
}

func (a *App) appendLog(message string) {
	line := time.Now().Format("15:04:05") + "  " + strings.TrimRight(message, "\r\n")
	a.logMu.Lock()
	a.logs = append(a.logs, line)
	if len(a.logs) > maxLogRows {
		a.logs = append([]string(nil), a.logs[len(a.logs)-maxLogRows:]...)
	}
	a.logMu.Unlock()
	a.emit("app:log", line)
}

func (a *App) logSnapshot() []string {
	a.logMu.Lock()
	defer a.logMu.Unlock()
	return append([]string(nil), a.logs...)
}

func (a *App) emit(name string, data ...any) {
	a.ctxMu.RLock()
	ctx := a.ctx
	a.ctxMu.RUnlock()
	if ctx == nil {
		return
	}
	runtime.EventsEmit(ctx, name, data...)
}

func (a *App) emitSnapshot() {
	a.emit("app:snapshot", a.snapshot())
}

func cloneMap(values map[string]any) map[string]any {
	if values == nil {
		return map[string]any{}
	}
	out := make(map[string]any, len(values))
	for key, value := range values {
		out[key] = value
	}
	return out
}

func cloneBoolMap(values map[string]bool) map[string]bool {
	if len(values) == 0 {
		return nil
	}
	out := make(map[string]bool, len(values))
	for key, value := range values {
		out[key] = value
	}
	return out
}

func cloneLicenseConfig(src *plugin.LicenseConfig) *plugin.LicenseConfig {
	if src == nil {
		return nil
	}
	copyCfg := *src
	return &copyCfg
}

func (a *App) saveAppConfig(cfg config.Config) error {
	a.configMu.Lock()
	defer a.configMu.Unlock()
	return a.saveAppConfigLocked(cfg)
}

// updateAppConfig 在同一临界区内完成快照修改和落盘。只有写入成功后才提交
// 内存配置，避免保存失败或并发旧快照覆盖新配置。
func (a *App) updateAppConfig(update func(*config.Config) error) error {
	a.configMu.Lock()
	defer a.configMu.Unlock()

	a.mu.RLock()
	next := cloneConfig(a.cfg)
	a.mu.RUnlock()
	if update != nil {
		if err := update(&next); err != nil {
			return err
		}
	}
	next.ConfigVersion = config.CurrentVersion
	if next.Enabled == nil {
		next.Enabled = map[string]bool{}
	}
	if err := a.saveAppConfigLocked(next); err != nil {
		return err
	}

	a.mu.Lock()
	a.cfg = next
	a.mu.Unlock()
	return nil
}

// saveAppConfigLocked 统一落盘应用配置。配置文件损坏且隔离失败时拒绝写入，
// 避免默认值覆盖损坏原文件，仅保留的隔离文件作为恢复证据。
func (a *App) saveAppConfigLocked(cfg config.Config) error {
	if a != nil && a.configBroken {
		target := a.configBackupPath
		if target == "" {
			target = a.cfgPath
		}
		return fmt.Errorf("配置文件已损坏（已保留为 %s），为保护数据已阻止自动保存，请手动检查后恢复", target)
	}
	return config.Save(a.cfgPath, cfg)
}

func cloneConfig(cfg config.Config) config.Config {
	cloned := cfg
	if cfg.Enabled != nil {
		cloned.Enabled = make(map[string]bool, len(cfg.Enabled))
		for name, enabled := range cfg.Enabled {
			cloned.Enabled[name] = enabled
		}
	}
	return cloned
}

// executableDir 返回当前可执行文件所在目录。获取失败时返回空字符串，
// 调用方应视为无便携目录可用，禁止回退到 CWD 祖先。
func executableDir() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	dir, err := filepath.Abs(filepath.Dir(exe))
	if err != nil {
		return filepath.Dir(exe)
	}
	return dir
}

func applicationDir() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	cwd, _ = filepath.Abs(cwd)
	exe, err := os.Executable()
	if err != nil {
		return cwd, err
	}
	exeDir, _ := filepath.Abs(filepath.Dir(exe))
	if strings.Contains(strings.ToLower(exeDir), "go-build") {
		return cwd, nil
	}
	return exeDir, nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
