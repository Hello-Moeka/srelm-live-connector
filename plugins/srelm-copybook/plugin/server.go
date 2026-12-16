package main

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

//go:embed all:webdist
var embeddedWebDist embed.FS

type wsClient struct {
	conn      *websocket.Conn
	sendCh    chan []byte
	closeOnce sync.Once
	isOverlay bool
}

func (c *wsClient) closeSend() {
	c.closeOnce.Do(func() {
		close(c.sendCh)
	})
}

type CopybookServer struct {
	mgr          *CopybookManager
	catalog      *StrokeCatalog
	dataDir      string
	avatarProxy  *avatarProxy
	httpServer   *http.Server
	handler      http.Handler
	port         int
	browserURL   string
	httpBase     string
	wsURL        string
	shuttingDown atomic.Bool

	wsMu      sync.Mutex
	wsClients map[*wsClient]struct{}
	upgrader  websocket.Upgrader

	fontsMu     sync.Mutex
	cachedFonts []string
}

func startCopybookServer(preferredPort int, dataDir string, mgr *CopybookManager, catalog *StrokeCatalog, ipcLog func(string, string)) (*CopybookServer, error) {
	if preferredPort < minBrowserPort || preferredPort > maxBrowserPort {
		preferredPort = defaultBrowserPort
	}

	var ln net.Listener
	var actualPort int
	var lastErr error
	for offset := 0; offset < 50; offset++ {
		candidate := preferredPort + offset
		if candidate > maxBrowserPort {
			candidate = minBrowserPort + (candidate - maxBrowserPort - 1)
		}
		l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", candidate))
		if err == nil {
			ln = l
			actualPort = candidate
			break
		}
		lastErr = err
	}
	if ln == nil {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return nil, fmt.Errorf("listen local http server: %w (last=%v)", err, lastErr)
		}
		ln = l
		actualPort = l.Addr().(*net.TCPAddr).Port
	}

	if actualPort != preferredPort && strings.TrimSpace(dataDir) != "" {
		if err := persistBrowserPortConfig(dataDir, actualPort); err != nil {
			if ipcLog != nil {
				ipcLog("warn", fmt.Sprintf("端口顺延至 %d 后回写 config.json 失败: %v", actualPort, err))
			}
		} else if ipcLog != nil {
			ipcLog("info", fmt.Sprintf("端口 %d 被占用，已自动顺延至 %d 并回写 config.json", preferredPort, actualPort))
		}
	}

	httpBase := fmt.Sprintf("http://127.0.0.1:%d", actualPort)
	browserURL := httpBase + "/?mode=overlay"
	wsURL := fmt.Sprintf("ws://127.0.0.1:%d/ws", actualPort)

	srv := &CopybookServer{
		mgr:         mgr,
		catalog:     catalog,
		dataDir:     dataDir,
		avatarProxy: newAvatarProxy(),
		port:        actualPort,
		browserURL:  browserURL,
		httpBase:    httpBase,
		wsURL:       wsURL,
		wsClients:   make(map[*wsClient]struct{}),
		upgrader: websocket.Upgrader{
			ReadBufferSize:  8192,
			WriteBufferSize: 8192,
			CheckOrigin: func(r *http.Request) bool {
				return isAllowedLocalOrigin(r.Header.Get("Origin"))
			},
		},
	}

	srv.buildHandler()
	srv.httpServer = &http.Server{
		Handler:           srv.handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		if err := srv.httpServer.Serve(ln); err != nil && err != http.ErrServerClosed {
			if ipcLog != nil {
				ipcLog("error", fmt.Sprintf("HTTP 服务异常退出: %v", err))
			}
		}
	}()

	return srv, nil
}

func (s *CopybookServer) Handler() http.Handler {
	return s.handler
}

func (s *CopybookServer) WebAssets() fs.FS {
	sub, err := fs.Sub(embeddedWebDist, "webdist")
	if err != nil {
		return embeddedWebDist
	}
	return sub
}

func (s *CopybookServer) BrowserURL() string {
	return s.browserURL
}

func (s *CopybookServer) Broadcast(msgType string, payload any) {
	s.broadcastExcept(nil, msgType, payload)
}

func (s *CopybookServer) broadcastExcept(sender *wsClient, msgType string, payload any) {
	msg := map[string]any{
		"type": msgType,
		"data": payload,
	}
	raw, err := json.Marshal(msg)
	if err != nil {
		return
	}
	s.wsMu.Lock()
	defer s.wsMu.Unlock()
	for c := range s.wsClients {
		if c == sender {
			continue
		}
		select {
		case c.sendCh <- raw:
		default:
			// Drop slow client frame rather than blocking state machine
		}
	}
}

