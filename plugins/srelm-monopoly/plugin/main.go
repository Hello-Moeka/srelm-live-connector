package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	pluginName    = "srelm-monopoly"
	pluginVersion = "1.0.6"
)

type pluginConfig struct {
	BrowserPort     string `json:"browserPort"`
	AutoOpenControl *bool  `json:"autoOpenControl,omitempty"`
}

func defaultPluginConfig() pluginConfig {
	autoOpen := true
	return pluginConfig{
		BrowserPort:     "17890",
		AutoOpenControl: &autoOpen,
	}
}

func (c pluginConfig) shouldAutoOpen() bool {
	if c.AutoOpenControl == nil {
		return true
	}
	return *c.AutoOpenControl
}

func (c pluginConfig) parsedPort() int {
	p, err := strconv.Atoi(strings.TrimSpace(c.BrowserPort))
	if err != nil || p < 1024 || p > 65535 {
		return 17890
	}
	return p
}

func (c pluginConfig) parsedPortWithWarn(logFn func(level, msg string)) int {
	raw := strings.TrimSpace(c.BrowserPort)
	p, err := strconv.Atoi(raw)
	if err != nil || p < 1024 || p > 65535 {
		if raw != "" && logFn != nil {
			logFn("warn", fmt.Sprintf("配置的浏览器源端口 %q 无效（需在 1024~65535 之间），已回退使用默认端口 17890", raw))
		}
		return 17890
	}
	return p
}

func loadPluginConfig(path string) pluginConfig {
	cfg := defaultPluginConfig()
	raw, err := os.ReadFile(path)
	if err != nil {
		return cfg
	}
	var parsed pluginConfig
	if json.Unmarshal(raw, &parsed) != nil {
		return cfg
	}
	if strings.TrimSpace(parsed.BrowserPort) != "" {
		cfg.BrowserPort = strings.TrimSpace(parsed.BrowserPort)
	}
	if parsed.AutoOpenControl != nil {
		cfg.AutoOpenControl = parsed.AutoOpenControl
	}
	return cfg
}

// savePluginBrowserPort 将自动顺延后的可用端口原子写回 config.json，保留其它字段。
// 若原配置文件已损坏，拒绝覆盖以保护用户原文件。
func savePluginBrowserPort(path string, port int) error {
	if port < 1024 || port > 65535 {
		return fmt.Errorf("browserPort %d 超出 1024~65535 范围", port)
	}
	if strings.TrimSpace(path) == "" {
		return nil
	}
	values := make(map[string]any)
	raw, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return err
		}
		values["autoOpenControl"] = true
	} else {
		trimmed := strings.TrimSpace(strings.TrimPrefix(string(raw), "\xef\xbb\xbf"))
		if trimmed != "" {
			if uerr := json.Unmarshal([]byte(trimmed), &values); uerr != nil {
				return uerr
			}
			if values == nil {
				return errors.New("config.json root must be object")
			}
		}
	}
	values["browserPort"] = strconv.Itoa(port)
	encoded, err := json.MarshalIndent(values, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, append(encoded, '\n'), 0600)
}

func openBrowserURL(targetURL string) {
	if strings.TrimSpace(targetURL) == "" {
		return
	}
	if os.Getenv("MONOPOLY_NO_BROWSER") == "1" {
		return
	}
	if runtime.GOOS == "windows" {
		cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", targetURL)
		configureHiddenCmd(cmd)
		_ = cmd.Start()
		return
	}
	_ = exec.Command("xdg-open", targetURL).Start()
}

type runtimeMetrics struct {
	mu          sync.Mutex
	eventsCount uint64
	lastEvent   string
	actualPort  int
}

func (m *runtimeMetrics) RecordEvent(kind string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.eventsCount++
	m.lastEvent = kind
}

func (m *runtimeMetrics) StatusPayload(store *stateStore, hub *sseHub) map[string]any {
	tiles, players, totalRolls := store.StatsSnapshot()
	clients := hub.ClientCount()
	m.mu.Lock()
	eventsCount := m.eventsCount
	lastEvent := m.lastEvent
	port := m.actualPort
	m.mu.Unlock()

	if lastEvent == "" {
		lastEvent = "-"
	}
	controlURL := fmt.Sprintf("http://127.0.0.1:%d/", port)
	overlayURL := fmt.Sprintf("http://127.0.0.1:%d/?mode=overlay", port)

	return map[string]any{
		"controlUrl":       controlURL,
		"browserSourceUrl": overlayURL,
		"browserPort":      strconv.Itoa(port),
		"tiles":            tiles,
		"players":          players,
		"totalRollsLeft":   totalRolls,
		"clients":          clients,
		"events":           eventsCount,
		"lastEvent":        lastEvent,
	}
}

