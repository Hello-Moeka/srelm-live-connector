package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"lockchain-base/internal/events"
	"lockchain-base/internal/fsutil"
	"lockchain-base/internal/plugin"
)

const (
	maxPluginStateKeys  = 64
	maxPluginStateBytes = 64 << 10
	maxPluginLogRunes   = 4000
)

func (a *App) ImportPluginZip() (Snapshot, error) {
	path, err := runtime.OpenFileDialog(a.ctxOrBackground(), runtime.OpenDialogOptions{
		DefaultDirectory: a.pluginsDir(),
		Title:            "选择插件安装包",
		Filters: []runtime.FileFilter{{
			DisplayName: "插件安装包 (*.zip)",
			Pattern:     "*.zip",
		}},
	})
	if err != nil {
		return a.snapshot(), fmt.Errorf("打开文件选择器失败：%w", err)
	}
	if path == "" {
		return a.snapshot(), nil
	}
	manifest, err := plugin.ImportZip(path, a.pluginsDir())
	if err != nil {
		return a.snapshot(), fmt.Errorf("导入插件失败：%w", err)
	}
	return a.finishPluginImport(manifest)
}

func (a *App) ImportPluginFolder() (Snapshot, error) {
	path, err := runtime.OpenDirectoryDialog(a.ctxOrBackground(), runtime.OpenDialogOptions{
		DefaultDirectory: a.pluginsDir(),
		Title:            "选择插件文件夹",
	})
	if err != nil {
		return a.snapshot(), fmt.Errorf("打开文件夹选择器失败：%w", err)
	}
	if path == "" {
		return a.snapshot(), nil
	}
	manifest, err := plugin.ImportDir(path, a.pluginsDir())
	if err != nil {
		return a.snapshot(), fmt.Errorf("导入插件失败：%w", err)
	}
	return a.finishPluginImport(manifest)
}

func (a *App) UpdatePluginZip(name string) (Snapshot, error) {
	path, err := runtime.OpenFileDialog(a.ctxOrBackground(), runtime.OpenDialogOptions{
		DefaultDirectory: a.pluginsDir(),
		Title:            "选择插件更新包",
		Filters: []runtime.FileFilter{{
			DisplayName: "插件安装包 (*.zip)",
			Pattern:     "*.zip",
		}},
	})
	if err != nil {
		return a.snapshot(), fmt.Errorf("打开文件选择器失败：%w", err)
	}
	if path == "" {
		return a.snapshot(), nil
	}
	confirmed, err := a.confirmPluginUpdate(name, path)
	if err != nil {
		return a.snapshot(), fmt.Errorf("无法打开更新确认：%w", err)
	}
	if !confirmed {
		return a.snapshot(), nil
	}

	a.lifecycleMu.Lock()
	defer a.lifecycleMu.Unlock()
	a.stopPluginNoLock(name)
	manifest, err := plugin.ReplaceZipFor(path, a.pluginsDir(), name)
	if err != nil {
		return a.snapshot(), fmt.Errorf("更新插件失败：%w", err)
	}
	a.appendLog(fmt.Sprintf("已更新插件 %s 到 %s，请重新启动", manifest.Name, manifest.Version))
	_, _ = a.refreshPluginManifests()
	snap := a.snapshot()
	a.emit("app:snapshot", snap)
	return snap, nil
}

func (a *App) UpdatePluginFolder(name string) (Snapshot, error) {
	path, err := runtime.OpenDirectoryDialog(a.ctxOrBackground(), runtime.OpenDialogOptions{
		DefaultDirectory: a.pluginsDir(),
		Title:            "选择插件更新文件夹",
	})
	if err != nil {
		return a.snapshot(), fmt.Errorf("打开文件夹选择器失败：%w", err)
	}
	if path == "" {
		return a.snapshot(), nil
	}
	confirmed, err := a.confirmPluginUpdate(name, path)
	if err != nil {
		return a.snapshot(), fmt.Errorf("无法打开更新确认：%w", err)
	}
	if !confirmed {
		return a.snapshot(), nil
	}

	a.lifecycleMu.Lock()
	defer a.lifecycleMu.Unlock()
	a.stopPluginNoLock(name)
	manifest, err := plugin.ReplaceDirFor(path, a.pluginsDir(), name)
	if err != nil {
		return a.snapshot(), fmt.Errorf("更新插件失败：%w", err)
	}
	a.appendLog(fmt.Sprintf("已更新插件 %s 到 %s，请重新启动", manifest.Name, manifest.Version))
	_, _ = a.refreshPluginManifests()
	snap := a.snapshot()
	a.emit("app:snapshot", snap)
	return snap, nil
}