func (s *CopybookServer) Shutdown(ctx context.Context) error {
	s.shuttingDown.Store(true)
	s.wsMu.Lock()
	for c := range s.wsClients {
		_ = c.conn.Close()
		c.closeSend()
		delete(s.wsClients, c)
	}
	s.wsMu.Unlock()
	if s.httpServer != nil {
		return s.httpServer.Shutdown(ctx)
	}
	return nil
}

func (s *CopybookServer) buildHandler() {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/runtime", s.handleRuntime)
	mux.HandleFunc("/api/state", s.handleState)
	mux.HandleFunc("/api/char/complete", s.handleCompleteChar)
	mux.HandleFunc("/api/char/skip", s.handleSkipChar)
	mux.HandleFunc("/api/card/select", s.handleSelectCard)
	mux.HandleFunc("/api/card/seal", s.handleSealCard)
	mux.HandleFunc("/api/card/delete", s.handleDeleteCard)
	mux.HandleFunc("/api/card/manual", s.handleManualCard)
	mux.HandleFunc("/api/queue/clear", s.handleClearQueue)
	mux.HandleFunc("/api/settings", s.handleSettings)
	mux.HandleFunc("/api/rules", s.handleRules)
	mux.HandleFunc("/api/strokes", s.handleStrokes)
	mux.HandleFunc("/api/system-fonts", s.handleSystemFonts)
	mux.HandleFunc("/api/custom-font", s.handleCustomFont)
	mux.Handle("/api/avatar", s.avatarProxy)
	mux.HandleFunc("/ws", s.handleWS)

	subFS := s.WebAssets()
	fileServer := http.FileServer(http.FS(subFS))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "" || p == "index.html" {
			s.serveIndexHTML(w, subFS)
			return
		}
		if _, err := fs.Stat(subFS, p); err == nil {
			fileServer.ServeHTTP(w, r)
			return
		}
		s.serveIndexHTML(w, subFS)
	})

	s.handler = withLocalCORS(mux)
}

func (s *CopybookServer) serveIndexHTML(w http.ResponseWriter, subFS fs.FS) {
	data, err := fs.ReadFile(subFS, "index.html")
	if err != nil {
		http.Error(w, "missing index.html", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	_, _ = w.Write(data)
}

func (s *CopybookServer) handleRuntime(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	snap := s.mgr.Snapshot()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"httpBase":         s.httpBase,
		"wsUrl":            s.wsURL,
		"browserSourceUrl": s.browserURL,
		"isDesktop":        snap.IsDesktop,
		"alwaysOnTop":      snap.Settings.AlwaysOnTop,
	})
}

func (s *CopybookServer) handleState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"state": s.mgr.Snapshot(),
	})
}

func (s *CopybookServer) handleCompleteChar(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		CardID    string      `json:"cardId"`
		CharIndex int         `json:"charIndex"`
		Strokes   []InkStroke `json:"strokes"`
	}
	if err := decodeJSONBody(r, &req, 4*1024*1024); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	snap, err := s.mgr.CompleteChar(req.CardID, req.CharIndex, req.Strokes)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": snap})
}

func (s *CopybookServer) handleSkipChar(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		CardID    string `json:"cardId"`
		CharIndex int    `json:"charIndex"`
	}
	if err := decodeJSONBody(r, &req, 64*1024); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	snap, err := s.mgr.SkipChar(req.CardID, req.CharIndex)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": snap})
}

func (s *CopybookServer) handleSelectCard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		CardID    string `json:"cardId"`
		CharIndex int    `json:"charIndex"`
	}
	if err := decodeJSONBody(r, &req, 64*1024); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	snap, err := s.mgr.SelectActive(req.CardID, req.CharIndex)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": snap})
}

func (s *CopybookServer) handleSealCard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		CardID string `json:"cardId"`
	}
	if err := decodeJSONBody(r, &req, 64*1024); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	snap, err := s.mgr.SealCard(req.CardID)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": snap})
}

func (s *CopybookServer) handleDeleteCard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		CardID string `json:"cardId"`
	}
	if err := decodeJSONBody(r, &req, 64*1024); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	snap, err := s.mgr.DeleteCard(req.CardID)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": snap})
}

