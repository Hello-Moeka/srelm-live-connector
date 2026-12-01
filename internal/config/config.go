package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"lockchain-base/internal/fsutil"
)

// CurrentVersion 是当前软件唯一接受的 config.json 格式版本。
const CurrentVersion = 2

const maxConfigBytes = int64(4 << 20)

var saveMu sync.Mutex

type Config struct {
	ConfigVersion int             `json:"configVersion"`
	Enabled       map[string]bool `json:"enabled"`
	Live          LiveConfig      `json:"live"`
}

type LiveConfig struct {
	Enabled bool   `json:"enabled"`
	Room    string `json:"room"`
}

func Default() Config {
	return Config{
		ConfigVersion: CurrentVersion,
		Enabled:       map[string]bool{},
		Live:          LiveConfig{},
	}
}

func Load(path string) (Config, error) {
	var c Config
	b, err := readFileLimited(path, maxConfigBytes, "config.json")
	if err != nil {
		return c, err
	}
	b = bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
	decoder := json.NewDecoder(bytes.NewReader(b))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&c); err != nil {
		return c, err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return c, fmt.Errorf("config.json 只能包含一个 JSON 对象")
		}
		return c, err
	}
	if c.ConfigVersion != CurrentVersion {
		return c, fmt.Errorf("不支持的 configVersion %d，当前只支持 %d", c.ConfigVersion, CurrentVersion)
	}
	if c.Enabled == nil {
		c.Enabled = map[string]bool{}
	}
	return c, nil
}

func Save(path string, c Config) error {
	saveMu.Lock()
	defer saveMu.Unlock()

	c.ConfigVersion = CurrentVersion
	if c.Enabled == nil {
		c.Enabled = map[string]bool{}
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := backupOldFile(path); err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(path, b, 0644)
}

// QuarantineCorruptFile renames a corrupt config file to
// config.corrupt-<timestamp>.json in the same directory and returns the new path.
// It never deletes data: callers keep the quarantined file as recovery evidence.
// If the source does not exist, the stat error is returned.
func QuarantineCorruptFile(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", fmt.Errorf("config path is empty")
	}
	if _, err := os.Stat(path); err != nil {
		return "", err
	}
	dir := filepath.Dir(path)
	base := filepath.Base(path)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	if strings.TrimSpace(stem) == "" {
		stem = base
		ext = ""
	}
	stamp := time.Now().Format("20060102-150405")
	candidate := filepath.Join(dir, fmt.Sprintf("%s.corrupt-%s%s", stem, stamp, ext))
	selected := false
	for i := 1; i < 200; i++ {
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			selected = true
			break
		} else if err != nil {
			return "", err
		}
		candidate = filepath.Join(dir, fmt.Sprintf("%s.corrupt-%s-%d%s", stem, stamp, i, ext))
	}
	if !selected {
		return "", fmt.Errorf("无法为损坏配置生成唯一隔离路径")
	}
	if err := os.Rename(path, candidate); err != nil {
		return "", err
	}
	return candidate, nil
}

// backupOldFile 在覆盖写入前把旧文件备份为 path+".bak"，供回滚排查。
// 旧文件不存在时跳过备份。
func backupOldFile(path string) error {
	old, err := readFileLimited(path, maxConfigBytes, filepath.Base(path))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	bakPath := path + ".bak"
	return fsutil.WriteFileAtomic(bakPath, old, 0644)
}

func readFileLimited(path string, limit int64, label string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() > limit {
		return nil, fmt.Errorf("%s 超过大小上限 %d MB", label, limit>>20)
	}
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s 超过大小上限 %d MB", label, limit>>20)
	}
	return data, nil
}