func (a *App) confirmPluginUpdate(name, source string) (bool, error) {
	result, err := runtime.MessageDialog(a.ctxOrBackground(), runtime.MessageDialogOptions{
		Type:          runtime.QuestionDialog,
		Title:         "确认更新插件",
		Message:       fmt.Sprintf("将停止插件 %s，并用以下来源覆盖当前版本：\n%s\n\n更新失败会恢复旧目录。", name, source),
		Buttons:       []string{"取消", "更新"},
		DefaultButton: "取消",
		CancelButton:  "取消",
	})
	if err != nil {
		return false, err
	}
	return result == "更新", nil
}

func (a *App) UninstallPlugin(name string) (Snapshot, error) {
	a.lifecycleMu.Lock()
	defer a.lifecycleMu.Unlock()

	a.mu.RLock()
	manifest, exists := a.manifests[name]
	a.mu.RUnlock()
	if !exists {
		return a.snapshot(), fmt.Errorf("插件 %s 不存在", name)
	}
	a.stopPluginNoLock(name)
	if err := plugin.Uninstall(
		a.pluginsDir(),
		filepath.Dir(a.pluginDataDir(name)),
		manifest,
	); err != nil {
		return a.snapshot(), fmt.Errorf("卸载插件失败：%w", err)
	}

	a.mu.Lock()
	delete(a.cfg.Enabled, name)
	cfg := cloneConfig(a.cfg)
	a.mu.Unlock()
	if err := a.saveAppConfig(cfg); err != nil {
		return a.snapshot(), fmt.Errorf("插件已卸载，但启用状态保存失败：%w", err)
	}
	a.appendLog("已卸载插件 " + name)
	_, _ = a.refreshPluginManifests()
	snap := a.snapshot()
	a.emit("app:snapshot", snap)
	return snap, nil
}

func (a *App) finishPluginImport(manifest plugin.Manifest) (Snapshot, error) {
	a.mu.Lock()
	if a.cfg.Enabled == nil {
		a.cfg.Enabled = map[string]bool{}
	}
	previous, hadPrevious := a.cfg.Enabled[manifest.Name]
	a.cfg.Enabled[manifest.Name] = false
	cfg := cloneConfig(a.cfg)
	a.mu.Unlock()

	if err := a.saveAppConfig(cfg); err != nil {
		a.mu.Lock()
		if hadPrevious {
			a.cfg.Enabled[manifest.Name] = previous
		} else {
			delete(a.cfg.Enabled, manifest.Name)
		}
		a.mu.Unlock()
		_ = os.RemoveAll(filepath.Join(a.pluginsDir(), manifest.Name))
		return a.snapshot(), fmt.Errorf("插件导入后无法保存停用状态：%w", err)
	}

	a.appendLog(fmt.Sprintf("已导入插件 %s %s", manifest.Name, manifest.Version))
	_, _ = a.refreshPluginManifests()
	snap := a.snapshot()
	a.emit("app:snapshot", snap)
	return snap, nil
}

func (a *App) SetPluginEnabled(name string, enabled bool) (Snapshot, error) {
	a.lifecycleMu.Lock()
	defer a.lifecycleMu.Unlock()

	a.mu.Lock()
	if a.cfg.Enabled == nil {
		a.cfg.Enabled = map[string]bool{}
	}
	previous, hadPrevious := a.cfg.Enabled[name]
	a.cfg.Enabled[name] = enabled
	cfg := cloneConfig(a.cfg)
	a.mu.Unlock()

	if err := a.saveAppConfig(cfg); err != nil {
		a.mu.Lock()
		if hadPrevious {
			a.cfg.Enabled[name] = previous
		} else {
			delete(a.cfg.Enabled, name)
		}
		a.mu.Unlock()
		return a.snapshot(), fmt.Errorf("保存插件状态失败：%w", err)
	}
	if enabled {
		a.appendLog("已启用插件 " + name)
	} else {
		a.stopPluginNoLock(name)
		a.appendLog("已停用插件 " + name)
	}
	snap := a.snapshot()
	a.emit("app:snapshot", snap)
	return snap, nil
}

