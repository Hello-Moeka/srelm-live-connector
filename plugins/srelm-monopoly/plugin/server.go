package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	maxSSEClients       = 32
	fontRefreshCooldown = 10 * time.Second
)

//go:embed all:webdist
var embeddedWebDist embed.FS

var cjkFontKeywords = []string{
	"microsoft yahei",
	"simhei",
	"kaiti",
	"simsun",
	"fangsong",
	"dengxian",
	"youyuan",
	"nsimsun",
	"harmonyos",
	"alimama",
	"source han",
	"noto sans sc",
	"noto serif sc",
	"smiley sans",
	"misans",
	"pingfang",
	"fz",
	"st",
}

type sseHub struct {
	mu          sync.Mutex
	nextID      uint64
	closed      bool
	subscribers map[uint64]chan []byte
}

func newSSEHub() *sseHub {
	return &sseHub{subscribers: make(map[uint64]chan []byte)}
}

func (h *sseHub) Subscribe() (<-chan []byte, func(), bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || len(h.subscribers) >= maxSSEClients {
		return nil, nil, false
	}
	h.nextID++
	id := h.nextID
	ch := make(chan []byte, 64)
	h.subscribers[id] = ch
	cancel := func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if existing, ok := h.subscribers[id]; ok {
			delete(h.subscribers, id)
			close(existing)
		}
	}
	return ch, cancel, true
}

func (h *sseHub) CloseAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for id, ch := range h.subscribers {
		delete(h.subscribers, id)
		close(ch)
	}
}

func (h *sseHub) ClientCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subscribers)
}

func (h *sseHub) Broadcast(payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	for id, ch := range h.subscribers {
		select {
		case ch <- data:
		default:
			delete(h.subscribers, id)
			close(ch)
		}
	}
}

type monopolyServer struct {
	dataDir     string
	store       *stateStore
	hub         *sseHub
	avatars     *avatarProxy
	onStatePush func()

	fontFetchMu     sync.Mutex
	fontMu          sync.Mutex
	systemFonts     []string
	lastFontRefresh time.Time
	webFS           fs.FS
}

func newMonopolyServer(dataDir string, store *stateStore, onStatePush func()) *monopolyServer {
	sub, err := fs.Sub(embeddedWebDist, "webdist")
	if err != nil {
		sub = embeddedWebDist
	}
	return &monopolyServer{
		dataDir:     dataDir,
		store:       store,
		hub:         newSSEHub(),
		avatars:     newAvatarProxy(),
		onStatePush: onStatePush,
		webFS:       sub,
	}
}

func (s *monopolyServer) Listen(startPort int) (net.Listener, int, error) {
	if startPort < 1024 || startPort > 65535 {
		startPort = 17890
	}
	for port := startPort; port <= 65535; port++ {
		ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
		if err == nil {
			return ln, port, nil
		}
	}
	return nil, 0, fmt.Errorf("no free local port starting from %d", startPort)
}

func isLoopbackHost(hostPort string) bool {
	trimmed := strings.TrimSpace(hostPort)
	if trimmed == "" {
		return false
	}
	host := trimmed
	if h, _, err := net.SplitHostPort(trimmed); err == nil {
		host = h
	}
	host = strings.TrimPrefix(strings.TrimSuffix(host, "]"), "[")
	return host == "127.0.0.1" || strings.EqualFold(host, "localhost") || host == "::1"
}

func localSecurityMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isLoopbackHost(r.Host) {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
			if strings.EqualFold(origin, "null") {
				http.Error(w, "forbidden origin", http.StatusForbidden)
				return
			}
			parsed, err := url.Parse(origin)
			if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || !isLoopbackHost(parsed.Host) {
				http.Error(w, "forbidden origin", http.StatusForbidden)
				return
			}
		}
		if sfs := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))); sfs != "" {
			if sfs != "same-origin" && sfs != "same-site" && sfs != "none" {
				http.Error(w, "forbidden cross-site request", http.StatusForbidden)
				return
			}
		}
		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			if r.URL.Path != "/api/font" {
				ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
				if !strings.HasPrefix(ct, "application/json") {
					http.Error(w, "unsupported media type", http.StatusUnsupportedMediaType)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *monopolyServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/state", s.handleState)
	mux.HandleFunc("/api/config", s.handleConfig)
	mux.HandleFunc("/api/session", s.handleSession)
	mux.HandleFunc("/api/roll", s.handleRoll)
	mux.HandleFunc("/api/events", s.handleEvents)
	mux.HandleFunc("/api/font", s.handleFont)
	mux.HandleFunc("/api/system-fonts", s.handleSystemFonts)
	mux.Handle("/api/avatar", s.avatars)
	mux.HandleFunc("/api/health", s.handleHealth)
	mux.HandleFunc("/", s.handleStatic)
	return localSecurityMiddleware(mux)
}

func setNoCacheHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, proxy-revalidate")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Expires", "0")
	w.Header().Set("X-Content-Type-Options", "nosniff")
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	setNoCacheHeaders(w)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *monopolyServer) BroadcastStateSync(senderID string, state GameState) {
	s.hub.Broadcast(map[string]any{
		"type":     "STATE_SYNC",
		"senderId": senderID,
		"state":    state,
		"clients":  s.hub.ClientCount(),
	})
}

