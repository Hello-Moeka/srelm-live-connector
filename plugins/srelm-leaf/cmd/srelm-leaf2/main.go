package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"srelm-leaf-v2/internal/bridge"
	"srelm-leaf-v2/internal/browser"
	"srelm-leaf-v2/internal/clipboard"
	"srelm-leaf-v2/internal/dedup"
	"srelm-leaf-v2/internal/ipc"
	"srelm-leaf-v2/internal/pace"
	"srelm-leaf-v2/internal/pluginconfig"
	"srelm-leaf-v2/internal/server"
	"srelm-leaf-v2/internal/storage"
)

const (
	pluginName    = "捡叶子模拟器"
	pluginVersion = "1.0.16"
)

var openBrowserFn = browser.OpenURL

type pluginStatus struct {
	mu            sync.Mutex
	events        int64
	clients       int
	pageConnected bool
	lastEvent     string
	discarded     int64
	browserPort   int
	browserToken  string
	paceState     pace.State
	lastAvgSpeed  string
	lastETA       string
}

func buildBrowserURL(port int, token string, debug bool) string {
	base := fmt.Sprintf("http://127.0.0.1:%d/", port)
	q := url.Values{}
	if debug {
		q.Set("debug", "1")
	}
	if token != "" {
		q.Set("token", token)
	}
	if len(q) == 0 {
		return base
	}
	return base + "?" + q.Encode()
}

func buildControlURL(port int, token string) string {
	base := fmt.Sprintf("http://127.0.0.1:%d/", port)
	q := url.Values{}
	q.Set("mode", "control")
	if token != "" {
		q.Set("token", token)
	}
	return base + "?" + q.Encode()
}

func (ps *pluginStatus) snapshot() map[string]any {
	now := time.Now()
	ps.mu.Lock()
	defer ps.mu.Unlock()
	snap := ps.paceState.Snapshot(now)
	ps.lastAvgSpeed = snap.AvgSpeedText
	ps.lastETA = snap.ETAText
	return map[string]any{
		"events":           ps.events,
		"clients":          ps.clients,
		"pageConnected":    fmt.Sprintf("%t", ps.pageConnected),
		"lastEvent":        ps.lastEvent,
		"discarded":        ps.discarded,
		"avgSpeed":         snap.AvgSpeedText,
		"eta":              snap.ETAText,
		"browserPort":      ps.browserPort,
		"browserSourceUrl": buildBrowserURL(ps.browserPort, ps.browserToken, false),
		"controlUrl":       buildControlURL(ps.browserPort, ps.browserToken),
	}
}

func (ps *pluginStatus) setPaceFromSave(raw json.RawMessage) bool {
	next := pace.ParseSaveState(raw)
	snap := next.Snapshot(time.Now())
	ps.mu.Lock()
	defer ps.mu.Unlock()
	changed := snap.AvgSpeedText != ps.lastAvgSpeed || snap.ETAText != ps.lastETA
	ps.paceState = next
	if changed {
		ps.lastAvgSpeed = snap.AvgSpeedText
		ps.lastETA = snap.ETAText
	}
	return changed
}

func (ps *pluginStatus) refreshPace() bool {
	now := time.Now()
	ps.mu.Lock()
	defer ps.mu.Unlock()
	snap := ps.paceState.Snapshot(now)
	changed := snap.AvgSpeedText != ps.lastAvgSpeed || snap.ETAText != ps.lastETA
	if changed {
		ps.lastAvgSpeed = snap.AvgSpeedText
		ps.lastETA = snap.ETAText
	}
	return changed
}

func (ps *pluginStatus) resetCounters() {
	ps.mu.Lock()
	ps.events = 0
	ps.discarded = 0
	ps.lastEvent = ""
	ps.paceState = pace.State{}
	ps.lastAvgSpeed = "--"
	ps.lastETA = "--"
	ps.mu.Unlock()
}

func (ps *pluginStatus) setBrowserPort(port int) {
	ps.mu.Lock()
	ps.browserPort = port
	ps.mu.Unlock()
}

type statusThrottler struct {
	mu       sync.Mutex
	interval time.Duration
	lastSent time.Time
	pending  bool
	stopped  bool
	timer    *time.Timer
	publish  func()
}

