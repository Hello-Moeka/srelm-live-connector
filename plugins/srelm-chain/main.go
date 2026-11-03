package main

import (
	"bytes"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"sync"
	"time"

	"golang.org/x/sys/windows"
	"lockchain-base/internal/eventrules"
	"lockchain-base/internal/events"
	"lockchain-base/internal/ipc"
	"lockchain-base/plugins/srelm-chain/rules"
)

var (
	st       State
	stdoutMu sync.Mutex
)

//go:embed assets/chain-overlay-v1.png assets/counter-plate-v2.png
var overlayAssets embed.FS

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
	want := configSnapshot().OverlayToken
	got := r.URL.Query().Get("token")
	if want == "" || got == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func browserSourceURL() string {
	c := configSnapshot()
	return fmt.Sprintf(
		"http://127.0.0.1:%s/overlay?token=%s",
		c.OverlayPort,
		url.QueryEscape(c.OverlayToken),
	)
}

func listenOverlay(startPort int) (net.Listener, int, error) {
	if startPort < 1024 || startPort > 65535 {
		return nil, 0, fmt.Errorf("overlay port %d is outside 1024-65535", startPort)
	}
	for port := startPort; port <= 65535; port++ {
		listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
		if err == nil {
			return listener, port, nil
		}
		if !errors.Is(err, windows.WSAEADDRINUSE) {
			return nil, 0, err
		}
	}
	return nil, 0, fmt.Errorf("no free overlay port from %d to 65535", startPort)
}

func overlayHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !authorized(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, pageHTML)
}

func overlayAssetHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var name string
	switch r.URL.Path {
	case "/assets/chain-overlay-v1.png":
		name = "assets/chain-overlay-v1.png"
	case "/assets/counter-plate-v2.png":
		name = "assets/counter-plate-v2.png"
	default:
		http.NotFound(w, r)
		return
	}
	data, err := overlayAssets.ReadFile(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=86400, immutable")
	if r.Method == http.MethodHead {
		return
	}
	_, _ = io.Copy(w, bytes.NewReader(data))
}

func stateHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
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
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !authorized(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(listWindows())
}