func (s *CopybookServer) handleManualCard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		UName string `json:"uname"`
		Text  string `json:"text"`
	}
	if err := decodeJSONBody(r, &req, 256*1024); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	snap, err := s.mgr.AddManualCard(req.UName, req.Text)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": snap})
}

func (s *CopybookServer) handleClearQueue(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	snap := s.mgr.ClearQueue()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": snap})
}

func (s *CopybookServer) handleSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req CopybookSettings
	if err := decodeJSONBody(r, &req, 128*1024); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	snap := s.mgr.UpdateSettings(req)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": snap})
}

func (s *CopybookServer) handleRules(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		snap := s.mgr.Snapshot()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "rules": snap.Rules})
		return
	}
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		Rules []Rule `json:"rules"`
	}
	if err := decodeJSONBody(r, &req, 512*1024); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	snap, err := s.mgr.SaveRules(req.Rules)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": snap, "rules": snap.Rules})
}

func (s *CopybookServer) handleStrokes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	ch := strings.TrimSpace(r.URL.Query().Get("char"))
	raw, ok := s.catalog.GetCharJSON(ch)
	if !ok {
		writeJSONError(w, http.StatusNotFound, "stroke data not found")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func (s *CopybookServer) handleSystemFonts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	forceRefresh := r.URL.Query().Get("refresh") == "1"
	fonts := s.listSystemFonts(forceRefresh)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"fonts": fonts,
	})
}

func (s *CopybookServer) listSystemFonts(force bool) []string {
	s.fontsMu.Lock()
	if !force && len(s.cachedFonts) > 0 {
		out := append([]string(nil), s.cachedFonts...)
		s.fontsMu.Unlock()
		return out
	}
	s.fontsMu.Unlock()

	defaults := []string{"KaiTi", "FangSong", "SimSun", "SimHei", "Microsoft YaHei", "STKaiti"}
	if runtime.GOOS != "windows" {
		return defaults
	}

	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	psCmd := "[Console]::OutputEncoding=[System.Text.Encoding]::UTF8; Add-Type -AssemblyName System.Drawing; (New-Object System.Drawing.Text.InstalledFontCollection).Families | ForEach-Object { $_.Name }"
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", psCmd)
	hideCmdWindow(cmd)
	outBytes, err := cmd.Output()
	if err != nil {
		return defaults
	}
	seen := make(map[string]bool)
	var priority, others []string
	for _, line := range strings.Split(string(outBytes), "\n") {
		name := strings.TrimSpace(line)
		if name == "" || strings.HasPrefix(name, "@") || seen[name] {
			continue
		}
		seen[name] = true
		if isCJKFontName(name) {
			priority = append(priority, name)
		} else {
			others = append(others, name)
		}
	}
	sort.Strings(priority)
	sort.Strings(others)
	merged := append(priority, others...)
	if len(merged) == 0 {
		merged = defaults
	}

	s.fontsMu.Lock()
	s.cachedFonts = merged
	s.fontsMu.Unlock()
	return merged
}

func isCJKFontName(name string) bool {
	for _, r := range name {
		if r >= 0x4e00 && r <= 0x9fff {
			return true
		}
	}
	low := strings.ToLower(name)
	for _, kw := range []string{"kaiti", "simsun", "simhei", "fangsong", "yahei", "dengxian", "youyuan", "source han", "noto", "harmonyos", "misans", "pingfang", "st"} {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return false
}

func (s *CopybookServer) handleCustomFont(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if strings.TrimSpace(s.dataDir) == "" {
			http.NotFound(w, r)
			return
		}
		binPath := filepath.Join(s.dataDir, "custom-font.bin")
		bin, err := os.ReadFile(binPath)
		if err != nil || len(bin) == 0 {
			http.NotFound(w, r)
			return
		}
		mime := "font/ttf"
		if snap := s.mgr.Snapshot(); snap.CustomFont != nil && snap.CustomFont.Mime != "" {
			mime = snap.CustomFont.Mime
		}
		w.Header().Set("Content-Type", mime)
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(bin)
	case http.MethodPost:
		const maxFontBytes = 20 << 20
		bin, err := io.ReadAll(io.LimitReader(r.Body, maxFontBytes+1))
		if err != nil || len(bin) == 0 || len(bin) > maxFontBytes {
			writeJSONError(w, http.StatusBadRequest, "字体文件无效或超过 20 MiB")
			return
		}
		fileName := strings.TrimSpace(r.URL.Query().Get("name"))
		if fileName == "" {
			fileName = "custom-font.ttf"
		}
		fileName = filepath.Base(fileName)
		mime := inferFontMime(fileName)
		meta, err := s.mgr.SaveCustomFont(fileName, mime, bin)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "customFont": meta})
	case http.MethodDelete:
		s.mgr.ClearCustomFont()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func inferFontMime(name string) string {
	low := strings.ToLower(name)
	switch {
	case strings.HasSuffix(low, ".woff2"):
		return "font/woff2"
	case strings.HasSuffix(low, ".woff"):
		return "font/woff"
	case strings.HasSuffix(low, ".otf"):
		return "font/otf"
	default:
		return "font/ttf"
	}
}