func (a *App) StartPlugin(name string) (Snapshot, error) {
	a.lifecycleMu.Lock()
	defer a.lifecycleMu.Unlock()
	err := a.startPluginNoLock(name)
	snap := a.snapshot()
	a.emit("app:snapshot", snap)
	return snap, err
}

func (a *App) StopPlugin(name string) (Snapshot, error) {
	a.lifecycleMu.Lock()
	defer a.lifecycleMu.Unlock()
	a.stopPluginNoLock(name)
	snap := a.snapshot()
	a.emit("app:snapshot", snap)
	return snap, nil
}

func (a *App) StartEnabledPlugins() (Snapshot, error) {
	a.lifecycleMu.Lock()
	defer a.lifecycleMu.Unlock()

	a.mu.RLock()
	names := make([]string, 0, len(a.manifests))
	for name, manifest := range a.manifests {
		if plugin.IsEnabled(manifest, a.cfg.Enabled) {
			names = append(names, name)
		}
	}
	a.mu.RUnlock()
	sort.Strings(names)

	errors := make([]string, 0)
	started := 0
	for _, name := range names {
		beforeRunning := a.pluginRunning(name)
		if err := a.startPluginNoLock(name); err != nil {
			errors = append(errors, name+"："+err.Error())
		} else if !beforeRunning && a.pluginRunning(name) {
			started++
		}
	}
	snap := a.snapshot()
	a.emit("app:snapshot", snap)
	if len(errors) > 0 {
		return snap, fmt.Errorf("部分插件启动失败：%s", strings.Join(errors, "；"))
	}
	a.appendLog(fmt.Sprintf("已启动 %d 个已启用插件", started))
	return snap, nil
}

func (a *App) StopAllPlugins() (Snapshot, error) {
	a.lifecycleMu.Lock()
	defer a.lifecycleMu.Unlock()
	a.mu.RLock()
	names := make([]string, 0, len(a.runnings))
	for name := range a.runnings {
		names = append(names, name)
	}
	a.mu.RUnlock()
	sort.Strings(names)
	var wait sync.WaitGroup
	for _, name := range names {
		wait.Add(1)
		go func(name string) {
			defer wait.Done()
			a.stopPluginNoLock(name)
		}(name)
	}
	wait.Wait()
	a.appendLog("已停止全部插件")
	snap := a.snapshot()
	a.emit("app:snapshot", snap)
	return snap, nil
}

func (a *App) startPluginNoLock(name string) error {
	if a.closing.Load() {
		return fmt.Errorf("正在退出，禁止启动插件")
	}
	a.mu.RLock()
	manifest, exists := a.manifests[name]
	enabled := exists && plugin.IsEnabled(manifest, a.cfg.Enabled)
	running := a.runnings[name]
	a.mu.RUnlock()
	if !exists {
		return fmt.Errorf("插件 %s 不存在", name)
	}
	if !enabled {
		return fmt.Errorf("插件已停用")
	}
	if running != nil && !running.Crashed() {
		return nil
	}
	if running != nil && running.Crashed() {
		a.mu.Lock()
		if a.runnings[name] == running {
			delete(a.runnings, name)
			delete(a.states, name)
		}
		a.mu.Unlock()
	}

	dataDir := a.pluginDataDir(name)
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return fmt.Errorf("插件数据目录创建失败：%w", err)
	}
	started, err := plugin.StartWithOptions(
		manifest,
		plugin.Options{
			ExtraEnv: map[string]string{
				"SRELM_PLUGIN_DATA_DIR": dataDir,
			},
		},
		a.onPluginAction,
		a.onPluginLog,
	)
	if err != nil {
		a.mu.Lock()
		a.lastError[name] = err.Error()
		a.mu.Unlock()
		a.appendLog("插件 " + name + " 启动失败：" + err.Error())
		return err
	}
	started.OnExit = func(pluginName string, exitErr error) {
		a.onPluginExit(pluginName, started, exitErr)
	}

	a.mu.Lock()
	if a.lastError[name] != "" {
		if a.restartCounts == nil {
			a.restartCounts = map[string]int{}
		}
		a.restartCounts[name]++
	}
	a.runnings[name] = started
	a.states[name] = map[string]any{}
	delete(a.lastError, name)
	a.mu.Unlock()
	a.appendLog("插件 " + name + " 已启动")
	if started.Crashed() {
		a.onPluginExit(name, started, nil)
		return fmt.Errorf("插件启动后立即退出")
	}
	return nil
}

