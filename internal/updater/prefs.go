package updater

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"lockchain-base/internal/fsutil"
)

const (
	PrefsSchemaVersion = 1
	PrefsFilename      = "updater.json"
	ResumeFilename     = ".update-resume.json"
)

// Prefs 存储独立的在线更新偏好与检查元数据（与 config.json 完全隔离）。
type Prefs struct {
	SchemaVersion       int    `json:"schemaVersion"`
	AutoCheckOnStartup  bool   `json:"autoCheckOnStartup"`
	AllowFallbackMirror bool   `json:"allowFallbackMirror"`
	LastManifestETag    string `json:"lastManifestETag,omitempty"`
	LastCheckedAt       string `json:"lastCheckedAt,omitempty"`
	LastGeneratedAt     string `json:"lastGeneratedAt,omitempty"`
	IgnoredBaseVersion  string `json:"ignoredBaseVersion,omitempty"`
}

// DefaultPrefs 返回默认更新偏好。
func DefaultPrefs() Prefs {
	return Prefs{
		SchemaVersion:       PrefsSchemaVersion,
		AutoCheckOnStartup:  true,
		AllowFallbackMirror: true,
	}
}

const maxPrefsFileBytes = 256 * 1024

// LoadPrefs 读取 updater.json；不存在时返回默认值；损坏时返回默认值与错误供上层记录日志。
func LoadPrefs(path string) (Prefs, error) {
	def := DefaultPrefs()
	raw, err := fsutil.ReadFileLimited(path, maxPrefsFileBytes)
	if err != nil {
		if os.IsNotExist(err) {
			return def, nil
		}
		return def, err
	}
	clean := bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	if len(bytes.TrimSpace(clean)) == 0 {
		return def, nil
	}
	var p Prefs
	if err := json.Unmarshal(clean, &p); err != nil {
		return def, fmt.Errorf("解析 %s 失败: %w", filepath.Base(path), err)
	}
	if p.SchemaVersion == 0 {
		p.SchemaVersion = PrefsSchemaVersion
	}
	if p.SchemaVersion != PrefsSchemaVersion {
		return def, fmt.Errorf("不支持的 updater.json schemaVersion=%d", p.SchemaVersion)
	}
	return p, nil
}

// SavePrefs 原子写入 updater.json。
func SavePrefs(path string, prefs Prefs) error {
	prefs.SchemaVersion = PrefsSchemaVersion
	b, err := json.MarshalIndent(prefs, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return fsutil.WriteFileAtomic(path, b, 0644)
}

// ResumeState 记录底座原地热重启前的插件运行现场。
type ResumeState struct {
	FromVersion    string   `json:"fromVersion"`
	ToVersion      string   `json:"toVersion"`
	RunningPlugins []string `json:"runningPlugins"`
	SavedAt        string   `json:"savedAt"`
}

// SaveResumeState 原子写入重启恢复标记。
func SaveResumeState(path string, state ResumeState) error {
	if strings.TrimSpace(state.SavedAt) == "" {
		state.SavedAt = time.Now().UTC().Format(time.RFC3339)
	}
	b, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return fsutil.WriteFileAtomic(path, b, 0644)
}

// LoadResumeState 读取重启恢复标记。
func LoadResumeState(path string) (ResumeState, bool, error) {
	raw, err := fsutil.ReadFileLimited(path, maxPrefsFileBytes)
	if err != nil {
		if os.IsNotExist(err) {
			return ResumeState{}, false, nil
		}
		return ResumeState{}, false, err
	}
	clean := bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	var state ResumeState
	if err := json.Unmarshal(clean, &state); err != nil {
		return ResumeState{}, true, err
	}
	return state, true, nil
}

// RemoveResumeState 删除重启恢复标记。
func RemoveResumeState(path string) error {
	err := os.Remove(path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
