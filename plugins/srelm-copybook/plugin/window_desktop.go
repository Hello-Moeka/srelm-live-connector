//go:build desktop

package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/logger"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type DesktopBridge struct {
	ctxMu   sync.RWMutex
	ctx     context.Context
	mgr     *CopybookManager
	srv     *CopybookServer
	quitting atomic.Bool
}

func newDesktopBridge(mgr *CopybookManager, srv *CopybookServer) *DesktopBridge {
	return &DesktopBridge{
		mgr: mgr,
		srv: srv,
	}
}

func (b *DesktopBridge) setCtx(ctx context.Context) {
	b.ctxMu.Lock()
	b.ctx = ctx
	b.ctxMu.Unlock()
}

func (b *DesktopBridge) getCtx() context.Context {
	b.ctxMu.RLock()
	defer b.ctxMu.RUnlock()
	return b.ctx
}

func (b *DesktopBridge) GetRuntimeInfo() map[string]any {
	snap := b.mgr.Snapshot()
	return map[string]any{
		"httpBase":         b.srv.httpBase,
		"wsUrl":            b.srv.wsURL,
		"browserSourceUrl": b.srv.browserURL,
		"alwaysOnTop":      snap.Settings.AlwaysOnTop,
		"isDesktop":        true,
	}
}

func (b *DesktopBridge) SetAlwaysOnTop(on bool) bool {
	ctx := b.getCtx()
	if ctx != nil {
		runtime.WindowSetAlwaysOnTop(ctx, on)
	}
	return on
}

func (b *DesktopBridge) HideWindow() {
	ctx := b.getCtx()
	if ctx != nil {
		runtime.WindowHide(ctx)
		b.mgr.SetWindowVisible(false)
	}
}

func (b *DesktopBridge) ShowWindow() {
	ctx := b.getCtx()
	if ctx != nil {
		runtime.WindowShow(ctx)
		runtime.WindowUnminimise(ctx)
		b.mgr.SetWindowVisible(true)
	}
}

func (b *DesktopBridge) SavePNGDataURL(defaultFileName string, dataURL string) (string, error) {
	ctx := b.getCtx()
	if ctx == nil {
		return "", fmt.Errorf("window not ready")
	}
	const maxPngBase64Len = 35 * 1024 * 1024
	const maxPngBytes = 25 * 1024 * 1024
	const prefix = "data:image/png;base64,"
	rawB64 := strings.TrimPrefix(dataURL, prefix)
	if rawB64 == dataURL || len(rawB64) == 0 || len(rawB64) > maxPngBase64Len {
		return "", fmt.Errorf("invalid or oversized png data url")
	}
	bin, err := base64.StdEncoding.DecodeString(rawB64)
	if err != nil || len(bin) == 0 || len(bin) > maxPngBytes {
		return "", fmt.Errorf("invalid png payload")
	}
	safeName := filepath.Base(strings.TrimSpace(defaultFileName))
	if safeName == "" || safeName == "." || safeName == ".." {
		safeName = "copybook-work.png"
	}
	target, err := runtime.SaveFileDialog(ctx, runtime.SaveDialogOptions{
		Title:           "保存高清字帖作品长图",
		DefaultFilename: safeName,
		Filters: []runtime.FileFilter{
			{DisplayName: "PNG 图片 (*.png)", Pattern: "*.png"},
		},
	})
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(target) == "" {
		return "", nil
	}
	if !strings.HasSuffix(strings.ToLower(target), ".png") {
		target += ".png"
	}
	if err := writeFileAtomic(target, bin, 0o644); err != nil {
		return "", err
	}
	return target, nil
}

type stderrWailsLogger struct{}

func (l *stderrWailsLogger) Print(message string)   {}
func (l *stderrWailsLogger) Trace(message string)   {}
func (l *stderrWailsLogger) Debug(message string)   {}
func (l *stderrWailsLogger) Info(message string)    {}
func (l *stderrWailsLogger) Warning(message string) {}
func (l *stderrWailsLogger) Error(message string) {
	fmt.Fprintln(os.Stderr, "[wails-error]", message)
}
func (l *stderrWailsLogger) Fatal(message string) {
	fmt.Fprintln(os.Stderr, "[wails-fatal]", message)
}

func isDesktopBuild() bool { return true }

func runDesktopApp(
	dataDir string,
	startHidden bool,
	mgr *CopybookManager,
	srv *CopybookServer,
	headless bool,
	ipcLog func(string, string),
) (showFn func(), topmostFn func(bool), quitFn func(), runFn func() error) {
	if headless {
		return runHeadlessWindow(mgr)
	}

	bridge := newDesktopBridge(mgr, srv)
	webviewData := ""
	if strings.TrimSpace(dataDir) != "" {
		webviewData = filepath.Join(dataDir, "webview2")
		_ = os.MkdirAll(webviewData, 0o755)
	}

	showFn = func() {
		bridge.ShowWindow()
	}
	topmostFn = func(on bool) {
		bridge.SetAlwaysOnTop(on)
	}
	quitFn = func() {
		bridge.quitting.Store(true)
		if ctx := bridge.getCtx(); ctx != nil {
			runtime.Quit(ctx)
		}
	}

	runFn = func() error {
		snap := mgr.Snapshot()
		return wails.Run(&options.App{
			Title:       "鼠标写字帖 - Srelm Copybook",
			Width:       1140,
			Height:      780,
			MinWidth:    860,
			MinHeight:   620,
			StartHidden: startHidden,
			AlwaysOnTop: snap.Settings.AlwaysOnTop,
			AssetServer: &assetserver.Options{
				Assets:  srv.WebAssets(),
				Handler: srv.Handler(),
			},
			Logger:             &stderrWailsLogger{},
			LogLevel:           logger.ERROR,
			LogLevelProduction: logger.ERROR,
			BackgroundColour:   &options.RGBA{R: 250, G: 247, B: 240, A: 255},
			OnStartup: func(ctx context.Context) {
				bridge.setCtx(ctx)
				mgr.SetWindowVisible(!startHidden)
				if snap.Settings.AlwaysOnTop {
					runtime.WindowSetAlwaysOnTop(ctx, true)
				}
			},
			OnBeforeClose: func(ctx context.Context) bool {
				if bridge.quitting.Load() {
					return false
				}
				runtime.WindowHide(ctx)
				mgr.SetWindowVisible(false)
				return true
			},
			Windows: &windows.Options{
				WebviewUserDataPath: webviewData,
				Theme:               windows.Light,
			},
			Bind: []interface{}{
				bridge,
			},
		})
	}
	if ipcLog != nil && startHidden {
		ipcLog("info", "桌面写字窗口已启动并保持隐藏，可在底座点击「打开写字窗口」唤出")
	}
	return showFn, topmostFn, quitFn, runFn
}
