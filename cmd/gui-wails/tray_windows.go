//go:build windows

package main

import (
	"fmt"
	"runtime"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	trayCallbackMessage = 0x8001
	trayMenuShow        = 1001
	trayMenuStopAll     = 1002
	trayMenuExit        = 1003

	trayNIMAdd         = 0x00000000
	trayNIMDelete      = 0x00000002
	trayNIFMessage     = 0x00000001
	trayNIFIcon        = 0x00000002
	trayNIFTip         = 0x00000004
	trayWMClose        = 0x0010
	trayWMCommand      = 0x0111
	trayTaskbarCreated = "TaskbarCreated"
)

var (
	trayUser32   = windows.NewLazySystemDLL("user32.dll")
	trayShell32  = windows.NewLazySystemDLL("shell32.dll")
	trayKernel32 = windows.NewLazySystemDLL("kernel32.dll")

	trayRegisterClassEx   = trayUser32.NewProc("RegisterClassExW")
	trayUnregisterClass   = trayUser32.NewProc("UnregisterClassW")
	trayCreateWindowEx    = trayUser32.NewProc("CreateWindowExW")
	trayDestroyWindow     = trayUser32.NewProc("DestroyWindow")
	trayDefWindowProc     = trayUser32.NewProc("DefWindowProcW")
	trayGetMessage        = trayUser32.NewProc("GetMessageW")
	trayTranslateMessage  = trayUser32.NewProc("TranslateMessage")
	trayDispatchMessage   = trayUser32.NewProc("DispatchMessageW")
	trayPostQuitMessage   = trayUser32.NewProc("PostQuitMessage")
	trayPostMessage       = trayUser32.NewProc("PostMessageW")
	traySetForeground     = trayUser32.NewProc("SetForegroundWindow")
	trayGetCursorPos      = trayUser32.NewProc("GetCursorPos")
	trayCreatePopupMenu   = trayUser32.NewProc("CreatePopupMenu")
	trayAppendMenu        = trayUser32.NewProc("AppendMenuW")
	trayTrackPopupMenu    = trayUser32.NewProc("TrackPopupMenu")
	trayDestroyMenu       = trayUser32.NewProc("DestroyMenu")
	trayLoadIcon          = trayUser32.NewProc("LoadIconW")
	trayDestroyIcon       = trayUser32.NewProc("DestroyIcon")
	trayRegisterWindowMsg = trayUser32.NewProc("RegisterWindowMessageW")
	trayExtractIconEx     = trayShell32.NewProc("ExtractIconExW")
	trayShellNotifyIcon   = trayShell32.NewProc("Shell_NotifyIconW")
	trayGetModuleHandle   = trayKernel32.NewProc("GetModuleHandleW")
)

type trayWndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   windows.Handle
	Icon       windows.Handle
	Cursor     windows.Handle
	Background windows.Handle
	MenuName   *uint16
	ClassName  *uint16
	IconSm     windows.Handle
}

type trayPoint struct {
	X int32
	Y int32
}

type trayMessage struct {
	HWnd    windows.HWND
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Point   trayPoint
	Private uint32
}

type notifyIconData struct {
	Size        uint32
	HWnd        windows.HWND
	ID          uint32
	Flags       uint32
	Callback    uint32
	Icon        windows.Handle
	Tip         [128]uint16
	State       uint32
	StateMask   uint32
	Info        [256]uint16
	Version     uint32
	InfoTitle   [64]uint16
	InfoFlags   uint32
	GuidItem    windows.GUID
	BalloonIcon windows.Handle
}

type systemTray struct {
	hwnd           atomic.Uintptr
	className      *uint16
	icon           windows.Handle
	iconOwned      bool
	show           func()
	stopAll        func()
	quit           func()
	done           chan struct{}
	taskbarCreated uint32

	// wndProcFunc 与 wndProcCallback 必须保存在结构体中：
	// windows.NewCallback 返回的句柄只在对应的 Go func 值存活期间有效，
	// 之前局部变量方案存在 GC 后回调失效风险。
	wndProcFunc     func(hwnd, msg, wParam, lParam uintptr) uintptr
	wndProcCallback uintptr

	// 右键菜单重入保护：TrackPopupMenu 为阻塞调用，不允许并发进入。
	menuOpen atomic.Bool
	// cancelled 用于 startSystemTray 超时后通知 run 放弃迟到的建窗，
	// 避免出现无 owner 的孤儿托盘图标。
	cancelled atomic.Bool
	// stopped 保证 stop 只投递一次 WM_CLOSE，可重复调用。
	stopped atomic.Bool
	// alive 在图标成功添加后为 true，消息循环退出后为 false。
	alive atomic.Bool
}

