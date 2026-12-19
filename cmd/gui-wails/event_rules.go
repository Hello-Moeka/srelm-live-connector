package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"lockchain-base/internal/eventrules"
	"lockchain-base/internal/fsutil"
	"lockchain-base/internal/plugin"
)

const eventRuleDraftFile = "event-rules.draft.json"

type EventRuleImportFile struct {
	Cancelled bool   `json:"cancelled"`
	Path      string `json:"path"`
	Content   string `json:"content"`
}

type EventRuleEditorView struct {
	Available    bool                `json:"available"`
	Path         string              `json:"path"`
	ResultTitle  string              `json:"resultTitle"`
	ResultUnit   string              `json:"resultUnit"`
	DefaultValue int64               `json:"defaultValue"`
	Applied      eventrules.Document `json:"applied"`
	Draft        eventrules.Document `json:"draft"`
	Dirty        bool                `json:"dirty"`
	Errors       []string            `json:"errors"`
	Warnings     []string            `json:"warnings"`
	DraftSavedAt string              `json:"draftSavedAt"`
}

func (a *App) GetEventRuleEditor(name string) (EventRuleEditorView, error) {
	a.mu.RLock()
	manifest, exists := a.manifests[name]
	running := a.runnings[name]
	a.mu.RUnlock()
	if !exists {
		return EventRuleEditorView{}, fmt.Errorf("插件 %s 不存在", name)
	}
	if manifest.EventRules == nil {
		return EventRuleEditorView{}, fmt.Errorf("插件未声明事件规则编辑器")
	}
	if running == nil || running.Crashed() {
		return EventRuleEditorView{}, fmt.Errorf("插件启动后才能编辑事件规则")
	}
	return a.eventRuleEditorView(manifest, a.pluginDataDir(name))
}

func (a *App) SaveEventRuleDraft(name string, doc eventrules.Document) (EventRuleEditorView, error) {
	a.mu.RLock()
	manifest, exists := a.manifests[name]
	running := a.runnings[name]
	a.mu.RUnlock()
	if !exists || manifest.EventRules == nil {
		return EventRuleEditorView{}, fmt.Errorf("插件 %s 不支持事件规则编辑", name)
	}
	if running == nil || running.Crashed() {
		return EventRuleEditorView{}, fmt.Errorf("插件启动后才能保存事件规则")
	}
	dataDir := a.pluginDataDir(name)
	unlockData := a.lockPluginData(name)
	defer unlockData()
	if err := ensureSafePluginDataDir(a.dataDir, dataDir, name); err != nil {
		return EventRuleEditorView{}, err
	}
	a.mu.RLock()
	_, stillInstalled := a.manifests[name]
	a.mu.RUnlock()
	if !stillInstalled {
		return EventRuleEditorView{}, fmt.Errorf("插件 %s 已卸载", name)
	}
	if err := saveEventRuleDraft(dataDir, doc); err != nil {
		return EventRuleEditorView{}, err
	}
	return a.eventRuleEditorView(manifest, dataDir)
}