func (a *App) stopPluginNoLock(name string) bool {
	a.mu.Lock()
	running := a.runnings[name]
	if running == nil {
		a.mu.Unlock()
		return false
	}
	delete(a.runnings, name)
	delete(a.states, name)
	a.mu.Unlock()
	running.Stop()
	a.appendLog("插件 " + name + " 已停止")
	return true
}

func (a *App) pluginRunning(name string) bool {
	a.mu.RLock()
	running := a.runnings[name]
	a.mu.RUnlock()
	return running != nil && !running.Crashed()
}

func (a *App) onPluginExit(name string, running *plugin.Running, exitErr error) {
	if a.closing.Load() {
		return
	}
	a.mu.Lock()
	current := a.runnings[name]
	if current == nil || current != running {
		a.mu.Unlock()
		return
	}
	delete(a.runnings, name)
	delete(a.states, name)
	if running.Crashed() {
		message := running.CrashError()
		if message == "" && exitErr != nil {
			message = exitErr.Error()
		}
		if message == "" {
			message = "插件进程已退出"
		}
		a.lastError[name] = message
	}
	a.mu.Unlock()

	if running.Crashed() {
		message := running.CrashError()
		if message == "" && exitErr != nil {
			message = exitErr.Error()
		}
		a.appendLog("插件 " + name + " 异常退出：" + message)
	} else {
		a.appendLog("插件 " + name + " 已退出")
	}
	a.emitSnapshot()
}

func (a *App) onPluginAction(name, messageID string, payload []byte) {
	var values map[string]any
	if err := json.Unmarshal(payload, &values); err != nil {
		a.appendLog("插件 " + name + " 返回了无效状态")
		return
	}
	if a.deliverPending(messageID, values) {
		return
	}
	if len(values) == 0 {
		return
	}

	a.mu.Lock()
	current := cloneMap(a.states[name])
	for key, value := range values {
		if _, exists := current[key]; !exists && len(current) >= maxPluginStateKeys {
			continue
		}
		current[key] = value
	}
	data, err := json.Marshal(current)
	if err != nil || len(data) > maxPluginStateBytes {
		a.mu.Unlock()
		a.appendLog("插件 " + name + " 状态数据过大，已丢弃")
		return
	}
	a.states[name] = current
	state := cloneMap(current)
	a.mu.Unlock()
	a.emit("plugin:state", map[string]any{"name": name, "state": state})
}

func (a *App) onPluginLog(name string, payload []byte) {
	var entry struct {
		Level string `json:"level"`
		Msg   string `json:"msg"`
	}
	text := strings.TrimSpace(string(payload))
	if json.Unmarshal(payload, &entry) == nil && entry.Msg != "" {
		level := strings.TrimSpace(entry.Level)
		if level == "" {
			level = "info"
		}
		text = "[" + level + "] " + entry.Msg
	}
	text = truncateRunes(text, maxPluginLogRunes)
	a.appendLog("[" + name + "] " + text)
}

func truncateRunes(value string, limit int) string {
	if limit <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "…"
}

func (a *App) GetPluginDetail(name string) (PluginDetail, error) {
	return a.pluginDetail(name)
}

