package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"lockchain-base/internal/updater"
)

var errElevationCancelled = errors.New("elevation cancelled")

func (a *App) isElevated() bool {
	if a != nil && a.isElevatedFn != nil {
		return a.isElevatedFn()
	}
	return isProcessElevated()
}

func (a *App) resolveCurrentExecutable() string {
	if exe, err := os.Executable(); err == nil && strings.TrimSpace(exe) != "" {
		return exe
	}
	return filepath.Join(a.baseDir, appName+".exe")
}

// RestartAsAdmin 请求系统 UAC 提权启动新的管理员实例，待授权成功后优雅停止当前现场并交接，
// 新实例会自动恢复运行中的插件。若用户取消授权或启动失败，当前进程保持原样运行。
func (a *App) RestartAsAdmin() error {
	if a.isElevated() {
		return nil
	}
	if a.closing.Load() {
		return fmt.Errorf("应用正在关闭")
	}
	if !a.restartingAdmin.CompareAndSwap(false, true) {
		return fmt.Errorf("正在等待管理员权限授权，请勿重复操作")
	}

	if a.updateMgr != nil {
		a.updateMgr.opMu.Lock()
		defer a.updateMgr.opMu.Unlock()
	}
	if a.closing.Load() {
		a.restartingAdmin.Store(false)
		return fmt.Errorf("应用正在关闭")
	}

	a.lifecycleMu.Lock()
	runningNames := a.collectRunningPluginNamesLocked()
	resumePath := filepath.Join(a.dataDir, updater.ResumeFilename)
	if err := updater.SaveResumeState(resumePath, updater.ResumeState{
		Reason:         "elevation",
		RunningPlugins: runningNames,
	}); err != nil {
		a.lifecycleMu.Unlock()
		a.restartingAdmin.Store(false)
		return fmt.Errorf("保存插件恢复清单失败：%w", err)
	}
	a.lifecycleMu.Unlock()

	launchFn := a.launchAdminFn
	if launchFn == nil {
		launchFn = launchElevatedSelf
	}
	exePath := a.resolveCurrentExecutable()
	args := []string{"--wait-pid", strconv.Itoa(os.Getpid())}
	if err := launchFn(exePath, args); err != nil {
		_ = updater.RemoveResumeState(resumePath)
		a.restartingAdmin.Store(false)
		return err
	}

	a.appendLog("已获取管理员授权，正在重启底座并自动恢复运行中插件")
	a.closing.Store(true)
	a.quitting.Store(true)

	a.liveLifecycleMu.Lock()
	a.stopLive()
	a.liveLifecycleMu.Unlock()
	a.stopEventDispatcher()
	a.stopTray()
	a.lifecycleMu.Lock()
	latestRunning := a.collectRunningPluginNamesLocked()
	if !equalStringSlices(runningNames, latestRunning) {
		if err := updater.SaveResumeState(resumePath, updater.ResumeState{
			Reason:         "elevation",
			RunningPlugins: latestRunning,
		}); err != nil {
			a.appendLog("更新提权恢复清单失败：" + err.Error())
		}
	}
	a.stopAllPluginsForUpdateNoLock(latestRunning)
	a.lifecycleMu.Unlock()

	exitFn := a.adminExitFn
	if exitFn == nil {
		exitFn = os.Exit
	}
	go func() {
		time.Sleep(80 * time.Millisecond)
		exitFn(0)
	}()
	return nil
}

func (a *App) collectRunningPluginNamesLocked() []string {
	a.mu.RLock()
	runningNames := make([]string, 0, len(a.runnings))
	for name, r := range a.runnings {
		if r != nil && !r.Crashed() {
			runningNames = append(runningNames, name)
		}
	}
	a.mu.RUnlock()
	sort.Strings(runningNames)
	return runningNames
}

func equalStringSlices(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
