package plugin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"lockchain-base/internal/eventrules"
	"lockchain-base/internal/events"
	"lockchain-base/internal/fsutil"
	"lockchain-base/internal/updater"
)

const CurrentPluginAPIVersion = 1

var strictMinBaseVersionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

type Entry struct {
	Command []string `json:"command"`
	Workdir string   `json:"workdir,omitempty"`
}

type ActionInput struct {
	Type        string `json:"type"`
	Label       string `json:"label"`
	Placeholder string `json:"placeholder,omitempty"`
	Min         *int64 `json:"min,omitempty"`
	Max         *int64 `json:"max,omitempty"`
}

type Action struct {
	ID          string       `json:"id"`
	Label       string       `json:"label"`
	Description string       `json:"description,omitempty"`
	Confirm     bool         `json:"confirm,omitempty"`
	Input       *ActionInput `json:"input,omitempty"`
}

type StatusField struct {
	Key    string            `json:"key"`
	Label  string            `json:"label"`
	Values map[string]string `json:"values,omitempty"`
}

type Status struct {
	Fields []StatusField `json:"fields,omitempty"`
}

type EditableFile struct {
	Path          string `json:"path"`
	Label         string `json:"label"`
	Description   string `json:"description,omitempty"`
	ReloadCommand string `json:"reloadCommand,omitempty"`
}

type EventRules struct {
	SchemaVersion int               `json:"schemaVersion"`
	Path          string            `json:"path"`
	ReloadCommand string            `json:"reloadCommand"`
	TestCommand   string            `json:"testCommand"`
	ResultTitle   string            `json:"resultTitle"`
	ResultUnit    string            `json:"resultUnit,omitempty"`
	DefaultValue  int64             `json:"defaultValue,omitempty"`
	DefaultRules  []eventrules.Rule `json:"defaultRules,omitempty"`
}

type Lifecycle struct {
	UninstallCleanup []string `json:"uninstallCleanup,omitempty"`
}

type LicenseConfig struct {
	Required    bool   `json:"required"`
	PurchaseURL string `json:"purchaseUrl,omitempty"`
	ConsoleURL  string `json:"consoleUrl,omitempty"`
}

type Manifest struct {
	Name                string          `json:"name"`
	DisplayName         string          `json:"displayName,omitempty"`
	Version             string          `json:"version"`
	Entry               Entry           `json:"entry"`
	Subscribe           []string        `json:"subscribe"`
	Permissions         map[string]bool `json:"permissions,omitempty"`
	ConfigSchema        map[string]any  `json:"configSchema,omitempty"`
	ConfigReloadCommand string          `json:"configReloadCommand,omitempty"`
	Actions             []Action        `json:"actions,omitempty"`
	Status              Status          `json:"status,omitempty"`
	EditableFiles       []EditableFile  `json:"editableFiles,omitempty"`
	Lifecycle           *Lifecycle      `json:"lifecycle,omitempty"`
	Enabled             *bool           `json:"enabled,omitempty"`
	PluginApiVersion    int             `json:"pluginApiVersion"`
	EventSchemaVersion  int             `json:"eventSchemaVersion"`
	MinBaseVersion      string          `json:"minBaseVersion,omitempty"`
	License             *LicenseConfig  `json:"license,omitempty"`
	EventRules          *EventRules     `json:"eventRules,omitempty"`
	Dir                 string          `json:"-"`
}

func LoadManifest(path string) (Manifest, error) {
	if isReparse, err := fsutil.IsReparseOrSymlink(path); err != nil && !os.IsNotExist(err) {
		return Manifest{}, fmt.Errorf("检查 plugin.json 属性失败：%w", err)
	} else if err == nil && isReparse {
		return Manifest{}, fmt.Errorf("plugin.json 不允许符号链接或目录联接点")
	}
	dirReparse, dirErr := fsutil.IsReparseOrSymlink(filepath.Dir(path))
	if dirErr != nil && !os.IsNotExist(dirErr) {
		return Manifest{}, fmt.Errorf("检查插件目录属性失败：%w", dirErr)
	} else if dirErr == nil && dirReparse {
		return Manifest{}, fmt.Errorf("插件目录不允许符号链接或目录联接点")
	}
	file, err := os.Open(path)
	if err != nil {
		return Manifest{}, err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return Manifest{}, err
	}
	if fsutil.IsFileInfoReparseOrSymlink(info) || !info.Mode().IsRegular() {
		return Manifest{}, fmt.Errorf("plugin.json 必须是常规文件")
	}
	if info.Size() > maxManifestBytes {
		return Manifest{}, fmt.Errorf("plugin.json 超过大小上限 %d MB", maxManifestBytes>>20)
	}
	b, err := io.ReadAll(io.LimitReader(file, maxManifestBytes+1))
	if err != nil {
		return Manifest{}, err
	}
	if int64(len(b)) > maxManifestBytes {
		return Manifest{}, fmt.Errorf("plugin.json 超过大小上限 %d MB", maxManifestBytes>>20)
	}
	return parseManifest(b, filepath.Dir(path))
}

