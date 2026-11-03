package main

import (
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
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"lockchain-base/internal/config"
	"lockchain-base/internal/events"
	"lockchain-base/internal/fsutil"
	"lockchain-base/internal/plugin"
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
	a.appendLog(fmt.Sprintf("已导入插件 %s %s", manifest.Name, manifest.Version))
	_, _ = a.refreshPluginManifests()
	snap := a.snapshot()
	a.emit("app:snapshot", snap)
	return snap, nil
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
	cfg := a.cfg
	a.mu.Unlock()

	if err := config.Save(a.cfgPath, cfg); err != nil {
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
	for _, name := range names {
		a.stopPluginNoLock(name)
	}
	a.appendLog("已停止全部插件")
	snap := a.snapshot()
	a.emit("app:snapshot", snap)
	return snap, nil
}

func (a *App) startPluginNoLock(name string) error {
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

	started, err := plugin.Start(manifest)
	if err != nil {
		a.mu.Lock()
		a.lastError[name] = err.Error()
		a.mu.Unlock()
		a.appendLog("插件 " + name + " 启动失败：" + err.Error())
		return err
	}
	started.OnAction = a.onPluginAction
	started.OnLog = a.onPluginLog
	started.OnExit = func(pluginName string, exitErr error) {
		a.onPluginExit(pluginName, started, exitErr)
	}

	a.mu.Lock()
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
	if raw, ok := values["options"]; ok {
		if options, ok := raw.(map[string]any); ok {
			a.deliverOptions(messageID, options)
		}
		delete(values, "options")
	}
	if len(values) == 0 {
		return
	}

	a.mu.Lock()
	if a.states[name] == nil {
		a.states[name] = map[string]any{}
	}
	for key, value := range values {
		a.states[name][key] = value
	}
	state := cloneMap(a.states[name])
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
	a.appendLog("[" + name + "] " + text)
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
		return PluginDetail{}, fmt.Errorf("插件尚未运行，配置与文件操作仅在启动后可用")
	}

	view := PluginView{
		Name:          manifest.Name,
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
	values, configErr := loadPluginConfig(manifest)
	detail := PluginDetail{
		Plugin: view,
		Config: values,
		Files:  make([]PluginFileView, 0, len(manifest.EditableFiles)),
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
		path, err := safePluginFile(manifest, file.Path)
		if err != nil {
			item.Error = err.Error()
		} else if data, err := os.ReadFile(path); err != nil {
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

	next, err := loadPluginConfig(manifest)
	if err != nil {
		return PluginDetail{}, err
	}
	for key, value := range values {
		next[key] = value
	}
	if err := validateConfigSchema(manifest.ConfigSchema, next); err != nil {
		return PluginDetail{}, err
	}
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return PluginDetail{}, fmt.Errorf("配置编码失败：%w", err)
	}
	if err := fsutil.WriteFileAtomic(filepath.Join(manifest.Dir, "config.json"), append(data, '\n'), 0644); err != nil {
		return PluginDetail{}, fmt.Errorf("配置写入失败：%w", err)
	}
	a.appendLog("插件 " + name + " 配置已保存")
	if manifest.ConfigReloadCommand != "" {
		if err := running.SendCommand(manifest.ConfigReloadCommand); err != nil {
			detail, detailErr := a.pluginDetail(name)
			if detailErr != nil {
				return PluginDetail{}, err
			}
			return detail, fmt.Errorf("配置已保存，但热重载失败：%w", err)
		}
		a.appendLog("插件 " + name + " 已请求重载配置")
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
		return PluginDetail{}, fmt.Errorf("文件未在插件清单中声明")
	}
	if strings.EqualFold(filepath.Ext(declared.Path), ".json") && !json.Valid([]byte(content)) {
		return PluginDetail{}, fmt.Errorf("%s 不是合法 JSON", declared.Label)
	}
	path, err := safePluginFile(manifest, declared.Path)
	if err != nil {
		return PluginDetail{}, err
	}
	if err := fsutil.WriteFileAtomic(path, []byte(content), 0644); err != nil {
		return PluginDetail{}, fmt.Errorf("文件写入失败：%w", err)
	}
	a.appendLog("插件 " + name + " 文件已保存：" + declared.Path)
	if declared.ReloadCommand != "" {
		if err := running.SendCommand(declared.ReloadCommand); err != nil {
			detail, detailErr := a.pluginDetail(name)
			if detailErr != nil {
				return PluginDetail{}, err
			}
			return detail, fmt.Errorf("文件已保存，但热重载失败：%w", err)
		}
		a.appendLog("插件 " + name + " 已请求重载：" + declared.ReloadCommand)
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
	found := false
	for _, action := range manifest.Actions {
		if action.ID == actionID {
			found = true
			break
		}
	}
	if !found {
		return a.snapshot(), fmt.Errorf("插件未声明操作 %s", actionID)
	}
	if err := running.SendCommand(actionID); err != nil {
		return a.snapshot(), fmt.Errorf("发送操作失败：%w", err)
	}
	a.appendLog("插件 " + name + " 执行操作 " + actionID)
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
		return nil, fmt.Errorf("字段 %s 未声明扫描命令", field)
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
	case options := <-channel:
		values := stringList(options[field])
		if len(values) == 0 {
			for _, value := range options {
				values = stringList(value)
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

func (a *App) deliverOptions(messageID string, options map[string]any) {
	a.pendingMu.Lock()
	channel := a.pending[messageID]
	delete(a.pending, messageID)
	a.pendingMu.Unlock()
	if channel == nil {
		return
	}
	select {
	case channel <- options:
	default:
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
		event.Data = map[string]any{"giftName": "gift1", "price": 1.0}
	case "guard":
		event.Data = map[string]any{"guard": "guard"}
	case "superchat":
		event.Data = map[string]any{"price": 30.0}
	}
	if err := events.Validate(event); err != nil {
		return SimulationResult{Snapshot: a.snapshot()}, fmt.Errorf("事件校验失败：%w", err)
	}

	a.mu.RLock()
	type target struct {
		name    string
		running *plugin.Running
	}
	targetsToSend := make([]target, 0, len(a.runnings))
	for name, running := range a.runnings {
		manifest, ok := a.manifests[name]
		if !ok || running == nil || running.Crashed() || !subscribes(manifest.Subscribe, kind) {
			continue
		}
		targetsToSend = append(targetsToSend, target{name: name, running: running})
	}
	a.mu.RUnlock()

	sort.Slice(targetsToSend, func(i, j int) bool { return targetsToSend[i].name < targetsToSend[j].name })
	targets := make([]string, 0, len(targetsToSend))
	for _, item := range targetsToSend {
		if err := item.running.SendEvent(event); err != nil {
			a.appendLog("发送给 " + item.name + " 失败：" + err.Error())
			continue
		}
		targets = append(targets, item.name)
	}
	message := fmt.Sprintf("模拟%s已发送给 %d 个插件", simKindLabel(kind), len(targets))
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

func loadPluginConfig(manifest plugin.Manifest) (map[string]any, error) {
	values := map[string]any{}
	properties, _ := manifest.ConfigSchema["properties"].(map[string]any)
	for key, raw := range properties {
		property, _ := raw.(map[string]any)
		if value, ok := property["default"]; ok {
			values[key] = value
		}
	}
	path := filepath.Join(manifest.Dir, "config.json")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return values, nil
		}
		return values, fmt.Errorf("读取插件配置失败：%w", err)
	}
	var current map[string]any
	if err := json.Unmarshal(data, &current); err != nil {
		return values, fmt.Errorf("插件配置不是合法 JSON：%w", err)
	}
	for key, value := range current {
		values[key] = value
	}
	return values, nil
}

func safePluginFile(manifest plugin.Manifest, relative string) (string, error) {
	root, err := filepath.Abs(manifest.Dir)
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
		return "送了小花"
	case "guard":
		return "开舰长了"
	case "superchat":
		return "SC 留言"
	case "interact":
		return "关注了"
	default:
		return "测试事件"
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
