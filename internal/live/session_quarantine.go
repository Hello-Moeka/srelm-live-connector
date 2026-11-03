package live

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func quarantineSessionFile(path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("session path is empty")
	}
	if _, err := os.Stat(path); err != nil {
		return "", err
	}
	dir := filepath.Dir(path)
	base := filepath.Base(path)
	ext := filepath.Ext(base)
	stem := base[:len(base)-len(ext)]
	if stem == "" {
		stem = base
		ext = ""
	}
	stamp := time.Now().Format("20060102-150405")
	for attempt := 0; attempt < 200; attempt++ {
		suffix := ""
		if attempt > 0 {
			suffix = fmt.Sprintf("-%d", attempt)
		}
		candidate := filepath.Join(
			dir,
			fmt.Sprintf("%s.corrupt-%s%s%s", stem, stamp, suffix, ext),
		)
		if _, err := os.Lstat(candidate); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return "", err
		}
		if err := os.Rename(path, candidate); err != nil {
			return "", err
		}
		return candidate, nil
	}
	return "", fmt.Errorf("无法为损坏的会话文件生成唯一隔离路径")
}
