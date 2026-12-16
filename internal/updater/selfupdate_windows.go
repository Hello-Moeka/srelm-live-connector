//go:build windows

package updater

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// WaitForProcessExit 等待指定 PID 退出（用于新主程序等待旧主程序释放单实例互斥锁）。
func WaitForProcessExit(pid int, timeout time.Duration) error {
	if pid <= 0 || pid == os.Getpid() {
		return nil
	}
	handle, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		// 进程已退出或句柄不可访问时直接返回
		return nil
	}
	defer windows.CloseHandle(handle)

	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	ms := uint32(timeout.Milliseconds())
	if ms == 0 {
		ms = 5000
	}
	_, _ = windows.WaitForSingleObject(handle, ms)
	return nil
}

func launchDetachedProcess(exePath string, args []string) error {
	cmd := exec.Command(exePath, args...)
	cmd.Dir = filepath.Dir(exePath)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_BREAKAWAY_FROM_JOB,
	}
	if err := cmd.Start(); err != nil {
		// 若父进程所在的 Job Object 不允许 BREAKAWAY，则退回仅使用 CREATE_NEW_PROCESS_GROUP
		retry := exec.Command(exePath, args...)
		retry.Dir = filepath.Dir(exePath)
		retry.SysProcAttr = &syscall.SysProcAttr{
			CreationFlags: windows.CREATE_NEW_PROCESS_GROUP,
		}
		if retryErr := retry.Start(); retryErr != nil {
			return retryErr
		}
		_ = retry.Process.Release()
		return nil
	}
	_ = cmd.Process.Release()
	return nil
}
