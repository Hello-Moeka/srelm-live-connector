package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"sync"
	"time"

	"lockchain-base/internal/events"
	"lockchain-base/internal/ipc"
	"lockchain-base/plugins/chain/rules"
)

var (
	st       State
	stdoutMu sync.Mutex
)

func emit(m ipc.Message) error {
	stdoutMu.Lock()
	defer stdoutMu.Unlock()
	return ipc.Encode(os.Stdout, m)
}

func protocolLog(level, msg string) {
	_ = emit(ipc.Message{
		Type: "log",
		ID:   fmt.Sprintf("log-%d", time.Now().UnixNano()),
		Payload: ipc.MustPayload(map[string]any{
			"level": level,
			"msg":   msg,
		}),
	})
}

func authorized(r *http.Request) bool {
	return r.URL.Query().Get("token") == configSnapshot().OverlayToken
}

func overlayHandler(w http.ResponseWriter, r *http.Request) {
	if !authorized(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, pageHTML)
}

func stateHandler(w http.ResponseWriter, r *http.Request) {
	if !authorized(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	c := configSnapshot()
	count, locked, hidden := st.Snapshot()
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"count":   count,
		"locked":  locked,
		"hidden":  hidden,
		"mode":    c.Mode,
		"target":  c.TargetTitle,
		"overlay": overlayDiag(),
		"input":   inputDiagText(),
	})
}

func windowsHandler(w http.ResponseWriter, r *http.Request) {
	if !authorized(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(listWindows())
}

const pageHTML = `<!doctype html>
<html>
<head>
<meta charset="utf-8">
<style>
html,body{margin:0;height:100%;background:transparent;overflow:hidden}
#x,#n{display:none}
#x{position:fixed;inset:0}
#x:before,#x:after{content:"";position:absolute;left:-10%;right:-10%;top:50%;height:26px;margin-top:-13px;background:repeating-linear-gradient(115deg,#6b4fa1 0 14px,#3d2b5c 14px 28px);box-shadow:0 0 12px #000}
#x:before{transform:rotate(24deg)}
#x:after{transform:rotate(-24deg)}
#n{position:fixed;left:50%;top:50%;transform:translate(-50%,-50%);background:#111;border:3px solid #999;border-radius:10px;color:#fff;font:700 64px/1.4 sans-serif;padding:6px 34px}
</style>
</head>
<body>
<div id="x"></div>
<div id="n">0</div>
<script>
const overlay = document.getElementById("x");
const number = document.getElementById("n");
const token = new URLSearchParams(location.search).get("token") || "";

async function refresh() {
  try {
    const response = await fetch("/state?token=" + encodeURIComponent(token), {cache: "no-store"});
    if (!response.ok) throw new Error("state unavailable");
    const state = await response.json();
    const visible = state.locked && !state.hidden;
    overlay.style.display = visible ? "block" : "none";
    number.style.display = visible ? "block" : "none";
    number.textContent = String(state.count);
  } catch (_) {
    overlay.style.display = "none";
    number.style.display = "none";
  }
}

refresh();
setInterval(refresh, 500);
</script>
</body>
</html>`

func emitState(id string) error {
	count, locked, hidden := st.Snapshot()
	return emit(ipc.Message{
		Type: "action",
		ID:   id,
		Payload: ipc.MustPayload(map[string]any{
			"count":   count,
			"locked":  locked,
			"hidden":  hidden,
			"overlay": overlayDiag(),
			"input":   inputDiagText(),
		}),
	})
}

func emitStateChanges() {
	last := ""
	for range time.Tick(250 * time.Millisecond) {
		count, locked, hidden := st.Snapshot()
		next := fmt.Sprintf("%d/%t/%t/%s/%s", count, locked, hidden, overlayDiag(), inputDiagText())
		if next == last {
			continue
		}
		last = next
		_ = emitState(fmt.Sprintf("state-%d", time.Now().UnixNano()))
	}
}

func main() {
	c, err := loadPluginConfig()
	if err != nil {
		protocolLog("error", "invalid chain config: "+err.Error())
		os.Exit(2)
	}

	rulesPath := pluginDataPath("rules.json")
	rs, err := rules.Load(rulesPath)
	if err != nil {
		protocolLog("error", "load rules failed: "+err.Error())
		rs = rules.Default()
	}
	if _, err := os.Stat(rulesPath); os.IsNotExist(err) {
		if saveErr := rules.Save(rulesPath, rs); saveErr != nil {
			protocolLog("error", "write default rules failed: "+saveErr.Error())
		}
	}

	http.HandleFunc("/overlay", overlayHandler)
	http.HandleFunc("/state", stateHandler)
	http.HandleFunc("/windows", windowsHandler)
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", c.OverlayPort))
	if err != nil {
		fmt.Fprintln(os.Stderr, "overlay listen failed:", err)
		protocolLog("error", "overlay port busy, kill stale chain.exe")
		os.Exit(3)
	}
	go func() {
		if err := http.Serve(ln, nil); err != nil {
			protocolLog("error", "overlay server stopped: "+err.Error())
		}
	}()
	writeStatus(c.OverlayPort)

	if os.Getenv("CHAIN_NATIVE") != "0" {
		startController()
	}
	_ = emit(ipc.Message{
		Type:    "ready",
		ID:      "r1",
		Payload: ipc.MustPayload(map[string]any{"plugin": "chain", "version": "0.1.0"}),
	})
	go emitStateChanges()

	_ = ipc.ScanLines(os.Stdin, func(m ipc.Message) error {
		switch m.Type {
		case "event":
			var e events.Event
			if err := json.Unmarshal(m.Payload, &e); err != nil {
				return nil
			}
			if d := rules.Apply(rs, e); d != 0 {
				st.Add(d)
				syncHooks()
			}
			return emitState(m.ID)
		case "ping":
			return emit(ipc.Message{Type: "pong", ID: m.ID})
		case "command":
			var command struct {
				Cmd string `json:"cmd"`
			}
			if err := json.Unmarshal(m.Payload, &command); err != nil {
				return nil
			}
			switch command.Cmd {
			case "resume":
				st.Resume()
				syncHooks()
			case "end":
				st.EndRound()
				hooksOn.Store(false)
			case "scan-windows":
				titles := make([]string, 0, 32)
				for _, item := range listWindows() {
					titles = append(titles, item.Title)
				}
				return emit(ipc.Message{
					Type: "action",
					ID:   m.ID,
					Payload: ipc.MustPayload(map[string]any{
						"options": map[string]any{"targetTitle": titles},
					}),
				})
			case "reload-rules":
				loaded, err := rules.Load(rulesPath)
				if err != nil {
					protocolLog("error", "reload rules failed: "+err.Error())
				} else {
					rs = loaded
					protocolLog("info", "rules reloaded")
				}
			case "reload-config":
				next, err := readPluginConfig(pluginDataPath("config.json"))
				if err != nil {
					protocolLog("error", "reload config failed: "+err.Error())
					break
				}
				current := configSnapshot()
				if next.OverlayPort != current.OverlayPort {
					next.OverlayPort = current.OverlayPort
					protocolLog("warn", "overlayPort change requires plugin restart")
				}
				applyPluginConfig(next)
				syncHooks()
				protocolLog("info", "chain config reloaded")
			}
			return emitState(m.ID)
		case "shutdown":
			os.Exit(0)
		}
		return nil
	})
}
