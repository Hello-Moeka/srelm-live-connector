package main

import (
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

	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
	"lockchain-base/internal/fsutil"
	"lockchain-base/internal/plugin"
)

type optionRequest struct {
	Plugin  string
	Deliver func(options map[string]any)
	Timer   *time.Timer
}

type configInput struct {
	readValue func(map[string]any) (any, error)
}

func (in configInput) value(prop map[string]any) (any, error) {
	if in.readValue == nil {
		return nil, nil
	}
	return in.readValue(prop)
}

type pluginPage struct {
	app    *app
	m      plugin.Manifest
	dlg    *walk.Dialog
	closed bool
	inputs map[string]configInput
	status map[string]**walk.Label
	notice *walk.Label
	live   *walk.Label
}

func (a *app) openPluginPage(name string) error {
	m, ok := a.mans[name]
	if !ok {
		return fmt.Errorf("插件 %s 不存在", name)
	}
	running := a.runnings[name]
	if running == nil || running.Crashed() {
		return fmt.Errorf("插件 %s 未运行", name)
	}
	if page := a.pages[name]; page != nil && !page.closed {
		page.dlg.Show()
		_ = page.dlg.Activate()
		return nil
	}

	page := &pluginPage{
		app:    a,
		m:      m,
		inputs: map[string]configInput{},
		status: map[string]**walk.Label{},
	}
	a.pages[name] = page
	if err := page.create(); err != nil {
		delete(a.pages, name)
		return err
	}
	page.updateState(a.states[name])
	return nil
}

func (a *app) closePluginPage(name string) {
	for id, request := range a.pendingOpts {
		if request.Plugin == name {
			if request.Timer != nil {
				request.Timer.Stop()
			}
			delete(a.pendingOpts, id)
		}
	}
	if page := a.pages[name]; page != nil {
		page.Close()
		delete(a.pages, name)
	}
}

func (p *pluginPage) Close() {
	if p == nil || p.closed {
		return
	}
	p.closed = true
	if p.dlg != nil {
		p.dlg.Close(walk.DlgCmdCancel)
	}
}

