package fsutil

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// WriteFileAtomic writes data to a sibling temp file, fsyncs it, and renames it into place.
func WriteFileAtomic(target string, data []byte) error {
	dir := filepath.Dir(target)
	base := filepath.Base(target)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("fsutil: create dir: %w", err)
	}
	tmp, err := os.CreateTemp(dir, "."+base+".tmp-*")
	if err != nil {
		return fmt.Errorf("fsutil: create temp %s: %w", base, err)
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}
	if err := tmp.Chmod(0o600); err != nil {
		cleanup()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	var renameErr error
	for attempt := 0; attempt < 5; attempt++ {
		renameErr = os.Rename(tmpPath, target)
		if renameErr == nil {
			return nil
		}
		if attempt < 4 {
			time.Sleep(15 * time.Millisecond)
		}
	}
	_ = os.Remove(tmpPath)
	return fmt.Errorf("fsutil: replace %s: %w", base, renameErr)
}

// QuarantineCorrupt renames a corrupted file aside as <path>.corrupt-<ns>.bak.
func QuarantineCorrupt(path string) string {
	backup := fmt.Sprintf("%s.corrupt-%d.bak", path, time.Now().UnixNano())
	if err := os.Rename(path, backup); err == nil {
		return backup
	}
	return ""
}

// WriteFileAtomicWithBackup preserves the previous valid file as <target>.prev.bak before swapping.
func WriteFileAtomicWithBackup(target string, data []byte) error {
	if existing, err := os.ReadFile(target); err == nil && len(bytes.TrimSpace(existing)) > 0 {
		trimmed := bytes.TrimPrefix(existing, []byte{0xEF, 0xBB, 0xBF})
		if len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') {
			_ = WriteFileAtomic(target+".prev.bak", existing)
		}
	}
	return WriteFileAtomic(target, data)
}

// ReadFileWithRecovery reads target, strips UTF-8 BOM, validates via validate, and on corruption
// quarantines the primary file and falls back to <target>.prev.bak (writing it back to target).
func ReadFileWithRecovery(target string, validate func([]byte) error) (data []byte, recoveredFromPrev bool, corruptBackup string, err error) {
	raw, readErr := os.ReadFile(target)
	if readErr != nil {
		if os.IsNotExist(readErr) {
			return nil, false, "", readErr
		}
		return nil, false, "", readErr
	}
	trimmed := bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	if validate == nil || validate(trimmed) == nil {
		return trimmed, false, "", nil
	}
	corruptBackup = QuarantineCorrupt(target)
	prevPath := target + ".prev.bak"
	prevRaw, prevErr := os.ReadFile(prevPath)
	if prevErr == nil {
		prevTrimmed := bytes.TrimPrefix(prevRaw, []byte{0xEF, 0xBB, 0xBF})
		if validate(prevTrimmed) == nil {
			_ = WriteFileAtomic(target, prevTrimmed)
			return prevTrimmed, true, corruptBackup, nil
		}
	}
	return nil, false, corruptBackup, fmt.Errorf("fsutil: %s corrupted and no valid backup available", filepath.Base(target))
}