func (a *App) ApplyEventRules(name string, doc eventrules.Document) (EventRuleEditorView, error) {
	a.mu.RLock()
	manifest, exists := a.manifests[name]
	running := a.runnings[name]
	a.mu.RUnlock()
	if !exists || manifest.EventRules == nil {
		return EventRuleEditorView{}, fmt.Errorf("插件 %s 不支持事件规则编辑", name)
	}
	if running == nil || running.Crashed() {
		return EventRuleEditorView{}, fmt.Errorf("插件启动后才能应用事件规则")
	}
	dataDir := a.pluginDataDir(name)
	normalizeEventRuleDocument(&doc)

	unlockData := a.lockPluginData(name)
	defer unlockData()
	if err := ensureSafePluginDataDir(a.dataDir, dataDir, name); err != nil {
		return EventRuleEditorView{}, err
	}
	a.mu.RLock()
	_, stillInstalled := a.manifests[name]
	a.mu.RUnlock()
	if !stillInstalled {
		return EventRuleEditorView{}, fmt.Errorf("插件 %s 已卸载", name)
	}
	if err := saveEventRuleDraft(dataDir, doc); err != nil {
		return EventRuleEditorView{}, err
	}
	if errs := eventrules.ValidateDocument(doc); len(errs) > 0 {
		view, viewErr := a.eventRuleEditorView(manifest, dataDir)
		if viewErr != nil {
			return EventRuleEditorView{}, errs[0]
		}
		return view, fmt.Errorf("规则未通过校验：%s", errs[0])
	}

	path, err := safePluginFileAt(dataDir, manifest.EventRules.Path)
	if err != nil {
		return EventRuleEditorView{}, err
	}
	previous, readErr := fsutil.ReadFileLimited(path, maxEditableFileBytes)
	hadPrevious := readErr == nil
	if readErr != nil && !os.IsNotExist(readErr) {
		return EventRuleEditorView{}, fmt.Errorf("读取当前规则失败：%w", readErr)
	}
	if hadPrevious {
		if err := fsutil.WriteFileAtomic(path+".bak", previous, 0600); err != nil {
			return EventRuleEditorView{}, fmt.Errorf("备份当前规则失败：%w", err)
		}
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return EventRuleEditorView{}, err
	}
	if err := fsutil.WriteFileAtomic(path, append(data, '\n'), 0600); err != nil {
		return EventRuleEditorView{}, fmt.Errorf("写入事件规则失败：%w", err)
	}

	if manifest.EventRules.ReloadCommand != "" {
		if _, err := a.requestPluginCommand(
			name,
			manifest.EventRules.ReloadCommand,
			nil,
			8*time.Second,
		); err != nil {
			restoreErr := restoreEventRulesFile(path, previous, hadPrevious)
			_, reloadErr := a.requestPluginCommand(
				name,
				manifest.EventRules.ReloadCommand,
				nil,
				3*time.Second,
			)
			if restoreErr != nil {
				return EventRuleEditorView{}, fmt.Errorf(
					"插件应用规则失败：%v；恢复旧规则失败：%v；重新加载旧规则失败：%v",
					err,
					restoreErr,
					reloadErr,
				)
			}
			if reloadErr != nil {
				return EventRuleEditorView{}, fmt.Errorf(
					"插件应用规则失败，旧规则文件已恢复但插件重新加载失败：%v；%w",
					reloadErr,
					err,
				)
			}
			return EventRuleEditorView{}, fmt.Errorf("插件应用规则失败，已恢复上一版：%w", err)
		}
	}
	a.appendLog("插件 " + name + " 事件规则已应用")
	return a.eventRuleEditorView(manifest, dataDir)
}

func (a *App) TestEventRule(
	name string,
	rule eventrules.Rule,
	input eventrules.TestInput,
) (eventrules.TestResult, error) {
	a.mu.RLock()
	manifest, exists := a.manifests[name]
	running := a.runnings[name]
	a.mu.RUnlock()
	if !exists || manifest.EventRules == nil {
		return eventrules.TestResult{}, fmt.Errorf("插件 %s 不支持事件规则测试", name)
	}
	if running == nil || running.Crashed() {
		return eventrules.TestResult{}, fmt.Errorf("插件启动后才能测试事件规则")
	}
	command := manifest.EventRules.TestCommand
	if command == "" {
		return eventrules.TestResult{}, fmt.Errorf("插件未声明规则测试命令")
	}
	response, err := a.requestPluginCommand(
		name,
		command,
		map[string]any{"rule": rule, "input": input},
		8*time.Second,
	)
	if err != nil {
		return eventrules.TestResult{}, err
	}
	raw, exists := response["result"]
	if !exists {
		return eventrules.TestResult{}, fmt.Errorf("插件没有返回测试结果")
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return eventrules.TestResult{}, err
	}
	var result eventrules.TestResult
	if err := json.Unmarshal(data, &result); err != nil {
		return eventrules.TestResult{}, fmt.Errorf("测试结果格式无效：%w", err)
	}
	return result, nil
}

func (a *App) eventRuleEditorView(
	manifest plugin.Manifest,
	dataDir string,
) (EventRuleEditorView, error) {
	if manifest.EventRules == nil {
		return EventRuleEditorView{}, fmt.Errorf("插件未声明事件规则")
	}
	defaults := eventrules.Document{
		SchemaVersion: eventrules.SchemaVersion,
		Rules:         append([]eventrules.Rule(nil), manifest.EventRules.DefaultRules...),
	}
	applied := defaults
	var loadWarnings []string
	appliedPath, err := safePluginFileAt(dataDir, manifest.EventRules.Path)
	if err != nil {
		return EventRuleEditorView{}, err
	}
	if loaded, loadErr := loadEventRuleDocument(appliedPath); loadErr == nil {
		applied = loaded
	} else if !os.IsNotExist(loadErr) {
		loadWarnings = append(loadWarnings,
			"现有 rules.json 不是可视化规则格式，已忽略；应用新规则前会保留 rules.json.bak")
	}
	draft := applied
	draftPath, derr := safePluginFileAt(dataDir, eventRuleDraftFile)
	if derr != nil {
		return EventRuleEditorView{}, derr
	}
	if loaded, loadErr := loadEventRuleDocument(draftPath); loadErr == nil {
		draft = loaded
	} else if !os.IsNotExist(loadErr) {
		loadWarnings = append(loadWarnings, "事件规则草稿无法读取，已回退到当前生效规则")
	}
	normalizeEventRuleDocument(&draft)
	errors := eventrules.ValidateDocument(draft)
	errorText := make([]string, 0, len(errors))
	for _, err := range errors {
		errorText = append(errorText, err.Error())
	}
	warnings := append(loadWarnings, eventrules.Warnings(draft)...)
	draftSavedAt := ""
	if info, statErr := os.Stat(draftPath); statErr == nil {
		draftSavedAt = info.ModTime().UTC().Format(time.RFC3339)
	}
	return EventRuleEditorView{
		Available:    true,
		Path:         filepath.ToSlash(manifest.EventRules.Path),
		ResultTitle:  manifest.EventRules.ResultTitle,
		ResultUnit:   manifest.EventRules.ResultUnit,
		DefaultValue: manifest.EventRules.DefaultValue,
		Applied:      normalizeDocument(applied),
		Draft:        normalizeDocument(draft),
		Dirty:        !documentsEqual(applied, draft),
		Errors:       errorText,
		Warnings:     warnings,
		DraftSavedAt: draftSavedAt,
	}, nil
}

