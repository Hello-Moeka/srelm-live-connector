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

// ChannelSyncState 按通道隔离保存 ETag 与防回滚时间戳，防止跨通道切换触发误报。
type ChannelSyncState struct {
	ETag            string `json:"etag,omitempty"`
	LastGeneratedAt string `json:"lastGeneratedAt,omitempty"`
}

// Prefs 存储独立的在线更新偏好与检查元数据（与 config.json 完全隔离）。
type Prefs struct {
	SchemaVersion       int                         `json:"schemaVersion"`
	AutoCheckOnStartup  bool                        `json:"autoCheckOnStartup"`
	AllowFallbackMirror bool                        `json:"allowFallbackMirror"`
	Channel             string                      `json:"channel,omitempty"`
	ChannelStates       map[string]ChannelSyncState `json:"channelStates,omitempty"`
	LastManifestETag    string                      `json:"lastManifestETag,omitempty"`
	LastCheckedAt       string                      `json:"lastCheckedAt,omitempty"`
	LastGeneratedAt     string                      `json:"lastGeneratedAt,omitempty"`
	IgnoredBaseVersion  string                      `json:"ignoredBaseVersion,omitempty"`
}

// DefaultPrefs 返回默认更新偏好。
func DefaultPrefs() Prefs {
	return Prefs{
		SchemaVersion:       PrefsSchemaVersion,
		AutoCheckOnStartup:  true,
		AllowFallbackMirror: true,
		Channel:             ChannelStable,
		ChannelStates:       map[string]ChannelSyncState{},
	}
}

// Clone 返回 Prefs 的深拷贝（隔离 ChannelStates map 引用），用于跨锁落盘与快照返回。
func (p Prefs) Clone() Prefs {
	out := p
	if p.ChannelStates != nil {
		out.ChannelStates = make(map[string]ChannelSyncState, len(p.ChannelStates))
		for k, v := range p.ChannelStates {
			out.ChannelStates[k] = v
		}
	}
	return out
}

// EffectiveChannel 返回经过白名单归一化的更新通道（默认为 stable）。
func (p Prefs) EffectiveChannel() string {
	ch, err := NormalizeChannel(p.Channel)
	if err != nil {
		return ChannelStable
	}
	return ch
}

// GetChannelState 返回指定通道独立的 ETag 与防回滚时间戳。
func (p Prefs) GetChannelState(channel string) ChannelSyncState {
	ch, err := NormalizeChannel(channel)
	if err != nil {
		ch = ChannelStable
	}
	if p.ChannelStates != nil {
		if st, ok := p.ChannelStates[ch]; ok {
			return st
		}
	}
	if ch == ChannelStable {
		return ChannelSyncState{
			ETag:            p.LastManifestETag,
			LastGeneratedAt: p.LastGeneratedAt,
		}
	}
	return ChannelSyncState{}
}

// SetChannelState 更新指定通道独立的同步元数据（stable 同时回写兼容旧字段）。
func (p *Prefs) SetChannelState(channel, etag, generatedAt string) {
	ch, err := NormalizeChannel(channel)
	if err != nil {
		ch = ChannelStable
	}
	if p.ChannelStates == nil {
		p.ChannelStates = map[string]ChannelSyncState{}
	}
	p.ChannelStates[ch] = ChannelSyncState{
		ETag:            strings.TrimSpace(etag),
		LastGeneratedAt: strings.TrimSpace(generatedAt),
	}
	if ch == ChannelStable {
		p.LastManifestETag = strings.TrimSpace(etag)
		p.LastGeneratedAt = strings.TrimSpace(generatedAt)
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
	if p.ChannelStates == nil {
		p.ChannelStates = map[string]ChannelSyncState{}
	}
	// 自动迁移旧版单字段同步状态至 stable 通道
	if _, hasStable := p.ChannelStates[ChannelStable]; !hasStable && (strings.TrimSpace(p.LastManifestETag) != "" || strings.TrimSpace(p.LastGeneratedAt) != "") {
		p.ChannelStates[ChannelStable] = ChannelSyncState{
			ETag:            strings.TrimSpace(p.LastManifestETag),
			LastGeneratedAt: strings.TrimSpace(p.LastGeneratedAt),
		}
	}
	var channelErr error
	normCh, err := NormalizeChannel(p.Channel)
	if err != nil {
		p.Channel = ChannelStable
		channelErr = err
	} else {
		p.Channel = normCh
	}
	return p, channelErr
}

// SavePrefs 原子写入 updater.json。
func SavePrefs(path string, prefs Prefs) error {
	prefs.SchemaVersion = PrefsSchemaVersion
	prefs.Channel = prefs.EffectiveChannel()
	if prefs.ChannelStates == nil {
		prefs.ChannelStates = map[string]ChannelSyncState{}
	}
	b, err := json.MarshalIndent(prefs, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return fsutil.WriteFileAtomic(path, b, 0644)
}

// ResumeState 记录底座原地热重启或权限切换重启前的插件运行现场。
type ResumeState struct {
	Reason         string   `json:"reason,omitempty"`
	FromVersion    string   `json:"fromVersion"`
	ToVersion      string   `json:"toVersion"`
	RunningPlugins []string `json:"runningPlugins"`
	SavedAt        string   `json:"savedAt"`
	Rollback       bool     `json:"rollback,omitempty"`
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