func parseManifest(b []byte, dir string) (Manifest, error) {
	var m Manifest
	b = bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
	decoder := json.NewDecoder(bytes.NewReader(b))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&m); err != nil {
		return m, fmt.Errorf("清单不是合法 JSON: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return m, fmt.Errorf("清单只能包含一个 JSON 对象")
		}
		return m, fmt.Errorf("清单不是合法 JSON: %w", err)
	}
	if m.Name == "" {
		return m, fmt.Errorf("清单缺少 name")
	}
	if err := validatePluginName(m.Name); err != nil {
		return m, err
	}
	if strings.TrimSpace(m.Version) == "" {
		return m, fmt.Errorf("清单缺少 version")
	}
	if m.Subscribe == nil {
		return m, fmt.Errorf("清单缺少 subscribe")
	}
	seenSub := make(map[string]bool, len(m.Subscribe))
	for _, kind := range m.Subscribe {
		if !events.ValidKind(kind) {
			return m, fmt.Errorf("subscribe 包含不支持的事件类型 %q", kind)
		}
		if seenSub[kind] {
			return m, fmt.Errorf("subscribe 包含重复事件类型 %q", kind)
		}
		seenSub[kind] = true
	}
	if err := ValidatePermissionDeclarations(m); err != nil {
		return m, err
	}
	if len(m.Entry.Command) == 0 || strings.TrimSpace(m.Entry.Command[0]) == "" {
		return m, fmt.Errorf("清单缺少 entry.command")
	}
	for i, arg := range m.Entry.Command[1:] {
		if strings.TrimSpace(arg) == "" {
			return m, fmt.Errorf("entry.command[%d] 不能为空", i+1)
		}
	}
	for _, field := range m.Status.Fields {
		if strings.TrimSpace(field.Key) == "" || strings.TrimSpace(field.Label) == "" {
			return m, fmt.Errorf("status.fields 必须同时包含 key 和 label")
		}
	}
	seenActionIDs := make(map[string]bool, len(m.Actions))
	for _, action := range m.Actions {
		trimmedID := strings.TrimSpace(action.ID)
		if trimmedID == "" || strings.TrimSpace(action.Label) == "" {
			return m, fmt.Errorf("actions 必须同时包含 id 和 label")
		}
		if seenActionIDs[trimmedID] {
			return m, fmt.Errorf("actions.id 重复：%s", trimmedID)
		}
		seenActionIDs[trimmedID] = true
		if action.Input != nil {
			if action.Input.Type != "integer" {
				return m, fmt.Errorf("actions.%s.input.type 当前只支持 integer", action.ID)
			}
			if strings.TrimSpace(action.Input.Label) == "" {
				return m, fmt.Errorf("actions.%s.input.label 不能为空", action.ID)
			}
			if action.Input.Min != nil && action.Input.Max != nil && *action.Input.Min > *action.Input.Max {
				return m, fmt.Errorf("actions.%s.input.min 不能大于 max", action.ID)
			}
		}
	}
	seenEditablePaths := make(map[string]bool, len(m.EditableFiles))
	for _, file := range m.EditableFiles {
		if strings.TrimSpace(file.Path) == "" || strings.TrimSpace(file.Label) == "" {
			return m, fmt.Errorf("editableFiles 必须同时包含 path 和 label")
		}
		if isAbsoluteLike(file.Path) {
			return m, fmt.Errorf("editableFiles.path 必须是插件数据目录内的安全相对路径")
		}
		if _, err := safeJoin(filepath.Join(dir, "_data"), filepath.FromSlash(file.Path)); err != nil {
			return m, fmt.Errorf("editableFiles.path 路径越界：%s", file.Path)
		}
		normPath := strings.ToLower(filepath.ToSlash(filepath.Clean(filepath.FromSlash(file.Path))))
		if seenEditablePaths[normPath] {
			return m, fmt.Errorf("editableFiles.path 重复：%s", file.Path)
		}
		seenEditablePaths[normPath] = true
	}
	if m.Lifecycle != nil {
		for _, p := range m.Lifecycle.UninstallCleanup {
			if strings.TrimSpace(p) == "" {
				return m, fmt.Errorf("lifecycle.uninstallCleanup 含空路径")
			}
			if isAbsoluteLike(p) {
				return m, fmt.Errorf("lifecycle.uninstallCleanup 路径越界：%s", p)
			}
			if _, err := safeJoin(filepath.Join(dir, "_data"), filepath.FromSlash(p)); err != nil {
				return m, fmt.Errorf("lifecycle.uninstallCleanup 路径越界：%s", p)
			}
		}
	}
	if m.PluginApiVersion != CurrentPluginAPIVersion {
		return m, fmt.Errorf("pluginApiVersion 必须为 %d", CurrentPluginAPIVersion)
	}
	if m.EventSchemaVersion != events.SchemaVersion {
		return m, fmt.Errorf("eventSchemaVersion 必须为 %d", events.SchemaVersion)
	}
	m.MinBaseVersion = strings.TrimSpace(m.MinBaseVersion)
	if m.MinBaseVersion != "" {
		if !strictMinBaseVersionPattern.MatchString(m.MinBaseVersion) {
			return m, fmt.Errorf("minBaseVersion 格式无效（%q）：必须为 x.y.z", m.MinBaseVersion)
		}
		sv, err := updater.ParseSemVer(m.MinBaseVersion, false)
		if err != nil {
			return m, fmt.Errorf("minBaseVersion 格式无效（%q）：%w", m.MinBaseVersion, err)
		}
		m.MinBaseVersion = sv.String()
	}
	if m.License != nil {
		purchaseURL, err := validateOptionalHTTPURL("license.purchaseUrl", m.License.PurchaseURL)
		if err != nil {
			return m, err
		}
		consoleURL, err := validateOptionalHTTPURL("license.consoleUrl", m.License.ConsoleURL)
		if err != nil {
			return m, err
		}
		m.License.PurchaseURL = purchaseURL
		m.License.ConsoleURL = consoleURL
	}
	if m.EventRules != nil {
		if m.EventRules.SchemaVersion != eventrules.SchemaVersion {
			return m, fmt.Errorf("eventRules.schemaVersion 必须为 %d", eventrules.SchemaVersion)
		}
		if strings.TrimSpace(m.EventRules.Path) == "" {
			return m, fmt.Errorf("eventRules.path 不能为空")
		}
		if isAbsoluteLike(m.EventRules.Path) {
			return m, fmt.Errorf("eventRules.path 必须是插件数据目录内的安全相对路径")
		}
		if _, err := safeJoin(filepath.Join(dir, "_data"), filepath.FromSlash(m.EventRules.Path)); err != nil {
			return m, fmt.Errorf("eventRules.path 路径越界：%s", m.EventRules.Path)
		}
		if strings.TrimSpace(m.EventRules.ResultTitle) == "" {
			return m, fmt.Errorf("eventRules.resultTitle 不能为空")
		}
		defaults := eventrules.Document{
			SchemaVersion: eventrules.SchemaVersion,
			Rules:         m.EventRules.DefaultRules,
		}
		if errs := eventrules.ValidateDocument(defaults); len(errs) > 0 {
			return m, fmt.Errorf("eventRules.defaultRules 非法：%v", errs[0])
		}
	}
	m.Dir = dir
	// 入口边界在加载时即做相对性校验：绝对路径与目录逃逸直接拒绝，
	// 可执行文件存在性由启动路径再校验（导入暂存时文件已就位）。
	if isAbsoluteLike(m.Entry.Command[0]) {
		return m, fmt.Errorf("entry.command 必须是插件目录内的相对路径")
	}
	if _, err := safeJoin(m.Dir, filepath.FromSlash(m.Entry.Command[0])); err != nil {
		return m, fmt.Errorf("entry.command 路径越界")
	}
	if m.Entry.Workdir != "" {
		if isAbsoluteLike(m.Entry.Workdir) {
			return m, fmt.Errorf("entry.workdir 必须是插件目录内的相对路径")
		}
		if _, err := safeJoin(m.Dir, filepath.FromSlash(m.Entry.Workdir)); err != nil {
			return m, fmt.Errorf("entry.workdir 路径越界")
		}
	}
	return m, nil
}

