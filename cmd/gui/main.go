package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
	"lockchain-base/internal/config"
	"lockchain-base/internal/events"
	"lockchain-base/internal/plugin"
)

type pluginRow struct {
	Name      string
	Version   string
	Enabled   bool
	Status    string
	Subscribe string
}

type pluginModel struct {
	walk.TableModelBase
	items          []pluginRow
	OnCheckChanged func(row int, checked bool)
}

func (m *pluginModel) RowCount() int { return len(m.items) }

func (m *pluginModel) Value(row, col int) interface{} {
	if row < 0 || row >= len(m.items) {
		return ""
	}
	it := m.items[row]
	switch col {
	case 0:
		return it.Name
	case 1:
		return it.Version
	case 2:
		return it.Status
	default:
		return it.Subscribe
	}
}

func (m *pluginModel) Checked(row int) bool {
	return row >= 0 && row < len(m.items) && m.items[row].Enabled
}

func (m *pluginModel) SetChecked(row int, checked bool) error {
	if row < 0 || row >= len(m.items) {
		return nil
	}
	m.items[row].Enabled = checked
	if m.OnCheckChanged != nil {
		m.OnCheckChanged(row, checked)
	}
	return nil
}

func (m *pluginModel) setItems(items []pluginRow) {
	if len(items) != len(m.items) {
		m.items = items
		m.PublishRowsReset()
		return
	}
	for i := range items {
		if items[i].Name != m.items[i].Name {
			m.items = items
			m.PublishRowsReset()
			return
		}
	}

	from, to := -1, -1
	for i := range items {
		if m.items[i] == items[i] {
			continue
		}
		m.items[i] = items[i]
		if from == -1 {
			from = i
		}
		to = i
	}
	if from != -1 {
		m.PublishRowsChanged(from, to)
	}
}

type app struct {
	mw      *walk.MainWindow
	cfg     config.Config
	cfgPath string
	baseDir string

	mans      map[string]plugin.Manifest
	runnings  map[string]*plugin.Running
	lastError map[string]string
	states    map[string]map[string]any

	pModel *pluginModel
	pTable *walk.TableView

	pStartBtn  *walk.PushButton
	pStopBtn   *walk.PushButton
	pEnterBtn  *walk.PushButton
	pStartAll  *walk.PushButton
	pStopAll   *walk.PushButton
	pDetailLbl *walk.Label
	pManifest  *walk.Label
	pEmpty     *walk.Label

	roomEdit   *walk.LineEdit
	liveCheck  *walk.CheckBox
	liveStatus *walk.Label
	liveEnv    *walk.Label

	simText   *walk.LineEdit
	simStatus *walk.Label

	headerStatus *walk.Label
	log          *walk.TextEdit
	statItem     *walk.StatusBarItem

	pages        map[string]*pluginPage
	pendingOpts  map[string]optionRequest
	manifestErrs string
	startupIssue string
	closing      atomic.Bool
}

func (a *app) appendLog(message string) {
	if a.log == nil {
		return
	}
	line := time.Now().Format("15:04:05") + "  " + message
	a.log.AppendText(line + "\r\n")
}

func (a *app) setStatus(message string) {
	if a.statItem != nil {
		a.statItem.SetText(message)
	}
}

func (a *app) pluginsDir() string {
	return filepath.Join(a.baseDir, "plugins")
}

func (a *app) pluginsDirLabel() string {
	dir := a.pluginsDir()
	if rel, err := filepath.Rel(a.baseDir, dir); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
		return rel
	}
	return dir
}

