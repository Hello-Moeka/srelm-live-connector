package plugin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"lockchain-base/internal/eventrules"
	"lockchain-base/internal/events"
)

const CurrentPluginAPIVersion = 1

type Entry struct {
	Command []string `json:"command"`
	Workdir string   `json:"workdir,omitempty"`
}

type Action struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	Confirm     bool   `json:"confirm,omitempty"`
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
	Lifecycle           map[string]any  `json:"lifecycle,omitempty"`
	Enabled             *bool           `json:"enabled,omitempty"`
	PluginApiVersion    int             `json:"pluginApiVersion"`
	EventSchemaVersion  int             `json:"eventSchemaVersion"`
	EventRules          *EventRules     `json:"eventRules,omitempty"`
	Dir                 string          `json:"-"`
}

func LoadManifest(path string) (Manifest, error) {
	var m Manifest
	b, err := os.ReadFile(path)
	if err != nil {
		return m, err
	}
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
	if m.Version == "" {
		return m, fmt.Errorf("清单缺少 version")
	}
	if len(m.Entry.Command) == 0 || m.Entry.Command[0] == "" {
		return m, fmt.Errorf("清单缺少 entry.command")
	}
	for _, action := range m.Actions {
		if action.ID == "" || action.Label == "" {
			return m, fmt.Errorf("actions 必须同时包含 id 和 label")
		}
	}
	for _, file := range m.EditableFiles {
		if file.Path == "" || file.Label == "" {
			return m, fmt.Errorf("editableFiles 必须同时包含 path 和 label")
		}
	}
	if m.PluginApiVersion != CurrentPluginAPIVersion {
		return m, fmt.Errorf("pluginApiVersion 必须为 %d", CurrentPluginAPIVersion)
	}
	if m.EventSchemaVersion != events.SchemaVersion {
		return m, fmt.Errorf("eventSchemaVersion 必须为 %d", events.SchemaVersion)
	}
	if m.EventRules != nil {
		if m.EventRules.SchemaVersion != eventrules.SchemaVersion {
			return m, fmt.Errorf("eventRules.schemaVersion 必须为 %d", eventrules.SchemaVersion)
		}
		if strings.TrimSpace(m.EventRules.Path) == "" {
			return m, fmt.Errorf("eventRules.path 不能为空")
		}
		if filepath.IsAbs(m.EventRules.Path) || strings.Contains(m.EventRules.Path, "..") {
			return m, fmt.Errorf("eventRules.path 必须是插件数据目录内的安全相对路径")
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
	m.Dir = filepath.Dir(path)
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

func validatePluginName(name string) error {
	if name != filepath.Base(name) ||
		name == "." ||
		name == ".." ||
		filepath.IsAbs(name) ||
		strings.ContainsAny(name, `/\:`) {
		return fmt.Errorf("清单 name 必须是安全的目录名")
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
	var errs []error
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
