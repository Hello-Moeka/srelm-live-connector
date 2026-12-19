package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"srelm-bomb/internal/clipboard"
	"srelm-bomb/internal/coordinator"
	"srelm-bomb/internal/game"
	"srelm-bomb/internal/ipc"
	"srelm-bomb/internal/multiplayer"
	"srelm-bomb/internal/pluginconfig"
	"srelm-bomb/internal/server"
)

const (
	pluginName    = "数字炸弹"
	pluginVersion = "1.0.1"
)

func buildURL(port int, token, route, layout string) string {
	base := fmt.Sprintf("http://127.0.0.1:%d%s", port, route)
	q := url.Values{}
	if layout != "" {
		q.Set("layout", layout)
	}
	if token != "" {
		q.Set("token", token)
	}
	if len(q) == 0 {
		return base
	}
	return base + "?" + q.Encode()
}

func buildInviteURL(serverURL, roomCode string) string {
	code := strings.ToUpper(strings.TrimSpace(roomCode))
	if code == "" {
		return ""
	}
	webBase := multiplayer.PublicWebURL(serverURL)
	if webBase == "" {
		webBase = "https://bomb.app.srelm.cn"
	}
	return webBase + "/?room=" + url.QueryEscape(code)
}

func openBrowserURL(target string) error {
	u, err := url.Parse(strings.TrimSpace(target))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("不支持的链接协议")
	}
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", u.String()).Start()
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
	return &statusThrottler{interval: interval, publish: publish}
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

type commandPayload struct {
	Cmd string `json:"cmd"`
}