func (a *app) refreshPlugins() {
	// Full discovery is reserved for startup, explicit refresh, and imports.
	// Runtime state transitions update only the affected table rows below.
	mans, errs := plugin.DiscoverAll(a.pluginsDir())
	errorText := make([]string, 0, len(errs))
	for _, err := range errs {
		errorText = append(errorText, err.Error())
	}
	if next := strings.Join(errorText, "\n"); next != "" && next != a.manifestErrs {
		a.appendLog("插件清单错误：" + strings.Join(errorText, "；"))
	}
	a.manifestErrs = strings.Join(errorText, "\n")
	if a.pManifest != nil {
		if a.manifestErrs == "" {
			setLabelText(a.pManifest, "")
			setLabelVisible(a.pManifest, false)
		} else {
			setLabelText(a.pManifest, "有插件未能加载："+strings.Join(errorText, "；"))
			a.pManifest.SetTextColor(colorDanger)
			setLabelVisible(a.pManifest, true)
		}
	}

	sort.Slice(mans, func(i, j int) bool { return mans[i].Name < mans[j].Name })
	a.mans = make(map[string]plugin.Manifest, len(mans))
	selectedName := a.selectedPluginName()
	rows := make([]pluginRow, 0, len(mans))
	for _, m := range mans {
		a.mans[m.Name] = m
		rows = append(rows, a.pluginRowFor(m))
	}
	a.pModel.setItems(rows)
	if a.pEmpty != nil {
		setLabelVisible(a.pEmpty, len(rows) == 0)
	}

	selectedRow := -1
	for i, row := range rows {
		if row.Name == selectedName {
			selectedRow = i
			break
		}
	}
	if selectedRow >= 0 && a.pTable != nil {
		if a.pTable.CurrentIndex() != selectedRow {
			a.pTable.SetCurrentIndex(selectedRow)
		}
	} else if len(rows) > 0 && a.pTable != nil {
		index := a.pTable.CurrentIndex()
		if index < 0 || index >= len(rows) {
			a.pTable.SetCurrentIndex(0)
		}
	}
	a.updatePluginActions()
	a.updateHeaderStatus()
}

func (a *app) pluginRowFor(m plugin.Manifest) pluginRow {
	enabled := plugin.IsEnabled(m, a.cfg.Enabled)
	status := "已启用"
	if !enabled {
		status = "已停用"
	} else if running, ok := a.runnings[m.Name]; ok && !running.Crashed() {
		status = "运行中"
	} else if a.lastError[m.Name] != "" {
		status = "异常退出"
	}
	return pluginRow{
		Name:      m.Name,
		Version:   m.Version,
		Enabled:   enabled,
		Status:    status,
		Subscribe: formatSubscriptions(m.Subscribe),
	}
}

func (a *app) updatePluginRows() {
	if a.pModel == nil {
		return
	}
	from, to := -1, -1
	for i, current := range a.pModel.items {
		m, ok := a.mans[current.Name]
		if !ok {
			continue
		}
		next := a.pluginRowFor(m)
		if current == next {
			continue
		}
		a.pModel.items[i] = next
		if from == -1 {
			from = i
		}
		to = i
	}
	if from != -1 {
		a.pModel.PublishRowsChanged(from, to)
	}
	a.updatePluginActions()
	a.updateHeaderStatus()
}

func (a *app) updateHeaderStatus() {
	if a.headerStatus == nil {
		return
	}
	enabled := 0
	for _, m := range a.mans {
		if plugin.IsEnabled(m, a.cfg.Enabled) {
			enabled++
		}
	}
	setLabelText(a.headerStatus, fmt.Sprintf("%d 个插件运行中 / %d 个已启用", len(a.runnings), enabled))
}

func (a *app) selectedPluginName() string {
	if a.pTable == nil || a.pModel == nil {
		return ""
	}
	index := a.pTable.CurrentIndex()
	if index < 0 || index >= len(a.pModel.items) {
		return ""
	}
	return a.pModel.items[index].Name
}

func (a *app) selectedPlugin() (plugin.Manifest, string, bool) {
	name := a.selectedPluginName()
	if name == "" {
		return plugin.Manifest{}, "", false
	}
	m, ok := a.mans[name]
	return m, name, ok
}