func (p *pluginPage) create() error {
	statusWidgets := p.buildStatusWidgets()
	actionWidgets := p.buildActionWidgets()
	configWidgets, hasConfig := p.buildConfigWidgets()
	filePages := p.buildFilePages()

	tabPages := []TabPage{
		{
			Title:           "概览",
			Background:      brushCanvas,
			DoubleBuffering: true,
			Layout:          VBox{Margins: Margins{Left: 20, Top: 18, Right: 20, Bottom: 18}, Spacing: 14, Alignment: AlignHNearVFar},
			Children: []Widget{
				pageIntro("运行状态", "状态值由插件进程实时上报，底座只负责展示。"),
				paperPanel(statusWidgets),
				pageIntro("插件操作", "以下按钮来自插件清单，只在插件运行时可用。"),
				paperPanel(actionWidgets),
				VSpacer{},
			},
		},
	}
	if hasConfig {
		tabPages = append(tabPages, TabPage{
			Title:           "配置",
			Background:      brushCanvas,
			DoubleBuffering: true,
			Layout:          VBox{Margins: Margins{Left: 20, Top: 16, Right: 20, Bottom: 16}, Spacing: 10, Alignment: AlignHNearVFar},
			Children: []Widget{
				ScrollView{
					HorizontalFixed: true,
					StretchFactor:   1,
					DoubleBuffering: true,
					Layout:          VBox{Margins: Margins{Left: 2, Top: 2, Right: 10, Bottom: 8}, Spacing: 10, Alignment: AlignHNearVFar},
					Children:        configWidgets,
				},
				actionFooter(
					p.configReloadHint(),
					PushButton{Text: "保存配置", Font: emphasisFont, MinSize: Size{Width: 120, Height: 38}, OnClicked: p.saveConfig},
				),
			},
		})
	}
	tabPages = append(tabPages, filePages...)

	var closeButton *walk.PushButton
	window := Dialog{
		AssignTo:        &p.dlg,
		Title:           "插件 · " + p.m.Name,
		Size:            Size{Width: 940, Height: 690},
		MinSize:         Size{Width: 780, Height: 560},
		Background:      brushCanvas,
		Font:            bodyFont,
		DoubleBuffering: true,
		Layout:          VBox{MarginsZero: true, SpacingZero: true, Alignment: AlignHNearVNear},
		CancelButton:    &closeButton,
		Children: []Widget{
			Composite{
				Background:      brushNavy2,
				DoubleBuffering: true,
				Layout:          HBox{Margins: Margins{Left: 20, Top: 14, Right: 20, Bottom: 14}, Spacing: 14, Alignment: AlignHNearVCenter},
				Children: []Widget{
					Composite{
						StretchFactor: 1,
						Layout:        VBox{MarginsZero: true, Spacing: 2, Alignment: AlignHNearVFar},
						Children: []Widget{
							Label{Text: p.m.Name, Font: Font{Family: "Segoe UI", PointSize: 17, Bold: true}, TextColor: walk.RGB(245, 248, 252)},
							Label{Text: "版本 " + p.m.Version + " / 独立插件子页", Font: smallFont, TextColor: walk.RGB(164, 178, 197)},
						},
					},
					HSpacer{},
					Label{AssignTo: &p.live, Text: "运行中", Font: emphasisFont, TextColor: walk.RGB(115, 213, 176)},
				},
			},
			TabWidget{
				StretchFactor:   1,
				Font:            bodyFont,
				DoubleBuffering: true,
				Pages:           tabPages,
			},
			Composite{
				Background:      brushPaper,
				DoubleBuffering: true,
				Layout:          HBox{Margins: Margins{Left: 16, Top: 8, Right: 16, Bottom: 8}, Spacing: 10, Alignment: AlignHFarVCenter},
				Children: []Widget{
					Label{AssignTo: &p.notice, Text: "配置与文件修改只作用于当前插件。", Font: smallFont, TextColor: colorMuted, StretchFactor: 1},
					PushButton{AssignTo: &closeButton, Text: "关闭", MinSize: Size{Width: 82, Height: 32}, OnClicked: func() {
						p.dlg.Close(walk.DlgCmdCancel)
					}},
					HSpacer{Size: 2},
				},
			},
		},
	}
	if err := window.Create(p.app.mw); err != nil {
		return err
	}
	if _, err := applyWalkChildClipping(p.dlg.Handle()); err != nil {
		p.app.appendLog("插件子页子控件裁剪设置失败：" + err.Error())
	}
	p.dlg.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		p.closed = true
		if p.app.pages[p.m.Name] == p {
			delete(p.app.pages, p.m.Name)
		}
	})
	p.dlg.Show()
	return nil
}

func (p *pluginPage) buildStatusWidgets() []Widget {
	if len(p.m.Status.Fields) == 0 {
		return []Widget{Label{Text: "该插件未声明状态字段。", Font: bodyFont, TextColor: colorMuted}}
	}
	widgets := make([]Widget, 0, len(p.m.Status.Fields))
	for _, field := range p.m.Status.Fields {
		var valueLabel *walk.Label
		widgets = append(widgets, Composite{
			DoubleBuffering: true,
			Layout:          HBox{MarginsZero: true, Spacing: 12},
			Children: []Widget{
				Label{Text: field.Label, MinSize: Size{Width: 140}, Font: emphasisFont, TextColor: colorMuted},
				Label{AssignTo: &valueLabel, Text: "等待插件上报", Font: emphasisFont, TextColor: colorInk, StretchFactor: 1},
			},
		})
		p.status[field.Key] = &valueLabel
	}
	return widgets
}

func (p *pluginPage) buildActionWidgets() []Widget {
	if len(p.m.Actions) == 0 {
		return []Widget{Label{Text: "该插件未声明操作按钮。", Font: bodyFont, TextColor: colorMuted}}
	}
	widgets := make([]Widget, 0, len(p.m.Actions)*2)
	for _, action := range p.m.Actions {
		action := action
		if action.Description != "" {
			widgets = append(widgets, Label{Text: action.Description, Font: smallFont, TextColor: colorMuted})
		}
		widgets = append(widgets, Composite{
			DoubleBuffering: true,
			Layout:          HBox{MarginsZero: true, Spacing: 8},
			Children: []Widget{
				PushButton{
					Text:    action.Label,
					Font:    emphasisFont,
					MinSize: Size{Width: 130, Height: 38},
					OnClicked: func() {
						p.runAction(action)
					},
				},
				HSpacer{},
			},
		})
	}
	return widgets
}