const pageHTML = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<style>
:root{
  --void:#030507;
  --iron:#0b0f15;
  --iron-deep:#06090d;
  --steel-dark:#2a303a;
  --steel:#737d8c;
  --steel-light:#c0c7d1;
  --cyan:#5bc9df;
  --amber:#e7b454;
  --ink:#f1f3f6;
  --muted:#aab2bf;
}
*{box-sizing:border-box}
html,body{margin:0;width:100%;height:100%;overflow:hidden;background:transparent}
body{font-family:"Bahnschrift","Segoe UI Variable Display","Segoe UI",sans-serif}
.hud{position:fixed;inset:0;display:grid;place-items:center;pointer-events:none;isolation:isolate;opacity:0;transition:opacity .12s linear}
.chain-cross{
  position:absolute;inset:0;background:url("/assets/chain-overlay-v1.png") center/cover no-repeat;
  opacity:.96;
}
.counter-shell{
  position:relative;z-index:2;
  width:min(520px,calc(100vw - 48px));
  aspect-ratio:1747/671;
  filter:drop-shadow(10px 14px 13px rgba(0,0,0,.72));
}
.counter-shell::before{
  content:"";position:absolute;inset:0;
  background:url("/assets/counter-plate-v2.png") center/100% 100% no-repeat;
}
.counter-shell::after{
  content:"";position:absolute;inset:12% 8%;
  background:radial-gradient(ellipse at center,rgba(2,5,8,.26),rgba(2,5,8,0) 68%);
  box-shadow:inset 0 0 22px rgba(0,0,0,.26);
  pointer-events:none;
}
.counter-inner{
  position:absolute;inset:11% 8% 10%;z-index:3;
  display:grid;grid-template-rows:24% 1fr 19%;
  align-items:center;justify-items:center;
}
.counter-top{display:flex;width:100%;align-items:center;justify-content:center;position:relative}
.counter-eyebrow{font:600 clamp(9px,1.4vw,13px)/1 "Bahnschrift","Segoe UI",sans-serif;letter-spacing:.26em;color:#d4d9df;text-shadow:0 1px 2px #000}
.counter-status{
  position:absolute;right:2%;top:-1px;
  font:700 clamp(8px,1.1vw,10px)/1 "Bahnschrift","Segoe UI",sans-serif;letter-spacing:.16em;
  color:#ffd277;text-shadow:0 1px 3px #000,0 0 8px rgba(231,180,84,.22);
}
.counter-value{
  color:var(--ink);font:700 clamp(60px,10vw,116px)/.78 "Bahnschrift SemiBold","Segoe UI",sans-serif;
  font-variant-numeric:tabular-nums;letter-spacing:0;
  transform:translateY(-2%);
  text-shadow:0 4px 0 #020305,0 7px 12px rgba(0,0,0,.62),0 -1px 0 rgba(255,255,255,.28),0 0 18px rgba(150,194,205,.1);
}
.counter-value.is-changing{animation:counterPulse .28s cubic-bezier(.2,.8,.2,1)}
.counter-bottom{display:flex;width:100%;align-items:center;justify-content:center;position:relative}
.counter-label{font:500 clamp(8px,1.25vw,11px)/1 "Bahnschrift","Segoe UI",sans-serif;letter-spacing:.26em;color:#b7c1cd;text-shadow:0 1px 2px #000}
.counter-ticks{position:absolute;right:4px;display:flex;gap:3px}
.counter-ticks i{display:block;width:2px;height:9px;background:rgba(91,201,223,.54)}
.counter-ticks i:nth-child(2){height:13px;background:var(--cyan)}
.counter-ticks i:nth-child(3){height:6px}
@keyframes counterPulse{0%{transform:translateY(-2%) scale(1)}45%{transform:translateY(-2%) scale(1.04);text-shadow:0 4px 0 #020305,0 -1px 0 rgba(255,255,255,.44),0 0 24px rgba(91,201,223,.28)}100%{transform:translateY(-2%) scale(1)}}
@media (prefers-reduced-motion:reduce){
  .counter-value.is-changing{animation:none}
}
@media (max-width:620px){
  .counter-shell{width:calc(100vw - 24px)}
  .counter-status{display:none}
  .counter-eyebrow{letter-spacing:.16em}
}
</style>
</head>
<body>
<main class="hud" id="hud" aria-hidden="true">
  <div class="chain-cross"></div>
  <section class="counter-shell">
    <div class="counter-inner">
      <div class="counter-top">
        <span class="counter-eyebrow">LOCK CHAIN / COUNTER</span>
        <span class="counter-status">LOCKED</span>
      </div>
      <strong class="counter-value" id="number">0</strong>
      <div class="counter-bottom">
        <span class="counter-label">REMAINING LINKS</span>
        <span class="counter-ticks" aria-hidden="true"><i></i><i></i><i></i></span>
      </div>
    </div>
  </section>
</main>
<script>
const hud = document.getElementById("hud");
const number = document.getElementById("number");
const token = new URLSearchParams(location.search).get("token") || "";
let lastCount = null;
let animationTimer = 0;

async function refresh() {
  try {
    const response = await fetch("/state?token=" + encodeURIComponent(token), {cache: "no-store"});
    if (!response.ok) throw new Error("state unavailable");
    const state = await response.json();
    const visible = state.locked && !state.hidden;
    hud.style.opacity = visible ? "1" : "0";
    if (!visible) return;
    const nextCount = Number(state.count) || 0;
    number.textContent = String(nextCount);
    if (lastCount !== null && lastCount !== nextCount) {
      number.classList.remove("is-changing");
      void number.offsetWidth;
      number.classList.add("is-changing");
      clearTimeout(animationTimer);
      animationTimer = setTimeout(() => number.classList.remove("is-changing"), 320);
    }
    lastCount = nextCount;
  } catch (_) {
    hud.style.opacity = "0";
  }
}

refresh();
setInterval(refresh, 500);
</script>
</body>
</html>`

func emitState(id string) error {
	count, locked, hidden := st.Snapshot()
	current := configSnapshot()
	return emit(ipc.Message{
		Type: "action",
		ID:   id,
		Payload: ipc.MustPayload(map[string]any{
			"count":            count,
			"locked":           locked,
			"hidden":           hidden,
			"mode":             current.Mode,
			"browserSourceUrl": browserSourceURL(),
			"overlay":          overlayDiag(),
			"input":            inputDiagText(),
		}),
	})
}

func eventFromTestInput(rule eventrules.Rule, input eventrules.TestInput) events.Event {
	event := events.Event{
		Kind: rule.Event,
		Data: map[string]any{},
	}
	if input.UID != 0 {
		name := input.UName
		if name == "" {
			name = "test-user"
		}
		event.User = &events.User{UID: input.UID, Uname: name}
	}
	switch rule.Event {
	case eventrules.EventDanmu:
		event.Data["text"] = input.Text
	case eventrules.EventGift:
		event.Data["giftName"] = input.GiftName
		event.Data["blindGiftName"] = input.BlindGiftName
		event.Data["quantity"] = input.Quantity
	case eventrules.EventGuard:
		event.Data["guardLevel"] = input.GuardLevel
		event.Data["quantity"] = input.Quantity
	case eventrules.EventSuperChat:
		event.Data["text"] = input.Text
		event.Data["amount"] = input.Amount
	case eventrules.EventInteract:
		event.Data["msgType"] = input.InteractType
	}
	return event
}

func emitStateChanges() {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	last := ""
	for range ticker.C {
		count, locked, hidden := st.Snapshot()
		current := configSnapshot()
		next := fmt.Sprintf(
			"%d/%t/%t/%s/%s/%s/%s",
			count,
			locked,
			hidden,
			current.Mode,
			browserSourceURL(),
			overlayDiag(),
			inputDiagText(),
		)
		if next == last {
			continue
		}
		last = next
		_ = emitState(fmt.Sprintf("state-%d", time.Now().UnixNano()))
	}
}

func main() {
	c, usedFallback, cfgErr := loadPluginConfigOrFallback()
	if usedFallback {
		protocolLog("error", "Srelm锁链整蛊配置已损坏，原文件已备份为同目录 .corrupt-*.bak，已恢复默认并继续运行，请在底座中重新配置："+cfgErr.Error())
	} else if cfgErr != nil {
		protocolLog("error", "Srelm锁链整蛊默认配置写入失败（已在内存中生效），请检查数据目录权限："+cfgErr.Error())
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
	http.HandleFunc("/assets/", overlayAssetHandler)
	http.HandleFunc("/state", stateHandler)
	http.HandleFunc("/windows", windowsHandler)
	configuredPort, _ := strconv.Atoi(c.OverlayPort)
	ln, actualPort, err := listenOverlay(configuredPort)
	if err != nil {
		fmt.Fprintln(os.Stderr, "overlay listen failed:", err)
		protocolLog("error", "overlay listen failed: "+err.Error())
		os.Exit(3)
	}
	if actualPort != configuredPort {
		c.OverlayPort = strconv.Itoa(actualPort)
		applyPluginConfig(c)
		if saveErr := savePluginConfig(pluginDataPath("config.json"), c); saveErr != nil {
			protocolLog("error", "保存自动顺延端口失败："+saveErr.Error())
		}
		protocolLog("warn", fmt.Sprintf("浏览器源端口 %d 已占用，自动改用 %d", configuredPort, actualPort))
	}
	srv := &http.Server{
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			protocolLog("error", "overlay server stopped: "+err.Error())
		}
	}()
	if err := writeStatus(strconv.Itoa(actualPort)); err != nil {
		protocolLog("error", "写入状态文件失败："+err.Error())
	}

	if os.Getenv("CHAIN_NATIVE") != "0" {
		startController()
		if err := waitNativeReady(5 * time.Second); err != nil {
			fmt.Fprintln(os.Stderr, "native init failed:", err)
			protocolLog("error", "Srelm锁链整蛊原生层初始化失败，插件退出："+err.Error())
			os.Exit(4)
		}
	}
	_ = emit(ipc.Message{
		Type:    "ready",
		ID:      "r1",
		Payload: ipc.MustPayload(map[string]any{"plugin": "Srelm锁链整蛊", "version": "1.1.2"}),
	})
	go emitStateChanges()

	_ = ipc.ScanLinesRecovering(os.Stdin, func(m ipc.Message) error {
		switch m.Type {
		case "event":
			var e events.Event
			if err := json.Unmarshal(m.Payload, &e); err != nil {
				protocolLog("warn", "收到无法解析的事件已忽略："+err.Error())
				return nil
			}
			if err := events.Validate(e); err != nil {
				protocolLog("warn", "收到不合法事件已忽略："+err.Error())
				return emitState(m.ID)
			}
			if seenEventID(e.ID) {
				protocolLog("debug", "重复事件已忽略："+e.ID)
				return emitState(m.ID)
			}
			changed := false
			st.UpdateCount(func(current int) int {
				next := eventrules.ApplyRules(rs, e, int64(current))
				changed = next != int64(current)
				return int(next)
			})
			if changed {
				syncHooks()
			}
			return emitState(m.ID)
		case "ping":
			return emit(ipc.Message{Type: "pong", ID: m.ID})
		case "command":
			var command struct {
				Cmd   string               `json:"cmd"`
				Rule  eventrules.Rule      `json:"rule"`
				Input eventrules.TestInput `json:"input"`
			}
			if err := json.Unmarshal(m.Payload, &command); err != nil {
				protocolLog("warn", "收到无法解析的命令已忽略："+err.Error())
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
					return emit(ipc.Message{
						Type: "action",
						ID:   m.ID,
						Payload: ipc.MustPayload(map[string]any{
							"eventRules": map[string]any{"ok": false, "error": err.Error()},
						}),
					})
				}
				rs = loaded
				protocolLog("info", "rules reloaded")
				return emit(ipc.Message{
					Type: "action",
					ID:   m.ID,
					Payload: ipc.MustPayload(map[string]any{
						"eventRules": map[string]any{"ok": true},
					}),
				})
			case "test-rules":
				event := eventFromTestInput(command.Rule, command.Input)
				result := eventrules.EvaluateRule(command.Rule, event, command.Input.Current)
				return emit(ipc.Message{
					Type: "action",
					ID:   m.ID,
					Payload: ipc.MustPayload(map[string]any{
						"result": result,
					}),
				})
			case "reload-config":
				next, err := readPluginConfig(pluginDataPath("config.json"))
				if err != nil {
					protocolLog("error", "reload config failed: "+err.Error())
					break
				}
				current := configSnapshot()
				restartRequired := next.OverlayPort != current.OverlayPort
				if restartRequired {
					next.OverlayPort = current.OverlayPort
					protocolLog("warn", "浏览器源端口变更需重启插件生效，已继续使用旧端口")
				}
				applyPluginConfig(next)
				syncHooks()
				protocolLog("info", "Srelm锁链整蛊配置已重载")
				if restartRequired {
					return emit(ipc.Message{
						Type: "action",
						ID:   m.ID,
						Payload: ipc.MustPayload(map[string]any{
							"restartRequired": true,
							"reason":          "overlayPort",
						}),
					})
				}
			}
			return emitState(m.ID)
		case "shutdown":
			disposeOverlayRasterAssets()
			os.Exit(0)
		}
		return nil
	}, func(line []byte, err error) {
		protocolLog("warn", "收到异常 IPC 行已跳过："+err.Error())
	})
}
