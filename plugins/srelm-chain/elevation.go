package main

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	inputDiagHooksInstalled = "把你电脑锁起来键鼠钩子已安装"
	inputDiagUIPIBlocked    = "前台窗口为管理员权限，受 Windows UIPI 隔离，当前按键与锁键鼠受限"
)

var (
	processElevatedCheck = defaultIsProcessElevated
	foregroundUIPIProbe  = probeForegroundWindowUIPI

	foregroundUIPIBlocked atomic.Bool
	lastUIPIWarnMu        sync.Mutex
	lastUIPIWarnPID       uint32
)

func defaultIsProcessElevated() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

func isProcessElevated() bool {
	if processElevatedCheck == nil {
		return false
	}
	return processElevatedCheck()
}

// probeForegroundWindowUIPI checks whether the current foreground window belongs
// to an elevated process. Must NOT be called from low-level hook callbacks.
func probeForegroundWindowUIPI() (blocked bool, pid uint32, title string) {
	fg, _, _ := procGetFgWin.Call()
	if fg == 0 {
		return false, 0, ""
	}
	_, _, _ = procGetWinPID.Call(fg, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 || pid == selfPID || (parentPID > 1 && pid == parentPID) {
		return false, 0, ""
	}
	buf := make([]uint16, winTextBufSize)
	if n, _, _ := procGetWinText.Call(fg, uintptr(unsafe.Pointer(&buf[0])), uintptr(winTextBufSize)); int(n) > 0 {
		title = strings.TrimSpace(windows.UTF16ToString(buf[:n]))
	}

	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return true, pid, title
		}
		return false, pid, title
	}
	defer func() { _ = windows.CloseHandle(h) }()

	var tok windows.Token
	if err := windows.OpenProcessToken(h, windows.TOKEN_QUERY, &tok); err != nil {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return true, pid, title
		}
		return false, pid, title
	}
	defer func() { _ = tok.Close() }()

	return tok.IsElevated(), pid, title
}

func evaluateForegroundUIPI(
	selfElevated bool,
	activeLock bool,
	mode string,
	probe func() (bool, uint32, string),
) (bool, uint32, string) {
	if selfElevated || !activeLock || mode == "browser" || probe == nil {
		return false, 0, ""
	}
	return probe()
}

func updateUIPIBlockState(activeLock bool, mode string) {
	blocked, pid, title := evaluateForegroundUIPI(isProcessElevated(), activeLock, mode, foregroundUIPIProbe)
	foregroundUIPIBlocked.Store(blocked)

	if blocked {
		setInputDiag(inputDiagUIPIBlocked)
		lastUIPIWarnMu.Lock()
		shouldWarn := pid == 0 || pid != lastUIPIWarnPID
		if shouldWarn {
			lastUIPIWarnPID = pid
		}
		lastUIPIWarnMu.Unlock()
		if shouldWarn {
			targetLabel := title
			if targetLabel == "" {
				targetLabel = fmt.Sprintf("PID %d", pid)
			}
			protocolLog("warn", fmt.Sprintf("检测到前台窗口「%s」以管理员权限运行，当前普通权限受 Windows UIPI 隔离限制无法拦截键鼠；请在底座点击「以管理员重启」后再试", targetLabel))
		}
		return
	}

	lastUIPIWarnMu.Lock()
	lastUIPIWarnPID = 0
	lastUIPIWarnMu.Unlock()
	if inputDiagText() == inputDiagUIPIBlocked {
		setInputDiag(inputDiagHooksInstalled)
	}
}