func (a *App) requestPluginCommand(
	name, command string,
	payload map[string]any,
	timeout time.Duration,
) (map[string]any, error) {
	a.mu.RLock()
	running := a.runnings[name]
	a.mu.RUnlock()
	if running == nil || running.Crashed() {
		return nil, fmt.Errorf("插件尚未运行")
	}
	requestID := fmt.Sprintf("event-rules:%s:%d:%d", name, time.Now().UnixNano(), a.reqSeq.Add(1))
	channel := make(chan map[string]any, 1)
	a.pendingMu.Lock()
	a.pending[requestID] = pendingRequest{pluginName: name, ch: channel}
	a.pendingMu.Unlock()
	defer func() {
		a.pendingMu.Lock()
		delete(a.pending, requestID)
		a.pendingMu.Unlock()
	}()
	if err := running.SendCommandPayloadWithID(command, requestID, payload); err != nil {
		return nil, fmt.Errorf("发送插件命令失败：%w", err)
	}
	select {
	case response := <-channel:
		if message := pluginResponseError(response); message != "" {
			return response, fmt.Errorf("%s", message)
		}
		return response, nil
	case <-time.After(timeout):
		return nil, fmt.Errorf("插件响应超时")
	}
}

func pluginResponseError(response map[string]any) string {
	if message := valueString(response["error"]); message != "" {
		return message
	}
	nested, _ := response["eventRules"].(map[string]any)
	if nested == nil {
		return ""
	}
	if ok, exists := nested["ok"].(bool); exists && !ok {
		return valueString(nested["error"])
	}
	return ""
}

func loadEventRuleDocument(path string) (eventrules.Document, error) {
	var doc eventrules.Document
	data, err := fsutil.ReadFileLimited(path, maxEditableFileBytes)
	if err != nil {
		return doc, err
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if err := json.Unmarshal(data, &doc); err != nil {
		return doc, err
	}
	if doc.SchemaVersion != eventrules.SchemaVersion {
		return doc, fmt.Errorf("不支持的规则版本 %d", doc.SchemaVersion)
	}
	normalizeEventRuleDocument(&doc)
	return doc, nil
}

func saveEventRuleDraft(dataDir string, doc eventrules.Document) error {
	normalizeEventRuleDocument(&doc)
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return fmt.Errorf("创建插件数据目录失败：%w", err)
	}
	draftPath, err := safePluginFileAt(dataDir, eventRuleDraftFile)
	if err != nil {
		return err
	}
	if err := fsutil.WriteFileAtomic(
		draftPath,
		append(data, '\n'),
		0600,
	); err != nil {
		return fmt.Errorf("保存事件规则草稿失败：%w", err)
	}
	return nil
}