func newStatusThrottler(interval time.Duration, publish func()) *statusThrottler {
	return &statusThrottler{
		interval: interval,
		publish:  publish,
	}
}

func (t *statusThrottler) Trigger() {
	t.mu.Lock()
	if t.stopped {
		t.mu.Unlock()
		return
	}
	now := time.Now()
	elapsed := now.Sub(t.lastSent)
	if t.lastSent.IsZero() || elapsed >= t.interval {
		t.lastSent = now
		t.pending = false
		if t.timer != nil {
			t.timer.Stop()
			t.timer = nil
		}
		t.mu.Unlock()
		t.publish()
		return
	}
	t.pending = true
	if t.timer == nil {
		wait := t.interval - elapsed
		t.timer = time.AfterFunc(wait, func() {
			t.mu.Lock()
			t.timer = nil
			if t.stopped || !t.pending {
				t.mu.Unlock()
				return
			}
			t.pending = false
			t.lastSent = time.Now()
			t.mu.Unlock()
			t.publish()
		})
	}
	t.mu.Unlock()
}

func (t *statusThrottler) Stop() {
	t.mu.Lock()
	t.stopped = true
	t.pending = false
	if t.timer != nil {
		t.timer.Stop()
		t.timer = nil
	}
	t.mu.Unlock()
}

func (ps *pluginStatus) setClients(n int) {
	ps.mu.Lock()
	ps.clients = n
	ps.pageConnected = n > 0
	ps.mu.Unlock()
}

func (ps *pluginStatus) recordEvent(kind string) {
	ps.mu.Lock()
	ps.events++
	ps.lastEvent = kind
	ps.mu.Unlock()
}

func (ps *pluginStatus) recordDiscarded(reason string) {
	ps.mu.Lock()
	ps.discarded++
	ps.lastEvent = reason
	ps.mu.Unlock()
}

type commandPayload struct {
	Cmd string `json:"cmd"`
}

