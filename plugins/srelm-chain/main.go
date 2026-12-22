package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows"
	"srelm-chain/internal/eventrules"
	"srelm-chain/internal/events"
	"srelm-chain/internal/ipc"
	"srelm-chain/rules"
)

var (
	st       State
	stdoutMu sync.Mutex
)

type pluginCommand struct {
	Cmd   string               `json:"cmd"`
	Rule  eventrules.Rule      `json:"rule"`
	Input eventrules.TestInput `json:"input"`
	Value *int                 `json:"value"`
}

const (
	liveStateQueueSize      = 256
	liveStateMaxSubscribers = 32
)

type browserStateSnapshot struct {
	Revision          uint64  `json:"revision"`
	Session           string  `json:"session"`
	Count             int     `json:"count"`
	Locked            bool    `json:"locked"`
	Hidden            bool    `json:"hidden"`
	ResumeCountdown   bool    `json:"resumeCountdown"`
	ResumeSeconds     int     `json:"resumeSeconds"`
	Mode              string  `json:"mode"`
	Target            string  `json:"target"`
	Elevated          bool    `json:"elevated"`
	UIPIBlocked       bool    `json:"uipiBlocked"`
	AvgSpeedPerMin    float64 `json:"avgSpeedPerMin"`
	AvgSpeedText      string  `json:"avgSpeed"`
	ETASeconds        int64   `json:"etaSeconds"`
	ETAText           string  `json:"eta"`
	OverlayDiagnostic string  `json:"overlay"`
	InputDiagnostic   string  `json:"input"`
}

type liveStateHub struct {
	mu          sync.Mutex
	nextID      uint64
	capacity    int
	closed      bool
	subscribers map[uint64]chan []byte
}

func newLiveStateHub(capacity int) *liveStateHub {
	if capacity <= 0 {
		capacity = liveStateQueueSize
	}
	return &liveStateHub{
		capacity:    capacity,
		subscribers: make(map[uint64]chan []byte),
	}
}

var (
	liveStateEvents  = newLiveStateHub(liveStateQueueSize)
	liveStateSession = fmt.Sprintf("srelm-%d", time.Now().UnixNano())
)

func (h *liveStateHub) subscribe() (<-chan []byte, func(), bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || len(h.subscribers) >= liveStateMaxSubscribers {
		return nil, func() {}, false
	}
	h.nextID++
	id := h.nextID
	ch := make(chan []byte, h.capacity)
	h.subscribers[id] = ch
	cancel := func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if current, ok := h.subscribers[id]; ok {
			delete(h.subscribers, id)
			close(current)
		}
	}
	return ch, cancel, true
}

func (h *liveStateHub) publish(payload []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	for id, ch := range h.subscribers {
		select {
		case ch <- payload:
		default:
			// A stalled OBS browser source must never block event processing.
			// Close it so EventSource reconnects and receives a fresh snapshot.
			delete(h.subscribers, id)
			close(ch)
		}
	}
}

func (h *liveStateHub) close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	h.closed = true
	for id, ch := range h.subscribers {
		delete(h.subscribers, id)
		close(ch)
	}
}

func currentBrowserState() browserStateSnapshot {
	count, locked, hidden, revision := readStateRevisionSnapshot()
	pace := st.PaceSnapshot(time.Now())
	resumeActive, resumeSeconds := resumeCountdownStatus()
	current := configSnapshot()
	return browserStateSnapshot{
		Revision:          revision,
		Session:           liveStateSession,
		Count:             count,
		Locked:            locked,
		Hidden:            hidden,
		ResumeCountdown:   resumeActive,
		ResumeSeconds:     resumeSeconds,
		Mode:              current.Mode,
		Target:            current.TargetTitle,
		Elevated:          isProcessElevated(),
		UIPIBlocked:       foregroundUIPIBlocked.Load(),
		AvgSpeedPerMin:    math.Round(pace.AvgPerMin*10) / 10,
		AvgSpeedText:      pace.AvgSpeedText,
		ETASeconds:        pace.ETASeconds,
		ETAText:           pace.ETAText,
		OverlayDiagnostic: overlayDiag(),
		InputDiagnostic:   inputDiagText(),
	}
}

func currentLiveStatePayload() []byte {
	payload, _ := json.Marshal(currentBrowserState())
	return payload
}

func publishLiveState() {
	liveStateEvents.publish(currentLiveStatePayload())
}

func setCountValue(command pluginCommand) (int, error) {
	if command.Value == nil {
		return 0, fmt.Errorf("value 必须是非负整数")
	}
	if *command.Value < 0 {
		return 0, fmt.Errorf("value 必须是非负整数")
	}
	return *command.Value, nil
}

//go:embed assets/chain-generated-seamless-strip-v2.png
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

const (
	pluginVersion          = "1.1.19"
	chainTokenCookiePrefix = "srelm_chain_session_"
	chainTokenCookieMaxAge = 30 * 24 * 3600
)

func chainSessionCookieName(port string) string {
	p := strings.TrimSpace(port)
	if p == "" {
		p = "17880"
	}
	return chainTokenCookiePrefix + p
}

func deriveChainCookieToken(overlayToken, port string) string {
	mac := hmac.New(sha256.New, []byte(overlayToken))
	mac.Write([]byte("chain-cookie-ro:"))
	mac.Write([]byte(strings.TrimSpace(port)))
	return hex.EncodeToString(mac.Sum(nil))
}

func authorizeRequest(r *http.Request) (ok bool, explicit bool, tok string) {
	c := configSnapshot()
	want := c.OverlayToken
	if want == "" {
		return false, false, ""
	}
	explicitCands := make([]string, 0, 3)
	if v := strings.TrimSpace(r.Header.Get("X-Srelm-Token")); v != "" {
		explicitCands = append(explicitCands, v)
	}
	if auth := strings.TrimSpace(r.Header.Get("Authorization")); len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
		if v := strings.TrimSpace(auth[7:]); v != "" {
			explicitCands = append(explicitCands, v)
		}
	}
	if v := strings.TrimSpace(r.URL.Query().Get("token")); v != "" {
		explicitCands = append(explicitCands, v)
	}
	for _, cand := range explicitCands {
		if len(cand) == len(want) && subtle.ConstantTimeCompare([]byte(cand), []byte(want)) == 1 {
			return true, true, cand
		}
	}
	cookieName := chainSessionCookieName(c.OverlayPort)
	if ck, err := r.Cookie(cookieName); err == nil {
		if v := strings.TrimSpace(ck.Value); v != "" {
			wantCookie := deriveChainCookieToken(want, c.OverlayPort)
			if len(v) == len(wantCookie) && subtle.ConstantTimeCompare([]byte(v), []byte(wantCookie)) == 1 {
				return true, false, ""
			}
		}
	}
	return false, false, ""
}

