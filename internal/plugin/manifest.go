package plugin

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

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

type Manifest struct {
	Name                string          `json:"name"`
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
	Dir                 string          `json:"-"`
}

func LoadManifest(path string) (Manifest, error) {
	var m Manifest
	b, err := os.ReadFile(path)
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(b, &m); err != nil {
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
	if len(m.Entry.Command) == 0 {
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
	m.Dir = filepath.Dir(path)
	return m, nil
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