func (a *app) updatePluginActions() {
	_, name, ok := a.selectedPlugin()
	enabled := false
	running := false
	runningCount := 0
	startableCount := 0
	for _, m := range a.mans {
		if plugin.IsEnabled(m, a.cfg.Enabled) {
			if current, exists := a.runnings[m.Name]; !exists || current.Crashed() {
				startableCount++
			}
		}
		if current, exists := a.runnings[m.Name]; exists && !current.Crashed() {
			runningCount++
		}
	}
	if ok && name != "" {
		enabled = plugin.IsEnabled(a.mans[name], a.cfg.Enabled)
		if r, exists := a.runnings[name]; exists && !r.Crashed() {
			running = true
		}
	}
	if a.pStartBtn != nil {
		a.pStartBtn.SetEnabled(ok && enabled && !running)
	}
	if a.pStopBtn != nil {
		a.pStopBtn.SetEnabled(ok && running)
	}
	if a.pEnterBtn != nil {
		a.pEnterBtn.SetEnabled(ok && running)
	}
	if a.pStartAll != nil {
		a.pStartAll.SetEnabled(startableCount > 0)
	}
	if a.pStopAll != nil {
		a.pStopAll.SetEnabled(runningCount > 0)
	}
	if a.pDetailLbl != nil {
		switch {
		case !ok:
			setLabelText(a.pDetailLbl, "选择一个插件查看可用操作")
			a.pDetailLbl.SetTextColor(colorMuted)
		case !enabled:
			setLabelText(a.pDetailLbl, "该插件已停用，勾选启用后才能启动")
			a.pDetailLbl.SetTextColor(colorWarn)
		case running:
			setLabelText(a.pDetailLbl, "插件正在运行，可进入独立子页管理状态、配置和文件")
			a.pDetailLbl.SetTextColor(colorAccent)
		case a.lastError[name] != "":
			setLabelText(a.pDetailLbl, "上次启动失败："+a.lastError[name])
			a.pDetailLbl.SetTextColor(colorDanger)
		default:
			setLabelText(a.pDetailLbl, "插件尚未运行，启动后进入子页")
			a.pDetailLbl.SetTextColor(colorMuted)
		}
	}
}

func setLabelText(label *walk.Label, text string) {
	if label != nil && label.Text() != text {
		label.SetText(text)
	}
}

func setLabelVisible(label *walk.Label, visible bool) {
	if label != nil && label.Visible() != visible {
		label.SetVisible(visible)
	}
}

