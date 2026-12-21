package fsutil

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// WriteFileAtomic writes a complete replacement in the same directory and
// renames it into place, so a crash cannot leave a partially written file.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tempPath := file.Name()
	cleanup := func() {
		_ = file.Close()
		_ = os.Remove(tempPath)
	}

	if err := file.Chmod(perm); err != nil {
		cleanup()
		return err
	}
	if _, err := file.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := file.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(tempPath)
		return err
	}
	if err := renameWithRetry(tempPath, path); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("替换 %s 失败：%w", filepath.Base(path), err)
	}
	return nil
}

// WriteFileAtomicWithBackup preserves the previous valid file as <path>.prev.bak
// before atomically swapping in the replacement bytes.
func WriteFileAtomicWithBackup(path string, data []byte, perm os.FileMode) error {
	if existing, err := os.ReadFile(path); err == nil && len(bytes.TrimSpace(existing)) > 0 {
		trimmed := bytes.TrimPrefix(existing, []byte{0xEF, 0xBB, 0xBF})
		if len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') {
			_ = WriteFileAtomic(path+".prev.bak", existing, perm)
		}
	}
	return WriteFileAtomic(path, data, perm)
}

func renameWithRetry(src, dst string) error {
	var err error
	attempts := 1
	if runtime.GOOS == "windows" {
		attempts = 5
	}
	for i := 0; i < attempts; i++ {
		err = os.Rename(src, dst)
		if err == nil {
			return nil
		}
		if i+1 < attempts {
			time.Sleep(time.Duration(i+1) * 15 * time.Millisecond)
		}
	}
	return err
}