func main() {
	standalone := flag.Bool("standalone", false, "run standalone local browser server without Srelm stdio IPC")
	portFlag := flag.Int("port", 0, "override HTTP browser source port (1024-65535)")
	webDirFlag := flag.String("web-dir", "", "optional directory to serve static web files instead of embedded assets")
	dataDirFlag := flag.String("data-dir", "", "optional directory for persistent game state and custom drops in standalone mode")
	flag.Parse()

	if *standalone {
		port := pluginconfig.DefaultBrowserPort
		if *portFlag > 0 {
			valid, err := pluginconfig.ValidatePort(*portFlag)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			port = valid
		}
		if err := runStandalone(port, *webDirFlag, *dataDirFlag); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	if strings.TrimSpace(os.Getenv("SRELM_PLUGIN_DATA_DIR")) == "" {
		baseDir := "."
		if exe, err := os.Executable(); err == nil && strings.TrimSpace(exe) != "" {
			baseDir = filepath.Dir(exe)
		}
		_ = os.Setenv("SRELM_PLUGIN_DATA_DIR", filepath.Join(baseDir, ".srelm-leaf-data"))
	}
	if err := runPlugin(os.Stdin, os.Stdout, *portFlag, *webDirFlag); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runStandalone(port int, webDir, dataDir string) error {
	store, err := storage.New(dataDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: persistent storage disabled (%v)\n", err)
	}
	var accessToken string
	if dataDir != "" {
		tok, tokErr := pluginconfig.EnsureBrowserToken(dataDir)
		if tokErr != nil {
			fmt.Fprintf(os.Stderr, "warning: persist browserToken failed (%v)\n", tokErr)
		}
		accessToken = tok
	}
	srv, err := server.New(server.Options{
		Port:        port,
		Version:     pluginVersion,
		Mode:        "standalone",
		WebDir:      webDir,
		AccessToken: accessToken,
		Store:       store,
	})
	if err != nil {
		return err
	}
	if _, err := srv.Start(); err != nil {
		return err
	}
	actualPort := srv.ActualPort()
	tok := srv.AccessToken()
	fmt.Printf("我爱捡叶子 v%s 独立模式已启动:\n", pluginVersion)
	fmt.Printf("  游戏地址: %s\n", buildBrowserURL(actualPort, tok, false))
	fmt.Printf("  操控地址: %s\n", buildControlURL(actualPort, tok))
	fmt.Printf("  调试地址: %s\n", buildBrowserURL(actualPort, tok, true))

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	<-sigCh

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return srv.Close(ctx)
}

func newWarnLimiter(interval time.Duration, sink func(key, msg string) error) func(string, string) {
	var mu sync.Mutex
	last := map[string]time.Time{}
	suppressed := map[string]int{}
	return func(key, msg string) {
		mu.Lock()
		now := time.Now()
		prev, seen := last[key]
		if seen && now.Sub(prev) < interval {
			suppressed[key]++
			mu.Unlock()
			return
		}
		count := suppressed[key]
		suppressed[key] = 0
		last[key] = now
		mu.Unlock()
		if count > 0 {
			msg = fmt.Sprintf("%s（此前已折叠 %d 条同类日志）", msg, count)
		}
		if sink != nil {
			_ = sink(key, msg)
		}
	}
}

func runPlugin(stdin io.Reader, stdout io.Writer, portOverride int, webDir string) error {
	writer := ipc.NewWriter(stdout)
	warnLimited := newWarnLimiter(time.Second, func(id, msg string) error {
		return writer.Log(id, "warn", msg)
	})

	dataDir := os.Getenv("SRELM_PLUGIN_DATA_DIR")
	cfg, err := pluginconfig.Load(dataDir)
	if err != nil {
		_ = writer.Log("log-config", "warn", "加载插件配置失败，已使用默认端口："+err.Error())
		cfg = pluginconfig.Default()
	}
	if portOverride > 0 {
		if valid, verr := pluginconfig.ValidatePort(portOverride); verr == nil {
			cfg.BrowserPort = valid
		} else {
			_ = writer.Log("log-port-override", "warn", "命令行端口覆盖参数无效已忽略："+verr.Error())
		}
	}

	browserToken, tokErr := pluginconfig.EnsureBrowserToken(dataDir)
	if tokErr != nil {
		_ = writer.Log("log-token", "warn", "持久化浏览器源 Token 失败，已临时使用内存随机 Token："+tokErr.Error())
	}

	status := &pluginStatus{
		browserPort:  cfg.BrowserPort,
		browserToken: browserToken,
		lastAvgSpeed: "--",
		lastETA:      "--",
	}
	dedupWin := dedup.NewEventWindow(dedup.DefaultWindowTTL, dedup.DefaultMaxItems)
	store, storeErr := storage.New(dataDir)
	if storeErr != nil {
		_ = writer.Log("log-storage", "warn", storeErr.Error())
	} else if store != nil {
		if pruned, perr := store.PruneOrphanDrops(5 * time.Minute); perr != nil {
			_ = writer.Log("log-storage-gc", "warn", "清理孤儿掉落物图片失败："+perr.Error())
		} else if pruned > 0 {
			_ = writer.Log("log-storage-gc", "info", fmt.Sprintf("已清理 %d 个未引用的孤儿掉落物缓存文件", pruned))
		}
		if doc, hasState, loadErr := store.LoadState(); loadErr == nil && hasState && len(doc.Save) > 0 {
			status.setPaceFromSave(doc.Save)
		}
	}

	var srv *server.Server
	publishStatus := func(id string) {
		_ = writer.Action(id, status.snapshot())
	}

	paceStatusThrottler := newStatusThrottler(500*time.Millisecond, func() {
		publishStatus("status-pace")
	})
	defer paceStatusThrottler.Stop()

	srv, err = server.New(server.Options{
		Port:        cfg.BrowserPort,
		Version:     pluginVersion,
		Mode:        "plugin",
		WebDir:      webDir,
		AccessToken: browserToken,
		Store:       store,
		OnClientsChange: func(clients int) {
			status.setClients(clients)
			publishStatus("status-clients")
		},
		OnSaveChange: func(save json.RawMessage) {
			if status.setPaceFromSave(save) {
				paceStatusThrottler.Trigger()
			}
		},
		OnWarn: func(msg string) {
			warnLimited("log-server-warn", msg)
		},
	})
	if err != nil {
		_ = writer.Log("log-init", "error", err.Error())
		return err
	}
	if _, err := srv.Start(); err != nil {
		_ = writer.Log("log-listen", "error", err.Error())
		return err
	}
	activePort := srv.ActualPort()
	if activePort != cfg.BrowserPort {
		status.setBrowserPort(activePort)
		if portOverride == 0 {
			if saveErr := pluginconfig.SaveBrowserPort(dataDir, activePort); saveErr != nil {
				_ = writer.Log("log-port-fallback", "warn", fmt.Sprintf("浏览器源端口 %d 已占用，自动顺延至 %d（写入配置失败：%v）", cfg.BrowserPort, activePort, saveErr))
			} else {
				_ = writer.Log("log-port-fallback", "warn", fmt.Sprintf("浏览器源端口 %d 已占用，已自动顺延并保存为 %d", cfg.BrowserPort, activePort))
			}
		} else {
			_ = writer.Log("log-port-fallback", "warn", fmt.Sprintf("浏览器源端口 %d 已占用，自动顺延至 %d", cfg.BrowserPort, activePort))
		}
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
		defer cancel()
		_ = srv.Close(ctx)
	}()

	eventStatusThrottler := newStatusThrottler(200*time.Millisecond, func() {
		publishStatus("status-event")
	})
	defer eventStatusThrottler.Stop()

	if err := writer.Ready("r1", pluginName, pluginVersion); err != nil {
		return err
	}
	publishStatus("status-init")

	paceStopCh := make(chan struct{})
	var paceStopOnce sync.Once
	stopPaceLoop := func() {
		paceStopOnce.Do(func() {
			close(paceStopCh)
		})
	}
	defer stopPaceLoop()
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-paceStopCh:
				return
			case <-ticker.C:
				if status.refreshPace() {
					paceStatusThrottler.Trigger()
				}
			}
		}
	}()

	// Fast-path ping handling: read loop answers pong directly so slow commands
	// or event bursts never stall base heartbeat probes. Commands and events use
	// separate queues with command priority so event floods cannot drop commands.
	commandCh := make(chan ipc.Message, 64)
	eventCh := make(chan ipc.Message, 256)
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		dispatch := func(msg ipc.Message) {
			switch msg.Type {
			case "event":
				if handlePluginEvent(msg.Payload, dedupWin, srv, status, warnLimited) {
					eventStatusThrottler.Trigger()
				}
			case "command":
				handlePluginCommand(msg.ID, msg.Payload, activePort, browserToken, dataDir, srv, dedupWin, status, writer)
			}
		}
		cmdQ := commandCh
		evQ := eventCh
		for cmdQ != nil || evQ != nil {
			if cmdQ != nil {
				select {
				case msg, ok := <-cmdQ:
					if !ok {
						cmdQ = nil
						continue
					}
					dispatch(msg)
					continue
				default:
				}
			}
			select {
			case msg, ok := <-cmdQ:
				if !ok {
					cmdQ = nil
					continue
				}
				dispatch(msg)
			case msg, ok := <-evQ:
				if !ok {
					evQ = nil
					continue
				}
				dispatch(msg)
			}
		}
	}()

	errStop := fmt.Errorf("shutdown")
	scanErr := ipc.ScanLinesRecovering(stdin, func(msg ipc.Message) error {
		switch msg.Type {
		case "ping":
			return writer.Pong(msg.ID)
		case "shutdown":
			stopPaceLoop()
			paceStatusThrottler.Stop()
			eventStatusThrottler.Stop()
			srv.FlushPendingEvents()
			return errStop
		case "hello":
			return nil
		case "command":
			select {
			case commandCh <- msg:
			default:
				warnLimited("log-command-queue-full", "命令队列已满，已丢弃命令："+msg.ID)
				_ = writer.Action(msg.ID, map[string]any{"ok": false, "error": "命令队列已满"})
			}
			return nil
		case "event":
			select {
			case eventCh <- msg:
			default:
				warnLimited("log-event-queue-full", "事件队列已满，已丢弃事件："+msg.ID)
			}
			return nil
		default:
			return nil
		}
	}, func(_ []byte, badErr error) {
		warnLimited("log-badline", badErr.Error())
	})
	close(commandCh)
	close(eventCh)
	select {
	case <-workerDone:
	case <-time.After(500 * time.Millisecond):
	}

	if scanErr == errStop {
		return nil
	}
	return scanErr
}

