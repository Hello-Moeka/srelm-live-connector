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
	"lockchain-base/internal/config"
	"lockchain-base/internal/live"
	"lockchain-base/internal/plugin"
)

const (
	appName    = "SrelmB站玩法连接器"
	appVersion = "1.0.0"
	maxLogRows = 500
)

type App struct {
	ctxMu sync.RWMutex
	ctx   context.Context

	baseDir string
	cfgPath string
	auth    *live.AuthManager

	mu          sync.RWMutex
	cfg         config.Config
	manifests   map[string]plugin.Manifest
	runnings    map[string]*plugin.Running
	lastError   map[string]string
	states      map[string]map[string]any
	manifestErr string

	logMu sync.Mutex
	logs  []string

	pendingMu sync.Mutex
	pending   map[string]chan map[string]any

	lifecycleMu sync.Mutex
	closing     atomic.Bool

	liveLifecycleMu sync.Mutex
	liveMu          sync.RWMutex
	liveGeneration  uint64
	liveSupervisor  *live.Supervisor
	liveStatus      live.ConnectionStatus
	liveEvents      []LiveEventView
	liveDeduper     liveEventDeduper
}

type AppInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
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

type PluginView struct {
	Name          string                `json:"name"`
	Version       string                `json:"version"`
	Enabled       bool                  `json:"enabled"`
	Running       bool                  `json:"running"`
	Crashed       bool                  `json:"crashed"`
	Status        string                `json:"status"`
	LastError     string                `json:"lastError"`
	Subscribe     []string              `json:"subscribe"`
	ConfigSchema  map[string]any        `json:"configSchema"`
	Actions       []plugin.Action       `json:"actions"`
	StatusFields  []plugin.StatusField  `json:"statusFields"`
	EditableFiles []plugin.EditableFile `json:"editableFiles"`
	State         map[string]any        `json:"state"`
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
	Plugin    PluginView       `json:"plugin"`
	Config    map[string]any   `json:"config"`
	Files     []PluginFileView `json:"files"`
	ConfigErr string           `json:"configError"`
}

type SimulationResult struct {
	Message  string   `json:"message"`
	Targets  []string `json:"targets"`
	Snapshot Snapshot `json:"snapshot"`
}

func NewApp() *App {
	baseDir, baseErr := applicationDir()
	a := &App{
		baseDir:   baseDir,
		cfgPath:   filepath.Join(baseDir, "config.json"),
		manifests: map[string]plugin.Manifest{},
		runnings:  map[string]*plugin.Running{},
		lastError: map[string]string{},
		states:    map[string]map[string]any{},
		pending:   map[string]chan map[string]any{},
		liveStatus: live.ConnectionStatus{
			State:        live.ConnectionIdle,
			StatusDetail: "尚未连接",
		},
	}
	if baseErr != nil {
		a.appendLog("工作目录检测失败：" + baseErr.Error())
	}

	cfg, err := config.Load(a.cfgPath)
	if err != nil {
		cfg = config.Default(baseDir)
		a.appendLog("配置文件未加载，已使用默认值：" + err.Error())
	}
	a.cfg = cfg
	auth, authErr := live.NewAuthManager(live.AuthOptions{})
	if authErr != nil {
		a.appendLog("B站登录组件初始化失败：" + authErr.Error())
	} else {
		a.auth = auth
	}
	if _, err := a.refreshPluginManifests(); err != nil {
		a.appendLog("插件清单加载失败：" + err.Error())
	}
	return a
}

func (a *App) startup(ctx context.Context) {
	a.ctxMu.Lock()
	a.ctx = ctx
	a.ctxMu.Unlock()
	a.appendLog(appName + " 已启动")
	if a.auth != nil {
		go func() {
			a.auth.Restore(ctx)
			a.emitSnapshot()
		}()
	}
}

func (a *App) shutdown(context.Context) {
	a.closing.Store(true)
	a.liveLifecycleMu.Lock()
	a.stopLive()
	a.liveLifecycleMu.Unlock()
	a.mu.RLock()
	runnings := make([]*plugin.Running, 0, len(a.runnings))
	for _, running := range a.runnings {
		runnings = append(runnings, running)
	}
	a.mu.RUnlock()
	for _, running := range runnings {
		running.Stop()
	}
}

func (a *App) GetSnapshot() (Snapshot, error) {
	return a.snapshot(), nil
}

func (a *App) RefreshPlugins() (Snapshot, error) {
	_, _ = a.refreshPluginManifests()
	snap := a.snapshot()
	a.emit("app:snapshot", snap)
	return snap, nil
}

func (a *App) SaveLiveConnection(room string, enabled bool) (Snapshot, error) {
	a.mu.Lock()
	a.cfg.Live.Room = strings.TrimSpace(room)
	a.cfg.Live.Enabled = enabled
	cfg := a.cfg
	a.mu.Unlock()

	if err := config.Save(a.cfgPath, cfg); err != nil {
		return a.snapshot(), fmt.Errorf("保存直播连接失败：%w", err)
	}
	a.appendLog("直播连接参数已保存")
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
	cfg := a.cfg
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
		plugins = append(plugins, PluginView{
			Name:          manifest.Name,
			Version:       manifest.Version,
			Enabled:       enabled,
			Running:       isRunning,
			Crashed:       crashed,
			Status:        status,
			LastError:     lastErrors[name],
			Subscribe:     append([]string(nil), manifest.Subscribe...),
			ConfigSchema:  manifest.ConfigSchema,
			Actions:       append([]plugin.Action(nil), manifest.Actions...),
			StatusFields:  append([]plugin.StatusField(nil), manifest.Status.Fields...),
			EditableFiles: append([]plugin.EditableFile(nil), manifest.EditableFiles...),
			State:         cloneMap(states[name]),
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
		App:        AppInfo{Name: appName, Version: appVersion},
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
		return "连接参数已保存，等待连接"
	default:
		return "仅保存参数，连接未启用"
	}
}

func (a *App) refreshPluginManifests() ([]plugin.Manifest, error) {
	manifests, errs := plugin.DiscoverAll(a.pluginsDir())
	sort.Slice(manifests, func(i, j int) bool { return manifests[i].Name < manifests[j].Name })
	next := make(map[string]plugin.Manifest, len(manifests))
	for _, manifest := range manifests {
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
		a.appendLog("插件清单错误：" + strings.Join(errorText, "；"))
	}
	if len(errs) > 0 {
		return manifests, fmt.Errorf("%s", strings.Join(errorText, "；"))
	}
	return manifests, nil
}

func (a *App) pluginsDir() string {
	a.mu.RLock()
	dir := a.cfg.PluginsDir
	a.mu.RUnlock()
	if filepath.IsAbs(dir) {
		return filepath.Clean(dir)
	}
	return filepath.Join(a.baseDir, dir)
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

	candidates := []string{exeDir, cwd}
	for current := cwd; ; current = filepath.Dir(current) {
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
		candidates = append(candidates, parent)
	}
	seen := map[string]bool{}
	for _, candidate := range candidates {
		candidate = filepath.Clean(candidate)
		key := strings.ToLower(candidate)
		if seen[key] {
			continue
		}
		seen[key] = true
		if fileExists(filepath.Join(candidate, "config.json")) {
			return candidate, nil
		}
	}
	if strings.Contains(strings.ToLower(exeDir), "go-build") {
		return cwd, nil
	}
	return exeDir, nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
