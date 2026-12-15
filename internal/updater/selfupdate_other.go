//go:build !windows

package updater

import (
	"os/exec"
	"path/filepath"
	"time"
)

// WaitForProcessExit 在非 Windows 平台为空实现。
func WaitForProcessExit(pid int, timeout time.Duration) error {
	return nil
}

func launchDetachedProcess(exePath string, args []string) error {
	cmd := exec.Command(exePath, args...)
	cmd.Dir = filepath.Dir(exePath)
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	return nil
}
