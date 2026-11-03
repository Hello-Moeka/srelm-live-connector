//go:build windows

package main

import (
	"errors"
	"testing"
	"time"
)

var (
	errTrayTestSentinel = errors.New("sentinel")
	errTrayTestOther    = errors.New("other")
)

func TestTrayHealthInitiallyNotAlive(t *testing.T) {
	if IsSystemTrayAlive() {
		t.Fatal("测试环境不应存在存活托盘")
	}
	if TrayAlive() {
		t.Fatal("TrayAlive 别名应与 IsSystemTrayAlive 一致")
	}
}

func TestSystemTrayAliveFlag(t *testing.T) {
	tray := &systemTray{done: make(chan struct{})}
	if tray.Alive() {
		t.Fatal("hwnd 为 0 时应为非存活")
	}
	tray.hwnd.Store(12345)
	if tray.Alive() {
		t.Fatal("alive 未设置时应为非存活")
	}
	tray.alive.Store(true)
	if !tray.Alive() {
		t.Fatal("hwnd 与 alive 均就绪时应为存活")
	}
	tray.alive.Store(false)
	if tray.Alive() {
		t.Fatal("alive 清除后应为非存活")
	}
	var nilTray *systemTray
	if nilTray.Alive() {
		t.Fatal("nil 托盘应为非存活")
	}
}

func TestSystemTrayStopIdempotentWithoutWindow(t *testing.T) {
	tray := &systemTray{done: make(chan struct{})}
	close(tray.done)
	start := time.Now()
	tray.stop()
	tray.stop()
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("无窗口 stop 应立即返回，实际耗时 %v", elapsed)
	}
	if !tray.stopped.Load() {
		t.Fatal("stop 后 stopped 应为 true")
	}
}

func TestReportTrayReadyNonBlocking(t *testing.T) {
	ready := make(chan error, 1)
	ready <- errTrayTestSentinel
	done := make(chan struct{})
	go func() {
		defer close(done)
		reportTrayReady(ready, errTrayTestOther)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("reportTrayReady 在缓冲已满时不应阻塞")
	}
	if got := <-ready; got != errTrayTestSentinel {
		t.Fatalf("缓冲已满时不应覆盖原值，得到 %v", got)
	}
}

func TestBeginMenuGuards(t *testing.T) {
	newGuarded := func() *systemTray {
		return &systemTray{done: make(chan struct{})}
	}

	t.Run("zero hwnd", func(t *testing.T) {
		tray := newGuarded()
		if tray.beginMenu(0) {
			t.Fatal("hwnd 为 0 时不应进入菜单")
		}
	})

	t.Run("stopped", func(t *testing.T) {
		tray := newGuarded()
		tray.hwnd.Store(12345)
		tray.stopped.Store(true)
		if tray.beginMenu(12345) {
			t.Fatal("已停止时不应进入菜单")
		}
	})

	t.Run("cancelled", func(t *testing.T) {
		tray := newGuarded()
		tray.hwnd.Store(12345)
		tray.cancelled.Store(true)
		if tray.beginMenu(12345) {
			t.Fatal("已取消时不应进入菜单")
		}
	})

	t.Run("reentrant", func(t *testing.T) {
		tray := newGuarded()
		tray.hwnd.Store(12345)
		tray.menuOpen.Store(true)
		if tray.beginMenu(12345) {
			t.Fatal("重入门卫不应允许第二个菜单")
		}
		if !tray.menuOpen.Load() {
			t.Fatal("重入门卫不应清除已有菜单标记")
		}
	})

	t.Run("acquire and release", func(t *testing.T) {
		tray := newGuarded()
		tray.hwnd.Store(12345)
		if !tray.beginMenu(12345) {
			t.Fatal("有效托盘应允许打开菜单")
		}
		tray.endMenu()
		if tray.menuOpen.Load() {
			t.Fatal("菜单关闭后应清除重入标记")
		}
	})
}
