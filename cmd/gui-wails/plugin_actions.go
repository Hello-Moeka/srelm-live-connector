package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"lockchain-base/internal/config"
	"lockchain-base/internal/events"
	"lockchain-base/internal/fsutil"
	"lockchain-base/internal/plugin"
	"lockchain-base/internal/updater"
)

const (
	maxPluginStateKeys   = 64
	maxPluginStateBytes  = 64 << 10
	maxPluginLogRunes    = 4000
	maxEditableFileBytes = 2 << 20
	pluginActionTimeout  = 8 * time.Second
	licenseStatusTimeout = 8 * time.Second
	licenseMutateTimeout = 15 * time.Second
)

var errCorruptPluginConfig = errors.New("plugin config json corrupt")

func requirePluginDialogSelection(action, item, selection string) error {
	if strings.TrimSpace(selection) != "" {
		return nil
	}
	return fmt.Errorf("已取消插件%s：未选择%s", action, item)
}

func (a *App) ImportPluginZip() (Snapshot, error) {
	if a.closing.Load() {
		return a.snapshot(), fmt.Errorf("应用正在关闭")
	}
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
	if err := requirePluginDialogSelection("导入", "ZIP", path); err != nil {
		return a.snapshot(), err
	}
	target, err := plugin.InspectZipManifest(path)
	if err != nil {
		return a.snapshot(), fmt.Errorf("读取插件安装包失败：%w", err)
	}
	if err := a.validatePluginCompatibilityForBase(target); err != nil {
		return a.snapshot(), fmt.Errorf("导入插件失败：%w", err)
	}
	a.lifecycleMu.Lock()
	defer a.lifecycleMu.Unlock()
	if a.closing.Load() {
		return a.snapshot(), fmt.Errorf("应用正在关闭")
	}
	manifest, err := plugin.ImportZip(path, a.pluginsDir())
	if err != nil {
		return a.snapshot(), fmt.Errorf("导入插件失败：%w", err)
	}
	return a.finishPluginImportNoLock(manifest)
}

func (a *App) ImportPluginFolder() (Snapshot, error) {
	if a.closing.Load() {
		return a.snapshot(), fmt.Errorf("应用正在关闭")
	}
	path, err := runtime.OpenDirectoryDialog(a.ctxOrBackground(), runtime.OpenDialogOptions{
		DefaultDirectory: a.pluginsDir(),
		Title:            "选择插件文件夹",
	})
	if err != nil {
		return a.snapshot(), fmt.Errorf("打开文件夹选择器失败：%w", err)
	}
	if err := requirePluginDialogSelection("导入", "文件夹", path); err != nil {
		return a.snapshot(), err
	}
	target, err := plugin.LoadManifest(filepath.Join(path, "plugin.json"))
	if err != nil {
		return a.snapshot(), fmt.Errorf("读取插件目录清单失败：%w", err)
	}
	if err := a.validatePluginCompatibilityForBase(target); err != nil {
		return a.snapshot(), fmt.Errorf("导入插件失败：%w", err)
	}
	a.lifecycleMu.Lock()
	defer a.lifecycleMu.Unlock()
	if a.closing.Load() {
		return a.snapshot(), fmt.Errorf("应用正在关闭")
	}
	manifest, err := plugin.ImportDir(path, a.pluginsDir())
	if err != nil {
		return a.snapshot(), fmt.Errorf("导入插件失败：%w", err)
	}
	return a.finishPluginImportNoLock(manifest)
}

func (a *App) UpdatePluginZip(name string) (Snapshot, error) {
	if a.closing.Load() {
		return a.snapshot(), fmt.Errorf("应用正在关闭")
	}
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
	if err := requirePluginDialogSelection("更新", "ZIP", path); err != nil {
		return a.snapshot(), err
	}
	current, err := a.installedPluginManifest(name)
	if err != nil {
		return a.snapshot(), fmt.Errorf("读取当前插件失败：%w", err)
	}
	target, err := plugin.InspectZipManifest(path)
	if err != nil {
		return a.snapshot(), fmt.Errorf("读取更新包失败：%w", err)
	}
	if target.Name != name {
		return a.snapshot(), fmt.Errorf("更新包属于插件 %s，与当前插件 %s 不一致", target.Name, name)
	}
	if err := validatePluginUpdateVersion(current.Version, target.Version); err != nil {
		return a.snapshot(), err
	}
	if err := a.validatePluginCompatibilityForBase(target); err != nil {
		return a.snapshot(), err
	}
	confirmed, err := a.confirmPluginUpdate(current, target, path)
	if err != nil {
		return a.snapshot(), fmt.Errorf("无法打开更新确认：%w", err)
	}
	if !confirmed {
		return a.snapshot(), fmt.Errorf("已取消插件更新，未修改任何文件")
	}

	a.lifecycleMu.Lock()
	defer a.lifecycleMu.Unlock()
	if a.closing.Load() {
		return a.snapshot(), fmt.Errorf("应用正在关闭")
	}
	recheckedCurrent, err := a.installedPluginManifest(name)
	if err != nil {
		return a.snapshot(), fmt.Errorf("读取当前插件失败：%w", err)
	}
	if err := validatePluginUpdateVersion(recheckedCurrent.Version, target.Version); err != nil {
		return a.snapshot(), err
	}
	if err := a.validatePluginCompatibilityForBase(target); err != nil {
		return a.snapshot(), err
	}
	a.stopPluginNoLock(name)
	manifest, err := plugin.ReplaceZipFor(path, a.pluginsDir(), name)
	if err != nil {
		snap := a.snapshot()
		a.emit("app:snapshot", snap)
		return snap, fmt.Errorf("更新插件失败：%w", err)
	}
	return a.finishPluginUpdate(manifest, recheckedCurrent.Version, path)
}

