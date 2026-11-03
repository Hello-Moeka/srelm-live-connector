//go:build !windows

package main

import "fmt"

func startSystemTray(show, stopAll, quit func()) (func(), error) {
	return nil, fmt.Errorf("当前平台不支持系统托盘")
}

// IsSystemTrayAlive 在非 Windows 平台恒为 false，与 Windows 版接口对齐。
func IsSystemTrayAlive() bool {
	return false
}

// TrayAlive 与 IsSystemTrayAlive 等价。
func TrayAlive() bool {
	return false
}