func (a *App) pluginDetail(name string) (PluginDetail, error) {
	a.mu.RLock()
	manifest, exists := a.manifests[name]
	running := a.runnings[name]
	state := cloneMap(a.states[name])
	a.mu.RUnlock()
	if !exists {
		return PluginDetail{}, fmt.Errorf("插件 %s 不存在", name)
	}
	if running == nil || running.Crashed() {
		return PluginDetail{}, fmt.Errorf("请先启动插件，再调整配置或文件")
	}

	view := PluginView{
		Name:          manifest.Name,
		DisplayName:   manifest.Label(),
		Version:       manifest.Version,
		Enabled:       true,
		Running:       true,
		Status:        "运行中",
		Subscribe:     append([]string(nil), manifest.Subscribe...),
		ConfigSchema:  manifest.ConfigSchema,
		Actions:       append([]plugin.Action(nil), manifest.Actions...),
		StatusFields:  append([]plugin.StatusField(nil), manifest.Status.Fields...),
		EditableFiles: append([]plugin.EditableFile(nil), manifest.EditableFiles...),
		State:         state,
	}
	runtimeStats := running.Stats()
	view.Stats = PluginRuntimeStats{
		EventsSent:        runtimeStats.EventsSent,
		EventsDropped:     runtimeStats.EventsDropped,
		QueueDepth:        runtimeStats.QueueDepth,
		QueueCapacity:     runtimeStats.QueueCapacity,
		AvgWriteLatencyMs: float64(runtimeStats.AverageWriteLatency.Microseconds()) / 1000,
		HeartbeatFailures: runtimeStats.HeartbeatFailures,
		HeartbeatsSent:    runtimeStats.HeartbeatsSent,
		HeartbeatsAcked:   runtimeStats.HeartbeatsAcked,
	}
	if !runtimeStats.LastHeartbeatAt.IsZero() {
		view.Stats.LastHeartbeatAt = runtimeStats.LastHeartbeatAt.UTC().Format(time.RFC3339)
	}
	a.mu.RLock()
	view.Stats.RestartCount = a.restartCounts[name]
	a.mu.RUnlock()
	dataDir := a.pluginDataDir(name)
	values, configErr := loadPluginConfigAt(manifest, dataDir)
	detail := PluginDetail{
		Plugin: view,
		Config: redactSecretConfig(manifest.ConfigSchema, values),
		Files:  make([]PluginFileView, 0, len(manifest.EditableFiles)),
	}
	if manifest.EventRules != nil {
		editor, err := a.eventRuleEditorView(manifest, dataDir)
		if err != nil {
			return PluginDetail{}, err
		}
		detail.EventRules = &editor
	}
	if configErr != nil {
		detail.ConfigErr = configErr.Error()
	}
	for _, file := range manifest.EditableFiles {
		item := PluginFileView{
			Path:          file.Path,
			Label:         file.Label,
			Description:   file.Description,
			ReloadCommand: file.ReloadCommand,
		}
		data, err := readPluginFile(dataDir, file.Path)
		if err != nil {
			item.Error = err.Error()
		} else {
			item.Content = string(data)
		}
		detail.Files = append(detail.Files, item)
	}
	return detail, nil
}

func (a *App) SavePluginConfig(name string, values map[string]any) (PluginDetail, error) {
	a.mu.RLock()
	manifest, exists := a.manifests[name]
	running := a.runnings[name]
	a.mu.RUnlock()
	if !exists {
		return PluginDetail{}, fmt.Errorf("插件 %s 不存在", name)
	}
	if running == nil || running.Crashed() {
		return PluginDetail{}, fmt.Errorf("插件尚未运行，无法保存配置")
	}

	dataDir := a.pluginDataDir(name)
	current, err := loadPluginConfigAt(manifest, dataDir)
	if err != nil {
		return PluginDetail{}, err
	}
	next := cloneMap(current)
	for key, value := range values {
		next[key] = value
	}
	next = preserveSecretConfig(manifest.ConfigSchema, current, next)
	if err := validateConfigSchemaFull(manifest.ConfigSchema, next); err != nil {
		return PluginDetail{}, err
	}
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return PluginDetail{}, fmt.Errorf("配置编码失败：%w", err)
	}
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return PluginDetail{}, fmt.Errorf("配置目录创建失败：%w", err)
	}
	if err := fsutil.WriteFileAtomic(filepath.Join(dataDir, "config.json"), append(data, '\n'), 0600); err != nil {
		return PluginDetail{}, fmt.Errorf("配置写入失败：%w", err)
	}
	a.appendLog("插件 " + name + " 配置已保存")
	if manifest.ConfigReloadCommand != "" {
		if err := running.SendCommand(manifest.ConfigReloadCommand); err != nil {
			detail, detailErr := a.pluginDetail(name)
			if detailErr != nil {
				return PluginDetail{}, err
			}
			return detail, fmt.Errorf("配置已保存，但插件未能自动应用：%w", err)
		}
		a.appendLog("插件 " + name + " 配置已应用")
	}
	return a.pluginDetail(name)
}