func (s *CopybookServer) handleWS(w http.ResponseWriter, r *http.Request) {
	if s.shuttingDown.Load() {
		http.Error(w, "server shutting down", http.StatusServiceUnavailable)
		return
	}
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	isOverlay := r.URL.Query().Get("client") == "overlay"
	client := &wsClient{
		conn:      conn,
		sendCh:    make(chan []byte, 64),
		isOverlay: isOverlay,
	}

	s.wsMu.Lock()
	if s.shuttingDown.Load() {
		s.wsMu.Unlock()
		_ = conn.Close()
		return
	}
	s.wsClients[client] = struct{}{}
	overlayCount := s.countOverlayClientsLocked()
	s.wsMu.Unlock()
	s.mgr.SetClientsCount(overlayCount)

	// Send initial full snapshot
	if initRaw, err := json.Marshal(map[string]any{
		"type": "state_sync",
		"data": s.mgr.Snapshot(),
	}); err == nil {
		select {
		case client.sendCh <- initRaw:
		default:
		}
	}

	// Writer goroutine
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(20 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case msg, ok := <-client.sendCh:
				if !ok {
					return
				}
				_ = conn.SetWriteDeadline(time.Now().Add(4 * time.Second))
				if err := conn.WriteMessage(websocket.TextMessage, msg); err != nil {
					return
				}
			case <-ticker.C:
				_ = conn.SetWriteDeadline(time.Now().Add(4 * time.Second))
				if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
					return
				}
			}
		}
	}()

	// Reader loop
	conn.SetReadLimit(512 * 1024)
	for {
		_, msgBytes, err := conn.ReadMessage()
		if err != nil {
			break
		}
		var env struct {
			Type string          `json:"type"`
			Data json.RawMessage `json:"data"`
		}
		if json.Unmarshal(msgBytes, &env) != nil {
			continue
		}
		if env.Type == "live_stroke" && len(env.Data) > 0 {
			var stroke LiveStrokeBroadcast
			if json.Unmarshal(env.Data, &stroke) == nil && isValidLiveStroke(stroke) {
				s.broadcastExcept(client, "live_stroke", stroke)
			}
		}
	}

	s.wsMu.Lock()
	delete(s.wsClients, client)
	overlayCount = s.countOverlayClientsLocked()
	s.wsMu.Unlock()
	client.closeSend()
	_ = conn.Close()
	<-done
	s.mgr.SetClientsCount(overlayCount)
}

func isValidLiveStroke(s LiveStrokeBroadcast) bool {
	if len(s.Strokes) > 128 {
		return false
	}
	for _, st := range s.Strokes {
		if len(st.Points) > 2000 {
			return false
		}
	}
	return true
}

func (s *CopybookServer) countOverlayClientsLocked() int {
	n := 0
	for c := range s.wsClients {
		if c.isOverlay {
			n++
		}
	}
	return n
}

func decodeJSONBody(r *http.Request, dst any, maxBytes int64) error {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBytes+1))
	if err != nil {
		return err
	}
	if int64(len(body)) > maxBytes {
		return fmt.Errorf("request body too large")
	}
	if err := json.Unmarshal(body, dst); err != nil {
		return fmt.Errorf("invalid json: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		http.Error(w, "encode error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{
		"ok":    false,
		"error": msg,
	})
}

func isAllowedLocalOrigin(rawOrigin string) bool {
	origin := strings.TrimSpace(rawOrigin)
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed == nil {
		return false
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" && scheme != "wails" {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	switch host {
	case "127.0.0.1", "localhost", "::1", "wails.localhost":
		return true
	default:
		return false
	}
}

func withLocalCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin != "" {
			if !isAllowedLocalOrigin(origin) {
				writeJSONError(w, http.StatusForbidden, "forbidden origin")
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
