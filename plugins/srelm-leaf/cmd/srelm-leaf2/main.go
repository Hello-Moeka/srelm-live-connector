package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"srelm-leaf-v2/internal/bridge"
	"srelm-leaf-v2/internal/clipboard"
	"srelm-leaf-v2/internal/dedup"
	"srelm-leaf-v2/internal/ipc"
	"srelm-leaf-v2/internal/pluginconfig"
	"srelm-leaf-v2/internal/server"
)

const (
	pluginName    = "捡叶子模拟器"
	pluginVersion = "1.0.1"
)

type pluginStatus struct {
	mu            sync.Mutex
	events        int64
	clients       int
	pageConnected bool
	lastEvent     string
	discarded     int64
	browserPort   int
}

func (ps *pluginStatus) snapshot() map[string]any {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	return map[string]any{
		"events":        ps.events,
		"clients":       ps.clients,
		"pageConnected": fmt.Sprintf("%t", ps.pageConnected),
		"lastEvent":     ps.lastEvent,
		"discarded":     ps.discarded,
		"browserPort":   ps.browserPort,
	}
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
		if err := runStandalone(port, *webDirFlag); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	if err := runPlugin(os.Stdin, os.Stdout, *portFlag, *webDirFlag); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runStandalone(port int, webDir string) error {
	srv, err := server.New(server.Options{
		Port:    port,
		Version: pluginVersion,
		Mode:    "standalone",
		WebDir:  webDir,
	})
	if err != nil {
		return err
	}
	addr, err := srv.Start()
	if err != nil {
		return err
	}
	fmt.Printf("捡叶子模拟器 v%s 独立模式已启动:\n", pluginVersion)
	fmt.Printf("  游戏地址: http://%s/\n", addr)
	fmt.Printf("  调试地址: http://%s/?debug=1\n", addr)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	<-sigCh

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return srv.Close(ctx)
}

func runPlugin(stdin io.Reader, stdout io.Writer, portOverride int, webDir string) error {
	dataDir := os.Getenv("SRELM_PLUGIN_DATA_DIR")
	cfg, err := pluginconfig.Load(dataDir)
	if err != nil {
		cfg = pluginconfig.Default()
	}
	if portOverride > 0 {
		if valid, verr := pluginconfig.ValidatePort(portOverride); verr == nil {
			cfg.BrowserPort = valid
		}
	}

	writer := ipc.NewWriter(stdout)
	status := &pluginStatus{browserPort: cfg.BrowserPort}
	dedupWin := dedup.NewEventWindow(dedup.DefaultWindowTTL, dedup.DefaultMaxItems)

	var srv *server.Server
	publishStatus := func(id string) {
		_ = writer.Action(id, status.snapshot())
	}

	srv, err = server.New(server.Options{
		Port:    cfg.BrowserPort,
		Version: pluginVersion,
		Mode:    "plugin",
		WebDir:  webDir,
		OnClientsChange: func(clients int) {
			status.setClients(clients)
			publishStatus("status-clients")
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
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
		defer cancel()
		_ = srv.Close(ctx)
	}()

	if err := writer.Ready("r1", pluginName, pluginVersion); err != nil {
		return err
	}
	publishStatus("status-init")

	errStop := fmt.Errorf("shutdown")
	scanErr := ipc.ScanLinesRecovering(stdin, func(msg ipc.Message) error {
		switch msg.Type {
		case "ping":
			return writer.Pong(msg.ID)
		case "shutdown":
			return errStop
		case "hello":
			return nil
		case "event":
			handlePluginEvent(msg.Payload, dedupWin, srv, status, writer)
			publishStatus("status-event")
			return nil
		case "command":
			handlePluginCommand(msg.ID, msg.Payload, cfg.BrowserPort, dataDir, status, writer)
			return nil
		default:
			return nil
		}
	}, func(_ []byte, badErr error) {
		_ = writer.Log("log-badline", "warn", badErr.Error())
	})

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
	writer *ipc.Writer,
) {
	kind, leaf, err := bridge.ParseAndMap(raw)
	if err != nil {
		status.recordDiscarded("invalid")
		_ = writer.Log("log-ev-invalid", "warn", err.Error())
		return
	}
	if leaf != nil {
		if !dedupWin.MarkIfNew(leaf.ID) {
			status.recordDiscarded("duplicate")
			return
		}
		srv.BroadcastLeafEvent(*leaf)
	}
	status.recordEvent(kind)
}

func handlePluginCommand(
	reqID string,
	raw json.RawMessage,
	activePort int,
	dataDir string,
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
			_ = writer.Action(reqID, map[string]any{"applied": false, "error": err.Error()})
			return
		}
		restartRequired := newCfg.BrowserPort != activePort
		_ = writer.Action(reqID, map[string]any{
			"applied":         true,
			"browserPort":     newCfg.BrowserPort,
			"restartRequired": restartRequired,
		})
	case "copy-obs-url":
		url := fmt.Sprintf("http://127.0.0.1:%d/", activePort)
		if err := clipboard.WriteText(url); err != nil {
			_ = writer.Action(reqID, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		_ = writer.Action(reqID, map[string]any{"ok": true, "url": url})
	case "copy-debug-url":
		url := fmt.Sprintf("http://127.0.0.1:%d/?debug=1", activePort)
		if err := clipboard.WriteText(url); err != nil {
			_ = writer.Action(reqID, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		_ = writer.Action(reqID, map[string]any{"ok": true, "url": url})
	default:
		res := status.snapshot()
		res["ignored"] = true
		_ = writer.Action(reqID, res)
	}
}