// activeTray 记录当前成功启动的托盘，供健康检查使用。
// 只在 startSystemTray 成功路径写入，在 run 退出时清理。
var activeTray atomic.Pointer[systemTray]

// Alive 报告托盘窗口与图标是否存活，可供 app 判断托盘线程健康度。
func (t *systemTray) Alive() bool {
	if t == nil {
		return false
	}
	return t.alive.Load() && t.hwnd.Load() != 0
}

// IsSystemTrayAlive 报告当前进程是否存在存活的托盘。
// app.go 如需在 showWindow/onBeforeClose 前校验，可直接调用本函数，无需改动本文件签名。
func IsSystemTrayAlive() bool {
	t := activeTray.Load()
	return t != nil && t.Alive()
}

// TrayAlive 与 IsSystemTrayAlive 等价，提供语义更短的别名。
func TrayAlive() bool {
	return IsSystemTrayAlive()
}

func reportTrayReady(ready chan<- error, err error) {
	if ready == nil {
		return
	}
	select {
	case ready <- err:
	default:
	}
}

func startSystemTray(show, stopAll, quit func()) (func(), error) {
	tray := &systemTray{
		show: show, stopAll: stopAll, quit: quit, done: make(chan struct{}),
	}
	ready := make(chan error, 1)
	go tray.run(ready)
	select {
	case err := <-ready:
		if err != nil {
			select {
			case <-tray.done:
			case <-time.After(2 * time.Second):
			}
			return nil, err
		}
		if tray.cancelled.Load() {
			tray.stop()
			return nil, fmt.Errorf("托盘初始化超时")
		}
		activeTray.Store(tray)
		return tray.stop, nil
	case <-time.After(5 * time.Second):
		// 超时后先标记取消，再尝试唤醒消息循环，最后等待 run 退出，
		// 保证迟到的 run 不会继续建窗成为无 owner 托盘。
		tray.cancelled.Store(true)
		tray.stop()
		select {
		case <-tray.done:
		case <-time.After(3 * time.Second):
		}
		return nil, fmt.Errorf("托盘初始化超时")
	}
}

func (t *systemTray) run(ready chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(t.done)
	defer func() {
		t.alive.Store(false)
		activeTray.CompareAndSwap(t, nil)
	}()

	if t.cancelled.Load() {
		reportTrayReady(ready, fmt.Errorf("托盘初始化已取消"))
		return
	}

	instance, _, _ := trayGetModuleHandle.Call(0)
	classNameText := fmt.Sprintf("SrelmConnectorTrayWindow-%d", windows.GetCurrentProcessId())
	className, err := windows.UTF16PtrFromString(classNameText)
	if err != nil {
		reportTrayReady(ready, err)
		return
	}
	title, _ := windows.UTF16PtrFromString(appName)
	t.className = className

	// 回调 func 与句柄都存放在 t 上并随窗口同生命周期，防止 GC 回收。
	t.wndProcFunc = t.windowProc
	t.wndProcCallback = windows.NewCallback(t.wndProcFunc)
	wc := trayWndClassEx{
		Size:      uint32(unsafe.Sizeof(trayWndClassEx{})),
		WndProc:   t.wndProcCallback,
		Instance:  windows.Handle(instance),
		ClassName: className,
	}
	if atom, _, callErr := trayRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
		reportTrayReady(ready, fmt.Errorf("注册托盘窗口失败：%v", callErr))
		return
	}

	if t.cancelled.Load() {
		_, _, _ = trayUnregisterClass.Call(uintptr(unsafe.Pointer(className)), instance)
		reportTrayReady(ready, fmt.Errorf("托盘初始化已取消"))
		return
	}

	hwnd, _, callErr := trayCreateWindowEx.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		0,
		0, 0, 0, 0,
		0,
		0,
		instance,
		0,
	)
	if hwnd == 0 {
		_, _, _ = trayUnregisterClass.Call(uintptr(unsafe.Pointer(className)), instance)
		reportTrayReady(ready, fmt.Errorf("创建托盘窗口失败：%v", callErr))
		return
	}
	t.hwnd.Store(hwnd)
	if t.cancelled.Load() {
		_, _, _ = trayDestroyWindow.Call(hwnd)
		_, _, _ = trayUnregisterClass.Call(uintptr(unsafe.Pointer(className)), instance)
		reportTrayReady(ready, fmt.Errorf("托盘初始化已取消"))
		return
	}
	t.icon, t.iconOwned = t.loadIcon()
	if taskbarMessage, err := windows.UTF16PtrFromString(trayTaskbarCreated); err == nil {
		messageID, _, _ := trayRegisterWindowMsg.Call(uintptr(unsafe.Pointer(taskbarMessage)))
		t.taskbarCreated = uint32(messageID)
	}
	if err := t.addIcon(); err != nil {
		if t.iconOwned && t.icon != 0 {
			_, _, _ = trayDestroyIcon.Call(uintptr(t.icon))
		}
		_, _, _ = trayDestroyWindow.Call(hwnd)
		_, _, _ = trayUnregisterClass.Call(uintptr(unsafe.Pointer(className)), instance)
		reportTrayReady(ready, err)
		return
	}
	if t.cancelled.Load() {
		t.deleteIcon()
		if t.iconOwned && t.icon != 0 {
			_, _, _ = trayDestroyIcon.Call(uintptr(t.icon))
		}
		_, _, _ = trayDestroyWindow.Call(hwnd)
		_, _, _ = trayUnregisterClass.Call(uintptr(unsafe.Pointer(className)), instance)
		reportTrayReady(ready, fmt.Errorf("托盘初始化已取消"))
		return
	}
	t.alive.Store(true)
	reportTrayReady(ready, nil)

	var msg trayMessage
	for {
		ret, _, _ := trayGetMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		_, _, _ = trayTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		_, _, _ = trayDispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	}

	t.alive.Store(false)
	t.deleteIcon()
	if t.iconOwned && t.icon != 0 {
		_, _, _ = trayDestroyIcon.Call(uintptr(t.icon))
	}
	_, _, _ = trayDestroyWindow.Call(hwnd)
	_, _, _ = trayUnregisterClass.Call(uintptr(unsafe.Pointer(className)), instance)
}