func (p *pluginPage) runAction(action plugin.Action) {
	running := p.app.runnings[p.m.Name]
	if running == nil || running.Crashed() {
		p.setNotice("插件已停止，无法执行操作。", colorDanger)
		return
	}
	if action.Confirm {
		description := strings.TrimSpace(action.Description)
		if description == "" {
			description = "该操作会立即改变插件状态。"
		}
		if walk.MsgBox(p.dlg, action.Label, description+"\n\n确认执行？", walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) != walk.DlgCmdYes {
			return
		}
	}
	if err := running.SendCommand(action.ID); err != nil {
		p.setNotice("操作失败："+err.Error(), colorDanger)
		return
	}
	p.setNotice("已发送操作："+action.Label, colorAccent)
	p.app.appendLog("插件 " + p.m.Name + " 执行操作 " + action.ID)
}

func (p *pluginPage) buildConfigWidgets() ([]Widget, bool) {
	fields := schemaFields(p.m.ConfigSchema)
	if len(fields) == 0 {
		return nil, false
	}
	values := loadPluginConfig(p.app.baseDir, p.m)
	widgets := make([]Widget, 0, len(fields))
	for _, field := range fields {
		prop, _ := field.Value.(map[string]any)
		current := values[field.Key]
		widget, input := p.buildConfigInput(field.Key, prop, current)
		p.inputs[field.Key] = input
		children := []Widget{
			Label{Text: configFieldTitle(field.Key, prop), Font: emphasisFont, TextColor: colorInk},
			widget,
		}
		if description, _ := prop["description"].(string); description != "" {
			children = append(children, TextLabel{
				Text:      description,
				MinSize:   Size{Width: 1},
				Font:      smallFont,
				TextColor: colorMuted,
			})
		}
		widgets = append(widgets, Composite{
			Background:      brushPaper,
			DoubleBuffering: true,
			Layout:          VBox{Margins: Margins{Left: 16, Top: 14, Right: 16, Bottom: 14}, Spacing: 7, Alignment: AlignHNearVFar},
			MinSize:         Size{Width: 680},
			Children:        children,
		})
	}
	return widgets, true
}

type schemaField struct {
	Key   string
	Value any
	Order int
}

func schemaFields(schema map[string]any) []schemaField {
	props, _ := schema["properties"].(map[string]any)
	keys := make([]string, 0, len(props))
	for key := range props {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	fields := make([]schemaField, 0, len(keys))
	for _, key := range keys {
		prop, _ := props[key].(map[string]any)
		fields = append(fields, schemaField{Key: key, Value: props[key], Order: schemaOrder(prop)})
	}
	sort.SliceStable(fields, func(i, j int) bool {
		if fields[i].Order == fields[j].Order {
			return fields[i].Key < fields[j].Key
		}
		return fields[i].Order < fields[j].Order
	})
	return fields
}

func schemaOrder(prop map[string]any) int {
	const unordered = 1 << 20
	if prop == nil {
		return unordered
	}
	switch value := prop["x-order"].(type) {
	case float64:
		return int(value)
	case int:
		return value
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(value))
		if err == nil {
			return parsed
		}
	}
	return unordered
}

func configFieldTitle(key string, prop map[string]any) string {
	if title := strings.TrimSpace(valueString(prop["title"])); title != "" {
		return title
	}
	words := strings.Builder{}
	for i, r := range key {
		if i > 0 && r >= 'A' && r <= 'Z' {
			words.WriteByte(' ')
		}
		if r == '_' || r == '-' {
			words.WriteByte(' ')
			continue
		}
		words.WriteRune(r)
	}
	label := strings.TrimSpace(words.String())
	if label == "" {
		return key
	}
	return label
}

