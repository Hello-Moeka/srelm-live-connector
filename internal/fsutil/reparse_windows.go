//go:build windows

package fsutil

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// IsFileInfoReparseOrSymlink reports whether fi represents a symlink, Windows
// reparse point (including NTFS directory junctions), or irregular file.
func IsFileInfoReparseOrSymlink(fi os.FileInfo) bool {
	if fi == nil {
		return false
	}
	if fi.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return true
	}
	if attr, ok := fi.Sys().(*syscall.Win32FileAttributeData); ok && attr != nil {
		return attr.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0
	}
	return false
}

// IsReparseOrSymlink checks path via Lstat and returns true if it is a symlink
// or Windows reparse point (such as an NTFS junction).
func IsReparseOrSymlink(path string) (bool, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return false, err
	}
	return IsFileInfoReparseOrSymlink(info), nil
}

// EnsureNoReparseInChain verifies that root and every existing path component
// between root and target is neither a symlink nor a Windows reparse point.
func EnsureNoReparseInChain(root, target string) error {
	absRoot, err := filepath.Abs(filepath.Clean(root))
	if err != nil {
		return err
	}
	absTarget, err := filepath.Abs(filepath.Clean(target))
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(absRoot, absTarget)
	if err != nil {
		return err
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return fmt.Errorf("目标路径越出根目录：%s", target)
	}
	if isReparse, err := IsReparseOrSymlink(absRoot); err != nil {
		if !os.IsNotExist(err) {
			return err
		}
		return nil
	} else if isReparse {
		return fmt.Errorf("路径包含符号链接或目录联接点：%s", absRoot)
	}
	if rel == "." {
		return nil
	}
	cur := absRoot
	for _, part := range strings.Split(rel, string(os.PathSeparator)) {
		if part == "" || part == "." {
			continue
		}
		cur = filepath.Join(cur, part)
		isReparse, err := IsReparseOrSymlink(cur)
		if os.IsNotExist(err) {
			break
		}
		if err != nil {
			return err
		}
		if isReparse {
			return fmt.Errorf("路径包含符号链接或目录联接点：%s", cur)
		}
	}
	return nil
}