func (t *systemTray) loadIcon() (windows.Handle, bool) {
	var buffer [windows.MAX_LONG_PATH]uint16
	length, err := windows.GetModuleFileName(
		0,
		&buffer[0],
		uint32(len(buffer)),
	)
	if err == nil && length > 0 {
		exe := windows.UTF16ToString(buffer[:length])
		var large windows.Handle
		var small windows.Handle
		path, _ := windows.UTF16PtrFromString(exe)
		count, _, _ := trayExtractIconEx.Call(
			uintptr(unsafe.Pointer(path)),
			0,
			uintptr(unsafe.Pointer(&large)),
			uintptr(unsafe.Pointer(&small)),
			1,
		)
		validCount := uint32(count) > 0 && uint32(count) != ^uint32(0)
		if validCount && small != 0 {
			if large != 0 {
				_, _, _ = trayDestroyIcon.Call(uintptr(large))
			}
			return small, true
		}
		if validCount && large != 0 {
			return large, true
		}
	}
	icon, _, _ := trayLoadIcon.Call(0, 32512)
	return windows.Handle(icon), false
}

func (t *systemTray) addIcon() error {
	hwnd := windows.HWND(t.hwnd.Load())
	if hwnd == 0 {
		return fmt.Errorf("托盘窗口尚未创建")
	}
	tip, _ := windows.UTF16FromString(appName)
	data := notifyIconData{
		HWnd:     hwnd,
		ID:       1,
		Flags:    trayNIFMessage | trayNIFIcon | trayNIFTip,
		Callback: trayCallbackMessage,
		Icon:     t.icon,
	}
	data.Size = uint32(unsafe.Sizeof(data))
	copy(data.Tip[:], tip)
	ok, _, callErr := trayShellNotifyIcon.Call(trayNIMAdd, uintptr(unsafe.Pointer(&data)))
	if ok == 0 {
		return fmt.Errorf("添加托盘图标失败：%v", callErr)
	}
	return nil
}

func (t *systemTray) deleteIcon() {
	hwnd := windows.HWND(t.hwnd.Load())
	if hwnd == 0 {
		return
	}
	data := notifyIconData{HWnd: hwnd, ID: 1}
	data.Size = uint32(unsafe.Sizeof(data))
	_, _, _ = trayShellNotifyIcon.Call(trayNIMDelete, uintptr(unsafe.Pointer(&data)))
}