func main() {
	dataDir := strings.TrimSpace(os.Getenv("SRELM_PLUGIN_DATA_DIR"))
	if dataDir == "" {
		dataDir = filepath.Join(".", "plugin-data")
	}
	_ = os.MkdirAll(dataDir, 0700)

	configPath := filepath.Join(dataDir, "config.json")
	cfg := loadPluginConfig(configPath)

	store := newStateStoreWithLogger(dataDir, emitLog)
	defer func() {
		if err := store.Flush(); err != nil {
			emitLog("warn", "保存已见事件去重状态失败: "+err.Error())
		}
	}()
	metrics := &runtimeMetrics{}

	var srvRef *monopolyServer
	pushStatus := func(msgID string) {
		if srvRef == nil {
			return
		}
		_ = emitAction(msgID, metrics.StatusPayload(store, srvRef.hub))
	}

	srvRef = newMonopolyServer(dataDir, store, func() {
		pushStatus("")
	})

	desiredPort := cfg.parsedPortWithWarn(emitLog)
	listener, actualPort, err := srvRef.Listen(desiredPort)
	if err != nil {
		emitLog("error", "大富翁本地服务启动失败: "+err.Error())
		os.Exit(1)
	}
	metrics.actualPort = actualPort
	if actualPort != desiredPort {
		if saveErr := savePluginBrowserPort(configPath, actualPort); saveErr != nil {
			emitLog("warn", fmt.Sprintf("浏览器源端口 %d 已占用，自动改用 %d（保存配置失败: %v）", desiredPort, actualPort, saveErr))
		} else {
			emitLog("warn", fmt.Sprintf("浏览器源端口 %d 已占用，已自动顺延并保存为 %d", desiredPort, actualPort))
		}
	}

	httpServer := &http.Server{
		Handler:           srvRef.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	var closing atomic.Bool
	go func() {
		if err := httpServer.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) && !closing.Load() {
			emitLog("error", "HTTP 服务异常: "+err.Error())
		}
	}()

	flushStop := make(chan struct{})
	flushTicker := time.NewTicker(30 * time.Second)
	go func() {
		defer flushTicker.Stop()
		for {
			select {
			case <-flushTicker.C:
				if err := store.Flush(); err != nil {
					emitLog("warn", "定时保存已见事件去重状态失败: "+err.Error())
				}
			case <-flushStop:
				return
			}
		}
	}()

	var shutdownOnce sync.Once
	gracefulShutdown := func() {
		shutdownOnce.Do(func() {
			closing.Store(true)
			close(flushStop)
			if err := store.Flush(); err != nil {
				emitLog("warn", "退出保存去重状态失败: "+err.Error())
			}
			srvRef.hub.CloseAll()
			ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
			_ = httpServer.Shutdown(ctx)
			cancel()
		})
	}

	if err := emitReady(pluginName, pluginVersion); err != nil {
		os.Exit(1)
	}
	pushStatus("")
	emitLog("info", fmt.Sprintf("直播活动大富翁已就绪: http://127.0.0.1:%d/", actualPort))

	if cfg.shouldAutoOpen() {
		openBrowserURL(fmt.Sprintf("http://127.0.0.1:%d/", actualPort))
	}

	_ = scanIPCLines(os.Stdin, func(msg ipcMessage) error {
		switch msg.Type {
		case "hello":
			return nil
		case "ping":
			return emitStdout(ipcMessage{Type: "pong", ID: msg.ID})
		case "event":
			var ev pluginEvent
			if err := json.Unmarshal(msg.Payload, &ev); err != nil {
				emitLog("warn", "收到无效事件包: "+err.Error())
				return nil
			}
			if err := validatePluginEvent(ev); err != nil {
				emitLog("warn", "收到不合法事件包: "+err.Error())
				return nil
			}
			if !store.AcceptEvent(ev.ID) {
				return nil
			}
			metrics.RecordEvent(ev.Kind)
			switch ev.Kind {
			case "gift":
				if ev.User != nil {
					giftName, _ := ev.Data["giftName"].(string)
					blindGiftName, _ := ev.Data["blindGiftName"].(string)
					qty, qerr := parseGiftQuantity(ev.Data)
					if qerr != nil {
						emitLog("warn", "礼物数量无效: "+qerr.Error())
						return nil
					}
					nextState, changed, _, err := store.ApplyGiftEvent(
						ev.User.UID,
						ev.User.Uname,
						ev.User.Face,
						giftName,
						blindGiftName,
						qty,
					)
					if err != nil {
						emitLog("warn", "处理礼物事件失败: "+err.Error())
					} else if changed {
						srvRef.BroadcastStateSync("srelm-base", nextState)
					}
				}
				pushStatus(msg.ID)
			case "danmu":
				if ev.User != nil {
					nextState, changed, err := store.RefreshPlayerIdentity(ev.User.UID, ev.User.Uname, ev.User.Face)
					if err == nil && changed {
						srvRef.BroadcastStateSync("srelm-base", nextState)
						pushStatus(msg.ID)
					}
				}
			}
		case "command":
			var cmd pluginCommand
			if err := json.Unmarshal(msg.Payload, &cmd); err != nil {
				emitLog("warn", "收到无效命令: "+err.Error())
				return nil
			}
			switch cmd.Cmd {
			case "open-control-gui":
				controlURL := fmt.Sprintf("http://127.0.0.1:%d/", actualPort)
				openBrowserURL(controlURL)
				emitLog("info", "已打开主播控制台: "+controlURL)
			case "reset-game":
				nextState, err := store.ResetProgress()
				if err != nil {
					emitLog("error", "重置对局失败: "+err.Error())
				} else {
					srvRef.BroadcastStateSync("srelm-base", nextState)
					emitLog("info", "已清空玩家位置与剩余次数")
				}
			case "reload-config":
				nextCfg := loadPluginConfig(configPath)
				if nextCfg.parsedPortWithWarn(emitLog) != actualPort {
					emitLog("warn", "浏览器源端口已修改，重启插件后生效")
					_ = emitAction(msg.ID, map[string]any{
						"restartRequired": true,
						"reason":          "browserPort",
					})
					return nil
				}
				emitLog("info", "配置已重载")
			}
			pushStatus(msg.ID)
		case "shutdown":
			gracefulShutdown()
			os.Exit(0)
		}
		return nil
	})

	gracefulShutdown()
}