func (a *App) SavePluginFile(name, relative, content string) (PluginDetail, error) {
	a.mu.RLock()
	manifest, exists := a.manifests[name]
	running := a.runnings[name]
	a.mu.RUnlock()
	if !exists {
		return PluginDetail{}, fmt.Errorf("插件 %s 不存在", name)
	}
	if running == nil || running.Crashed() {
		return PluginDetail{}, fmt.Errorf("插件尚未运行，无法保存文件")
	}

	var declared *plugin.EditableFile
	for index := range manifest.EditableFiles {
		if filepath.ToSlash(manifest.EditableFiles[index].Path) == filepath.ToSlash(relative) {
			declared = &manifest.EditableFiles[index]
			break
		}
	}
	if declared == nil {
		return PluginDetail{}, fmt.Errorf("文件不在插件允许的编辑范围内")
	}
	if strings.EqualFold(filepath.Ext(declared.Path), ".json") && !json.Valid([]byte(content)) {
		return PluginDetail{}, fmt.Errorf("%s 不是合法 JSON", declared.Label)
	}
	dataDir := a.pluginDataDir(name)
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return PluginDetail{}, fmt.Errorf("插件数据目录创建失败：%w", err)
	}
	path, err := safePluginFileAt(dataDir, declared.Path)
	if err != nil {
		return PluginDetail{}, err
	}
	if err := fsutil.WriteFileAtomic(path, []byte(content), 0600); err != nil {
		return PluginDetail{}, fmt.Errorf("文件写入失败：%w", err)
	}
	a.appendLog("插件 " + name + " 文件已保存：" + declared.Path)
	if declared.ReloadCommand != "" {
		if err := running.SendCommand(declared.ReloadCommand); err != nil {
			detail, detailErr := a.pluginDetail(name)
			if detailErr != nil {
				return PluginDetail{}, err
			}
			return detail, fmt.Errorf("文件已保存，但插件未能自动应用：%w", err)
		}
		a.appendLog("插件 " + name + " 文件已应用：" + declared.Path)
	}
	return a.pluginDetail(name)
}

func (a *App) RunPluginAction(name, actionID string) (Snapshot, error) {
	a.mu.RLock()
	manifest, exists := a.manifests[name]
	running := a.runnings[name]
	a.mu.RUnlock()
	if !exists {
		return a.snapshot(), fmt.Errorf("插件 %s 不存在", name)
	}
	if running == nil || running.Crashed() {
		return a.snapshot(), fmt.Errorf("插件尚未运行")
	}
	var selected *plugin.Action
	for index := range manifest.Actions {
		action := &manifest.Actions[index]
		if action.ID == actionID {
			selected = action
			break
		}
	}
	if selected == nil {
		return a.snapshot(), fmt.Errorf("插件未声明操作 %s", actionID)
	}
	if err := running.SendCommand(actionID); err != nil {
		return a.snapshot(), fmt.Errorf("发送操作失败：%w", err)
	}
	a.appendLog("插件 " + name + " 执行操作 " + selected.Label)
	snap := a.snapshot()
	a.emit("app:snapshot", snap)
	return snap, nil
}