func (t *systemTray) stop() {
	if t == nil {
		return
	}
	if t.stopped.CompareAndSwap(false, true) {
		if hwnd := t.hwnd.Load(); hwnd != 0 {
			if t.menuOpen.Load() {
				const wmCancelMode = 0x001F
				_, _, _ = trayPostMessage.Call(hwnd, wmCancelMode, 0, 0)
			}
			_, _, _ = trayPostMessage.Call(hwnd, trayWMClose, 0, 0)
		}
	}
	if t.done == nil {
		return
	}
	select {
	case <-t.done:
	case <-time.After(3 * time.Second):
	}
}

func (t *systemTray) windowProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	if t.taskbarCreated != 0 && uint32(msg) == t.taskbarCreated {
		_ = t.addIcon()
		return 0
	}
	switch uint32(msg) {
	case trayCallbackMessage:
		if t.stopped.Load() {
			return 0
		}
		event := uint32(lParam) & 0xffff
		switch event {
		case 0x0203, 0x0202:
			go t.callShow()
			return 0
		case 0x0205, 0x007b:
			// 菜单必须在创建托盘窗口的线程上打开。此前放到临时
			// goroutine 会让 SetForegroundWindow/TrackPopupMenu 失去
			// 正确的 owner 线程，表现为右键没有菜单。
			t.requestMenu(hwnd)
			return 0
		}
	case trayWMCommand:
		if t.stopped.Load() {
			return 0
		}
		switch uint32(wParam) & 0xffff {
		case trayMenuShow:
			go t.callShow()
		case trayMenuStopAll:
			if t.stopAll != nil {
				go t.stopAll()
			}
		case trayMenuExit:
			if t.quit != nil {
				go t.quit()
			}
		}
		return 0
	case trayWMClose:
		_, _, _ = trayPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := trayDefWindowProc.Call(hwnd, msg, wParam, lParam)
	return ret
}

func (t *systemTray) callShow() {
	if t.show != nil {
		t.show()
	}
}

func (t *systemTray) requestMenu(hwnd uintptr) {
	if !t.beginMenu(hwnd) {
		return
	}
	defer t.endMenu()
	t.showMenu(hwnd)
}

func (t *systemTray) beginMenu(hwnd uintptr) bool {
	if t == nil {
		return false
	}
	if t.stopped.Load() || t.cancelled.Load() {
		return false
	}
	if hwnd == 0 || t.hwnd.Load() == 0 {
		return false
	}
	if !t.menuOpen.CompareAndSwap(false, true) {
		return false
	}
	return true
}

func (t *systemTray) endMenu() {
	if t != nil {
		t.menuOpen.Store(false)
	}
}

func (t *systemTray) showMenu(hwnd uintptr) {
	if t.stopped.Load() {
		return
	}
	if hwnd == 0 || t.hwnd.Load() == 0 {
		return
	}
	menu, _, _ := trayCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer trayDestroyMenu.Call(menu)
	showText, _ := windows.UTF16PtrFromString("显示主界面")
	stopText, _ := windows.UTF16PtrFromString("停止全部插件")
	exitText, _ := windows.UTF16PtrFromString("退出")
	_, _, _ = trayAppendMenu.Call(menu, 0, trayMenuShow, uintptr(unsafe.Pointer(showText)))
	_, _, _ = trayAppendMenu.Call(menu, 0, trayMenuStopAll, uintptr(unsafe.Pointer(stopText)))
	_, _, _ = trayAppendMenu.Call(menu, 0x00000800, 0, 0)
	_, _, _ = trayAppendMenu.Call(menu, 0, trayMenuExit, uintptr(unsafe.Pointer(exitText)))

	var pt trayPoint
	_, _, _ = trayGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	_, _, _ = traySetForeground.Call(hwnd)
	const (
		tpmLeftAlign   = 0x0000
		tpmRightButton = 0x0002
		tpmBottomAlign = 0x0020
		tpmReturnCmd   = 0x0100
	)
	command, _, _ := trayTrackPopupMenu.Call(
		menu,
		tpmLeftAlign|tpmRightButton|tpmBottomAlign|tpmReturnCmd,
		uintptr(pt.X),
		uintptr(pt.Y),
		0,
		hwnd,
		0,
	)
	_, _, _ = trayPostMessage.Call(hwnd, 0, 0, 0)
	switch command {
	case trayMenuShow:
		go t.callShow()
	case trayMenuStopAll:
		if t.stopAll != nil {
			go t.stopAll()
		}
	case trayMenuExit:
		if t.quit != nil {
			go t.quit()
		}
	}
}