func authorized(r *http.Request) bool {
	ok, _, _ := authorizeRequest(r)
	return ok
}

func setChainTokenCookie(w http.ResponseWriter, tok string) {
	port := configSnapshot().OverlayPort
	http.SetCookie(w, &http.Cookie{
		Name:     chainSessionCookieName(port),
		Value:    deriveChainCookieToken(tok, port),
		Path:     "/",
		MaxAge:   chainTokenCookieMaxAge,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func isLoopbackHost(hostHeader string) bool {
	host := strings.TrimSpace(hostHeader)
	if host == "" {
		return false
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	return host == "127.0.0.1" || strings.EqualFold(host, "localhost") || host == "::1"
}

func localOverlayMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isLoopbackHost(r.Host) {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || !strings.EqualFold(u.Host, r.Host) {
				http.Error(w, "forbidden cross-origin request", http.StatusForbidden)
				return
			}
		}
		site := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")))
		mode := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Mode")))
		if site != "" && site != "same-origin" && site != "none" {
			// Allow opening /overlay from external links when explicitly carrying ?token=
			isOverlayNav := r.URL.Path == "/overlay" &&
				(r.Method == http.MethodGet || r.Method == http.MethodHead) &&
				mode == "navigate" &&
				strings.TrimSpace(r.URL.Query().Get("token")) != ""
			if !isOverlayNav {
				http.Error(w, "forbidden cross-site request", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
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
		if !errors.Is(err, windows.WSAEADDRINUSE) && !errors.Is(err, windows.WSAEACCES) {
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
	ok, explicit, tok := authorizeRequest(r)
	if !ok {
		w.Header().Set("Cache-Control", "no-store")
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if explicit && tok != "" {
		setChainTokenCookie(w, tok)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = io.WriteString(w, pageHTML)
}

func overlayAssetHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !authorized(r) {
		w.Header().Set("Cache-Control", "no-store")
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var name string
	switch r.URL.Path {
	case "/assets/chain-generated-seamless-strip-v2.png":
		name = "assets/chain-generated-seamless-strip-v2.png"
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
		w.Header().Set("Cache-Control", "no-store")
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_ = json.NewEncoder(w).Encode(currentBrowserState())
}

func stateEventsHandler(w http.ResponseWriter, r *http.Request) {
	serveStateEvents(w, r, liveStateEvents)
}

func serveStateEvents(w http.ResponseWriter, r *http.Request, hub *liveStateHub) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !authorized(r) {
		w.Header().Set("Cache-Control", "no-store")
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	updates, cancel, ok := hub.subscribe()
	if !ok {
		http.Error(w, "stream closed", http.StatusServiceUnavailable)
		return
	}
	defer cancel()

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = io.WriteString(w, "retry: 1000\n")
	if err := writeStateSSE(w, currentLiveStatePayload()); err != nil {
		return
	}
	flusher.Flush()

	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case payload, open := <-updates:
			if !open {
				return
			}
			if err := writeStateSSE(w, payload); err != nil {
				return
			}
			flusher.Flush()
		case <-heartbeat.C:
			if _, err := io.WriteString(w, ": keepalive\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func writeStateSSE(w io.Writer, payload []byte) error {
	_, err := fmt.Fprintf(w, "event: state\ndata: %s\n\n", payload)
	return err
}

const pageHTML = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<style>
:root{
  color-scheme:dark;
  --text:#f2efe6;
  --muted:#9ea39e;
  --mint:#8de1cc;
  --copper:#c68756;
  --copper-bright:#f0b57f;
}
*{box-sizing:border-box}
html,body{margin:0;width:100%;height:100%;overflow:hidden;background:transparent}
body{font-family:"Bahnschrift","Segoe UI Variable Display","Microsoft YaHei UI",sans-serif}
.hud{
  position:fixed;inset:0;overflow:hidden;pointer-events:none;isolation:isolate;
  opacity:0;transition:opacity 120ms linear;
}
.chain-field{
  position:absolute;inset:0;overflow:hidden;
  filter:saturate(.82) brightness(.94);
  opacity:1;transition:opacity 220ms ease;
}
.chain-beams{position:absolute;inset:0}
.chain-beam{
  position:absolute;left:0;top:0;height:62px;transform-origin:0 50%;
  background-image:url("/assets/chain-generated-seamless-strip-v2.png");
  background-repeat:repeat-x;background-position:50% 50%;background-size:auto 100%;
  filter:saturate(.72) contrast(1.06) drop-shadow(0 4px 3px rgba(0,0,0,.74));
  will-change:transform;
}
.lock-plate{
  --plate-w:390px;
  --plate-h:158px;
  --count-size:98px;
  position:absolute;left:50%;top:50%;width:var(--plate-w);height:var(--plate-h);
  transform:translate(-50%,-50%);z-index:3;
  filter:drop-shadow(0 13px 12px rgba(0,0,0,.76)) drop-shadow(0 2px 0 rgba(255,255,255,.08));
}
.lock-plate::before,.lock-plate::after{
  content:"";position:absolute;top:50%;z-index:-1;width:5.2%;height:23%;
  background:linear-gradient(180deg,#6b716c,#232725 38%,#121413 72%,#464b47);
  border:1px solid rgba(238,236,226,.18);transform:translateY(-50%);
  box-shadow:0 3px 6px rgba(0,0,0,.6);
}
.lock-plate::before{left:-2.8%;clip-path:polygon(0 18%,100% 0,100% 100%,0 82%)}
.lock-plate::after{right:-2.8%;clip-path:polygon(0 0,100% 18%,100% 82%,0 100%)}
.plate-rim{
  position:absolute;inset:0;padding:3px;
  clip-path:polygon(7% 0,93% 0,100% 20%,100% 80%,93% 100%,7% 100%,0 80%,0 20%);
  background:linear-gradient(157deg,#eee6d6 0%,#6c706b 15%,#1e211f 36%,#090a0a 50%,#333733 70%,#d2c7b5 88%,#4b4f4b 100%);
  box-shadow:inset 0 0 0 1px rgba(255,255,255,.22);
}
.plate-face{
  position:absolute;inset:max(5px,calc(var(--plate-h) * .038));
  clip-path:polygon(6.8% 0,93.2% 0,100% 20%,100% 80%,93.2% 100%,6.8% 100%,0 80%,0 20%);
  overflow:hidden;
  background:
    linear-gradient(102deg,rgba(255,255,255,.08),transparent 16%,transparent 73%,rgba(255,255,255,.05)),
    linear-gradient(180deg,#2b2f2c 0%,#111312 42%,#0a0b0b 100%);
  box-shadow:inset 0 0 0 1px rgba(0,0,0,.92),inset 0 1px 0 rgba(255,255,255,.12),inset 0 -7px 18px rgba(0,0,0,.48);
}
.plate-face::before{
  content:"";position:absolute;inset:0;opacity:.18;pointer-events:none;
  background-image:
    repeating-linear-gradient(90deg,transparent 0 3px,rgba(255,255,255,.035) 3px 4px),
    repeating-linear-gradient(0deg,transparent 0 5px,rgba(0,0,0,.14) 5px 6px);
  mix-blend-mode:soft-light;
}
.plate-face::after{
  content:"";position:absolute;inset:0;pointer-events:none;
  background:
    linear-gradient(90deg,rgba(198,135,86,.24),transparent 8%,transparent 92%,rgba(141,225,204,.15)),
    linear-gradient(180deg,rgba(255,255,255,.04),transparent 28%);
}
.plate-content{
  position:absolute;inset:11% 7% 9%;z-index:2;display:grid;
  grid-template-rows:auto minmax(0,1fr) auto;align-items:center;
}
.plate-head,.plate-foot{
  display:flex;align-items:center;justify-content:space-between;gap:12px;min-width:0;
}
.plate-head{padding:0 1.5%}
.plate-status{
  display:flex;align-items:center;gap:7px;min-width:0;color:#e4e5dc;
  font-size:max(8px,calc(var(--plate-w) * .026));font-weight:600;
  letter-spacing:.11em;white-space:nowrap;text-shadow:0 1px 2px #000;
}
.status-dot{
  width:max(5px,calc(var(--plate-w) * .014));aspect-ratio:1;flex:none;border-radius:50%;
  background:var(--mint);box-shadow:0 0 0 3px rgba(141,225,204,.1),0 0 11px rgba(141,225,204,.52);
}
.status-en{
  color:#8c938d;font-size:max(6px,calc(var(--plate-w) * .019));font-weight:500;
  letter-spacing:.18em;
}
.plate-protocol{
  flex:none;color:var(--copper-bright);font-family:"Bahnschrift Condensed","Bahnschrift",sans-serif;
  font-size:max(7px,calc(var(--plate-w) * .022));letter-spacing:.15em;text-shadow:0 1px 2px #000;
}
.plate-count-wrap{
  position:relative;display:grid;place-items:center;min-height:0;padding:2% 0 1%;
  overflow:hidden;
}
.plate-count-wrap::before{
  content:"";position:absolute;width:74%;height:1px;top:50%;
  background:linear-gradient(90deg,transparent,rgba(255,255,255,.08),transparent);
}
.plate-count{
  position:relative;z-index:1;display:flex;flex-direction:column;align-items:center;justify-content:center;
  max-width:90%;max-height:100%;overflow:hidden;color:#f5f1e8;font-family:"Impact","Bahnschrift Condensed","Arial Narrow",sans-serif;
  font-size:var(--count-size);font-weight:700;font-variant-numeric:tabular-nums;
  letter-spacing:.015em;line-height:.84;text-align:center;white-space:nowrap;
  text-shadow:0 3px 0 #000,0 7px 13px rgba(0,0,0,.8),0 -1px 0 rgba(255,255,255,.24),0 0 18px rgba(141,225,204,.08);
  transform:translateY(1%);
}
.plate-count.is-multiline{line-height:.86;letter-spacing:0}
.plate-count.is-hidden-count{visibility:hidden}
.plate-count.is-impact{animation:count-impact 260ms cubic-bezier(.18,.82,.24,1)}
.plate-foot{
  padding:0 1.5%;color:#949b95;font-size:max(7px,calc(var(--plate-w) * .022));
  letter-spacing:.10em;text-shadow:0 1px 2px #000;white-space:nowrap;overflow:hidden;
}
.plate-foot-label{flex:none;letter-spacing:.14em}
.plate-pace{
  display:flex;align-items:center;justify-content:flex-end;gap:6px;min-width:0;
  font-variant-numeric:tabular-nums;letter-spacing:.03em;overflow:hidden;text-overflow:ellipsis;
}
.pace-speed{color:#aeb7b0;white-space:nowrap}
.pace-sep{color:#6a726c;flex:none}
.pace-eta{color:var(--mint);font-weight:600;white-space:nowrap}
.lock-plate.is-released .pace-eta{color:var(--copper-bright)}
.plate-rivet{
  position:absolute;z-index:3;width:max(5px,calc(var(--plate-h) * .047));aspect-ratio:1;border-radius:50%;
  background:radial-gradient(circle at 34% 28%,#e3dfd3 0 10%,#777b75 25%,#242725 56%,#090a0a 100%);
  box-shadow:0 0 0 1px rgba(0,0,0,.8),0 0 0 3px rgba(255,255,255,.035),0 2px 3px rgba(0,0,0,.8);
}
.plate-rivet.tl{left:3.1%;top:16%}
.plate-rivet.tr{right:3.1%;top:16%}
.plate-rivet.bl{left:3.1%;bottom:16%}
.plate-rivet.br{right:3.1%;bottom:16%}
.lock-plate.is-compact .status-en,
.lock-plate.is-compact .plate-protocol,
.lock-plate.is-compact .plate-foot-label{display:none}
.lock-plate.is-compact .plate-head{justify-content:flex-start}
.lock-plate.is-compact .plate-foot{justify-content:center}
.lock-plate.is-compact .plate-pace{justify-content:center;gap:4px}
.impact-ring{
  position:absolute;left:50%;top:50%;width:70%;height:84%;
  border:1px solid rgba(141,225,204,.48);
  clip-path:polygon(9% 0,91% 0,100% 23%,100% 77%,91% 100%,9% 100%,0 77%,0 23%);
  transform:translate(-50%,-50%) scale(.82);opacity:0;z-index:4;
}
.lock-plate.is-impact{animation:plate-impact 260ms cubic-bezier(.18,.82,.24,1)}
.lock-plate.is-impact .impact-ring{animation:ring-release 420ms ease-out}
.chain-field.is-straining{animation:chain-strain 260ms ease-out}
.lock-plate.is-released .status-dot{
  background:var(--copper-bright);box-shadow:0 0 0 3px rgba(198,135,86,.11),0 0 11px rgba(198,135,86,.4);
}
.lock-plate.is-released .plate-ticks i:nth-child(2){background:var(--copper);box-shadow:0 0 8px rgba(198,135,86,.35)}
.lock-plate.is-released .plate-count{
  color:#d5cfc3;text-shadow:0 3px 0 #000,0 7px 13px rgba(0,0,0,.8),0 0 18px rgba(198,135,86,.08);
}
.hud.is-released .chain-field{opacity:.48;filter:saturate(.45)}
.hud.is-visible .lock-plate{animation:plate-enter 520ms cubic-bezier(.16,.78,.2,1) both}
.hud.is-visible .chain-field{animation:chain-enter 440ms ease-out both}
@keyframes plate-enter{
  0%{opacity:0;transform:translate(-50%,-50%) scale(.88);filter:blur(5px) drop-shadow(0 30px 20px rgba(0,0,0,0))}
  55%{opacity:1;transform:translate(-50%,-50%) scale(1.018)}
  100%{opacity:1;transform:translate(-50%,-50%) scale(1)}
}
@keyframes chain-enter{from{opacity:0;transform:scale(1.035)}to{opacity:1;transform:scale(1)}}
@keyframes plate-impact{0%,100%{transform:translate(-50%,-50%) scale(1)}36%{transform:translate(-50%,-50%) scale(1.018,.984)}68%{transform:translate(-50%,-50%) scale(.996,1.008)}}
@keyframes count-impact{0%{transform:translateY(1%) scale(1);filter:brightness(1)}42%{transform:translateY(1%) scale(1.06);filter:brightness(1.45)}100%{transform:translateY(1%) scale(1);filter:brightness(1)}}
@keyframes ring-release{0%{opacity:.6;transform:translate(-50%,-50%) scale(.8)}100%{opacity:0;transform:translate(-50%,-50%) scale(1.32)}}
@keyframes chain-strain{0%,100%{transform:scale(1)}40%{transform:scale(1.008)}}
@media (prefers-reduced-motion:reduce){
  .hud,.chain-field,.lock-plate,.plate-count{transition:none!important}
  .hud.is-visible .lock-plate,.hud.is-visible .chain-field,.lock-plate.is-impact,
  .lock-plate.is-impact .impact-ring,.plate-count.is-impact,.chain-field.is-straining{animation:none!important}
}
</style>
</head>
<body>
<main class="hud" id="hud" aria-hidden="true">
  <div class="chain-field" id="chainField">
    <div class="chain-beams" id="chainRails"></div>
  </div>
  <section class="lock-plate" id="lockPlate">
    <div class="impact-ring"></div>
    <div class="plate-rim">
      <div class="plate-face">
        <i class="plate-rivet tl"></i><i class="plate-rivet tr"></i>
        <i class="plate-rivet bl"></i><i class="plate-rivet br"></i>
        <div class="plate-content">
          <div class="plate-head">
            <div class="plate-status">
              <i class="status-dot"></i>
              <span><span id="statusZh">封链中</span> <small class="status-en" id="statusEn">CHAIN LOCKED</small></span>
            </div>
            <span class="plate-protocol">SR / CHAIN</span>
          </div>
          <div class="plate-count-wrap">
            <strong class="plate-count" id="number"><span>0</span></strong>
          </div>
          <div class="plate-foot">
            <span class="plate-foot-label">剩余次数</span>
            <span class="plate-pace" id="paceText">
              <span class="pace-speed" id="avgSpeedText">近10分均速 --</span>
              <span class="pace-sep" aria-hidden="true">·</span>
              <span class="pace-eta" id="etaText">预计 --</span>
            </span>
          </div>
        </div>
      </div>
    </div>
  </section>
</main>
<script>
const hud = document.getElementById("hud");
const chainField = document.getElementById("chainField");
const chainRails = document.getElementById("chainRails");
const lockPlate = document.getElementById("lockPlate");
const number = document.getElementById("number");
const statusZh = document.getElementById("statusZh");
const statusEn = document.getElementById("statusEn");
const avgSpeedEl = document.getElementById("avgSpeedText");
const etaEl = document.getElementById("etaText");
const token = new URLSearchParams(location.search).get("token") || "";
const measureCanvas = document.createElement("canvas");
const measureContext = measureCanvas.getContext("2d");
let lastCount = null;
let currentCount = 0;
let lastAvgSpeed = "--";
let lastEta = "--";
let visible = false;
let animationTimer = 0;
let enterTimer = 0;
let resizeFrame = 0;
let lastRevision = -1;
let lastSession = "";
let eventSource = null;
let pollTimer = 0;
let queueDraining = false;
const stateQueue = [];

function splitCounterTextInto(text, parts) {
  const chars = Array.from(text);
  const negative = chars[0] === "-" && chars.length > 1;
  const body = negative ? chars.slice(1) : chars;
  if (parts <= 1 || body.length <= 1) return [text];
  parts = Math.min(parts, body.length);
  const lines = [];
  for (let index = 0; index < parts; index += 1) {
    const start = Math.floor(index * body.length / parts);
    const end = Math.floor((index + 1) * body.length / parts);
    let line = body.slice(start, end).join("");
    if (index === 0 && negative) line = "-" + line;
    lines.push(line);
  }
  return lines;
}

function measureCounterLine(text, size) {
  if (!measureContext) return text.length * size * 0.58;
  measureContext.font = "700 " + size + "px Impact, 'Bahnschrift Condensed', 'Arial Narrow', sans-serif";
  return measureContext.measureText(text).width;
}

function counterLayout(text, plateWidth, plateHeight) {
  if (plateWidth <= 4 || plateHeight <= 4 || !text) return {lines: [], size: 4};
  const chars = Array.from(text);
  const maxHeight = plateHeight * 0.46;
  const gap = plateHeight < 24 ? 0 : Math.min(4, Math.max(1, plateHeight * 0.012));
  for (let parts = 1; parts <= chars.length; parts += 1) {
    const lines = splitCounterTextInto(text, parts);
    const maxWidth = plateWidth * (parts === 1 ? 0.76 : 0.90);
    let high = parts === 1 ? plateHeight * 0.62 : Math.min(maxHeight, plateHeight / parts);
    high = Math.floor(high);
    const minimum = parts === 1 && plateHeight >= 40 ? 18 : 4;
    for (let size = high; size >= minimum; size -= 1) {
      const widthsFit = lines.every((line) => measureCounterLine(line, size) <= maxWidth);
      const renderedHeight = lines.length * size * 0.86 + (lines.length - 1) * gap;
      if (widthsFit && renderedHeight <= maxHeight) return {lines, size};
    }
  }
  return {lines: [], size: 4};
}

function layoutPlate() {
  const width = window.innerWidth;
  const height = window.innerHeight;
  if (!width || !height) return;
  const portrait = width / height < 0.82;
  const availableWidth = Math.max(4, width - 8);
  let plateWidth = portrait
    ? Math.min(width - 32, width * 0.60, height * 0.32, 500)
    : Math.min(width - 40, height * 0.50, 500);
  plateWidth = Math.max(4, Math.min(Math.max(4, plateWidth), availableWidth));
  const plateHeight = Math.max(2, plateWidth * 0.405);
  const layout = counterLayout(String(currentCount), plateWidth, plateHeight);
  lockPlate.classList.toggle("is-compact", plateWidth < 300);
  renderPace();
  lockPlate.style.setProperty("--plate-w", plateWidth.toFixed(2) + "px");
  lockPlate.style.setProperty("--plate-h", plateHeight.toFixed(2) + "px");
  lockPlate.style.setProperty("--count-size", layout.size.toFixed(2) + "px");
  number.classList.toggle("is-multiline", layout.lines.length > 1);
  number.classList.toggle("is-hidden-count", layout.lines.length === 0);
  number.replaceChildren(...layout.lines.map((line) => {
    const span = document.createElement("span");
    span.textContent = line;
    return span;
  }));
}

function drawChains() {
  const width = window.innerWidth;
  const height = window.innerHeight;
  const plateRect = lockPlate.getBoundingClientRect();
  if (!width || !height || !plateRect.width) return;
  chainRails.replaceChildren();
  const beamHeight = Math.max(46, Math.min(108, Math.min(width, height) * 0.085));
  const left = plateRect.left;
  const top = plateRect.top;
  const plateW = plateRect.width;
  const plateH = plateRect.height;
  const anchorX = plateW * 0.18;
  const anchorY = plateH * 0.33;
  const overshoot = beamHeight * 1.1;
  const anchors = [
    [{x: left + anchorX, y: top + anchorY}, {x: -overshoot, y: -overshoot}],
    [{x: left + plateW - anchorX, y: top + anchorY}, {x: width + overshoot, y: -overshoot}],
    [{x: left + anchorX, y: top + plateH - anchorY}, {x: -overshoot, y: height + overshoot}],
    [{x: left + plateW - anchorX, y: top + plateH - anchorY}, {x: width + overshoot, y: height + overshoot}]
  ];
  anchors.forEach(([anchor, target], index) => {
    const dx = target.x - anchor.x;
    const dy = target.y - anchor.y;
    const distance = Math.hypot(dx, dy);
    if (distance < beamHeight) return;
    const angle = Math.atan2(dy, dx);
    const backstop = beamHeight * 0.72;
    const beam = document.createElement("div");
    beam.className = "chain-beam";
    beam.dataset.rail = String(index);
    beam.style.width = (distance + backstop + overshoot * 0.35).toFixed(2) + "px";
    beam.style.height = beamHeight.toFixed(2) + "px";
    beam.style.left = (anchor.x - Math.cos(angle) * backstop).toFixed(2) + "px";
    beam.style.top = (anchor.y - Math.sin(angle) * backstop - beamHeight / 2).toFixed(2) + "px";
    beam.style.transform = "rotate(" + (angle * 180 / Math.PI).toFixed(3) + "deg)";
    chainRails.appendChild(beam);
  });
}

function layoutAll() {
  layoutPlate();
  drawChains();
}

function scheduleLayout() {
  cancelAnimationFrame(resizeFrame);
  resizeFrame = requestAnimationFrame(layoutAll);
}

function triggerImpact() {
  lockPlate.classList.remove("is-impact");
  chainField.classList.remove("is-straining");
  void lockPlate.offsetWidth;
  lockPlate.classList.add("is-impact");
  chainField.classList.add("is-straining");
  clearTimeout(animationTimer);
  animationTimer = setTimeout(() => {
    lockPlate.classList.remove("is-impact");
    chainField.classList.remove("is-straining");
  }, 460);
}

function showHud(nextVisible) {
  hud.style.opacity = nextVisible ? "1" : "0";
  if (nextVisible && !visible) {
    hud.classList.remove("is-visible");
    void hud.offsetWidth;
    hud.classList.add("is-visible");
    clearTimeout(enterTimer);
    enterTimer = setTimeout(() => hud.classList.remove("is-visible"), 620);
  } else if (!nextVisible) {
    hud.classList.remove("is-visible");
  }
  visible = nextVisible;
}

function updateCount(nextCount, animate) {
  currentCount = nextCount;
  const released = currentCount === 0;
  lockPlate.classList.toggle("is-released", released);
  hud.classList.toggle("is-released", released);
  statusZh.textContent = released ? "已解除" : "封链中";
  statusEn.textContent = released ? "CHAIN RELEASED" : "CHAIN LOCKED";
  layoutAll();
  if (animate) {
    number.classList.remove("is-impact");
    void number.offsetWidth;
    number.classList.add("is-impact");
    triggerImpact();
    setTimeout(() => number.classList.remove("is-impact"), 320);
  }
}

function wait(milliseconds) {
  return new Promise((resolve) => setTimeout(resolve, milliseconds));
}

function renderPace() {
  const compact = lockPlate.classList.contains("is-compact");
  if (avgSpeedEl) {
    avgSpeedEl.textContent = (compact ? "均速 " : "近10分均速 ") + (lastAvgSpeed || "--");
  }
  if (etaEl) {
    etaEl.textContent = "预计 " + (lastEta || "--");
  }
}

function applyState(state) {
  const nextVisible = Boolean(state.locked && !state.hidden);
  const nextCount = Math.trunc(Number(state.count) || 0);
  const changed = lastCount !== null && lastCount !== nextCount;
  if (typeof state.avgSpeed === "string") lastAvgSpeed = state.avgSpeed;
  if (typeof state.eta === "string") lastEta = state.eta;
  showHud(nextVisible);
  if (changed || lastCount === null) {
    updateCount(nextCount, changed);
  } else {
    renderPace();
  }
  lastCount = nextCount;
}

async function drainStateQueue() {
  if (queueDraining) return;
  queueDraining = true;
  try {
    while (stateQueue.length) {
      const state = stateQueue.shift();
      const before = lastCount;
      applyState(state);
      if (stateQueue.length && before !== lastCount) await wait(72);
    }
  } finally {
    queueDraining = false;
  }
}

function enqueueState(state) {
  if (state.session && state.session !== lastSession) {
    lastSession = state.session;
    lastRevision = -1;
    stateQueue.length = 0;
  }
  const revision = Number(state.revision);
  if (Number.isFinite(revision) && revision < lastRevision) return;
  if (Number.isFinite(revision)) lastRevision = revision;
  stateQueue.push(state);
  if (stateQueue.length > 256) stateQueue.splice(0, stateQueue.length - 256);
  drainStateQueue();
}

async function pollState() {
  try {
    const query = token ? "?token=" + encodeURIComponent(token) : "";
    const response = await fetch("/state" + query, {cache: "no-store", credentials: "same-origin"});
    if (!response.ok) throw new Error("state unavailable");
    enqueueState(await response.json());
  } catch (_) {
    showHud(false);
  }
}

function stopPolling() {
  if (!pollTimer) return;
  clearInterval(pollTimer);
  pollTimer = 0;
}

function startPolling() {
  if (pollTimer) return;
  pollState();
  pollTimer = setInterval(pollState, 1000);
}

function startStateStream() {
  if (!window.EventSource) {
    startPolling();
    return;
  }
  const query = token ? "?token=" + encodeURIComponent(token) : "";
  eventSource = new EventSource("/events" + query);
  eventSource.addEventListener("state", (event) => {
    try {
      enqueueState(JSON.parse(event.data));
    } catch (_) {
      showHud(false);
    }
  });
  eventSource.onopen = stopPolling;
  eventSource.onerror = startPolling;
}

window.addEventListener("resize", scheduleLayout);
requestAnimationFrame(() => {
  layoutAll();
  startStateStream();
});
document.fonts?.ready.then(layoutAll);
</script>
</body>
</html>`

func emitState(id string) error {
	state := currentBrowserState()
	publishLiveState()
	return emit(ipc.Message{
		Type: "action",
		ID:   id,
		Payload: ipc.MustPayload(map[string]any{
			"revision":         state.Revision,
			"count":            state.Count,
			"locked":           state.Locked,
			"hidden":           state.Hidden,
			"resumeCountdown":  state.ResumeCountdown,
			"resumeSeconds":    state.ResumeSeconds,
			"mode":             state.Mode,
			"elevated":         state.Elevated,
			"uipiBlocked":      state.UIPIBlocked,
			"avgSpeed":         state.AvgSpeedText,
			"eta":              state.ETAText,
			"avgSpeedPerMin":   state.AvgSpeedPerMin,
			"etaSeconds":       state.ETASeconds,
			"browserSourceUrl": browserSourceURL(),
			"overlay":          state.OverlayDiagnostic,
			"input":            state.InputDiagnostic,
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
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	last := ""
	for range ticker.C {
		state := currentBrowserState()
		next := fmt.Sprintf(
			"%d/%d/%t/%t/%t/%d/%s/%s/%t/%t/%s/%s/%s/%s/%s",
			state.Revision,
			state.Count,
			state.Locked,
			state.Hidden,
			state.ResumeCountdown,
			state.ResumeSeconds,
			state.Mode,
			browserSourceURL(),
			state.Elevated,
			state.UIPIBlocked,
			state.AvgSpeedText,
			state.ETAText,
			state.Target,
			state.OverlayDiagnostic,
			state.InputDiagnostic,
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
		protocolLog("error", "把你电脑锁起来配置已损坏，原文件已备份为同目录 .corrupt-*.bak，已恢复默认并继续运行，请在底座中重新配置："+cfgErr.Error())
	} else if cfgErr != nil {
		protocolLog("error", "把你电脑锁起来默认配置写入失败（已在内存中生效），请检查数据目录权限："+cfgErr.Error())
	}
	restoredCount, restoreErr := configureRuntimeState(pluginDataPath("runtime-state.json"))
	defer flushRuntimeState()
	if restoreErr != nil {
		protocolLog("warn", "运行状态文件已损坏，原文件已备份为同目录 .corrupt-*.bak，将从空状态启动："+restoreErr.Error())
	} else if restoredCount > 0 {
		protocolLog("info", fmt.Sprintf("已恢复剩余次数 %d，启动时保持隐藏，点击“继续本轮”开始 10 秒倒计时", restoredCount))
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

	mux := http.NewServeMux()
	mux.HandleFunc("/overlay", overlayHandler)
	mux.HandleFunc("/assets/", overlayAssetHandler)
	mux.HandleFunc("/state", stateHandler)
	mux.HandleFunc("/events", stateEventsHandler)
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
		Handler:           localOverlayMiddleware(mux),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       5 * time.Second,
		// SSE responses are intentionally long-lived. Handler cancellation and
		// heartbeats provide liveness without a global write deadline.
		WriteTimeout: 0,
		IdleTimeout:  60 * time.Second,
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
		if err := waitNativeReady(3 * time.Second); err != nil {
			fmt.Fprintln(os.Stderr, "native init failed:", err)
			protocolLog("error", "把你电脑锁起来原生层初始化失败，插件退出："+err.Error())
			os.Exit(4)
		}
	}
	if isProcessElevated() {
		protocolLog("info", "把你电脑锁起来当前以管理员权限运行，可完整拦截管理员权限窗口键鼠")
	} else {
		protocolLog("info", "把你电脑锁起来当前以普通权限运行；若目标程序以管理员权限运行，请在底座点击「以管理员重启」")
	}
	_ = emit(ipc.Message{
		Type:    "ready",
		ID:      "r1",
		Payload: ipc.MustPayload(map[string]any{"plugin": "Srelm锁链整蛊", "version": pluginVersion}),
	})
	_ = emitState("state-init")
	go emitStateChanges()

	// Fast-path ping handling: read loop answers pong directly so slow business
	// commands or rule reloads can never stall base heartbeat probes. Commands
	// and events use separate queues with command priority so event floods
	// cannot drop host commands.
	commandCh := make(chan ipc.Message, 64)
	eventCh := make(chan ipc.Message, 256)
	shutdownCh := make(chan struct{}, 1)
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		handleMessage := func(m ipc.Message) error {
			switch m.Type {
			case "event":
				var e events.Event
				if err := json.Unmarshal(m.Payload, &e); err != nil {
					protocolLog("warn", "收到无法解析的事件已忽略："+err.Error())
					return nil
				}
				if err := validateIncomingEvent(e); err != nil {
					protocolLog("warn", "收到不合法事件已忽略："+err.Error())
					return nil
				}
				if isSeenEventID(e.ID) {
					protocolLog("debug", "重复事件已忽略："+e.ID)
					return nil
				}
				// Always record validated event IDs regardless of whether count changed,
				// preventing replay of zero-delta events from affecting a later round.
				recordSeenEventID(e.ID)
				changed := false
				nextCount := 0
				st.UpdateCount(func(current int) int {
					next := eventrules.ApplyRules(rs, e, int64(current))
					if next > math.MaxInt32 {
						next = math.MaxInt32
					} else if next < math.MinInt32 {
						next = math.MinInt32
					}
					changed = next != int64(current)
					nextCount = int(next)
					return int(next)
				})
				if changed {
					if nextCount <= 0 {
						cancelResumeCountdown()
					}
					syncHooks()
					return emitState(m.ID)
				}
				return nil
			case "command":
				var command pluginCommand
				if err := json.Unmarshal(m.Payload, &command); err != nil {
					msg := "无法解析命令：" + err.Error()
					protocolLog("warn", "收到无法解析的命令已忽略："+err.Error())
					return emit(ipc.Message{
						Type:    "action",
						ID:      m.ID,
						Payload: ipc.MustPayload(map[string]any{"error": msg}),
					})
				}
				switch command.Cmd {
				case "resume":
					startResumeCountdown()
				case "end":
					cancelResumeCountdown()
					st.EndRound()
					scheduleRuntimeStateSave()
					syncHooks()
					wakeOverlay()
				case "set-count":
					value, err := setCountValue(command)
					if err != nil {
						message := "设置数量失败：value 必须是非负整数"
						protocolLog("warn", message)
						return emit(ipc.Message{
							Type: "action",
							ID:   m.ID,
							Payload: ipc.MustPayload(map[string]any{
								"error": message,
							}),
						})
					}
					if value <= 0 {
						cancelResumeCountdown()
					}
					st.SetCount(value)
					scheduleRuntimeStateSave()
					syncHooks()
					wakeOverlay()
					protocolLog("info", fmt.Sprintf("剩余次数已手动设置为 %d", value))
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
					cfgPath := pluginDataPath("config.json")
					next, hasDiskToken, err := readPluginConfigWithTokenFlag(cfgPath)
					if err != nil {
						msg := "配置校验失败：" + err.Error()
						protocolLog("error", "reload config failed: "+err.Error())
						return emit(ipc.Message{
							Type: "action",
							ID:   m.ID,
							Payload: ipc.MustPayload(map[string]any{
								"error": msg,
							}),
						})
					}
					current := configSnapshot()
					if !hasDiskToken {
						if strings.TrimSpace(current.OverlayToken) != "" && current.OverlayToken != "srelm-chain" {
							next.OverlayToken = current.OverlayToken
						}
						if saveErr := savePluginConfigDirect(cfgPath, next); saveErr != nil {
							protocolLog("warn", "回写缺失的 overlayToken 失败："+saveErr.Error())
						}
					}
					restartRequired := next.OverlayPort != current.OverlayPort
					if restartRequired {
						next.OverlayPort = current.OverlayPort
						protocolLog("warn", "浏览器源端口变更需重启插件生效，已继续使用旧端口")
					}
					applyPluginConfig(next)
					syncHooks()
					protocolLog("info", "把你电脑锁起来配置已重载")
					if restartRequired {
						publishLiveState()
						state := currentBrowserState()
						return emit(ipc.Message{
							Type: "action",
							ID:   m.ID,
							Payload: ipc.MustPayload(map[string]any{
								"restartRequired":  true,
								"reason":           "overlayPort",
								"mode":             state.Mode,
								"browserSourceUrl": browserSourceURL(),
							}),
						})
					}
				}
				return emitState(m.ID)
			}
			return nil
		}

		drainPending := func() {
			dqCmd := commandCh
			dqEv := eventCh
			for {
				if dqCmd != nil {
					select {
					case m, ok := <-dqCmd:
						if ok {
							_ = handleMessage(m)
						} else {
							dqCmd = nil
						}
						continue
					default:
					}
				}
				if dqEv != nil {
					select {
					case m, ok := <-dqEv:
						if ok {
							_ = handleMessage(m)
						} else {
							dqEv = nil
						}
						continue
					default:
					}
				}
				return
			}
		}

		cmdQ := commandCh
		evQ := eventCh
		for cmdQ != nil || evQ != nil {
			if cmdQ != nil {
				select {
				case <-shutdownCh:
					drainPending()
					return
				case m, ok := <-cmdQ:
					if !ok {
						cmdQ = nil
						continue
					}
					_ = handleMessage(m)
					continue
				default:
				}
			}
			select {
			case <-shutdownCh:
				drainPending()
				return
			case m, ok := <-cmdQ:
				if !ok {
					cmdQ = nil
					continue
				}
				_ = handleMessage(m)
			case m, ok := <-evQ:
				if !ok {
					evQ = nil
					continue
				}
				_ = handleMessage(m)
			}
		}
	}()

	cleanup := func(waitWorker time.Duration) {
		select {
		case shutdownCh <- struct{}{}:
		default:
		}
		select {
		case <-workerDone:
		case <-time.After(waitWorker):
		}
		hooksOn.Store(false)
		cancelResumeCountdown()
		liveStateEvents.close()
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			shutdownContext, cancelShutdown := context.WithTimeout(context.Background(), 350*time.Millisecond)
			if err := srv.Shutdown(shutdownContext); err != nil {
				protocolLog("warn", "浏览器源 HTTP 服务停止超时："+err.Error())
			}
			cancelShutdown()
		}()
		if os.Getenv("CHAIN_NATIVE") != "0" {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if !stopHookThread(350 * time.Millisecond) {
					protocolLog("warn", "键鼠钩子线程未在超时内退出")
				}
			}()
			wg.Add(1)
			go func() {
				defer wg.Done()
				if !requestOverlayShutdown(350 * time.Millisecond) {
					protocolLog("warn", "覆盖层线程未在超时内退出")
				}
			}()
		}
		flushRuntimeState()
		doneCh := make(chan struct{})
		go func() {
			wg.Wait()
			close(doneCh)
		}()
		select {
		case <-doneCh:
		case <-time.After(450 * time.Millisecond):
		}
	}

	_ = ipc.ScanLinesRecovering(os.Stdin, func(m ipc.Message) error {
		switch m.Type {
		case "ping":
			return emit(ipc.Message{Type: "pong", ID: m.ID})
		case "shutdown":
			cleanup(1200 * time.Millisecond)
			os.Exit(0)
		case "command":
			select {
			case commandCh <- m:
			default:
				protocolLog("warn", "命令队列已满，已丢弃命令："+m.ID)
				_ = emit(ipc.Message{
					Type:    "action",
					ID:      m.ID,
					Payload: ipc.MustPayload(map[string]any{"error": "命令队列已满"}),
				})
			}
		case "event":
			select {
			case eventCh <- m:
			default:
				protocolLog("warn", "事件队列已满，已丢弃事件："+m.ID)
			}
		default:
			select {
			case commandCh <- m:
			default:
				protocolLog("warn", "消息队列已满，已丢弃消息："+m.Type)
			}
		}
		return nil
	}, func(line []byte, err error) {
		protocolLog("warn", "收到异常 IPC 行已跳过："+err.Error())
	})
	close(commandCh)
	close(eventCh)
	cleanup(250 * time.Millisecond)
}

func validateIncomingEvent(e events.Event) error {
	if e.SchemaVersion != events.SchemaVersion {
		return fmt.Errorf("unsupported schemaVersion: %d", e.SchemaVersion)
	}
	if strings.TrimSpace(e.ID) == "" {
		return fmt.Errorf("missing id")
	}
	if !events.ValidKind(e.Kind) {
		// Tolerant Reader: silently ignore unknown future event kinds instead of erroring.
		return fmt.Errorf("ignored unknown kind: %s", e.Kind)
	}
	if strings.TrimSpace(e.Source) == "" {
		return fmt.Errorf("missing source")
	}
	if _, err := time.Parse(time.RFC3339, e.TS); err != nil {
		return fmt.Errorf("bad ts: %w", err)
	}
	if e.User != nil {
		if e.User.UID <= 0 {
			return fmt.Errorf("user.uid must be positive")
		}
		if strings.TrimSpace(e.User.Uname) == "" {
			return fmt.Errorf("user.uname must not be empty")
		}
	}
	if e.Data == nil {
		return fmt.Errorf("missing data")
	}
	switch e.Kind {
	case "danmu":
		return requireEventText(e.Data, "text")
	case "gift":
		if err := requireEventText(e.Data, "giftName"); err != nil {
			return err
		}
		if val, exists := e.Data["blindGiftName"]; exists && val != nil {
			if _, ok := val.(string); !ok {
				return fmt.Errorf("data.blindGiftName must be a string")
			}
		}
		if err := requireEventIntRange(e.Data, "quantity", 1, math.MaxInt32); err != nil {
			return err
		}
		return requireEventNonNegativeNumber(e.Data, "unitPrice")
	case "guard":
		if err := requireEventIntRange(e.Data, "guardLevel", 0, 3); err != nil {
			return err
		}
		return requireEventIntRange(e.Data, "quantity", 1, math.MaxInt32)
	case "superchat":
		if err := requireEventText(e.Data, "text"); err != nil {
			return err
		}
		return requireEventNonNegativeNumber(e.Data, "amount")
	case "interact":
		return requireEventIntRange(e.Data, "msgType", 1, 6)
	case "system":
		if err := requireEventText(e.Data, "command"); err != nil {
			return err
		}
		if _, ok := e.Data["unknown"].(bool); !ok {
			return fmt.Errorf("data.unknown must be a boolean")
		}
	}
	return nil
}

func requireEventText(data map[string]any, key string) error {
	val, ok := data[key]
	if !ok {
		return fmt.Errorf("missing data.%s", key)
	}
	text, ok := val.(string)
	if !ok || strings.TrimSpace(text) == "" {
		return fmt.Errorf("data.%s must be a non-empty string", key)
	}
	return nil
}

func requireEventIntRange(data map[string]any, key string, minVal, maxVal int64) error {
	num, ok := eventNumber(data[key])
	if !ok || math.IsNaN(num) || math.IsInf(num, 0) || math.Trunc(num) != num {
		return fmt.Errorf("data.%s must be an integer", key)
	}
	if num < float64(minVal) || num > float64(maxVal) {
		return fmt.Errorf("data.%s is out of range", key)
	}
	return nil
}

func requireEventNonNegativeNumber(data map[string]any, key string) error {
	num, ok := eventNumber(data[key])
	if !ok || math.IsNaN(num) || math.IsInf(num, 0) || num < 0 {
		return fmt.Errorf("data.%s must be a non-negative number", key)
	}
	return nil
}

func eventNumber(value any) (float64, bool) {
	switch typed := value.(type) {
	case json.Number:
		n, err := typed.Float64()
		return n, err == nil
	case float64:
		return typed, true
	case float32:
		return float64(typed), true
	case int:
		return float64(typed), true
	case int64:
		return float64(typed), true
	default:
		return 0, false
	}
}