func (p *pluginPage) buildConfigInput(key string, prop map[string]any, current any) (Widget, configInput) {
	description, _ := prop["description"].(string)
	switch {
	case valueType(prop) == "boolean":
		var check *walk.CheckBox
		widget := CheckBox{
			AssignTo:    &check,
			Text:        "启用",
			Checked:     boolValue(current),
			ToolTipText: description,
		}
		input := configInput{readValue: func(map[string]any) (any, error) {
			return check != nil && check.Checked(), nil
		}}
		return widget, input

	case valueType(prop) == "integer" || valueType(prop) == "number":
		var number *walk.NumberEdit
		decimals := 0
		increment := 1.0
		if valueType(prop) == "number" {
			decimals = 2
			increment = 0.1
		}
		minValue, hasMin := numberConstraint(prop, "minimum")
		maxValue, hasMax := numberConstraint(prop, "maximum")
		if !hasMin {
			minValue = -1e12
		}
		if !hasMax {
			maxValue = 1e12
		}
		widget := NumberEdit{
			AssignTo:           &number,
			Value:              numberValue(current),
			Decimals:           decimals,
			Increment:          increment,
			MinValue:           minValue,
			MaxValue:           maxValue,
			SpinButtonsVisible: true,
			ToolTipText:        description,
		}
		input := configInput{readValue: func(prop map[string]any) (any, error) {
			if number == nil {
				return nil, fmt.Errorf("控件未就绪")
			}
			value := number.Value()
			if valueType(prop) == "integer" {
				return int(value), nil
			}
			return value, nil
		}}
		return widget, input

	case len(stringList(prop["enum"])) > 0:
		var combo *walk.ComboBox
		values := stringList(prop["enum"])
		widget := ComboBox{
			AssignTo:     &combo,
			Model:        values,
			CurrentIndex: indexOf(values, valueString(current)),
			ToolTipText:  description,
		}
		input := configInput{readValue: func(map[string]any) (any, error) {
			if combo == nil {
				return "", nil
			}
			return strings.TrimSpace(combo.Text()), nil
		}}
		return widget, input

	case valueString(prop["x-optionsCommand"]) != "":
		var combo *walk.ComboBox
		initial := []string{}
		if text := valueString(current); text != "" {
			initial = append(initial, text)
		}
		comboWidget := ComboBox{
			AssignTo:     &combo,
			Model:        initial,
			Editable:     true,
			CurrentIndex: pickIndex(initial),
			ToolTipText:  description,
		}
		button := PushButton{
			Text:    "扫描",
			MinSize: Size{Width: 82, Height: 32},
			OnClicked: func() {
				p.scanOptions(key, combo)
			},
		}
		widget := Composite{
			DoubleBuffering: true,
			Layout:          HBox{MarginsZero: true, Spacing: 8},
			Children: []Widget{
				comboWidget,
				button,
			},
		}
		input := configInput{readValue: func(map[string]any) (any, error) {
			if combo == nil {
				return "", nil
			}
			return strings.TrimSpace(combo.Text()), nil
		}}
		return widget, input

	default:
		var line *walk.LineEdit
		widget := LineEdit{
			AssignTo:    &line,
			Text:        valueString(current),
			ToolTipText: description,
		}
		input := configInput{readValue: func(prop map[string]any) (any, error) {
			if line == nil {
				return nil, nil
			}
			text := strings.TrimSpace(line.Text())
			switch valueType(prop) {
			case "integer":
				if text == "" {
					return nil, fmt.Errorf("不能为空")
				}
				value, err := strconv.Atoi(text)
				if err != nil {
					return nil, fmt.Errorf("需要整数")
				}
				return value, nil
			case "number":
				if text == "" {
					return nil, fmt.Errorf("不能为空")
				}
				value, err := strconv.ParseFloat(text, 64)
				if err != nil {
					return nil, fmt.Errorf("需要数字")
				}
				return value, nil
			default:
				return text, nil
			}
		}}
		return widget, input
	}
}