func (a *App) UpdatePluginFolder(name string) (Snapshot, error) {
	if a.closing.Load() {
		return a.snapshot(), fmt.Errorf("应用正在关闭")
	}
	path, err := runtime.OpenDirectoryDialog(a.ctxOrBackground(), runtime.OpenDialogOptions{
		DefaultDirectory: a.pluginsDir(),
		Title:            "选择插件更新文件夹",
	})
	if err != nil {
		return a.snapshot(), fmt.Errorf("打开文件夹选择器失败：%w", err)
	}
	if err := requirePluginDialogSelection("更新", "文件夹", path); err != nil {
		return a.snapshot(), err
	}
	current, err := a.installedPluginManifest(name)
	if err != nil {
		return a.snapshot(), fmt.Errorf("读取当前插件失败：%w", err)
	}
	target, err := plugin.LoadManifest(filepath.Join(path, "plugin.json"))
	if err != nil {
		return a.snapshot(), fmt.Errorf("读取更新目录失败：%w", err)
	}
	if target.Name != name {
		return a.snapshot(), fmt.Errorf("更新目录属于插件 %s，与当前插件 %s 不一致", target.Name, name)
	}
	if err := validatePluginUpdateVersion(current.Version, target.Version); err != nil {
		return a.snapshot(), err
	}
	if err := a.validatePluginCompatibilityForBase(target); err != nil {
		return a.snapshot(), err
	}
	confirmed, err := a.confirmPluginUpdate(current, target, path)
	if err != nil {
		return a.snapshot(), fmt.Errorf("无法打开更新确认：%w", err)
	}
	if !confirmed {
		return a.snapshot(), fmt.Errorf("已取消插件更新，未修改任何文件")
	}

	a.lifecycleMu.Lock()
	defer a.lifecycleMu.Unlock()
	if a.closing.Load() {
		return a.snapshot(), fmt.Errorf("应用正在关闭")
	}
	recheckedCurrent, err := a.installedPluginManifest(name)
	if err != nil {
		return a.snapshot(), fmt.Errorf("读取当前插件失败：%w", err)
	}
	if err := validatePluginUpdateVersion(recheckedCurrent.Version, target.Version); err != nil {
		return a.snapshot(), err
	}
	if err := a.validatePluginCompatibilityForBase(target); err != nil {
		return a.snapshot(), err
	}
	a.stopPluginNoLock(name)
	manifest, err := plugin.ReplaceDirFor(path, a.pluginsDir(), name)
	if err != nil {
		snap := a.snapshot()
		a.emit("app:snapshot", snap)
		return snap, fmt.Errorf("更新插件失败：%w", err)
	}
	return a.finishPluginUpdate(manifest, recheckedCurrent.Version, path)
}

func (a *App) installedPluginManifest(name string) (plugin.Manifest, error) {
	a.mu.RLock()
	_, exists := a.manifests[name]
	a.mu.RUnlock()
	if !exists {
		return plugin.Manifest{}, fmt.Errorf("插件 %s 不存在或未通过清单校验", name)
	}
	manifest, err := plugin.LoadManifest(filepath.Join(a.pluginsDir(), name, "plugin.json"))
	if err != nil {
		return plugin.Manifest{}, err
	}
	if manifest.Name != name {
		return plugin.Manifest{}, fmt.Errorf("插件目录 %s 中的清单名称是 %s", name, manifest.Name)
	}
	return manifest, nil
}

func (a *App) finishPluginUpdate(manifest plugin.Manifest, previousVersion, source string) (Snapshot, error) {
	installedDir := filepath.Join(a.pluginsDir(), manifest.Name)
	onDisk, err := plugin.LoadManifest(filepath.Join(installedDir, "plugin.json"))
	if err != nil {
		return a.snapshot(), fmt.Errorf("更新文件已写入，但重新读取插件失败：%w", err)
	}
	if onDisk.Name != manifest.Name || onDisk.Version != manifest.Version {
		return a.snapshot(), fmt.Errorf(
			"更新文件校验失败：目标为 %s %s，磁盘上为 %s %s（%s）",
			manifest.Name,
			manifest.Version,
			onDisk.Name,
			onDisk.Version,
			installedDir,
		)
	}

	refreshErr := a.refreshPluginManifests()
	a.stopPluginsWithoutManifestNoLock()
	snap := a.snapshot()
	found := false
	for _, item := range snap.Plugins {
		if item.Name == manifest.Name && item.Version == manifest.Version {
			found = true
			break
		}
	}
	if !found {
		if refreshErr != nil {
			return snap, fmt.Errorf("插件文件已更新到 %s，但重新扫描失败：%w", manifest.Version, refreshErr)
		}
		return snap, fmt.Errorf("插件文件已更新到 %s，但界面快照仍未加载新版本", manifest.Version)
	}

	a.appendLog(fmt.Sprintf(
		"已更新插件 %s：%s -> %s；安装目录：%s；来源：%s。请重新启动插件",
		manifest.Name,
		previousVersion,
		manifest.Version,
		installedDir,
		source,
	))
	a.emit("app:snapshot", snap)
	return snap, nil
}

func (a *App) confirmPluginUpdate(current, target plugin.Manifest, source string) (bool, error) {
	result, err := runtime.MessageDialog(a.ctxOrBackground(), runtime.MessageDialogOptions{
		Type:  runtime.QuestionDialog,
		Title: "确认更新插件",
		Message: fmt.Sprintf(
			"当前版本：%s %s\n更新版本：%s %s\n安装目录：%s\n更新来源：%s\n\n点击“是”停止插件并执行更新；点击“否”取消。更新失败会恢复旧目录。",
			current.Label(),
			current.Version,
			target.Label(),
			target.Version,
			filepath.Join(a.pluginsDir(), current.Name),
			source,
		),
		DefaultButton: "No",
		CancelButton:  "No",
	})
	if err != nil {
		return false, err
	}
	return pluginUpdateDialogConfirmed(result), nil
}