func (m Manifest) Label() string {
	if label := strings.TrimSpace(m.DisplayName); label != "" {
		return label
	}
	return m.Name
}

func validateOptionalHTTPURL(fieldName, raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if strings.ContainsAny(trimmed, " \t\r\n") {
		return "", fmt.Errorf("%s 不能包含空白字符", fieldName)
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("%s URL 格式无效：%w", fieldName, err)
	}
	if !(strings.EqualFold(parsed.Scheme, "http") || strings.EqualFold(parsed.Scheme, "https")) || strings.TrimSpace(parsed.Host) == "" {
		return "", fmt.Errorf("%s 必须是合法的 http:// 或 https:// 地址", fieldName)
	}
	return trimmed, nil
}

func validatePluginName(name string) error {
	if strings.TrimSpace(name) != name {
		return fmt.Errorf("清单 name 不能包含首尾空白")
	}
	if strings.HasSuffix(name, ".") {
		return fmt.Errorf("清单 name 不能以句点结尾")
	}
	if strings.HasPrefix(strings.ToLower(name), ".plugin-") {
		return fmt.Errorf("清单 name 不能使用 .plugin- 保留前缀")
	}
	if strings.EqualFold(name, "plugin-data") {
		return fmt.Errorf("清单 name 不能使用保留名称 plugin-data")
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("清单 name 不能包含控制字符")
		}
	}
	if name != filepath.Base(name) ||
		name == "." ||
		name == ".." ||
		filepath.IsAbs(name) ||
		strings.ContainsAny(name, `/\:`) {
		return fmt.Errorf("清单 name 必须是安全的目录名")
	}
	deviceBase := name
	if index := strings.IndexByte(deviceBase, '.'); index >= 0 {
		deviceBase = deviceBase[:index]
	}
	deviceBase = strings.TrimRight(deviceBase, " .")
	switch strings.ToUpper(deviceBase) {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return fmt.Errorf("清单 name 不能使用 Windows 保留设备名 %s", deviceBase)
	}
	return nil
}