func (a *app) setPluginEnabled(row int, checked bool) {
	if row < 0 || row >= len(a.pModel.items) {
		return
	}
	name := a.pModel.items[row].Name
	if a.cfg.Enabled == nil {
		a.cfg.Enabled = map[string]bool{}
	}
	old, hadOld := a.cfg.Enabled[name]
	a.cfg.Enabled[name] = checked
	if err := config.Save(a.cfgPath, a.cfg); err != nil {
		if hadOld {
			a.cfg.Enabled[name] = old
		} else {
			delete(a.cfg.Enabled, name)
		}
		walk.MsgBox(a.mw, "保存插件状态", "保存失败："+err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		a.setStatus("插件状态保存失败：" + name)
		a.updatePluginRows()
		return
	}
	if checked {
		a.appendLog("已启用插件 " + name)
		a.setStatus("已启用插件 " + name)
	} else {
		a.appendLog("已停用插件 " + name)
		a.setStatus("已停用插件 " + name)
		a.stopPluginState(name)
	}
	a.updatePluginRows()
}

func (a *app) startPlugin(name string, quiet bool) bool {
	m, ok := a.mans[name]
	if !ok {
		return false
	}
	if !plugin.IsEnabled(m, a.cfg.Enabled) {
		if !quiet {
			walk.MsgBox(a.mw, "启动插件", "插件已停用，请先勾选启用。", walk.MsgBoxOK|walk.MsgBoxIconWarning)
		}
		return false
	}
	if current, exists := a.runnings[name]; exists {
		if !current.Crashed() {
			return true
		}
		delete(a.runnings, name)
		delete(a.states, name)
		a.closePluginPage(name)
	}
	dataDir := filepath.Join(a.baseDir, "plugin-data", m.Name)
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		a.lastError[name] = err.Error()
		a.appendLog("插件 " + name + " 数据目录创建失败：" + err.Error())
		return false
	}
	running, err := plugin.StartWithOptions(
		m,
		plugin.Options{
			ExtraEnv: map[string]string{"SRELM_PLUGIN_DATA_DIR": dataDir},
			OnExit: func(pluginName string, exitErr error) {
				if a.closing.Load() {
					return
				}
				a.mw.Synchronize(func() { a.onPluginExit(pluginName, nil, exitErr) })
			},
		},
		a.onPluginAction,
		a.onPluginLog,
	)
	if err != nil {
		a.lastError[name] = err.Error()
		a.appendLog("插件 " + name + " 启动失败：" + err.Error())
		a.setStatus("插件 " + name + " 启动失败")
		if !quiet {
			walk.MsgBox(a.mw, "启动插件", "启动失败："+err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		}
		a.updatePluginRows()
		return false
	}
	a.runnings[name] = running
	delete(a.lastError, name)
	a.states[name] = map[string]any{}
	if running.Crashed() {
		a.onPluginExit(name, running, nil)
		return false
	}
	a.appendLog("插件 " + name + " 已启动")
	a.setStatus("插件 " + name + " 已启动")
	a.updatePluginRows()
	return true
}

func (a *app) stopPlugin(name string) {
	if a.stopPluginState(name) {
		a.updatePluginRows()
	}
}

func (a *app) stopPluginState(name string) bool {
	running, ok := a.runnings[name]
	if !ok {
		return false
	}
	delete(a.runnings, name)
	delete(a.states, name)
	a.closePluginPage(name)
	running.Stop()
	a.appendLog("插件 " + name + " 已停止")
	a.setStatus("插件 " + name + " 已停止")
	return true
}

func (a *app) startEnabledPlugins() {
	names := make([]string, 0, len(a.mans))
	for name, m := range a.mans {
		if plugin.IsEnabled(m, a.cfg.Enabled) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	started := 0
	for _, name := range names {
		if _, running := a.runnings[name]; !running {
			if a.startPlugin(name, true) {
				started++
			}
		}
	}
	if len(names) == 0 {
		a.setStatus("没有已启用的插件")
		a.appendLog("没有已启用的插件可启动")
	} else {
		a.setStatus(fmt.Sprintf("已启动 %d 个插件", started))
	}
}

func (a *app) stopAllPlugins() {
	if len(a.runnings) == 0 {
		a.setStatus("没有正在运行的插件")
		return
	}
	if walk.MsgBox(
		a.mw,
		"停止全部插件",
		"这会停止所有正在运行的插件并关闭对应子页。\n\n确认继续？",
		walk.MsgBoxYesNo|walk.MsgBoxIconQuestion,
	) != walk.DlgCmdYes {
		return
	}
	for name := range a.runnings {
		a.stopPluginState(name)
	}
	a.states = map[string]map[string]any{}
	a.appendLog("已停止全部插件")
	a.setStatus("已停止全部插件")
	a.updatePluginRows()
}

func (a *app) onPluginExit(name string, running *plugin.Running, exitErr error) {
	current, ok := a.runnings[name]
	if running == nil {
		running = current
	}
	if !ok || running == nil || current != running {
		return
	}
	delete(a.runnings, name)
	delete(a.states, name)
	a.closePluginPage(name)
	running.StopDispatch()
	if running.Crashed() {
		message := running.CrashError()
		if message == "" && exitErr != nil {
			message = exitErr.Error()
		}
		a.lastError[name] = message
		a.appendLog("插件 " + name + " 异常退出：" + message)
	} else {
		a.appendLog("插件 " + name + " 已退出")
	}
	a.updatePluginRows()
}

func (a *app) onPluginAction(name, messageID string, payload []byte) {
	if a.mw == nil || a.closing.Load() {
		return
	}
	a.mw.Synchronize(func() {
		var values map[string]any
		if json.Unmarshal(payload, &values) != nil {
			return
		}
		if options, ok := values["options"].(map[string]any); ok {
			if request, exists := a.pendingOpts[messageID]; exists {
				if request.Timer != nil {
					request.Timer.Stop()
				}
				delete(a.pendingOpts, messageID)
				request.Deliver(options)
			}
		}
		if a.states[name] == nil {
			a.states[name] = map[string]any{}
		}
		for key, value := range values {
			if key != "options" {
				a.states[name][key] = value
			}
		}
		if page := a.pages[name]; page != nil {
			page.updateState(a.states[name])
		}
	})
}

func (a *app) onPluginLog(name string, payload []byte) {
	if a.mw == nil || a.closing.Load() {
		return
	}
	var entry struct {
		Level string `json:"level"`
		Msg   string `json:"msg"`
	}
	text := string(payload)
	if json.Unmarshal(payload, &entry) == nil && entry.Msg != "" {
		level := entry.Level
		if level == "" {
			level = "info"
		}
		text = "[" + level + "] " + entry.Msg
	}
	a.mw.Synchronize(func() {
		a.appendLog("[" + name + "] " + text)
	})
}

func (a *app) openSelectedPlugin() {
	_, name, ok := a.selectedPlugin()
	if !ok {
		return
	}
	running, exists := a.runnings[name]
	if !exists || running.Crashed() {
		walk.MsgBox(a.mw, "进入插件", "插件尚未运行，请先启动。", walk.MsgBoxOK|walk.MsgBoxIconWarning)
		return
	}
	if err := a.openPluginPage(name); err != nil {
		walk.MsgBox(a.mw, "进入插件", "打开子页失败："+err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
	}
}

func (a *app) importZip() {
	dlg := walk.FileDialog{Title: "选择插件 zip", Filter: "插件包 (*.zip)|*.zip|所有文件 (*.*)|*.*"}
	if accepted, err := dlg.ShowOpen(a.mw); err != nil {
		walk.MsgBox(a.mw, "导入插件", "打开文件失败："+err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		return
	} else if !accepted {
		return
	}
	m, err := plugin.ImportZip(dlg.FilePath, a.pluginsDir())
	if err != nil {
		walk.MsgBox(a.mw, "导入插件", "导入失败："+err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		return
	}
	a.appendLog("已导入插件 " + m.Name + " " + m.Version)
	a.refreshPlugins()
	a.selectPlugin(m.Name)
	a.setStatus("已导入插件 " + m.Name + " " + m.Version)
}

func (a *app) importFolder() {
	dlg := walk.FileDialog{Title: "选择插件文件夹"}
	if accepted, err := dlg.ShowBrowseFolder(a.mw); err != nil {
		walk.MsgBox(a.mw, "导入插件", "选择文件夹失败："+err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		return
	} else if !accepted {
		return
	}
	m, err := plugin.ImportDir(dlg.FilePath, a.pluginsDir())
	if err != nil {
		walk.MsgBox(a.mw, "导入插件", "导入失败："+err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		return
	}
	a.appendLog("已导入插件 " + m.Name + " " + m.Version)
	a.refreshPlugins()
	a.selectPlugin(m.Name)
	a.setStatus("已导入插件 " + m.Name + " " + m.Version)
}

func (a *app) selectPlugin(name string) {
	if a.pTable == nil || a.pModel == nil {
		return
	}
	for row, item := range a.pModel.items {
		if item.Name == name {
			a.pTable.SetCurrentIndex(row)
			return
		}
	}
}

func (a *app) saveConnection() {
	a.cfg.Live.Room = strings.TrimSpace(a.roomEdit.Text())
	a.cfg.Live.Enabled = a.liveCheck.Checked()
	if err := config.Save(a.cfgPath, a.cfg); err != nil {
		walk.MsgBox(a.mw, "保存连接", "保存失败："+err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		return
	}
	a.updateLiveStatus()
	a.appendLog("直播连接参数已保存；真实连接尚未接入")
	a.setStatus("直播连接参数已保存")
}

func (a *app) updateLiveStatus() {
	if a.liveStatus == nil {
		return
	}
	room := strings.TrimSpace(a.roomEdit.Text())
	if room == "" {
		a.liveStatus.SetText("直播间：未配置")
	} else if a.liveCheck.Checked() {
		a.liveStatus.SetText("直播间 " + room + "：连接开关已保存，真实接入待完成")
	} else {
		a.liveStatus.SetText("直播间 " + room + "：仅保存参数，连接未启用")
	}
	if a.liveEnv != nil {
		if os.Getenv("BILI_SESSDATA") == "" {
			a.liveEnv.SetText("凭据环境：BILI_SESSDATA 未配置")
			a.liveEnv.SetTextColor(colorWarn)
		} else {
			a.liveEnv.SetText("凭据环境：BILI_SESSDATA 已配置")
			a.liveEnv.SetTextColor(colorAccent)
		}
	}
}

func (a *app) sendSim(kind string) {
	text := strings.TrimSpace(a.simText.Text())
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
		walk.MsgBox(a.mw, "模拟器", "事件校验失败："+err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		return
	}

	targets := make([]string, 0, len(a.runnings))
	for name, running := range a.runnings {
		m, ok := a.mans[name]
		if !ok || running.Crashed() || !subscribes(m.Subscribe, kind) {
			continue
		}
		if err := running.SendEvent(event); err == nil {
			targets = append(targets, name)
		} else {
			a.appendLog("发送给 " + name + " 失败：" + err.Error())
		}
	}
	sort.Strings(targets)
	message := fmt.Sprintf("模拟 %s 已发送给 %d 个插件", simKindLabel(kind), len(targets))
	if len(targets) > 0 {
		message += "：" + strings.Join(targets, "、")
	}
	a.simStatus.SetText(message)
	a.appendLog(message)
	a.setStatus(message)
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

func formatSubscriptions(items []string) string {
	labels := make([]string, 0, len(items))
	for _, item := range items {
		labels = append(labels, simKindLabel(item))
	}
	return strings.Join(labels, " / ")
}

func (a *app) createMainWindow() error {
	a.pModel.OnCheckChanged = func(row int, checked bool) {
		a.setPluginEnabled(row, checked)
	}

	window := MainWindow{
		AssignTo:        &a.mw,
		Title:           "锁链整蛊 · 直播插件底座",
		Size:            Size{Width: 1120, Height: 760},
		MinSize:         Size{Width: 980, Height: 680},
		Background:      brushCanvas,
		Font:            bodyFont,
		DoubleBuffering: true,
		Layout:          VBox{MarginsZero: true, SpacingZero: true, Alignment: AlignHNearVNear},
		StatusBarItems: []StatusBarItem{{
			AssignTo: &a.statItem,
			Text:     "就绪",
			Width:    600,
		}},
		Children: []Widget{
			Composite{
				Background:      brushNavy,
				DoubleBuffering: true,
				Layout:          HBox{Margins: Margins{Left: 24, Top: 18, Right: 24, Bottom: 18}, Spacing: 20, Alignment: AlignHNearVNear},
				Children: []Widget{
					Composite{
						StretchFactor: 1,
						Layout:        VBox{MarginsZero: true, Spacing: 2},
						Children: []Widget{
							Label{Text: "锁链整蛊", Font: Font{Family: "Segoe UI", PointSize: 20, Bold: true}, TextColor: walk.RGB(245, 248, 252)},
							Label{Text: "B站事件入口、插件进程与开发模拟器", Font: smallFont, TextColor: walk.RGB(164, 178, 197)},
						},
					},
					HSpacer{},
					Label{AssignTo: &a.headerStatus, Text: "0 个插件运行中", Font: emphasisFont, TextColor: walk.RGB(115, 213, 176)},
				},
			},
			TabWidget{
				StretchFactor:   1,
				Font:            bodyFont,
				DoubleBuffering: true,
				Pages: []TabPage{
					{
						Title:           "直播连接",
						Background:      brushCanvas,
						DoubleBuffering: true,
						Layout:          VBox{Margins: Margins{Left: 24, Top: 20, Right: 24, Bottom: 20}, Spacing: 16, Alignment: AlignHNearVFar},
						Children: []Widget{
							pageIntro(
								"直播连接",
								"底座只负责 B 站事件入口。当前版本保存连接参数；真实直播 WebSocket 接入仍处于待联调状态。",
							),
							paperPanel([]Widget{
								Label{Text: "连接参数", Font: sectionFont, TextColor: colorInk},
								TextLabel{
									Text:      "填写直播间短号或真实房间号。真实连接接入前，保存参数不会建立网络连接。",
									MinSize:   Size{Width: 1},
									Font:      smallFont,
									TextColor: colorMuted,
								},
								Label{Text: "B站直播间", Font: emphasisFont, TextColor: colorInk},
								LineEdit{AssignTo: &a.roomEdit, Text: a.cfg.Live.Room, MaxLength: 32, ToolTipText: "填写短号或真实房间号"},
								CheckBox{AssignTo: &a.liveCheck, Text: "启用真实连接（接入完成后生效）", Checked: a.cfg.Live.Enabled},
								Label{AssignTo: &a.liveStatus, Text: "直播间：未配置", Font: emphasisFont, TextColor: colorInk},
								Label{AssignTo: &a.liveEnv, Text: "凭据环境：检测中", Font: smallFont},
								buttonRow(
									PushButton{
										Text:        "保存连接设置",
										Font:        emphasisFont,
										MinSize:     Size{Width: 148, Height: 38},
										ToolTipText: "保存直播间号和连接开关",
										OnClicked:   a.saveConnection,
									},
								),
							}),
							VSpacer{},
						},
					},
					{
						Title:           "插件",
						Background:      brushCanvas,
						DoubleBuffering: true,
						Layout:          VBox{Margins: Margins{Left: 24, Top: 20, Right: 24, Bottom: 20}, Spacing: 12, Alignment: AlignHNearVFar},
						Children: []Widget{
							pageIntro(
								"插件",
								"勾选启用，启动后进入独立子页。底座只管理插件生命周期与事件互联，不读取插件业务配置。",
							),
							Label{AssignTo: &a.pManifest, Visible: false, Font: smallFont, TextColor: colorDanger},
							Composite{
								Background:      brushPaper,
								DoubleBuffering: true,
								Layout:          VBox{Margins: Margins{Left: 12, Top: 12, Right: 12, Bottom: 12}, Spacing: 8, Alignment: AlignHNearVFar},
								StretchFactor:   1,
								Children: []Widget{
									TableView{
										AssignTo:            &a.pTable,
										Model:               a.pModel,
										DoubleBuffering:     true,
										MinSize:             Size{Height: 260},
										StretchFactor:       1,
										LastColumnStretched: true,
										AlternatingRowBG:    true,
										CheckBoxes:          true,
										ToolTipText:         "勾选启用插件；双击运行中的插件可进入子页",
										OnCurrentIndexChanged: func() {
											a.updatePluginActions()
										},
										OnItemActivated: a.openSelectedPlugin,
										StyleCell: func(style *walk.CellStyle) {
											if style.Row() < 0 || style.Row() >= len(a.pModel.items) {
												return
											}
											row := a.pModel.items[style.Row()]
											if !row.Enabled {
												style.TextColor = colorMuted
											}
											if style.Col() == 2 {
												style.TextColor = statusTextColor(row.Status)
											}
										},
										Columns: []TableViewColumn{
											{Title: "插件", Width: 180},
											{Title: "版本", Width: 90},
											{Title: "状态", Width: 110},
											{Title: "订阅事件", Width: 300},
										},
									},
									Label{AssignTo: &a.pEmpty, Visible: false, Text: "未发现插件。检查插件目录，或使用下方按钮导入。", Font: bodyFont, TextColor: colorWarn},
								},
							},
							Label{AssignTo: &a.pDetailLbl, Text: "选择一个插件查看可用操作", Font: smallFont, TextColor: colorMuted},
							buttonRow(
								PushButton{AssignTo: &a.pStartBtn, Text: "启动", MinSize: Size{Width: 94, Height: 36}, ToolTipText: "启动当前选中的插件", OnClicked: func() {
									if name := a.selectedPluginName(); name != "" {
										a.startPlugin(name, false)
									}
								}},
								PushButton{AssignTo: &a.pStopBtn, Text: "停止", MinSize: Size{Width: 94, Height: 36}, ToolTipText: "停止当前选中的插件并关闭子页", OnClicked: func() {
									if name := a.selectedPluginName(); name != "" {
										a.stopPlugin(name)
									}
								}},
								PushButton{AssignTo: &a.pStartAll, Text: "启动已启用插件", MinSize: Size{Width: 134, Height: 36}, OnClicked: a.startEnabledPlugins},
								PushButton{AssignTo: &a.pStopAll, Text: "停止全部", MinSize: Size{Width: 94, Height: 36}, ToolTipText: "停止全部插件；执行前会再次确认", OnClicked: a.stopAllPlugins},
								PushButton{AssignTo: &a.pEnterBtn, Text: "进入插件", Font: emphasisFont, MinSize: Size{Width: 122, Height: 36}, ToolTipText: "打开插件运行状态、配置和文件子页", OnClicked: a.openSelectedPlugin},
							),
							buttonRow(
								PushButton{Text: "刷新列表", MinSize: Size{Width: 100, Height: 34}, OnClicked: a.refreshPlugins},
								PushButton{Text: "导入 ZIP", MinSize: Size{Width: 100, Height: 34}, OnClicked: a.importZip},
								PushButton{Text: "导入文件夹", MinSize: Size{Width: 110, Height: 34}, OnClicked: a.importFolder},
							),
							Label{Text: "插件目录：" + a.pluginsDirLabel(), Font: smallFont, TextColor: colorMuted, EllipsisMode: EllipsisEnd, ToolTipText: a.pluginsDir()},
						},
					},
					{
						Title:           "模拟器",
						Background:      brushCanvas,
						DoubleBuffering: true,
						Layout:          VBox{Margins: Margins{Left: 24, Top: 20, Right: 24, Bottom: 20}, Spacing: 16, Alignment: AlignHNearVFar},
						Children: []Widget{
							pageIntro(
								"开发模拟器",
								"事件只发送给已启动且订阅该类型的插件，不经过真实 B 站连接。适合在插件子页调完配置后立即验证。",
							),
							paperPanel([]Widget{
								Label{Text: "事件文案", Font: sectionFont, TextColor: colorInk},
								LineEdit{AssignTo: &a.simText, ToolTipText: "留空时使用当前事件的默认文案"},
								buttonRowLeft(
									PushButton{Text: "发送礼物", Font: emphasisFont, MinSize: Size{Width: 112, Height: 38}, OnClicked: func() { a.sendSim("gift") }},
									PushButton{Text: "发送弹幕", MinSize: Size{Width: 106, Height: 38}, OnClicked: func() { a.sendSim("danmu") }},
									PushButton{Text: "发送上舰", MinSize: Size{Width: 106, Height: 38}, OnClicked: func() { a.sendSim("guard") }},
									PushButton{Text: "发送醒目留言", MinSize: Size{Width: 124, Height: 38}, OnClicked: func() { a.sendSim("superchat") }},
									PushButton{Text: "发送互动", MinSize: Size{Width: 106, Height: 38}, OnClicked: func() { a.sendSim("interact") }},
								),
								Label{AssignTo: &a.simStatus, Text: "等待发送事件", Font: emphasisFont, TextColor: colorInk},
							}),
							VSpacer{},
						},
					},
					{
						Title:           "日志",
						Background:      brushCanvas,
						DoubleBuffering: true,
						Layout:          VBox{Margins: Margins{Left: 24, Top: 20, Right: 24, Bottom: 20}, Spacing: 14, Alignment: AlignHNearVFar},
						Children: []Widget{
							pageIntroWithAction(
								"运行日志",
								"底座、插件进程和热重载结果会显示在这里。",
								PushButton{Text: "清空日志", MinSize: Size{Width: 92, Height: 34}, OnClicked: func() {
									a.log.SetText("")
								}},
							),
							TextEdit{AssignTo: &a.log, ReadOnly: true, VScroll: true, StretchFactor: 1, DoubleBuffering: true, Font: Font{Family: "Cascadia Mono", PointSize: 9}},
						},
					},
				},
			},
		},
	}
	if err := window.Create(); err != nil {
		return err
	}
	if _, err := applyWalkChildClipping(a.mw.Handle()); err != nil {
		a.appendLog("GUI 子控件裁剪设置失败：" + err.Error())
	}
	a.mw.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		a.closing.Store(true)
	})
	a.refreshPlugins()
	a.updateLiveStatus()
	a.appendLog("底座 GUI 已启动")
	return nil
}

func main() {
	baseDir, baseErr := applicationDir()
	a := &app{
		cfgPath:     "config.json",
		baseDir:     baseDir,
		mans:        map[string]plugin.Manifest{},
		runnings:    map[string]*plugin.Running{},
		lastError:   map[string]string{},
		states:      map[string]map[string]any{},
		pModel:      &pluginModel{},
		pages:       map[string]*pluginPage{},
		pendingOpts: map[string]optionRequest{},
	}
	if baseErr != nil {
		a.startupIssue = "工作目录检测失败：" + baseErr.Error()
	}
	a.cfgPath = filepath.Join(baseDir, "config.json")
	cfg, err := config.Load(a.cfgPath)
	if err != nil {
		cfg = config.Default()
		if a.startupIssue != "" {
			a.startupIssue += "；"
		}
		a.startupIssue += "配置文件未加载，已使用默认值：" + err.Error()
	}
	a.cfg = cfg

	if err := a.createMainWindow(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if a.startupIssue != "" {
		a.appendLog(a.startupIssue)
		a.setStatus(a.startupIssue)
	}
	a.mw.Run()
	a.closing.Store(true)
	for name, page := range a.pages {
		page.Close()
		delete(a.pages, name)
	}
	for _, running := range a.runnings {
		running.Stop()
	}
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
	if samePath(exeDir, cwd) {
		return cwd, nil
	}
	if pathExists(filepath.Join(exeDir, "config.json")) {
		return exeDir, nil
	}
	if pathExists(filepath.Join(cwd, "config.json")) {
		return cwd, nil
	}
	if strings.Contains(strings.ToLower(exeDir), "go-build") {
		return cwd, nil
	}
	return exeDir, nil
}

func samePath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

func pathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func pluginConfigPath(baseDir string, m plugin.Manifest) string {
	return filepath.Join(baseDir, "plugin-data", m.Name, "config.json")
}