func (a *App) ScanPluginOptions(name, field string) ([]string, error) {
	a.mu.RLock()
	manifest, exists := a.manifests[name]
	running := a.runnings[name]
	a.mu.RUnlock()
	if !exists {
		return nil, fmt.Errorf("插件 %s 不存在", name)
	}
	if running == nil || running.Crashed() {
		return nil, fmt.Errorf("插件尚未运行，无法扫描选项")
	}
	properties, _ := manifest.ConfigSchema["properties"].(map[string]any)
	property, _ := properties[field].(map[string]any)
	command := valueString(property["x-optionsCommand"])
	if command == "" {
		return nil, fmt.Errorf("该配置项不支持自动扫描")
	}

	requestID := fmt.Sprintf("options:%s:%s:%d", name, field, time.Now().UnixNano())
	channel := make(chan map[string]any, 1)
	a.pendingMu.Lock()
	a.pending[requestID] = channel
	a.pendingMu.Unlock()
	defer func() {
		a.pendingMu.Lock()
		delete(a.pending, requestID)
		a.pendingMu.Unlock()
	}()

	if err := running.SendCommandWithID(command, requestID); err != nil {
		return nil, fmt.Errorf("发送扫描命令失败：%w", err)
	}
	a.appendLog("插件 " + name + " 正在扫描 " + field)
	select {
	case response := <-channel:
		options, _ := response["options"].(map[string]any)
		if options == nil {
			options = response
		}
		values := stringList(options[field])
		if len(values) == 0 {
			keys := make([]string, 0, len(options))
			for key := range options {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			for _, key := range keys {
				values = stringList(options[key])
				if len(values) > 0 {
					break
				}
			}
		}
		sort.Strings(values)
		return values, nil
	case <-time.After(8 * time.Second):
		return nil, fmt.Errorf("扫描超时，插件没有返回可选目标")
	}
}

func (a *App) deliverPending(messageID string, payload map[string]any) bool {
	a.pendingMu.Lock()
	channel := a.pending[messageID]
	delete(a.pending, messageID)
	a.pendingMu.Unlock()
	if channel == nil {
		return false
	}
	select {
	case channel <- payload:
		return true
	default:
		return false
	}
}

func (a *App) SendSimulator(kind, text string) (SimulationResult, error) {
	kind = strings.TrimSpace(kind)
	text = strings.TrimSpace(text)
	if text == "" {
		text = defaultSimText(kind)
	}
	event := events.NewSim(kind, fmt.Sprintf("gui-%s-%d", kind, time.Now().UnixNano()), text)
	switch kind {
	case "gift":
		event.Data = map[string]any{"giftName": text, "quantity": 1.0, "unitPrice": 1.0}
	case "guard":
		event.Data = map[string]any{"guardLevel": 3.0, "quantity": 1.0}
	case "superchat":
		event.Data = map[string]any{"text": text, "amount": 30.0}
	case "interact":
		event.Data = map[string]any{"msgType": 2.0}
	}
	if err := events.Validate(event); err != nil {
		return SimulationResult{Snapshot: a.snapshot()}, fmt.Errorf("事件校验失败：%w", err)
	}

	targets, failures := a.dispatchEventToPlugins(event)
	for _, failure := range failures {
		a.appendLog("发送给 " + failure.plugin + " 失败：" + failure.category)
	}
	message := fmt.Sprintf("演练%s已发送给 %d 个插件", simKindLabel(kind), len(targets))
	if len(targets) > 0 {
		message += "：" + strings.Join(targets, "、")
	}
	a.appendLog(message)
	return SimulationResult{
		Message:  message,
		Targets:  targets,
		Snapshot: a.snapshot(),
	}, nil
}

func (a *App) ctxOrBackground() context.Context {
	a.ctxMu.RLock()
	ctx := a.ctx
	a.ctxMu.RUnlock()
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

func loadPluginConfigAt(manifest plugin.Manifest, dataDir string) (map[string]any, error) {
	values := map[string]any{}
	properties, _ := manifest.ConfigSchema["properties"].(map[string]any)
	for key, raw := range properties {
		property, _ := raw.(map[string]any)
		if value, ok := property["default"]; ok {
			values[key] = value
		}
	}
	if strings.TrimSpace(dataDir) == "" {
		return values, fmt.Errorf("插件数据目录为空")
	}
	path := filepath.Join(dataDir, "config.json")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return values, nil
		}
		return values, fmt.Errorf("读取插件配置失败：%w", err)
	}
	var current map[string]any
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if err := json.Unmarshal(data, &current); err != nil {
		return values, fmt.Errorf("插件配置不是合法 JSON：%w", err)
	}
	for key, value := range current {
		values[key] = value
	}
	return values, nil
}

func safePluginFileAt(rootDir, relative string) (string, error) {
	root, err := filepath.Abs(rootDir)
	if err != nil {
		return "", err
	}
	target, err := filepath.Abs(filepath.Join(root, filepath.Clean(relative)))
	if err != nil {
		return "", err
	}
	if !pathWithin(root, target) {
		return "", fmt.Errorf("文件必须位于插件目录内")
	}
	if err := rejectSymlinkComponents(root, target); err != nil {
		return "", err
	}
	if info, err := os.Lstat(target); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("不允许编辑符号链接")
	}
	if resolved, err := filepath.EvalSymlinks(target); err == nil {
		resolvedRoot, rootErr := filepath.EvalSymlinks(root)
		if rootErr != nil || !pathWithin(resolvedRoot, resolved) {
			return "", fmt.Errorf("文件解析后越出插件目录")
		}
	}
	return target, nil
}

func rejectSymlinkComponents(root, target string) error {
	relative, err := filepath.Rel(root, target)
	if err != nil || relative == "." {
		return err
	}
	current := root
	for _, part := range strings.Split(relative, string(os.PathSeparator)) {
		if part == "" || part == "." {
			continue
		}
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("文件路径包含符号链接，已拒绝写入")
		}
	}
	return nil
}

func readPluginFile(dataDir, relative string) ([]byte, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, fmt.Errorf("插件数据目录为空")
	}
	path, err := safePluginFileAt(dataDir, relative)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}

func pathWithin(root, target string) bool {
	relative, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	return relative != ".." &&
		!strings.HasPrefix(relative, ".."+string(os.PathSeparator)) &&
		!filepath.IsAbs(relative)
}

