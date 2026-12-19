//go:build windows

package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

func isProcessElevated() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

func formatShellExecuteArgs(args []string) string {
	if len(args) == 0 {
		return ""
	}
	parts := make([]string, 0, len(args))
	for _, arg := range args {
		parts = append(parts, syscall.EscapeArg(arg))
	}
	return strings.Join(parts, " ")
}

func launchElevatedSelf(exePath string, args []string) error {
	cleanExe, err := filepath.Abs(filepath.Clean(exePath))
	if err != nil {
		return fmt.Errorf("解析主程序路径失败：%w", err)
	}
	verbPtr, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	filePtr, err := windows.UTF16PtrFromString(cleanExe)
	if err != nil {
		return err
	}
	var argsPtr *uint16
	if joined := formatShellExecuteArgs(args); joined != "" {
		argsPtr, err = windows.UTF16PtrFromString(joined)
		if err != nil {
			return err
		}
	}
	dirPtr, err := windows.UTF16PtrFromString(filepath.Dir(cleanExe))
	if err != nil {
		return err
	}

	if err := windows.ShellExecute(0, verbPtr, filePtr, argsPtr, dirPtr, windows.SW_SHOWNORMAL); err != nil {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return fmt.Errorf("%w：已取消管理员权限授权", errElevationCancelled)
		}
		return fmt.Errorf("以管理员身份启动失败：%w", err)
	}
	return nil
}