func restoreEventRulesFile(path string, previous []byte, hadPrevious bool) error {
	if hadPrevious {
		return fsutil.WriteFileAtomic(path, previous, 0600)
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func normalizeEventRuleDocument(doc *eventrules.Document) {
	if doc.SchemaVersion == 0 {
		doc.SchemaVersion = eventrules.SchemaVersion
	}
	if doc.Rules == nil {
		doc.Rules = []eventrules.Rule{}
	}
	for index := range doc.Rules {
		rule := &doc.Rules[index]
		if rule.Match.TextMode == "" {
			rule.Match.TextMode = eventrules.TextContains
		}
		if rule.Match.MinQuantity < 0 {
			rule.Match.MinQuantity = 0
		}
	}
}

func normalizeDocument(doc eventrules.Document) eventrules.Document {
	doc.Rules = append([]eventrules.Rule(nil), doc.Rules...)
	for index := range doc.Rules {
		doc.Rules[index].UserFilter.UIDs = append(
			[]int64(nil),
			doc.Rules[index].UserFilter.UIDs...,
		)
	}
	normalizeEventRuleDocument(&doc)
	return doc
}

func documentsEqual(a, b eventrules.Document) bool {
	left, _ := json.Marshal(normalizeDocument(a))
	right, _ := json.Marshal(normalizeDocument(b))
	return bytes.Equal(left, right)
}

func (a *App) ExportEventRulesFile(name string, doc eventrules.Document) (string, error) {
	if a.closing.Load() {
		return "", fmt.Errorf("应用正在关闭")
	}
	a.mu.RLock()
	manifest, exists := a.manifests[name]
	a.mu.RUnlock()
	if !exists {
		return "", fmt.Errorf("插件 %s 不存在", name)
	}
	if manifest.EventRules == nil {
		return "", fmt.Errorf("插件 %s 未声明事件规则编辑器", name)
	}
	normalizeEventRuleDocument(&doc)
	if len(doc.Rules) == 0 {
		return "", fmt.Errorf("没有可导出的规则")
	}
	if errs := eventrules.ValidateDocument(doc); len(errs) > 0 {
		return "", fmt.Errorf("规则未通过校验：%s", errs[0])
	}

	path, err := runtime.SaveFileDialog(a.ctxOrBackground(), runtime.SaveDialogOptions{
		DefaultFilename: sanitizeEventRuleExportFilename(manifest.Label()),
		Title:           "导出事件规则",
		Filters: []runtime.FileFilter{{
			DisplayName: "事件规则文件 (*.json)",
			Pattern:     "*.json",
		}},
	})
	if err != nil {
		return "", fmt.Errorf("打开文件保存对话框失败：%w", err)
	}
	if strings.TrimSpace(path) == "" {
		return "", nil
	}
	if err := writeEventRulesExportFile(path, doc); err != nil {
		return "", err
	}
	a.appendLog(fmt.Sprintf("已导出插件 %s 的事件规则（%d 条）到 %s", name, len(doc.Rules), path))
	return path, nil
}

func (a *App) PickEventRulesImportFile(name string) (EventRuleImportFile, error) {
	if a.closing.Load() {
		return EventRuleImportFile{}, fmt.Errorf("应用正在关闭")
	}
	a.mu.RLock()
	manifest, exists := a.manifests[name]
	a.mu.RUnlock()
	if !exists {
		return EventRuleImportFile{}, fmt.Errorf("插件 %s 不存在", name)
	}
	if manifest.EventRules == nil {
		return EventRuleImportFile{}, fmt.Errorf("插件 %s 未声明事件规则编辑器", name)
	}

	path, err := runtime.OpenFileDialog(a.ctxOrBackground(), runtime.OpenDialogOptions{
		Title: "选择要导入的事件规则文件",
		Filters: []runtime.FileFilter{
			{DisplayName: "事件规则文件 (*.json)", Pattern: "*.json"},
			{DisplayName: "所有文件 (*.*)", Pattern: "*.*"},
		},
	})
	if err != nil {
		return EventRuleImportFile{}, fmt.Errorf("打开文件选择器失败：%w", err)
	}
	if strings.TrimSpace(path) == "" {
		return EventRuleImportFile{Cancelled: true}, nil
	}
	content, err := readEventRulesImportFile(path)
	if err != nil {
		return EventRuleImportFile{}, err
	}
	return EventRuleImportFile{
		Path:    path,
		Content: content,
	}, nil
}

func sanitizeEventRuleExportFilename(label string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(label) {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			b.WriteByte('-')
			continue
		}
		b.WriteRune(r)
	}
	clean := strings.Trim(b.String(), " .-\t\r\n")
	if clean == "" {
		return "event-rules.json"
	}
	return clean + "-event-rules.json"
}

func writeEventRulesExportFile(path string, doc eventrules.Document) error {
	normalizeEventRuleDocument(&doc)
	if len(doc.Rules) == 0 {
		return fmt.Errorf("没有可导出的规则")
	}
	if errs := eventrules.ValidateDocument(doc); len(errs) > 0 {
		return fmt.Errorf("规则未通过校验：%s", errs[0])
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化导出规则失败：%w", err)
	}
	if err := fsutil.WriteFileAtomic(path, append(data, '\n'), 0644); err != nil {
		return fmt.Errorf("写入导出文件失败：%w", err)
	}
	return nil
}

func readEventRulesImportFile(path string) (string, error) {
	data, err := fsutil.ReadFileLimited(path, maxEditableFileBytes)
	if err != nil {
		return "", fmt.Errorf("读取导入文件失败：%w", err)
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if !utf8.Valid(data) {
		return "", fmt.Errorf("导入文件不是有效的 UTF-8 文本")
	}
	return string(data), nil
}