func DiscoverAll(pluginsDir string) ([]Manifest, []error) {
	return discover(pluginsDir, nil, false)
}

func Discover(pluginsDir string, enabled map[string]bool) ([]Manifest, []error) {
	return discover(pluginsDir, enabled, true)
}

func discover(pluginsDir string, enabled map[string]bool, filter bool) ([]Manifest, []error) {
	var out []Manifest
	cleanPluginsDir, err := validatePluginsDir(pluginsDir)
	if err != nil {
		return out, []error{err}
	}
	pluginsDir = cleanPluginsDir
	errs := recoverPluginTransactions(pluginsDir)
	entries, err := os.ReadDir(pluginsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return out, []error{err}
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if strings.HasPrefix(e.Name(), ".plugin-") {
			continue
		}
		p := filepath.Join(pluginsDir, e.Name(), "plugin.json")
		m, err := LoadManifest(p)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", e.Name(), err))
			continue
		}
		if m.Name != e.Name() {
			errs = append(errs, fmt.Errorf("%s: 清单 name %q 必须与插件目录名一致", e.Name(), m.Name))
			continue
		}
		if filter && !IsEnabled(m, enabled) {
			continue
		}
		out = append(out, m)
	}
	return out, errs
}

func IsEnabled(m Manifest, enabled map[string]bool) bool {
	if v, ok := enabled[m.Name]; ok {
		return v
	}
	return m.Enabled == nil || *m.Enabled
}

// ValidateContract 校验插件是否声明当前唯一支持的接口契约版本。
func ValidateContract(m Manifest, apiVersion, eventSchemaVersion int) error {
	if m.PluginApiVersion != apiVersion {
		return fmt.Errorf("插件 %s 需要 pluginApi %d，当前为 %d", m.Name, m.PluginApiVersion, apiVersion)
	}
	if m.EventSchemaVersion != eventSchemaVersion {
		return fmt.Errorf("插件 %s 需要 eventSchema %d，当前为 %d", m.Name, m.EventSchemaVersion, eventSchemaVersion)
	}
	return nil
}

// ValidateMinBaseVersion 校验当前底座版本是否满足插件声明的最低底座要求。
// 若插件未声明 minBaseVersion，则兼容同一契约版本下的任意底座版本。
func ValidateMinBaseVersion(m Manifest, baseVersion string) error {
	req := strings.TrimSpace(m.MinBaseVersion)
	if req == "" {
		return nil
	}
	cmp, err := updater.CompareVersionStrings(baseVersion, req, true)
	if err != nil {
		return fmt.Errorf("插件 %s 最低底座版本 %q 校验失败：%w", m.Name, req, err)
	}
	if cmp < 0 {
		return fmt.Errorf("插件 %s 需要底座 v%s 及以上（当前为 v%s），请先升级底座", m.Name, req, strings.TrimSpace(baseVersion))
	}
	return nil
}