func (p *pluginPage) scanOptions(field string, combo *walk.ComboBox) {
	running := p.app.runnings[p.m.Name]
	if running == nil || running.Crashed() {
		p.setNotice("插件未运行，无法扫描选项。", colorDanger)
		return
	}
	props, _ := p.m.ConfigSchema["properties"].(map[string]any)
	prop, _ := props[field].(map[string]any)
	command := valueString(prop["x-optionsCommand"])
	if command == "" {
		return
	}
	requestID := fmt.Sprintf("options:%s:%s:%d", p.m.Name, field, time.Now().UnixNano())
	request := optionRequest{
		Plugin: p.m.Name,
		Deliver: func(options map[string]any) {
			if p.closed || combo == nil {
				return
			}
			items := stringList(options[field])
			if len(items) == 0 {
				p.setNotice("扫描完成，但没有可选项。", colorWarn)
				return
			}
			current := combo.Text()
			if err := combo.SetModel(items); err != nil {
				p.setNotice("更新选项失败："+err.Error(), colorDanger)
				return
			}
			if index := indexOf(items, current); index >= 0 {
				combo.SetCurrentIndex(index)
			} else {
				combo.SetCurrentIndex(0)
			}
			p.setNotice(fmt.Sprintf("已获取 %d 个选项。", len(items)), colorAccent)
		},
	}
	request.Timer = time.AfterFunc(8*time.Second, func() {
		p.app.mw.Synchronize(func() {
			if pending, ok := p.app.pendingOpts[requestID]; ok && pending.Plugin == p.m.Name {
				delete(p.app.pendingOpts, requestID)
				p.setNotice("扫描超时，插件没有返回可选目标。", colorDanger)
			}
		})
	})
	p.app.pendingOpts[requestID] = request
	if err := running.SendCommandWithID(command, requestID); err != nil {
		request.Timer.Stop()
		delete(p.app.pendingOpts, requestID)
		p.setNotice("扫描失败："+err.Error(), colorDanger)
		return
	}
	p.setNotice("正在扫描可选目标…", colorMuted)
}

func (p *pluginPage) saveConfig() {
	fields := schemaFields(p.m.ConfigSchema)
	values := loadPluginConfig(p.app.baseDir, p.m)
	for _, field := range fields {
		input, ok := p.inputs[field.Key]
		if !ok {
			continue
		}
		prop, _ := field.Value.(map[string]any)
		value, err := input.value(prop)
		if err != nil {
			p.setNotice(field.Key+" 保存失败："+err.Error(), colorDanger)
			return
		}
		if err := validateConfigValue(value, prop, schemaRequires(p.m.ConfigSchema, field.Key)); err != nil {
			p.setNotice(configFieldTitle(field.Key, prop)+"："+err.Error(), colorDanger)
			return
		}
		values[field.Key] = value
	}
	data, err := json.MarshalIndent(values, "", "  ")
	if err != nil {
		p.setNotice("配置编码失败："+err.Error(), colorDanger)
		return
	}
	path := pluginConfigPath(p.app.baseDir, p.m)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		p.setNotice("配置目录创建失败："+err.Error(), colorDanger)
		return
	}
	if err := fsutil.WriteFileAtomic(path, append(data, '\n'), 0600); err != nil {
		p.setNotice("配置写入失败："+err.Error(), colorDanger)
		return
	}
	p.setNotice("配置已保存。", colorAccent)
	p.app.appendLog("插件 " + p.m.Name + " 配置已保存")
	p.sendReload(p.m.ConfigReloadCommand, "配置")
}

func (p *pluginPage) configReloadHint() string {
	if p.m.ConfigReloadCommand == "" {
		return "保存后可能需要重启插件生效"
	}
	return "保存后发送 " + p.m.ConfigReloadCommand
}

func (p *pluginPage) buildFilePages() []TabPage {
	pages := make([]TabPage, 0, len(p.m.EditableFiles))
	dataDir := filepath.Dir(pluginConfigPath(p.app.baseDir, p.m))
	for _, file := range p.m.EditableFiles {
		file := file
		path, err := safePluginFileAt(dataDir, file.Path)
		content := ""
		if err == nil {
			if data, readErr := os.ReadFile(path); readErr == nil {
				content = string(data)
			}
		}
		var editor *walk.TextEdit
		description := file.Description
		if description == "" {
			description = "只编辑当前插件目录内的文件。"
		}
		pages = append(pages, TabPage{
			Title:           file.Label,
			Background:      brushCanvas,
			DoubleBuffering: true,
			Layout:          VBox{Margins: Margins{Left: 20, Top: 16, Right: 20, Bottom: 16}, Spacing: 12, Alignment: AlignHNearVFar},
			Children: []Widget{
				pageIntro(file.Label, description+" / "+file.Path),
				TextEdit{
					AssignTo:        &editor,
					Text:            content,
					VScroll:         true,
					HScroll:         true,
					StretchFactor:   1,
					DoubleBuffering: true,
					Font:            Font{Family: "Cascadia Mono", PointSize: 9},
				},
				actionFooter(
					p.fileReloadHint(file),
					PushButton{Text: "保存文件", Font: emphasisFont, MinSize: Size{Width: 112, Height: 36}, OnClicked: func() {
						p.saveFile(file, editor)
					}},
				),
			},
		})
	}
	return pages
}

