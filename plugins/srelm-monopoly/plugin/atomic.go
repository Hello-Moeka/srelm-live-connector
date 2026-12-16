package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// writeFileAtomic writes a complete replacement in the same directory and
// renames it into place, so a crash cannot leave a partially written file.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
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
	var renameErr error
	for attempt := 0; attempt < 5; attempt++ {
		renameErr = os.Rename(tempPath, path)
		if renameErr == nil {
			return nil
		}
		if attempt < 4 {
			time.Sleep(15 * time.Millisecond)
		}
	}
	_ = os.Remove(tempPath)
	return fmt.Errorf("替换 %s 失败：%w", filepath.Base(path), renameErr)
}

// backupCorruptFile preserves an unreadable or invalid persisted file next to
// the original with a .corrupt-<unixNano>.bak suffix.
func backupCorruptFile(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	backup := fmt.Sprintf("%s.corrupt-%d.bak", path, time.Now().UnixNano())
	if err := os.WriteFile(backup, raw, 0600); err != nil {
		return "", err
	}
	return backup, nil
}