func pluginUpdateDialogConfirmed(result string) bool {
	return strings.EqualFold(strings.TrimSpace(result), "Yes")
}

func validatePluginUpdateVersion(current, target string) error {
	currentVer, err := updater.ParseSemVer(current, true)
	if err != nil {
		return fmt.Errorf("当前插件版本 %q 无法比较：%w", current, err)
	}
	targetVer, err := updater.ParseSemVer(target, false)
	if err != nil {
		return fmt.Errorf("更新包版本 %q 无法比较：%w", target, err)
	}
	comparison := currentVer.Compare(targetVer)
	if comparison == 0 {
		return fmt.Errorf("更新包版本 %s 与当前版本相同，无需更新", target)
	}
	if comparison > 0 {
		return fmt.Errorf("不允许降级：当前版本 %s，更新包版本 %s", current, target)
	}
	return nil
}

func (a *App) UninstallPlugin(name string) (Snapshot, error) {
	a.lifecycleMu.Lock()
	defer a.lifecycleMu.Unlock()
	if a.closing.Load() {
		return a.snapshot(), fmt.Errorf("应用正在关闭")
	}

	a.mu.RLock()
	manifest, exists := a.manifests[name]
	a.mu.RUnlock()
	if !exists {
		return a.snapshot(), fmt.Errorf("插件 %s 不存在", name)
	}
	a.stopPluginNoLock(name)

	unlockData := a.lockPluginData(name)
	uninstallErr := plugin.Uninstall(
		a.pluginsDir(),
		a.pluginDataDir(name),
		manifest,
	)
	unlockData()
	if uninstallErr != nil {
		return a.snapshot(), fmt.Errorf("卸载插件失败：%w", uninstallErr)
	}

	if err := a.updateAppConfig(func(next *config.Config) error {
		delete(next.Enabled, name)
		return nil
	}); err != nil {
		return a.snapshot(), fmt.Errorf("插件已卸载，但启用状态保存失败：%w", err)
	}
	a.appendLog("已卸载插件 " + name)
	refreshErr := a.refreshPluginManifests()
	a.stopPluginsWithoutManifestNoLock()
	snap := a.snapshot()
	a.emit("app:snapshot", snap)
	if refreshErr != nil {
		return snap, fmt.Errorf("插件已卸载，但刷新插件列表失败：%w", refreshErr)
	}
	return snap, nil
}

func (a *App) finishPluginImport(manifest plugin.Manifest) (Snapshot, error) {
	a.lifecycleMu.Lock()
	defer a.lifecycleMu.Unlock()
	return a.finishPluginImportNoLock(manifest)
}

func (a *App) finishPluginImportNoLock(manifest plugin.Manifest) (Snapshot, error) {

	if err := a.updateAppConfig(func(next *config.Config) error {
		if next.Enabled == nil {
			next.Enabled = map[string]bool{}
		}
		next.Enabled[manifest.Name] = false
		return nil
	}); err != nil {
		installedDir := filepath.Join(a.pluginsDir(), manifest.Name)
		if cleanupErr := os.RemoveAll(installedDir); cleanupErr != nil {
			return a.snapshot(), fmt.Errorf(
				"插件导入后无法保存停用状态，且回滚失败（残留目录 %s）：%w；回滚错误：%v",
				installedDir,
				err,
				cleanupErr,
			)
		}
		return a.snapshot(), fmt.Errorf("插件导入后无法保存停用状态：%w", err)
	}

	a.appendLog(fmt.Sprintf("已导入插件 %s %s", manifest.Name, manifest.Version))
	refreshErr := a.refreshPluginManifests()
	a.stopPluginsWithoutManifestNoLock()
	snap := a.snapshot()
	a.emit("app:snapshot", snap)
	if refreshErr != nil {
		return snap, fmt.Errorf("插件已导入，但刷新插件列表失败：%w", refreshErr)
	}
	return snap, nil
}

func (a *App) SetPluginEnabled(name string, enabled bool) (Snapshot, error) {
	a.lifecycleMu.Lock()
	defer a.lifecycleMu.Unlock()

	a.mu.RLock()
	_, exists := a.manifests[name]
	a.mu.RUnlock()
	if !exists {
		return a.snapshot(), fmt.Errorf("插件 %s 不存在", name)
	}

	if err := a.updateAppConfig(func(next *config.Config) error {
		if next.Enabled == nil {
			next.Enabled = map[string]bool{}
		}
		next.Enabled[name] = enabled
		return nil
	}); err != nil {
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
			delete(a.licenseStates, name)
		}
		a.mu.Unlock()
	}

	dataDir := a.pluginDataDir(name)
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return fmt.Errorf("插件数据目录创建失败：%w", err)
	}
	instance := a.beginPluginInstance(name)
	started, err := plugin.StartWithOptions(
		manifest,
		plugin.Options{
			ExtraEnv: map[string]string{
				"SRELM_PLUGIN_DATA_DIR": dataDir,
			},
			OnExit: func(pluginName string, exitErr error) {
				a.onPluginExitForInstance(pluginName, instance, nil, exitErr)
			},
		},
		func(pluginName, messageID string, payload []byte) {
			a.onPluginActionForInstance(pluginName, instance, messageID, payload)
		},
		func(pluginName string, payload []byte) {
			a.onPluginLogForInstance(pluginName, instance, payload)
		},
	)
	if err != nil {
		a.clearPluginInstance(name, instance)
		a.mu.Lock()
		a.lastError[name] = err.Error()
		a.mu.Unlock()
		a.appendLog("插件 " + name + " 启动失败：" + err.Error())
		return err
	}
	a.mu.Lock()
	if a.lastError[name] != "" {
		if a.restartCounts == nil {
			a.restartCounts = map[string]int{}
		}
		a.restartCounts[name]++
	}
	a.runnings[name] = started
	delete(a.lastError, name)
	a.mu.Unlock()
	a.appendLog("插件 " + name + " 已启动")
	if started.Crashed() {
		a.onPluginExitForInstance(name, instance, started, nil)
		return fmt.Errorf("插件启动后立即退出")
	}
	return nil
}