func (p *pluginPage) saveFile(file plugin.EditableFile, editor *walk.TextEdit) {
	if editor == nil {
		return
	}
	content := editor.Text()
	if strings.EqualFold(filepath.Ext(file.Path), ".json") && !json.Valid([]byte(content)) {
		p.setNotice(file.Label+" 不是合法 JSON，未保存。", colorDanger)
		return
	}
	dataDir := filepath.Dir(pluginConfigPath(p.app.baseDir, p.m))
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		p.setNotice("插件数据目录创建失败："+err.Error(), colorDanger)
		return
	}
	path, err := safePluginFileAt(dataDir, file.Path)
	if err != nil {
		p.setNotice("文件路径非法："+err.Error(), colorDanger)
		return
	}
	if err := fsutil.WriteFileAtomic(path, []byte(content), 0600); err != nil {
		p.setNotice("文件写入失败："+err.Error(), colorDanger)
		return
	}
	p.setNotice(file.Label+" 已保存。", colorAccent)
	p.app.appendLog("插件 " + p.m.Name + " 文件已保存：" + file.Path)
	p.sendReload(file.ReloadCommand, file.Label)
}

func (p *pluginPage) fileReloadHint(file plugin.EditableFile) string {
	if file.ReloadCommand == "" {
		return "保存后可能需要重启插件生效"
	}
	return "保存后发送 " + file.ReloadCommand
}

func (p *pluginPage) sendReload(command, label string) {
	if command == "" {
		return
	}
	running := p.app.runnings[p.m.Name]
	if running == nil || running.Crashed() {
		p.setNotice(label+"已保存，插件未运行，未发送热重载。", colorWarn)
		return
	}
	if err := running.SendCommand(command); err != nil {
		p.setNotice(label+"已保存，热重载失败："+err.Error(), colorDanger)
		return
	}
	p.app.appendLog("插件 " + p.m.Name + " 已请求热重载：" + command)
}

func (p *pluginPage) updateState(state map[string]any) {
	if p == nil || p.closed {
		return
	}
	for _, field := range p.m.Status.Fields {
		labelRef := p.status[field.Key]
		if labelRef == nil || *labelRef == nil {
			continue
		}
		label := *labelRef
		value, ok := state[field.Key]
		if !ok {
			label.SetText("等待插件上报")
			continue
		}
		label.SetText(formatStatusValue(value, field.Values))
	}
}

func (p *pluginPage) setNotice(message string, color walk.Color) {
	if p.notice == nil {
		return
	}
	p.notice.SetText(message)
	p.notice.SetTextColor(color)
}

func formatStatusValue(value any, mappings map[string]string) string {
	text := valueString(value)
	if mapped, ok := mappings[text]; ok {
		return mapped
	}
	switch value.(type) {
	case nil:
		return "—"
	case bool:
		if value.(bool) {
			return "是"
		}
		return "否"
	default:
		if text == "" {
			return "—"
		}
		return text
	}
}

func loadPluginConfig(baseDir string, m plugin.Manifest) map[string]any {
	values := map[string]any{}
	for _, field := range schemaFields(m.ConfigSchema) {
		prop, _ := field.Value.(map[string]any)
		if value, ok := prop["default"]; ok {
			values[field.Key] = value
		}
	}
	if data, err := os.ReadFile(pluginConfigPath(baseDir, m)); err == nil {
		var current map[string]any
		if json.Unmarshal(data, &current) == nil {
			for key, value := range current {
				values[key] = value
			}
		}
	}
	return values
}

func safePluginFileAt(dataDir, relative string) (string, error) {
	root, err := filepath.Abs(dataDir)
	if err != nil {
		return "", err
	}
	target, err := filepath.Abs(filepath.Join(root, filepath.Clean(relative)))
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return "", err
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("文件必须位于插件目录内")
	}
	return target, nil
}