func main() {
	// Keep the original stdout exclusively for stdio JSON Lines IPC.
	protoOut := os.Stdout
	os.Stdout = os.Stderr

	standalone := flag.Bool("standalone", false, "run standalone local web server without Srelm stdio IPC")
	portFlag := flag.Int("port", 0, "override HTTP browser source port (1024-65535)")
	webDirFlag := flag.String("web-dir", "", "optional directory to serve static web files")
	dataDirFlag := flag.String("data-dir", "", "optional writable data directory")
	flag.Parse()

	dataDir := strings.TrimSpace(*dataDirFlag)
	if dataDir == "" {
		dataDir = strings.TrimSpace(os.Getenv("SRELM_PLUGIN_DATA_DIR"))
	}
	if dataDir == "" {
		baseDir := "."
		if exe, err := os.Executable(); err == nil && strings.TrimSpace(exe) != "" {
			baseDir = filepath.Dir(exe)
		}
		dataDir = filepath.Join(baseDir, ".srelm-bomb-data")
	}

	if *standalone {
		if err := runStandalone(dataDir, *portFlag, *webDirFlag, protoOut); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	if err := runPlugin(os.Stdin, protoOut, dataDir, *portFlag, *webDirFlag); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runStandalone(dataDir string, portOverride int, webDir string, infoOut io.Writer) error {
	cfg, err := pluginconfig.Load(dataDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: load config: %v\n", err)
		cfg = pluginconfig.Default()
	}
	if portOverride > 0 {
		if valid, verr := pluginconfig.ValidatePort(portOverride); verr == nil {
			cfg.BrowserPort = valid
		}
	}
	token, tokErr := pluginconfig.EnsureBrowserToken(dataDir)
	if tokErr != nil {
		fmt.Fprintf(os.Stderr, "warning: persist browserToken: %v\n", tokErr)
	}
	settings, sErr := game.LoadSettings(dataDir)
	if sErr != nil {
		fmt.Fprintf(os.Stderr, "warning: load settings: %v\n", sErr)
		settings = game.DefaultSettings()
	}

	coord := coordinator.New(dataDir, cfg, settings, func(msg string) {
		fmt.Fprintln(os.Stderr, msg)
	})
	defer coord.Close()

	srv, err := server.New(server.Options{
		Port:                cfg.BrowserPort,
		Version:             pluginVersion,
		Mode:                "standalone",
		WebDir:              webDir,
		AccessToken:         token,
		EnableDebugEndpoint: true,
		GetSnapshot:         coord.Snapshot,
		OnAction:            coord.Dispatch,
		OnDebugDanmu:        coord.HandleDirectDanmu,
		OnWarn: func(msg string) {
			fmt.Fprintln(os.Stderr, msg)
		},
	})
	if err != nil {
		return err
	}
	if _, err := srv.Start(); err != nil {
		return err
	}
	activePort := srv.ActualPort()
	if activePort != cfg.BrowserPort && portOverride == 0 {
		_ = pluginconfig.SaveBrowserPort(dataDir, activePort)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
		defer cancel()
		_ = srv.Close(ctx)
	}()

	coord.Subscribe(func(snap game.StateSnapshot) {
		srv.BroadcastState(snap)
	})

	fmt.Fprintf(infoOut, "数字炸弹 v%s 独立网页模式已启动:\n", pluginVersion)
	fmt.Fprintf(infoOut, "  OBS 浏览器源: %s\n", buildURL(activePort, token, "/overlay", ""))
	fmt.Fprintf(infoOut, "  网页控制台:   %s\n", buildURL(activePort, token, "/control", ""))

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	<-sigCh
	return nil
}

func runPlugin(stdin io.Reader, stdout io.Writer, dataDir string, portOverride int, webDir string) error {
	writer := ipc.NewWriter(stdout)
	logWarn := func(id, msg string) {
		_ = writer.Log(id, "warn", msg)
	}

	cfg, err := pluginconfig.Load(dataDir)
	if err != nil {
		logWarn("log-config", "加载插件配置失败，已使用默认值："+err.Error())
		cfg = pluginconfig.Default()
	}
	if portOverride > 0 {
		if valid, verr := pluginconfig.ValidatePort(portOverride); verr == nil {
			cfg.BrowserPort = valid
		} else {
			logWarn("log-port-override", "端口覆盖参数无效已忽略："+verr.Error())
		}
	}

	browserToken, tokErr := pluginconfig.EnsureBrowserToken(dataDir)
	if tokErr != nil {
		logWarn("log-token", "持久化浏览器源令牌失败："+tokErr.Error())
	}

	settings, sErr := game.LoadSettings(dataDir)
	if sErr != nil {
		logWarn("log-settings", "加载玩法设置失败，已使用默认值："+sErr.Error())
		settings = game.DefaultSettings()
	}

	coord := coordinator.New(dataDir, cfg, settings, func(msg string) {
		logWarn("log-engine", msg)
	})
	defer coord.Close()

	var obsClientsMu sync.Mutex
	obsClients := 0
	var activePort int

	buildStatus := func() map[string]any {
		st := coord.StatusFields()
		obsClientsMu.Lock()
		st["obsClients"] = obsClients
		obsClientsMu.Unlock()
		st["browserPort"] = activePort
		st["browserSourceUrl"] = buildURL(activePort, browserToken, "/overlay", "")
		st["controlUrl"] = buildURL(activePort, browserToken, "/control", "")
		snap := coord.Snapshot()
		inviteURL := ""
		if snap.Multiplayer.Active && snap.Multiplayer.RoomCode != "" {
			srvURL := snap.Multiplayer.ServerURL
			if srvURL == "" {
				srvURL = coord.DefaultServerURL()
			}
			inviteURL = buildInviteURL(srvURL, snap.Multiplayer.RoomCode)
		}
		st["inviteUrl"] = inviteURL
		return st
	}

	throttler := newStatusThrottler(200*time.Millisecond, func() {
		_ = writer.Action("status-update", buildStatus())
	})
	defer throttler.Stop()

	srv, err := server.New(server.Options{
		Port:        cfg.BrowserPort,
		Version:     pluginVersion,
		Mode:        "plugin",
		WebDir:      webDir,
		AccessToken: browserToken,
		GetSnapshot: coord.Snapshot,
		OnAction:    coord.Dispatch,
		OnClientsChange: func(n int) {
			obsClientsMu.Lock()
			obsClients = n
			obsClientsMu.Unlock()
			throttler.Trigger()
		},
		OnWarn: func(msg string) {
			logWarn("log-server", msg)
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
	activePort = srv.ActualPort()
	if activePort != cfg.BrowserPort && portOverride == 0 {
		if saveErr := pluginconfig.SaveBrowserPort(dataDir, activePort); saveErr != nil {
			logWarn("log-port-fallback", fmt.Sprintf("端口 %d 已占用，顺延至 %d（写回配置失败：%v）", cfg.BrowserPort, activePort, saveErr))
		} else {
			logWarn("log-port-fallback", fmt.Sprintf("端口 %d 已占用，已自动顺延并保存为 %d", cfg.BrowserPort, activePort))
		}
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
		defer cancel()
		_ = srv.Close(ctx)
	}()

	coord.Subscribe(func(snap game.StateSnapshot) {
		srv.BroadcastState(snap)
		throttler.Trigger()
	})

	if err := writer.Ready("r1", pluginName, pluginVersion); err != nil {
		return err
	}
	_ = writer.Action("status-init", buildStatus())

	commandCh := make(chan ipc.Message, 64)
	eventCh := make(chan ipc.Message, 256)
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		dispatch := func(msg ipc.Message) {
			switch msg.Type {
			case "event":
				if handled, _ := coord.HandleBaseEvent(msg.Payload); handled {
					throttler.Trigger()
				}
			case "command":
				handleCommand(msg.ID, msg.Payload, dataDir, activePort, browserToken, coord, writer, buildStatus, throttler)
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
			throttler.Stop()
			coord.Flush()
			return errStop
		case "hello":
			return nil
		case "command":
			select {
			case commandCh <- msg:
			default:
				logWarn("log-cmd-full", "命令队列已满，已丢弃："+msg.ID)
				_ = writer.Action(msg.ID, map[string]any{"ok": false, "error": "命令队列已满"})
			}
			return nil
		case "event":
			select {
			case eventCh <- msg:
			default:
				logWarn("log-ev-full", "事件队列已满，已丢弃："+msg.ID)
			}
			return nil
		default:
			return nil
		}
	}, func(_ []byte, badErr error) {
		logWarn("log-badline", badErr.Error())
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

func handleCommand(
	reqID string,
	raw json.RawMessage,
	dataDir string,
	activePort int,
	browserToken string,
	coord *coordinator.Coordinator,
	writer *ipc.Writer,
	buildStatus func() map[string]any,
	throttler *statusThrottler,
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
			_ = writer.Log("log-reload-config", "warn", "重载配置失败："+err.Error())
			_ = writer.Action(reqID, map[string]any{"applied": false, "error": err.Error()})
			return
		}
		if newCfg.BrowserToken == "" && browserToken != "" {
			_ = pluginconfig.SaveBrowserToken(dataDir, browserToken)
		}
		coord.ApplyConfig(newCfg)
		st := buildStatus()
		st["applied"] = true
		st["restartRequired"] = newCfg.BrowserPort != activePort
		_ = writer.Action(reqID, st)

	case "open-control":
		target := buildURL(activePort, browserToken, "/control", "")
		if err := openBrowserURL(target); err != nil {
			_ = writer.Action(reqID, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		_ = writer.Action(reqID, map[string]any{"ok": true, "url": target})

	case "open-cloud-web":
		webBase := multiplayer.PublicWebURL(coord.DefaultServerURL())
		if webBase == "" {
			webBase = "https://bomb.app.srelm.cn"
		}
		snap := coord.Snapshot()
		if snap.Multiplayer.Active && snap.Multiplayer.RoomCode != "" {
			webBase = buildInviteURL(coord.DefaultServerURL(), snap.Multiplayer.RoomCode)
		}
		if err := openBrowserURL(webBase); err != nil {
			_ = writer.Action(reqID, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		_ = writer.Action(reqID, map[string]any{"ok": true, "url": webBase})

	case "copy-obs-url":
		target := buildURL(activePort, browserToken, "/overlay", "")
		if err := clipboard.WriteText(target); err != nil {
			_ = writer.Action(reqID, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		_ = writer.Action(reqID, map[string]any{"ok": true, "url": target})

	case "copy-control-url":
		target := buildURL(activePort, browserToken, "/control", "")
		if err := clipboard.WriteText(target); err != nil {
			_ = writer.Action(reqID, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		_ = writer.Action(reqID, map[string]any{"ok": true, "url": target})

	case "copy-invite-url":
		snap := coord.Snapshot()
		if !snap.Multiplayer.Active || snap.Multiplayer.RoomCode == "" {
			_ = writer.Action(reqID, map[string]any{"ok": false, "error": "当前未创建或加入联机房间，请先在网页控制台创建房间"})
			return
		}
		invite := buildInviteURL(snap.Multiplayer.ServerURL, snap.Multiplayer.RoomCode)
		if err := clipboard.WriteText(invite); err != nil {
			_ = writer.Action(reqID, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		_ = writer.Action(reqID, map[string]any{"ok": true, "url": invite})

	case "start-signup":
		if _, err := coord.Dispatch("start_signup", nil); err != nil {
			_ = writer.Action(reqID, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		throttler.Trigger()
		_ = writer.Action(reqID, buildStatus())

	case "stop-signup":
		if _, err := coord.Dispatch("stop_signup", nil); err != nil {
			_ = writer.Action(reqID, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		throttler.Trigger()
		_ = writer.Action(reqID, buildStatus())

	case "start-game":
		if _, err := coord.Dispatch("start_game", nil); err != nil {
			_ = writer.Action(reqID, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		throttler.Trigger()
		_ = writer.Action(reqID, buildStatus())

	case "reset-game":
		if _, err := coord.Dispatch("reset_game", json.RawMessage(`{"clearViewers":true}`)); err != nil {
			_ = writer.Action(reqID, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		throttler.Trigger()
		_ = writer.Action(reqID, buildStatus())

	default:
		st := buildStatus()
		st["ignored"] = true
		_ = writer.Action(reqID, st)
	}
}
