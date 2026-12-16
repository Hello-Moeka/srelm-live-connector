package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

func runHeadlessWindow(mgr *CopybookManager) (showFn func(), topmostFn func(bool), quitFn func(), runFn func() error) {
	stopCh := make(chan struct{})
	var once sync.Once
	showFn = func() {
		mgr.SetWindowVisible(true)
	}
	topmostFn = func(on bool) {}
	quitFn = func() {
		once.Do(func() { close(stopCh) })
	}
	runFn = func() error {
		<-stopCh
		return nil
	}
	return showFn, topmostFn, quitFn, runFn
}

func main() {
	// Capture real stdout exclusively for stdio JSON Lines protocol;
	// redirect os.Stdout to os.Stderr so third-party libs/WebView2 can never corrupt IPC.
	ipcOut := os.Stdout
	os.Stdout = os.Stderr

	var (
		standalone = flag.Bool("standalone", false, "run standalone without parent stdin/stdout IPC")
		headless   = flag.Bool("headless", false, "run without opening desktop WebView2 window")
		portFlag   = flag.Int("port", 0, "override HTTP/OBS port")
		dataDirFlg = flag.String("data-dir", "", "override runtime data directory")
	)
	flag.Parse()

	dataDir := *dataDirFlg
	if dataDir == "" {
		dataDir = os.Getenv("SRELM_PLUGIN_DATA_DIR")
	}
	if dataDir == "" {
		if exe, err := os.Executable(); err == nil {
			dataDir = filepath.Join(filepath.Dir(exe), "local-data")
		} else {
			dataDir = filepath.Join(".", "local-data")
		}
	}
	_ = os.MkdirAll(dataDir, 0o755)

	cfg, cfgWarnings := loadPluginConfig(dataDir)
	if *portFlag >= minBrowserPort && *portFlag <= maxBrowserPort {
		cfg.BrowserPort = *portFlag
	}

	var writer *IPCWriter
	if !*standalone {
		writer = NewIPCWriter(ipcOut)
	}
	logFn := func(level, msg string) {
		if writer != nil {
			writer.SendLog(level, msg)
		} else {
			fmt.Fprintf(os.Stderr, "[%s] %s\n", level, msg)
		}
	}

	catalog := DefaultStrokeCatalog()
	mgr, stateWarnings := NewCopybookManager(dataDir, catalog, isDesktopBuild() && !*headless)

	srv, err := startCopybookServer(cfg.BrowserPort, dataDir, mgr, catalog, logFn)
	if err != nil {
		logFn("error", fmt.Sprintf("启动本地 HTTP/WS 服务失败: %v", err))
		os.Exit(1)
	}

	var statusThrottle *StatusThrottle
	if writer != nil {
		statusThrottle = NewStatusThrottle(writer, mgr.StatusPayload)
	}

	startHidden := !cfg.AutoOpenWindow
	if *headless {
		startHidden = true
	}
	showWin, setTopmost, quitWin, runWin := runDesktopApp(dataDir, startHidden, mgr, srv, *headless, logFn)

	mgr.SetCallbacks(
		func(msgType string, payload any) {
			srv.Broadcast(msgType, payload)
		},
		func() {
			if statusThrottle != nil {
				statusThrottle.Trigger()
			}
		},
		func(on bool) {
			if setTopmost != nil {
				setTopmost(on)
			}
		},
		logFn,
	)
	mgr.SetRuntimeMeta(srv.BrowserURL(), !startHidden)

	var shutdownOnce sync.Once
	shutdownFn := func() {
		shutdownOnce.Do(func() {
			// Hard safety timer inside 2s parent grace window
			time.AfterFunc(1500*time.Millisecond, func() {
				os.Exit(0)
			})
			_ = mgr.SaveNow()
			ctx, cancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
			_ = srv.Shutdown(ctx)
			cancel()
			if statusThrottle != nil {
				statusThrottle.Stop()
			}
			if quitWin != nil {
				quitWin()
			}
		})
	}

	if *standalone {
		sigCh := make(chan os.Signal, 2)
		signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
		go func() {
			<-sigCh
			shutdownFn()
		}()
		fmt.Fprintf(os.Stderr, "鼠标写字帖 standalone 运行中: GUI/OBS -> %s\n", srv.httpBase)
	} else {
		// Start stdin protocol loop before ready or blocking UI
		go RunProtocolLoop(os.Stdin, ProtocolLoopCallbacks{
			Manager: mgr,
			Writer:  writer,
			Status:  statusThrottle,
			OnReloadConfig: func() {
				nextCfg, warnings := loadPluginConfig(dataDir)
				for _, w := range warnings {
					logFn("warn", w)
				}
				logFn("info", fmt.Sprintf("配置已重载（port=%d, autoOpenWindow=%v）", nextCfg.BrowserPort, nextCfg.AutoOpenWindow))
			},
			OnOpenWindow: func() {
				if showWin != nil {
					showWin()
				}
			},
			OnToggleTopmost: func() bool {
				return mgr.ToggleAlwaysOnTop()
			},
			OnShutdownSignal: shutdownFn,
		})

		if err := writer.SendReady(); err != nil {
			fmt.Fprintf(os.Stderr, "send ready failed: %v\n", err)
			os.Exit(1)
		}
		for _, w := range cfgWarnings {
			logFn("warn", w)
		}
		for _, w := range stateWarnings {
			logFn("warn", w)
		}
		if statusThrottle != nil {
			statusThrottle.FlushNow()
		}
	}

	if err := runWin(); err != nil {
		logFn("error", fmt.Sprintf("桌面窗口运行退出: %v", err))
	}
	shutdownFn()
}