func valueType(prop map[string]any) string {
	return strings.ToLower(valueString(prop["type"]))
}

func valueString(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case float64:
		if v == float64(int64(v)) {
			return strconv.FormatInt(int64(v), 10)
		}
		return strconv.FormatFloat(v, 'f', -1, 64)
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case bool:
		return strconv.FormatBool(v)
	default:
		return fmt.Sprint(v)
	}
}

func boolValue(value any) bool {
	switch v := value.(type) {
	case bool:
		return v
	case string:
		parsed, _ := strconv.ParseBool(v)
		return parsed
	default:
		return false
	}
}

func schemaRequires(schema map[string]any, key string) bool {
	switch required := schema["required"].(type) {
	case []string:
		for _, item := range required {
			if item == key {
				return true
			}
		}
	case []any:
		for _, item := range required {
			if valueString(item) == key {
				return true
			}
		}
	}
	return false
}

func numberConstraint(prop map[string]any, key string) (float64, bool) {
	value, ok := prop[key]
	if !ok {
		return 0, false
	}
	switch number := value.(type) {
	case float64:
		return number, true
	case float32:
		return float64(number), true
	case int:
		return float64(number), true
	case int64:
		return float64(number), true
	case json.Number:
		parsed, err := number.Float64()
		return parsed, err == nil
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(number), 64)
		return parsed, err == nil
	default:
		return 0, false
	}
}

func numberValue(value any) float64 {
	switch number := value.(type) {
	case float64:
		return number
	case float32:
		return float64(number)
	case int:
		return float64(number)
	case int64:
		return float64(number)
	case json.Number:
		parsed, _ := number.Float64()
		return parsed
	case string:
		parsed, _ := strconv.ParseFloat(strings.TrimSpace(number), 64)
		return parsed
	default:
		return 0
	}
}

func validateConfigValue(value any, prop map[string]any, required bool) error {
	if value == nil || valueString(value) == "" {
		if required {
			return fmt.Errorf("不能为空")
		}
		return nil
	}

	kind := valueType(prop)
	switch kind {
	case "string":
		text, ok := value.(string)
		if !ok {
			return fmt.Errorf("需要文本")
		}
		if minLength, ok := numberConstraint(prop, "minLength"); ok && float64(len([]rune(text))) < minLength {
			return fmt.Errorf("至少需要 %d 个字符", int(minLength))
		}
		if maxLength, ok := numberConstraint(prop, "maxLength"); ok && float64(len([]rune(text))) > maxLength {
			return fmt.Errorf("不能超过 %d 个字符", int(maxLength))
		}
		if pattern := valueString(prop["pattern"]); pattern != "" {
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
		if minimum, ok := numberConstraint(prop, "minimum"); ok && number < minimum {
			return fmt.Errorf("不能小于 %s", valueString(minimum))
		}
		if maximum, ok := numberConstraint(prop, "maximum"); ok && number > maximum {
			return fmt.Errorf("不能大于 %s", valueString(maximum))
		}

	case "boolean":
		if _, ok := value.(bool); !ok {
			return fmt.Errorf("需要布尔值")
		}
	}

	if values := stringList(prop["enum"]); len(values) > 0 {
		found := false
		text := valueString(value)
		for _, allowed := range values {
			if text == allowed {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("必须是以下值之一：%s", strings.Join(values, "、"))
		}
	}
	return nil
}

func numericValue(value any) (float64, bool) {
	switch number := value.(type) {
	case float64:
		return number, true
	case float32:
		return float64(number), true
	case int:
		return float64(number), true
	case int64:
		return float64(number), true
	case json.Number:
		parsed, err := number.Float64()
		return parsed, err == nil
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(number), 64)
		return parsed, err == nil
	default:
		return 0, false
	}
}

func stringList(value any) []string {
	switch values := value.(type) {
	case []string:
		return values
	case []any:
		out := make([]string, 0, len(values))
		for _, item := range values {
			out = append(out, valueString(item))
		}
		return out
	default:
		return nil
	}
}

func indexOf(values []string, want string) int {
	for i, value := range values {
		if value == want {
			return i
		}
	}
	if len(values) == 0 {
		return -1
	}
	return 0
}

func pickIndex(values []string) int {
	if len(values) == 0 {
		return -1
	}
	return 0
}