func validateConfigSchema(schema map[string]any, values map[string]any) error {
	properties, _ := schema["properties"].(map[string]any)
	required := stringList(schema["required"])
	requiredSet := make(map[string]bool, len(required))
	for _, key := range required {
		requiredSet[key] = true
	}
	for key, raw := range properties {
		property, _ := raw.(map[string]any)
		value, exists := values[key]
		if !exists || value == nil || valueString(value) == "" {
			if requiredSet[key] {
				return fmt.Errorf("%s 不能为空", configFieldTitle(key, property))
			}
			continue
		}
		if err := validateConfigValue(value, property); err != nil {
			return fmt.Errorf("%s：%w", configFieldTitle(key, property), err)
		}
	}
	return nil
}

func validateConfigValue(value any, property map[string]any) error {
	kind := strings.ToLower(valueString(property["type"]))
	switch kind {
	case "string":
		text, ok := value.(string)
		if !ok {
			return fmt.Errorf("需要文本")
		}
		if minimum, ok := numberConstraint(property, "minLength"); ok && float64(len([]rune(text))) < minimum {
			return fmt.Errorf("至少需要 %d 个字符", int(minimum))
		}
		if maximum, ok := numberConstraint(property, "maxLength"); ok && float64(len([]rune(text))) > maximum {
			return fmt.Errorf("不能超过 %d 个字符", int(maximum))
		}
		if pattern := valueString(property["pattern"]); pattern != "" {
			matched, err := regexp.MatchString(pattern, text)
			if err != nil {
				return fmt.Errorf("字段格式规则无效")
			}
			if !matched {
				return fmt.Errorf("格式不符合要求")
			}
		}
	case "integer", "number":
		number, ok := numericValue(value)
		if !ok {
			return fmt.Errorf("需要数字")
		}
		if kind == "integer" && math.Trunc(number) != number {
			return fmt.Errorf("需要整数")
		}
		if minimum, ok := numberConstraint(property, "minimum"); ok && number < minimum {
			return fmt.Errorf("不能小于 %s", valueString(minimum))
		}
		if maximum, ok := numberConstraint(property, "maximum"); ok && number > maximum {
			return fmt.Errorf("不能大于 %s", valueString(maximum))
		}
	case "boolean":
		if _, ok := value.(bool); !ok {
			return fmt.Errorf("需要布尔值")
		}
	}

	if allowed := stringList(property["enum"]); len(allowed) > 0 {
		text := valueString(value)
		for _, item := range allowed {
			if item == text {
				return nil
			}
		}
		return fmt.Errorf("必须是以下值之一：%s", strings.Join(allowed, "、"))
	}
	return nil
}

func configFieldTitle(key string, property map[string]any) string {
	if title := strings.TrimSpace(valueString(property["title"])); title != "" {
		return title
	}
	return key
}

func valueString(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case bool:
		return strconv.FormatBool(typed)
	case float64:
		if typed == float64(int64(typed)) {
			return strconv.FormatInt(int64(typed), 10)
		}
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(typed), 'f', -1, 32)
	case int:
		return strconv.Itoa(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	case json.Number:
		return typed.String()
	default:
		return fmt.Sprint(typed)
	}
}

func stringList(value any) []string {
	switch typed := value.(type) {
	case []string:
		return append([]string(nil), typed...)
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			out = append(out, valueString(item))
		}
		return out
	case nil:
		return nil
	default:
		return nil
	}
}

func numericValue(value any) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, true
	case float32:
		return float64(typed), true
	case int:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case json.Number:
		number, err := typed.Float64()
		return number, err == nil
	case string:
		number, err := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		return number, err == nil
	default:
		return 0, false
	}
}

func numberConstraint(property map[string]any, key string) (float64, bool) {
	value, exists := property[key]
	if !exists {
		return 0, false
	}
	return numericValue(value)
}

func subscribes(items []string, kind string) bool {
	for _, item := range items {
		if item == kind {
			return true
		}
	}
	return false
}

func defaultSimText(kind string) string {
	switch kind {
	case "danmu":
		return "来了"
	case "gift":
		return "小心心"
	case "guard":
		return "开舰长了"
	case "superchat":
		return "SC 留言"
	case "interact":
		return "关注了"
	default:
		return "演练事件"
	}
}

func simKindLabel(kind string) string {
	switch kind {
	case "danmu":
		return "弹幕"
	case "gift":
		return "礼物"
	case "guard":
		return "上舰"
	case "superchat":
		return "醒目留言"
	case "interact":
		return "互动"
	default:
		return kind
	}
}