func handlePluginEvent(
	raw json.RawMessage,
	dedupWin *dedup.EventWindow,
	srv *server.Server,
	status *pluginStatus,
	warnLimited func(string, string),
) bool {
	kind, leaf, err := bridge.ParseAndMap(raw)
	if err != nil {
		status.recordDiscarded("invalid")
		warnLimited("log-ev-invalid", err.Error())
		return true
	}
	// 仅付费礼物、醒目留言 (SC) 与大航海会产出 leaf；点赞/弹幕/系统/免费礼物直接忽略，不计入事件。
	if leaf == nil {
		return false
	}
	if !dedupWin.MarkIfNew(leaf.ID) {
		status.recordDiscarded("duplicate")
		return true
	}
	srv.BroadcastLeafEvent(*leaf)
	status.recordEvent(kind)
	return true
}

func handlePluginCommand(
	reqID string,
	raw json.RawMessage,
	activePort int,
	browserToken string,
	dataDir string,
	srv *server.Server,
	dedupWin *dedup.EventWindow,
	status *pluginStatus,
	writer *ipc.Writer,
) {
	var cmd commandPayload
	if err := json.Unmarshal(raw, &cmd); err != nil {
		_ = writer.Action(reqID, map[string]any{"ok": false, "error": "invalid command payload"})
		return
	}

	switch cmd.Cmd {
	case "reload-config":
		newCfg, err := pluginconfig.Load(dataDir)
		if err != nil {
			_ = writer.Log("log-reload-config", "warn", "重载插件配置失败："+err.Error())
			_ = writer.Action(reqID, map[string]any{"applied": false, "error": err.Error()})
			return
		}
		if newCfg.BrowserToken == "" && browserToken != "" {
			if saveErr := pluginconfig.SaveBrowserToken(dataDir, browserToken); saveErr != nil {
				_ = writer.Log("log-reload-config-token", "warn", "回写缺失的 browserToken 失败："+saveErr.Error())
			}
		}
		restartRequired := newCfg.BrowserPort != activePort
		_ = writer.Action(reqID, map[string]any{
			"applied":          true,
			"browserPort":      newCfg.BrowserPort,
			"restartRequired":  restartRequired,
			"browserSourceUrl": buildBrowserURL(activePort, browserToken, false),
		})
	case "open-browser":
		targetURL := buildControlURL(activePort, browserToken)
		if err := openBrowserFn(targetURL); err != nil {
			_ = writer.Action(reqID, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		_ = writer.Action(reqID, map[string]any{"ok": true, "url": targetURL})
	case "copy-obs-url":
		targetURL := buildBrowserURL(activePort, browserToken, false)
		if err := clipboard.WriteText(targetURL); err != nil {
			_ = writer.Action(reqID, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		_ = writer.Action(reqID, map[string]any{"ok": true, "url": targetURL})
	case "copy-debug-url":
		targetURL := buildBrowserURL(activePort, browserToken, true)
		if err := clipboard.WriteText(targetURL); err != nil {
			_ = writer.Action(reqID, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		_ = writer.Action(reqID, map[string]any{"ok": true, "url": targetURL})
	case "reset-all-data":
		if _, err := srv.ResetAllData(); err != nil {
			_ = writer.Log("log-reset-all", "error", "重置所有数据失败："+err.Error())
			_ = writer.Action(reqID, map[string]any{"ok": false, "error": "重置数据失败：" + err.Error()})
			return
		}
		if dedupWin != nil {
			dedupWin.Reset()
		}
		status.resetCounters()
		_ = writer.Log("log-reset-all", "info", "已重置所有游戏数据、设置与自定义掉落资源（已保留端口与访问链接）")
		snap := status.snapshot()
		snap["ok"] = true
		_ = writer.Action(reqID, snap)
	default:
		res := status.snapshot()
		res["ignored"] = true
		_ = writer.Action(reqID, res)
	}
}