func (a *App) beginPluginInstance(name string) uint64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.pluginInstanceSeq++
	if a.pluginInstances == nil {
		a.pluginInstances = map[string]uint64{}
	}
	a.pluginInstances[name] = a.pluginInstanceSeq
	if a.states == nil {
		a.states = map[string]map[string]any{}
	}
	a.states[name] = map[string]any{}
	delete(a.licenseStates, name)
	return a.pluginInstanceSeq
}

func (a *App) clearPluginInstance(name string, instance uint64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.pluginInstances[name] == instance {
		delete(a.pluginInstances, name)
	}
}

func (a *App) pluginInstanceCurrent(name string, instance uint64) bool {
	if instance == 0 {
		return true
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.pluginInstances[name] == instance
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
	delete(a.licenseStates, name)
	delete(a.pluginInstances, name)
	a.mu.Unlock()
	a.failPendingForPlugin(name, "插件已停止")
	running.Stop()
	a.appendLog("插件 " + name + " 已停止")
	return true
}

func (a *App) failPendingForPlugin(name, reason string) {
	a.pendingMu.Lock()
	var targets []pendingRequest
	for id, req := range a.pending {
		if req.pluginName == name {
			targets = append(targets, req)
			delete(a.pending, id)
		}
	}
	a.pendingMu.Unlock()
	for _, req := range targets {
		if req.ch == nil {
			continue
		}
		select {
		case req.ch <- map[string]any{"error": reason}:
		default:
		}
	}
}

func (a *App) pluginRunning(name string) bool {
	a.mu.RLock()
	running := a.runnings[name]
	a.mu.RUnlock()
	return running != nil && !running.Crashed()
}

func (a *App) onPluginExit(name string, running *plugin.Running, exitErr error) {
	a.onPluginExitForInstance(name, 0, running, exitErr)
}

func (a *App) onPluginExitForInstance(
	name string,
	instance uint64,
	running *plugin.Running,
	exitErr error,
) {
	if a.closing.Load() {
		return
	}
	a.mu.Lock()
	if instance != 0 && a.pluginInstances[name] != instance {
		a.mu.Unlock()
		return
	}
	current := a.runnings[name]
	if running == nil {
		running = current
	}
	if current == nil || running == nil || current != running {
		a.mu.Unlock()
		return
	}
	delete(a.runnings, name)
	delete(a.states, name)
	delete(a.licenseStates, name)
	delete(a.pluginInstances, name)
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

	a.failPendingForPlugin(name, "插件已退出")
	running.StopDispatch()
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
	a.onPluginActionForInstance(name, 0, messageID, payload)
}

func (a *App) onPluginActionForInstance(
	name string,
	instance uint64,
	messageID string,
	payload []byte,
) {
	if !a.pluginInstanceCurrent(name, instance) {
		return
	}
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
	if rawLicense, hasLicense := values["license"]; hasLicense {
		delete(values, "license")
		if licMap, ok := rawLicense.(map[string]any); ok {
			a.storePluginLicenseState(name, instance, parsePluginLicenseStatus(licMap))
		}
		if len(values) == 0 {
			return
		}
	}
	if errMsg := valueString(values["error"]); errMsg != "" {
		delete(values, "error")
		a.appendLog("插件 " + name + " 上报错误：" + truncateRunes(errMsg, maxPluginLogRunes))
		if len(values) == 0 {
			return
		}
	} else {
		delete(values, "error")
	}

	a.mergeAndEmitPluginState(name, instance, values)
}

func (a *App) mergeAndEmitPluginState(name string, instance uint64, values map[string]any) {
	if len(values) == 0 {
		return
	}
	a.mu.Lock()
	if instance != 0 && a.pluginInstances[name] != instance {
		a.mu.Unlock()
		return
	}
	current := cloneMap(a.states[name])
	for key, value := range values {
		if key == "error" || key == "license" {
			continue
		}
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
	a.onPluginLogForInstance(name, 0, payload)
}

func (a *App) onPluginLogForInstance(name string, instance uint64, payload []byte) {
	if !a.pluginInstanceCurrent(name, instance) {
		return
	}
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
	licState, hasLicState := a.licenseStates[name]
	a.mu.RUnlock()
	if !exists {
		return PluginDetail{}, fmt.Errorf("插件 %s 不存在", name)
	}
	if running == nil || running.Crashed() {
		return PluginDetail{}, fmt.Errorf("请先启动插件，再调整配置或文件")
	}

	var licStatePtr *PluginLicenseStatus
	if hasLicState {
		licCopy := licState
		licStatePtr = &licCopy
	}
	displayName, mergedLicense := a.mergeOnlinePluginMeta(manifest.Name, manifest.Label(), manifest.License)
	view := PluginView{
		Name:           manifest.Name,
		DisplayName:    displayName,
		Version:        manifest.Version,
		Enabled:        true,
		Running:        true,
		Status:         "运行中",
		Subscribe:      append([]string(nil), manifest.Subscribe...),
		Permissions:    cloneBoolMap(manifest.Permissions),
		MinBaseVersion: manifest.MinBaseVersion,
		License:        mergedLicense,
		LicenseState:   licStatePtr,
		ConfigSchema:   manifest.ConfigSchema,
		Actions:        append([]plugin.Action(nil), manifest.Actions...),
		StatusFields:   append([]plugin.StatusField(nil), manifest.Status.Fields...),
		EditableFiles:  append([]plugin.EditableFile(nil), manifest.EditableFiles...),
		State:          state,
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
	if guide, err := plugin.LoadOnboarding(manifest.Dir); err != nil {
		a.appendLog("插件 " + name + " 新手引导读取失败：" + err.Error())
	} else {
		detail.Onboarding = guide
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
	if err := a.writePluginConfig(manifest, dataDir, values); err != nil {
		return PluginDetail{}, err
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

func (a *App) writePluginConfig(manifest plugin.Manifest, dataDir string, values map[string]any) error {
	unlockData := a.lockPluginData(manifest.Name)
	defer unlockData()

	if err := ensureSafePluginDataDir(a.dataDir, dataDir, manifest.Name); err != nil {
		return err
	}
	a.mu.RLock()
	_, stillInstalled := a.manifests[manifest.Name]
	a.mu.RUnlock()
	if !stillInstalled {
		return fmt.Errorf("插件 %s 不存在或已卸载", manifest.Name)
	}

	current, err := loadPluginConfigAt(manifest, dataDir)
	configRecovered := false
	if err != nil {
		if !errors.Is(err, errCorruptPluginConfig) {
			return err
		}
		cfgPath, pathErr := safePluginFileAt(dataDir, "config.json")
		if pathErr != nil {
			return pathErr
		}
		bakPath := fmt.Sprintf("%s.corrupt-%d.bak", cfgPath, time.Now().UnixNano())
		if rerr := os.Rename(cfgPath, bakPath); rerr != nil {
			return fmt.Errorf("备份损坏的插件配置失败：%w", rerr)
		}
		a.appendLog(fmt.Sprintf("插件 %s 配置已损坏，原文件已备份为 %s，本次保存将按新配置重建", manifest.Name, filepath.Base(bakPath)))
		configRecovered = true
	}
	if configRecovered {
		properties, _ := manifest.ConfigSchema["properties"].(map[string]any)
		for key, raw := range properties {
			property, _ := raw.(map[string]any)
			if secret, _ := property["x-secret"].(bool); secret && valueString(values[key]) == secretConfigSentinel {
				return fmt.Errorf("原配置已损坏，请重新填写密钥字段 %s", key)
			}
		}
	}
	next := cloneMap(current)
	for key, value := range values {
		next[key] = value
	}
	next = preserveSecretConfig(manifest.ConfigSchema, current, next)
	if err := validateConfigSchemaFull(manifest.ConfigSchema, next); err != nil {
		return err
	}
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return fmt.Errorf("配置编码失败：%w", err)
	}
	data = append(data, '\n')
	if len(data) > maxEditableFileBytes {
		return fmt.Errorf("配置内容超过大小上限 (%d MB)", maxEditableFileBytes>>20)
	}
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return fmt.Errorf("配置目录创建失败：%w", err)
	}
	cfgTarget, err := safePluginFileAt(dataDir, "config.json")
	if err != nil {
		return err
	}
	if err := fsutil.WriteFileAtomic(cfgTarget, data, 0600); err != nil {
		return fmt.Errorf("配置写入失败：%w", err)
	}
	return nil
}

func (a *App) SavePluginFile(name, relative, content string) (PluginDetail, error) {
	if int64(len(content)) > maxEditableFileBytes {
		return PluginDetail{}, fmt.Errorf("文件内容超过大小上限 (%d MB)", maxEditableFileBytes>>20)
	}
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
	unlockData := a.lockPluginData(name)
	if err := ensureSafePluginDataDir(a.dataDir, dataDir, name); err != nil {
		unlockData()
		return PluginDetail{}, err
	}
	a.mu.RLock()
	_, stillInstalled := a.manifests[name]
	a.mu.RUnlock()
	if !stillInstalled {
		unlockData()
		return PluginDetail{}, fmt.Errorf("插件 %s 已卸载", name)
	}
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		unlockData()
		return PluginDetail{}, fmt.Errorf("插件数据目录创建失败：%w", err)
	}
	path, err := safePluginFileAt(dataDir, declared.Path)
	if err != nil {
		unlockData()
		return PluginDetail{}, err
	}
	if err := fsutil.WriteFileAtomic(path, []byte(content), 0600); err != nil {
		unlockData()
		return PluginDetail{}, fmt.Errorf("文件写入失败：%w", err)
	}
	unlockData()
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
	return a.runPluginAction(name, actionID, nil)
}

func (a *App) RunPluginActionWithValue(name, actionID string, value int64) (Snapshot, error) {
	return a.runPluginAction(name, actionID, &value)
}

func (a *App) runPluginAction(name, actionID string, value *int64) (Snapshot, error) {
	a.mu.RLock()
	manifest, exists := a.manifests[name]
	running := a.runnings[name]
	instance := a.pluginInstances[name]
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
	var extraPayload map[string]any
	if selected.Input != nil {
		if value == nil {
			return a.snapshot(), fmt.Errorf("操作 %s 需要填写%s", selected.Label, selected.Input.Label)
		}
		if selected.Input.Type != "integer" {
			return a.snapshot(), fmt.Errorf("操作 %s 的输入类型不受支持", actionID)
		}
		if selected.Input.Min != nil && *value < *selected.Input.Min {
			return a.snapshot(), fmt.Errorf("%s不能小于 %d", selected.Input.Label, *selected.Input.Min)
		}
		if selected.Input.Max != nil && *value > *selected.Input.Max {
			return a.snapshot(), fmt.Errorf("%s不能大于 %d", selected.Input.Label, *selected.Input.Max)
		}
		extraPayload = map[string]any{"value": *value}
	} else if value != nil {
		return a.snapshot(), fmt.Errorf("操作 %s 不接受参数", selected.Label)
	}

	requestID := fmt.Sprintf("action:%s:%s:%d:%d", name, actionID, time.Now().UnixNano(), a.reqSeq.Add(1))
	ch := make(chan map[string]any, 1)
	a.pendingMu.Lock()
	a.pending[requestID] = pendingRequest{pluginName: name, ch: ch}
	a.pendingMu.Unlock()
	defer func() {
		a.pendingMu.Lock()
		delete(a.pending, requestID)
		a.pendingMu.Unlock()
	}()

	var sendErr error
	if extraPayload != nil {
		sendErr = running.SendCommandPayloadWithID(actionID, requestID, extraPayload)
	} else {
		sendErr = running.SendCommandWithID(actionID, requestID)
	}
	if sendErr != nil {
		return a.snapshot(), fmt.Errorf("发送操作失败：%w", sendErr)
	}

	select {
	case response := <-ch:
		if rawLicense, hasLic := response["license"]; hasLic {
			if licMap, ok := rawLicense.(map[string]any); ok {
				a.storePluginLicenseState(name, instance, parsePluginLicenseStatus(licMap))
			}
		}
		if errMsg := valueString(response["error"]); errMsg != "" {
			a.appendLog("插件 " + name + " 执行操作 " + selected.Label + " 失败：" + truncateRunes(errMsg, maxPluginLogRunes))
			return a.snapshot(), fmt.Errorf("%s", errMsg)
		}
		// 同步响应携带的其余状态字段照常合并进宿主状态，避免吞掉插件返回的新状态快照。
		stateFields := cloneMap(response)
		delete(stateFields, "error")
		delete(stateFields, "license")
		if len(stateFields) > 0 {
			a.mergeAndEmitPluginState(name, instance, stateFields)
		}
	case <-time.After(pluginActionTimeout):
		a.appendLog("插件 " + name + " 执行操作 " + selected.Label + " 响应超时")
		return a.snapshot(), fmt.Errorf("操作 %s 响应超时", selected.Label)
	}

	logText := "插件 " + name + " 执行操作 " + selected.Label
	if value != nil {
		logText += fmt.Sprintf("：%d", *value)
	}
	a.appendLog(logText)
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

	requestID := fmt.Sprintf("options:%s:%s:%d:%d", name, field, time.Now().UnixNano(), a.reqSeq.Add(1))
	channel := make(chan map[string]any, 1)
	a.pendingMu.Lock()
	a.pending[requestID] = pendingRequest{pluginName: name, ch: channel}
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
		if errMsg := valueString(response["error"]); errMsg != "" {
			return nil, fmt.Errorf("%s", errMsg)
		}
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
	req, exists := a.pending[messageID]
	delete(a.pending, messageID)
	a.pendingMu.Unlock()
	if !exists || req.ch == nil {
		return false
	}
	select {
	case req.ch <- payload:
		return true
	default:
		return false
	}
}

// GetPluginLicenseStatus 查询已启用声明式授权的运行中插件当前授权状态。
func (a *App) GetPluginLicenseStatus(name string) (PluginLicenseStatus, error) {
	return a.runPluginLicenseCommand(name, "license-status", nil, licenseStatusTimeout)
}

// ActivatePluginLicense 向已启用声明式授权的运行中插件转发激活码并同步返回最新状态。
func (a *App) ActivatePluginLicense(name, key string) (PluginLicenseStatus, error) {
	trimmedKey := strings.TrimSpace(key)
	if trimmedKey == "" {
		return PluginLicenseStatus{}, fmt.Errorf("请输入激活码")
	}
	if len([]rune(trimmedKey)) > 256 {
		return PluginLicenseStatus{}, fmt.Errorf("激活码长度超出限制")
	}
	if _, _, err := a.requireLicensePluginRunning(name); err != nil {
		return PluginLicenseStatus{}, err
	}
	a.appendLog("插件 " + name + " 提交了授权激活请求")
	status, err := a.runPluginLicenseCommand(
		name,
		"license-activate",
		map[string]any{"key": trimmedKey},
		licenseMutateTimeout,
	)
	if err != nil {
		a.appendLog("插件 " + name + " 授权激活失败：" + err.Error())
		return status, err
	}
	a.appendLog("插件 " + name + " 授权状态已更新：" + status.State)
	return status, nil
}

// UnbindPluginLicense 向已启用声明式授权的运行中插件转发解绑换机指令。
func (a *App) UnbindPluginLicense(name string) (PluginLicenseStatus, error) {
	if _, _, err := a.requireLicensePluginRunning(name); err != nil {
		return PluginLicenseStatus{}, err
	}
	a.appendLog("插件 " + name + " 提交了解绑换机请求")
	status, err := a.runPluginLicenseCommand(name, "license-unbind", nil, licenseMutateTimeout)
	if err != nil {
		a.appendLog("插件 " + name + " 解绑失败：" + err.Error())
		return status, err
	}
	a.appendLog("插件 " + name + " 解绑完成，当前状态：" + status.State)
	return status, nil
}

func (a *App) requireLicensePluginRunning(name string) (*plugin.Running, uint64, error) {
	a.mu.RLock()
	manifest, exists := a.manifests[name]
	running := a.runnings[name]
	instance := a.pluginInstances[name]
	a.mu.RUnlock()
	if !exists {
		return nil, 0, fmt.Errorf("插件 %s 不存在", name)
	}
	if manifest.License == nil || !manifest.License.Required {
		return nil, 0, fmt.Errorf("插件 %s 未声明授权校验", name)
	}
	if running == nil || running.Crashed() {
		return nil, 0, fmt.Errorf("插件尚未运行")
	}
	return running, instance, nil
}

func (a *App) runPluginLicenseCommand(
	name, command string,
	payload map[string]any,
	timeout time.Duration,
) (PluginLicenseStatus, error) {
	running, instance, err := a.requireLicensePluginRunning(name)
	if err != nil {
		return PluginLicenseStatus{}, err
	}
	requestID := fmt.Sprintf("license:%s:%s:%d:%d", name, command, time.Now().UnixNano(), a.reqSeq.Add(1))
	channel := make(chan map[string]any, 1)
	a.pendingMu.Lock()
	if a.pending == nil {
		a.pending = map[string]pendingRequest{}
	}
	a.pending[requestID] = pendingRequest{pluginName: name, ch: channel}
	a.pendingMu.Unlock()
	defer func() {
		a.pendingMu.Lock()
		delete(a.pending, requestID)
		a.pendingMu.Unlock()
	}()

	if err := running.SendCommandPayloadWithID(command, requestID, payload); err != nil {
		return PluginLicenseStatus{}, fmt.Errorf("发送授权命令失败：%w", err)
	}
	select {
	case response := <-channel:
		var status PluginLicenseStatus
		hasLicense := false
		if licMap, ok := response["license"].(map[string]any); ok {
			status = parsePluginLicenseStatus(licMap)
			hasLicense = true
			a.storePluginLicenseState(name, instance, status)
		}
		if errMsg := licenseResponseError(response, status); errMsg != "" {
			if !hasLicense {
				a.mu.RLock()
				if prev, ok := a.licenseStates[name]; ok {
					status = prev
				} else {
					status = PluginLicenseStatus{State: "unknown", Message: errMsg}
				}
				a.mu.RUnlock()
			}
			return status, fmt.Errorf("%s", errMsg)
		}
		if !hasLicense {
			return PluginLicenseStatus{}, fmt.Errorf("插件未返回有效授权状态")
		}
		return status, nil
	case <-time.After(timeout):
		return PluginLicenseStatus{}, fmt.Errorf("插件授权响应超时")
	}
}

func (a *App) storePluginLicenseState(name string, instance uint64, status PluginLicenseStatus) bool {
	a.mu.Lock()
	if instance != 0 && a.pluginInstances[name] != instance {
		a.mu.Unlock()
		return false
	}
	if a.licenseStates == nil {
		a.licenseStates = map[string]PluginLicenseStatus{}
	}
	a.licenseStates[name] = status
	a.mu.Unlock()
	a.emit("plugin:license", map[string]any{"name": name, "license": status})
	return true
}

func parsePluginLicenseStatus(raw map[string]any) PluginLicenseStatus {
	state := strings.TrimSpace(truncateRunes(valueString(raw["state"]), 64))
	if state == "" {
		state = "unknown"
	}
	return PluginLicenseStatus{
		State:             state,
		MaskedKey:         strings.TrimSpace(truncateRunes(valueString(raw["maskedKey"]), 128)),
		ActivatedAt:       strings.TrimSpace(truncateRunes(valueString(raw["activatedAt"]), 64)),
		UnbindAvailableAt: strings.TrimSpace(truncateRunes(valueString(raw["unbindAvailableAt"]), 64)),
		Message:           strings.TrimSpace(truncateRunes(valueString(raw["message"]), 1024)),
	}
}

func licenseResponseError(response map[string]any, status PluginLicenseStatus) string {
	if msg := strings.TrimSpace(valueString(response["error"])); msg != "" {
		return msg
	}
	if okVal, exists := response["ok"].(bool); exists && !okVal {
		if status.Message != "" {
			return status.Message
		}
		return "授权操作失败"
	}
	return ""
}

func (a *App) SendSimulator(request SimulatorRequest) (SimulationResult, error) {
	event, err := buildSimulatorEvent(request)
	if err != nil {
		return SimulationResult{Snapshot: a.snapshot()}, fmt.Errorf("事件校验失败：%w", err)
	}

	targets, failures := a.dispatchEventToPlugins(event)
	for _, failure := range failures {
		a.appendLog("发送给 " + failure.plugin + " 失败：" + failure.category)
	}
	if len(targets) == 0 {
		if len(failures) > 0 {
			details := make([]string, 0, len(failures))
			for _, failure := range failures {
				details = append(details, failure.plugin+"="+failure.category)
			}
			return SimulationResult{Snapshot: a.snapshot()}, fmt.Errorf(
				"模拟事件未发送到任何插件：%s",
				strings.Join(details, "，"),
			)
		}
		return SimulationResult{Snapshot: a.snapshot()}, fmt.Errorf(
			"没有运行中且订阅%s事件的插件",
			simKindLabel(event.Kind),
		)
	}
	message := fmt.Sprintf("模拟%s已发送给 %d 个插件", simKindLabel(event.Kind), len(targets))
	if len(targets) > 0 {
		message += "：" + strings.Join(targets, "、")
	}
	if len(failures) > 0 {
		message += fmt.Sprintf("；另有 %d 个插件分发失败", len(failures))
	}
	a.appendLog(message)
	return SimulationResult{
		Message:  message,
		Targets:  targets,
		Snapshot: a.snapshot(),
	}, nil
}

func buildSimulatorEvent(request SimulatorRequest) (events.Event, error) {
	kind := strings.TrimSpace(request.Kind)
	switch kind {
	case "danmu", "gift", "guard", "superchat", "interact":
	default:
		return events.Event{}, fmt.Errorf("不支持模拟事件类型 %s", kind)
	}

	text := strings.TrimSpace(request.Text)
	if text == "" {
		text = defaultSimText(kind)
	}
	event := events.NewSim(kind, fmt.Sprintf("gui-%s-%d", kind, time.Now().UnixNano()), text)
	uid := request.UID
	if uid == 0 {
		uid = 10001
	}
	uname := strings.TrimSpace(request.Uname)
	if uname == "" {
		uname = "模拟用户"
	}
	event.User = &events.User{
		UID:   uid,
		Uname: uname,
		Face:  strings.TrimSpace(request.Face),
	}

	switch kind {
	case "danmu":
		event.Data = map[string]any{"text": text}
	case "gift":
		giftName := strings.TrimSpace(request.GiftName)
		if giftName == "" {
			giftName = text
		}
		quantity := request.Quantity
		if quantity == 0 {
			quantity = 1
		}
		giftData := map[string]any{
			"giftName":  giftName,
			"quantity":  quantity,
			"unitPrice": request.UnitPrice,
		}
		if blind := strings.TrimSpace(request.BlindGiftName); blind != "" {
			giftData["blindGiftName"] = blind
		}
		event.Data = giftData
	case "guard":
		guardLevel := request.GuardLevel
		if guardLevel == 0 {
			guardLevel = 3
		}
		quantity := request.Quantity
		if quantity == 0 {
			quantity = 1
		}
		event.Data = map[string]any{"guardLevel": guardLevel, "quantity": quantity}
	case "superchat":
		event.Data = map[string]any{"text": text, "amount": request.Amount}
	case "interact":
		msgType := request.InteractType
		if msgType == 0 {
			msgType = events.InteractFollowMsgType
		}
		event.Data = map[string]any{"msgType": msgType}
	}
	if err := events.Validate(event); err != nil {
		return events.Event{}, err
	}
	return event, nil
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
	path, err := safePluginFileAt(dataDir, "config.json")
	if err != nil {
		return values, err
	}
	data, err := fsutil.ReadFileLimited(path, maxEditableFileBytes)
	if err != nil {
		if os.IsNotExist(err) {
			return values, nil
		}
		return values, fmt.Errorf("读取插件配置失败：%w", err)
	}
	var current map[string]any
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if err := json.Unmarshal(data, &current); err != nil {
		return values, fmt.Errorf("%w：%v", errCorruptPluginConfig, err)
	}
	for key, value := range current {
		values[key] = value
	}
	return values, nil
}

// ensureSafePluginDataDir 校验 plugin-data 父目录与目标插件数据目录均非符号链接或
// Windows NTFS 目录联接点，防止受控插件利用 Junction 诱导底座越界写文件。
func ensureSafePluginDataDir(baseDir, dataDir, pluginName string) error {
	if strings.TrimSpace(baseDir) == "" || strings.TrimSpace(dataDir) == "" {
		return fmt.Errorf("插件数据目录为空")
	}
	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return err
	}
	absData, err := filepath.Abs(dataDir)
	if err != nil {
		return err
	}
	parentDir := filepath.Join(absBase, "plugin-data")
	if filepath.Dir(absData) != parentDir || filepath.Base(absData) != pluginName {
		return fmt.Errorf("插件数据目录路径不合法")
	}
	for _, dirPath := range []string{absBase, parentDir, absData} {
		isReparse, rerr := fsutil.IsReparseOrSymlink(dirPath)
		if os.IsNotExist(rerr) {
			continue
		}
		if rerr != nil {
			return rerr
		}
		if isReparse {
			return fmt.Errorf("拒绝访问符号链接或目录联接点：%s", dirPath)
		}
	}
	return nil
}

func safePluginFileAt(rootDir, relative string) (string, error) {
	root, err := filepath.Abs(rootDir)
	if err != nil {
		return "", err
	}
	if isReparse, rerr := fsutil.IsReparseOrSymlink(root); rerr == nil && isReparse {
		return "", fmt.Errorf("插件目录不允许符号链接或目录联接点")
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
	if isReparse, rerr := fsutil.IsReparseOrSymlink(target); rerr == nil && isReparse {
		return "", fmt.Errorf("不允许编辑符号链接或目录联接点")
	}
	resolvedRoot, rootErr := filepath.EvalSymlinks(root)
	if rootErr == nil {
		if resolved, err := filepath.EvalSymlinks(target); err == nil {
			if !pathWithin(resolvedRoot, resolved) {
				return "", fmt.Errorf("文件解析后越出插件目录")
			}
		} else if os.IsNotExist(err) {
			// 新建文件尚不存在时，校验其已存在的最近祖先目录不越出 root。
			probe := filepath.Dir(target)
			for probe != "" && probe != root {
				if resolvedDir, derr := filepath.EvalSymlinks(probe); derr == nil {
					if !pathWithin(resolvedRoot, resolvedDir) {
						return "", fmt.Errorf("父目录解析后越出插件目录")
					}
					break
				}
				next := filepath.Dir(probe)
				if next == probe {
					break
				}
				probe = next
			}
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
		isReparse, err := fsutil.IsReparseOrSymlink(current)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if isReparse {
			return fmt.Errorf("文件路径包含符号链接或目录联接点，已拒绝访问")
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
	return fsutil.ReadFileLimited(path, maxEditableFileBytes)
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
		return "模拟事件"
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