func (s *monopolyServer) handleHealth(w http.ResponseWriter, r *http.Request) {
	tiles, players, rolls := s.store.StatsSnapshot()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"tiles":          tiles,
		"players":        players,
		"totalRollsLeft": rolls,
		"clients":        s.hub.ClientCount(),
	})
}

func (s *monopolyServer) handleState(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		st, hasSaved := s.store.Snapshot()
		var stateOut any
		if hasSaved {
			stateOut = st
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"initialized": hasSaved,
			"state":       stateOut,
			"clients":     s.hub.ClientCount(),
		})
	case http.MethodPost:
		raw, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		var body struct {
			SenderID           string          `json:"senderId"`
			BaseConfigRevision uint64          `json:"baseConfigRevision"`
			BaseSessionRev     uint64          `json:"baseSessionRevision"`
			Force              bool            `json:"force"`
			State              json.RawMessage `json:"state"`
		}
		if err := json.Unmarshal(raw, &body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		if len(body.State) > 0 && string(body.State) != "null" {
			force := body.Force
			saved, err := s.store.SetStateRawChecked(body.State, body.BaseConfigRevision, body.BaseSessionRev, force)
			if err != nil {
				if errors.Is(err, ErrRevisionConflict) {
					writeJSON(w, http.StatusConflict, map[string]any{
						"ok":       false,
						"conflict": true,
						"error":    err.Error(),
						"state":    saved,
						"clients":  s.hub.ClientCount(),
					})
					return
				}
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
				return
			}
			sender := body.SenderID
			if sender == "" {
				sender = "server"
			}
			s.BroadcastStateSync(sender, saved)
			if s.onStatePush != nil {
				s.onStatePush()
			}
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": saved, "clients": s.hub.ClientCount()})
			return
		}
		current, _ := s.store.Snapshot()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": current, "clients": s.hub.ClientCount()})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *monopolyServer) handleConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	var body struct {
		SenderID           string          `json:"senderId"`
		BaseConfigRevision uint64          `json:"baseConfigRevision"`
		Config             *MonopolyConfig `json:"config"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if body.Config == nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "missing config"})
		return
	}
	saved, err := s.store.UpdateConfig(*body.Config, body.BaseConfigRevision)
	if err != nil {
		if errors.Is(err, ErrRevisionConflict) {
			writeJSON(w, http.StatusConflict, map[string]any{
				"ok":       false,
				"conflict": true,
				"error":    err.Error(),
				"state":    saved,
				"clients":  s.hub.ClientCount(),
			})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sender := body.SenderID
	if sender == "" {
		sender = "server"
	}
	s.BroadcastStateSync(sender, saved)
	if s.onStatePush != nil {
		s.onStatePush()
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": saved, "clients": s.hub.ClientCount()})
}

func (s *monopolyServer) handleSession(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	var body struct {
		SenderID           string           `json:"senderId"`
		BaseSessionRev     uint64           `json:"baseSessionRevision"`
		Session            *MonopolySession `json:"session"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if body.Session == nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "missing session"})
		return
	}
	saved, err := s.store.UpdateSession(*body.Session, body.BaseSessionRev)
	if err != nil {
		if errors.Is(err, ErrRevisionConflict) {
			writeJSON(w, http.StatusConflict, map[string]any{
				"ok":       false,
				"conflict": true,
				"error":    err.Error(),
				"state":    saved,
				"clients":  s.hub.ClientCount(),
			})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sender := body.SenderID
	if sender == "" {
		sender = "server"
	}
	s.BroadcastStateSync(sender, saved)
	if s.onStatePush != nil {
		s.onStatePush()
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": saved, "clients": s.hub.ClientCount()})
}

func (s *monopolyServer) handleRoll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	var body struct {
		SenderID       string           `json:"senderId"`
		BaseSessionRev uint64           `json:"baseSessionRevision"`
		Session        *MonopolySession `json:"session"`
		State          json.RawMessage  `json:"state"`
		RollEvent      json.RawMessage  `json:"rollEvent"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	var saved GameState
	if body.Session != nil {
		saved, err = s.store.UpdateSession(*body.Session, body.BaseSessionRev)
		if err != nil {
			if errors.Is(err, ErrRevisionConflict) {
				writeJSON(w, http.StatusConflict, map[string]any{
					"ok":       false,
					"conflict": true,
					"error":    err.Error(),
					"state":    saved,
					"clients":  s.hub.ClientCount(),
				})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
	} else if len(body.State) > 0 && string(body.State) != "null" {
		var legacySess MonopolySession
		if uerr := json.Unmarshal(body.State, &legacySess); uerr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": uerr.Error()})
			return
		}
		saved, err = s.store.UpdateSession(legacySess, body.BaseSessionRev)
		if err != nil {
			if errors.Is(err, ErrRevisionConflict) {
				writeJSON(w, http.StatusConflict, map[string]any{
					"ok":       false,
					"conflict": true,
					"error":    err.Error(),
					"state":    saved,
					"clients":  s.hub.ClientCount(),
				})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
	} else {
		saved, _ = s.store.Snapshot()
	}
	sender := body.SenderID
	if sender == "" {
		sender = "server"
	}
	s.hub.Broadcast(map[string]any{
		"type":      "ROLL_TRIGGER",
		"senderId":  sender,
		"state":     saved,
		"rollEvent": body.RollEvent,
		"clients":   s.hub.ClientCount(),
	})
	if s.onStatePush != nil {
		s.onStatePush()
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": saved, "clients": s.hub.ClientCount()})
}

func (s *monopolyServer) handleEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	updates, cancel, ok := s.hub.Subscribe()
	if !ok {
		http.Error(w, "too many active event subscribers", http.StatusServiceUnavailable)
		return
	}
	defer func() {
		cancel()
		s.hub.Broadcast(map[string]any{
			"type":    "CLIENTS_COUNT",
			"clients": s.hub.ClientCount(),
		})
		if s.onStatePush != nil {
			s.onStatePush()
		}
	}()

	setNoCacheHeaders(w)
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	_, _ = io.WriteString(w, ": connected\n\n")
	if st, hasSaved := s.store.Snapshot(); hasSaved {
		payload, _ := json.Marshal(map[string]any{
			"type":     "STATE_SYNC",
			"senderId": "server-init",
			"state":    st,
			"clients":  s.hub.ClientCount(),
		})
		_, _ = fmt.Fprintf(w, "event: sync\ndata: %s\n\n", payload)
	}
	flusher.Flush()

	s.hub.Broadcast(map[string]any{
		"type":    "CLIENTS_COUNT",
		"clients": s.hub.ClientCount(),
	})
	if s.onStatePush != nil {
		s.onStatePush()
	}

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
			if _, err := fmt.Fprintf(w, "event: sync\ndata: %s\n\n", payload); err != nil {
				return
			}
			flusher.Flush()
		case <-heartbeat.C:
			if _, err := io.WriteString(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func inferFontMime(fileName string) string {
	lower := strings.ToLower(fileName)
	switch {
	case strings.HasSuffix(lower, ".woff2"):
		return "font/woff2"
	case strings.HasSuffix(lower, ".woff"):
		return "font/woff"
	case strings.HasSuffix(lower, ".otf"):
		return "font/otf"
	default:
		return "font/ttf"
	}
}

func (s *monopolyServer) handleFont(w http.ResponseWriter, r *http.Request) {
	fontFile := filepath.Join(s.dataDir, "custom-font.bin")
	metaFile := filepath.Join(s.dataDir, "custom-font.json")

	switch r.Method {
	case http.MethodGet:
		metaBytes, err := os.ReadFile(metaFile)
		if err != nil {
			setNoCacheHeaders(w)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var meta struct {
			FileName string `json:"fileName"`
			Mime     string `json:"mime"`
		}
		if json.Unmarshal(metaBytes, &meta) != nil {
			meta.Mime = "font/ttf"
		}
		bin, err := os.ReadFile(fontFile)
		if err != nil {
			setNoCacheHeaders(w)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		setNoCacheHeaders(w)
		if meta.Mime == "" {
			meta.Mime = "font/ttf"
		}
		w.Header().Set("Content-Type", meta.Mime)
		w.Header().Set("Content-Length", strconv.Itoa(len(bin)))
		_, _ = w.Write(bin)
	case http.MethodPost:
		bin, err := io.ReadAll(io.LimitReader(r.Body, (20<<20)+1))
		if err != nil || len(bin) == 0 || len(bin) > (20<<20) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "font payload invalid or > 20 MiB"})
			return
		}
		fileName := r.URL.Query().Get("name")
		if strings.TrimSpace(fileName) == "" {
			fileName = "custom-font.ttf"
		}
		mimeType := inferFontMime(fileName)
		if err := writeFileAtomic(fontFile, bin, 0600); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		metaRaw, err := json.Marshal(map[string]string{"fileName": fileName, "mime": mimeType})
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		if err := writeFileAtomic(metaFile, metaRaw, 0600); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}

		writeJSON(w, http.StatusOK, map[string]any{
			"ok":       true,
			"url":      fmt.Sprintf("/api/font?v=%d", time.Now().UnixMilli()),
			"fileName": fileName,
		})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func isCjkPriorityFont(name string) bool {
	for _, r := range name {
		if r >= 0x4e00 && r <= 0x9fa5 {
			return true
		}
	}
	lower := strings.ToLower(name)
	for _, kw := range cjkFontKeywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

func (s *monopolyServer) handleSystemFonts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	forceRefresh := r.URL.Query().Get("refresh") == "1"

	s.fontMu.Lock()
	cached := s.systemFonts
	lastRefresh := s.lastFontRefresh
	s.fontMu.Unlock()

	if cached != nil && (!forceRefresh || (!lastRefresh.IsZero() && time.Since(lastRefresh) < fontRefreshCooldown)) {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":    true,
			"total": len(cached),
			"fonts": cached,
		})
		return
	}

	if runtime.GOOS != "windows" {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "total": 0, "fonts": []string{}})
		return
	}

	s.fontFetchMu.Lock()
	defer s.fontFetchMu.Unlock()

	s.fontMu.Lock()
	cached = s.systemFonts
	lastRefresh = s.lastFontRefresh
	s.fontMu.Unlock()
	if cached != nil && (!forceRefresh || (!lastRefresh.IsZero() && time.Since(lastRefresh) < fontRefreshCooldown)) {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":    true,
			"total": len(cached),
			"fonts": cached,
		})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	psCmd := "[Console]::OutputEncoding=[System.Text.Encoding]::UTF8; Add-Type -AssemblyName System.Drawing; (New-Object System.Drawing.Text.InstalledFontCollection).Families | ForEach-Object { $_.Name }"
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", psCmd)
	configureHiddenCmd(cmd)
	out, err := cmd.Output()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"ok":    false,
			"total": 0,
			"fonts": []string{},
			"error": "扫描系统字体失败",
		})
		return
	}

	unique := make(map[string]struct{})
	for _, line := range strings.Split(string(out), "\n") {
		name := strings.TrimSpace(line)
		if name == "" || strings.HasPrefix(name, "@") {
			continue
		}
		unique[name] = struct{}{}
	}
	sorted := make([]string, 0, len(unique))
	for name := range unique {
		sorted = append(sorted, name)
	}
	sort.Slice(sorted, func(i, j int) bool {
		ai := isCjkPriorityFont(sorted[i])
		aj := isCjkPriorityFont(sorted[j])
		if ai != aj {
			return ai
		}
		return strings.ToLower(sorted[i]) < strings.ToLower(sorted[j])
	})

	s.fontMu.Lock()
	s.systemFonts = sorted
	s.lastFontRefresh = time.Now()
	s.fontMu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"total": len(sorted),
		"fonts": sorted,
	})
}

func (s *monopolyServer) handleStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	reqPath := strings.TrimPrefix(r.URL.Path, "/")
	if reqPath == "" {
		reqPath = "index.html"
	}
	reqPath = filepath.ToSlash(filepath.Clean(reqPath))
	if strings.HasPrefix(reqPath, "..") {
		http.NotFound(w, r)
		return
	}

	f, err := s.webFS.Open(reqPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) && !strings.Contains(reqPath, ".") {
			reqPath = "index.html"
			f, err = s.webFS.Open(reqPath)
		}
		if err != nil {
			http.NotFound(w, r)
			return
		}
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil || info.IsDir() {
		reqPath = "index.html"
		f2, err2 := s.webFS.Open(reqPath)
		if err2 != nil {
			http.NotFound(w, r)
			return
		}
		defer f2.Close()
		f = f2
	}

	data, err := io.ReadAll(f)
	if err != nil {
		http.Error(w, "read failed", http.StatusInternalServerError)
		return
	}

	ext := filepath.Ext(reqPath)
	ctype := mime.TypeByExtension(ext)
	if ctype == "" {
		ctype = "application/octet-stream"
	}
	if strings.EqualFold(reqPath, "index.html") {
		setNoCacheHeaders(w)
		ctype = "text/html; charset=utf-8"
	} else {
		w.Header().Set("Cache-Control", "public, max-age=86400, immutable")
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", ctype)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(data)
}
