package server

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"srelm-bomb/internal/game"
)

const (
	eventBufferTTL        = 5 * time.Minute
	eventBufferMax        = 256
	clientQueueCapacity   = 64
	maxSSEClients         = 32
	maxWriteReadDeadline  = 15 * time.Second
	bombTokenCookiePrefix = "srelm_bomb_session_"
	bombTokenCookieMaxAge = 30 * 24 * 3600
)

type Options struct {
	Port                int
	Version             string
	Mode                string
	WebDir              string
	AccessToken         string
	EnableDebugEndpoint bool
	GetSnapshot         func() game.StateSnapshot
	OnAction            func(actionType string, payload json.RawMessage) (game.StateSnapshot, error)
	OnDebugDanmu        func(ev game.DanmuEvent) game.StateSnapshot
	OnClientsChange     func(clients int)
	OnWarn              func(msg string)
}

type bufferedFrame struct {
	seq   uint64
	frame []byte
	ts    time.Time
}

type Server struct {
	opts       Options
	writeToken string
	bootID     string
	httpSrv    *http.Server
	listener   net.Listener
	actualPort int
	now        func() time.Time

	mu           sync.Mutex
	clients      map[chan []byte]struct{}
	history      []bufferedFrame
	nextSeq      uint64
	closed       bool
	shuttingDown atomic.Bool
	notifyMu     sync.Mutex
}

func newBootID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err == nil {
		return hex.EncodeToString(b)
	}
	return fmt.Sprintf("%x", time.Now().UnixNano())
}

func (s *Server) sessionCookieName() string {
	return bombTokenCookiePrefix + strconv.Itoa(s.ActualPort())
}

func (s *Server) cookieToken() string {
	mac := hmac.New(sha256.New, []byte(s.writeToken))
	mac.Write([]byte("bomb-cookie-ro:"))
	mac.Write([]byte(strconv.Itoa(s.ActualPort())))
	return hex.EncodeToString(mac.Sum(nil))
}

func New(opts Options) (*Server, error) {
	var staticFS fs.FS
	if strings.TrimSpace(opts.WebDir) != "" {
		staticFS = os.DirFS(opts.WebDir)
	} else {
		sub, err := EmbeddedFS()
		if err != nil {
			return nil, fmt.Errorf("server: load embedded assets: %w", err)
		}
		staticFS = sub
	}

	writeToken := strings.TrimSpace(opts.AccessToken)
	if writeToken == "" {
		tokenBytes := make([]byte, 24)
		if _, err := rand.Read(tokenBytes); err == nil {
			writeToken = base64.RawURLEncoding.EncodeToString(tokenBytes)
		} else {
			writeToken = fmt.Sprintf("srelm-bomb-%d", time.Now().UnixNano())
		}
	}

	s := &Server{
		opts:       opts,
		writeToken: writeToken,
		bootID:     newBootID(),
		now:        time.Now,
		clients:    make(map[chan []byte]struct{}),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/state", s.handleGetState)
	mux.HandleFunc("GET /api/events", s.handleEvents)
	mux.HandleFunc("POST /api/action", s.handleAction)
	if opts.EnableDebugEndpoint || opts.Mode == "standalone" || opts.Mode == "test" {
		mux.HandleFunc("POST /api/debug/danmu", s.handleDebugDanmu)
	}
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})
	mux.Handle("/", s.staticHandler(staticFS))

	s.httpSrv = &http.Server{
		Handler:           s.localLoopbackSecurityMiddleware(mux),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	return s, nil
}

func (s *Server) WriteToken() string {
	return s.writeToken
}

func (s *Server) ActualPort() int {
	if s.actualPort > 0 {
		return s.actualPort
	}
	return s.opts.Port
}

func (s *Server) ClientCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.clients)
}

func (s *Server) Start() (string, error) {
	var ln net.Listener
	var err error
	if s.opts.Port == 0 {
		ln, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return "", fmt.Errorf("server: listen 127.0.0.1:0: %w", err)
		}
	} else {
		startPort := s.opts.Port
		if startPort < 1024 || startPort > 65535 {
			return "", fmt.Errorf("server: port %d outside 1024-65535", startPort)
		}
		var lastErr error
		for port := startPort; port <= 65535; port++ {
			addr := fmt.Sprintf("127.0.0.1:%d", port)
			ln, err = net.Listen("tcp", addr)
			if err == nil {
				break
			}
			lastErr = err
		}
		if ln == nil {
			return "", fmt.Errorf("server: no free port from %d to 65535: %w", startPort, lastErr)
		}
	}
	s.listener = ln
	if tcpAddr, ok := ln.Addr().(*net.TCPAddr); ok {
		s.actualPort = tcpAddr.Port
	} else {
		s.actualPort = s.opts.Port
	}
	go func() {
		_ = s.httpSrv.Serve(ln)
	}()
	return ln.Addr().String(), nil
}

func (s *Server) Close(ctx context.Context) error {
	s.shuttingDown.Store(true)
	s.mu.Lock()
	if !s.closed {
		s.closed = true
		for ch := range s.clients {
			close(ch)
			delete(s.clients, ch)
		}
	}
	s.mu.Unlock()
	if s.opts.OnClientsChange != nil {
		s.notifyMu.Lock()
		s.opts.OnClientsChange(0)
		s.notifyMu.Unlock()
	}
	return s.httpSrv.Shutdown(ctx)
}

func isLoopbackHostname(rawHost string) bool {
	host := strings.TrimSpace(rawHost)
	if host == "" {
		return false
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	return host == "127.0.0.1" || strings.EqualFold(host, "localhost") || host == "::1"
}

func (s *Server) isSameOriginPort(parsed *url.URL) bool {
	if parsed == nil || !isLoopbackHostname(parsed.Host) {
		return false
	}
	portStr := parsed.Port()
	if portStr == "" {
		return false
	}
	port, err := strconv.Atoi(portStr)
	return err == nil && port == s.ActualPort()
}

func (s *Server) hasValidExplicitWriteToken(r *http.Request) bool {
	cands := make([]string, 0, 3)
	if v := strings.TrimSpace(r.Header.Get("X-Srelm-Token")); v != "" {
		cands = append(cands, v)
	}
	if auth := strings.TrimSpace(r.Header.Get("Authorization")); len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
		if v := strings.TrimSpace(auth[7:]); v != "" {
			cands = append(cands, v)
		}
	}
	if v := strings.TrimSpace(r.URL.Query().Get("token")); v != "" {
		cands = append(cands, v)
	}
	for _, cand := range cands {
		if len(cand) == len(s.writeToken) && subtle.ConstantTimeCompare([]byte(cand), []byte(s.writeToken)) == 1 {
			return true
		}
	}
	return false
}

func (s *Server) validateReadToken(r *http.Request) (valid bool, explicit bool) {
	if s.hasValidExplicitWriteToken(r) {
		return true, true
	}
	if c, err := r.Cookie(s.sessionCookieName()); err == nil {
		if v := strings.TrimSpace(c.Value); v != "" {
			want := s.cookieToken()
			if len(v) == len(want) && subtle.ConstantTimeCompare([]byte(v), []byte(want)) == 1 {
				return true, false
			}
		}
	}
	return false, false
}

func (s *Server) localLoopbackSecurityMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isLoopbackHostname(r.Host) {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		isAPI := strings.HasPrefix(r.URL.Path, "/api/")
		if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
			parsed, err := url.Parse(origin)
			if err != nil || !isLoopbackHostname(parsed.Host) || (isAPI && !s.isSameOriginPort(parsed)) {
				http.Error(w, "forbidden origin", http.StatusForbidden)
				return
			}
		}
		site := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")))
		mode := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Mode")))
		explicitValid := s.hasValidExplicitWriteToken(r)

		if isAPI {
			if site != "" && site != "same-origin" && site != "none" {
				http.Error(w, "forbidden cross-site request", http.StatusForbidden)
				return
			}
		} else if site == "cross-site" {
			if !((r.Method == http.MethodGet || r.Method == http.MethodHead) && mode == "navigate" && explicitValid) {
				http.Error(w, "forbidden cross-site request", http.StatusForbidden)
				return
			}
		}

		if r.Method == http.MethodPut || r.Method == http.MethodPost || r.Method == http.MethodDelete {
			if site != "" && site != "same-origin" {
				http.Error(w, "forbidden cross-site mutation", http.StatusForbidden)
				return
			}
			// Mutations strictly require explicit writeToken in header (cookie-only rejected to prevent CSRF).
			tok := strings.TrimSpace(r.Header.Get("X-Srelm-Token"))
			if tok == "" {
				if auth := strings.TrimSpace(r.Header.Get("Authorization")); len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
					tok = strings.TrimSpace(auth[7:])
				}
			}
			if len(tok) != len(s.writeToken) || subtle.ConstantTimeCompare([]byte(tok), []byte(s.writeToken)) != 1 {
				http.Error(w, "forbidden write token", http.StatusForbidden)
				return
			}
		} else {
			valid, explicit := s.validateReadToken(r)
			if !valid {
				w.Header().Set("Cache-Control", "no-store")
				http.Error(w, "401 Unauthorized: missing or invalid session token", http.StatusUnauthorized)
				return
			}
			if explicit {
				http.SetCookie(w, &http.Cookie{
					Name:     s.sessionCookieName(),
					Value:    s.cookieToken(),
					Path:     "/",
					MaxAge:   bombTokenCookieMaxAge,
					HttpOnly: true,
					SameSite: http.SameSiteLaxMode,
				})
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) pruneHistoryLocked(now time.Time) {
	cutoff := now.Add(-eventBufferTTL)
	keep := 0
	for keep < len(s.history) && s.history[keep].ts.Before(cutoff) {
		keep++
	}
	if keep > 0 {
		s.history = append([]bufferedFrame(nil), s.history[keep:]...)
	}
	if len(s.history) > eventBufferMax {
		s.history = append([]bufferedFrame(nil), s.history[len(s.history)-eventBufferMax:]...)
	}
}

func (s *Server) BroadcastState(snap game.StateSnapshot) {
	payload, err := json.Marshal(snap)
	if err != nil {
		return
	}
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.nextSeq++
	seq := s.nextSeq
	frame := []byte(fmt.Sprintf("id: %s:%d\nevent: state\ndata: %s\n\n", s.bootID, seq, payload))
	for ch := range s.clients {
		select {
		case ch <- frame:
		default:
		}
	}
	s.pruneHistoryLocked(now)
	s.history = append(s.history, bufferedFrame{seq: seq, frame: frame, ts: now})
	if len(s.history) > eventBufferMax {
		s.history = append([]bufferedFrame(nil), s.history[len(s.history)-eventBufferMax:]...)
	}
}

func (s *Server) notifyClientsCount() {
	if s.opts.OnClientsChange == nil || s.shuttingDown.Load() {
		return
	}
	s.notifyMu.Lock()
	defer s.notifyMu.Unlock()
	if s.shuttingDown.Load() {
		return
	}
	s.opts.OnClientsChange(s.ClientCount())
}

func (s *Server) subscribeClient(lastSeq uint64, hasLastSeq bool) (chan []byte, [][]byte, bool) {
	now := s.now()
	s.mu.Lock()
	if s.closed || len(s.clients) >= maxSSEClients {
		s.mu.Unlock()
		return nil, nil, false
	}
	s.pruneHistoryLocked(now)
	var replay [][]byte
	if hasLastSeq {
		for _, item := range s.history {
			if item.seq > lastSeq {
				replay = append(replay, item.frame)
			}
		}
	}
	ch := make(chan []byte, clientQueueCapacity)
	s.clients[ch] = struct{}{}
	s.mu.Unlock()
	s.notifyClientsCount()
	return ch, replay, true
}

func (s *Server) removeClient(ch chan []byte) {
	s.mu.Lock()
	_, existed := s.clients[ch]
	if existed {
		delete(s.clients, ch)
		close(ch)
	}
	s.mu.Unlock()
	if existed {
		s.notifyClientsCount()
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"version": s.opts.Version,
		"mode":    s.opts.Mode,
		"port":    s.ActualPort(),
		"clients": s.ClientCount(),
	})
}

func (s *Server) handleGetState(w http.ResponseWriter, r *http.Request) {
	if s.opts.GetSnapshot == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": "engine unavailable"})
		return
	}
	snap := s.opts.GetSnapshot()
	explicitWrite := s.hasValidExplicitWriteToken(r)
	if explicitWrite {
		w.Header().Set("X-Srelm-Write-Token", s.writeToken)
	}
	resp := map[string]any{
		"ok":    true,
		"state": snap,
		"port":  s.ActualPort(),
	}
	if explicitWrite {
		resp["writeToken"] = s.writeToken
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	lastIDStr := strings.TrimSpace(r.Header.Get("Last-Event-ID"))
	if lastIDStr == "" {
		lastIDStr = strings.TrimSpace(r.URL.Query().Get("lastEventId"))
	}
	var lastSeq uint64
	var hasLastSeq bool
	if lastIDStr != "" {
		if bootPrefix, seqPart, hasSep := strings.Cut(lastIDStr, ":"); hasSep {
			if bootPrefix == s.bootID {
				if parsed, err := strconv.ParseUint(seqPart, 10, 64); err == nil && parsed > 0 {
					lastSeq = parsed
					hasLastSeq = true
				}
			}
		} else if parsed, err := strconv.ParseUint(lastIDStr, 10, 64); err == nil && parsed > 0 {
			lastSeq = parsed
			hasLastSeq = true
		}
	}
	ch, replay, ok := s.subscribeClient(lastSeq, hasLastSeq)
	if !ok {
		http.Error(w, "server busy or closing", http.StatusServiceUnavailable)
		return
	}
	defer s.removeClient(ch)

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	_, _ = io.WriteString(w, "event: connected\ndata: {\"ok\":true}\n\n")
	if hasLastSeq && len(replay) > 0 {
		for _, frame := range replay {
			if _, err := w.Write(frame); err != nil {
				return
			}
		}
	} else if s.opts.GetSnapshot != nil {
		if raw, err := json.Marshal(s.opts.GetSnapshot()); err == nil {
			if _, err := fmt.Fprintf(w, "event: state\ndata: %s\n\n", raw); err != nil {
				return
			}
		}
	}
	flusher.Flush()

	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case msg, open := <-ch:
			if !open {
				return
			}
			if _, err := w.Write(msg); err != nil {
				return
			}
			flusher.Flush()
		case <-ticker.C:
			if _, err := io.WriteString(w, ": keepalive\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (s *Server) handleAction(w http.ResponseWriter, r *http.Request) {
	if s.opts.OnAction == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]any{"ok": false, "error": "actions disabled"})
		return
	}
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(maxWriteReadDeadline))
	var req struct {
		ActionType string          `json:"actionType"`
		Payload    json.RawMessage `json:"payload"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128*1024)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid json"})
		return
	}
	snap, err := s.opts.OnAction(req.ActionType, req.Payload)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error(), "state": snap})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": snap})
}

func (s *Server) handleDebugDanmu(w http.ResponseWriter, r *http.Request) {
	if s.opts.OnDebugDanmu == nil {
		http.NotFound(w, r)
		return
	}
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(maxWriteReadDeadline))
	var ev struct {
		ID    string `json:"id"`
		UID   int64  `json:"uid"`
		Uname string `json:"uname"`
		Face  string `json:"face"`
		Text  string `json:"text"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024)).Decode(&ev); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid json"})
		return
	}
	if ev.ID == "" {
		ev.ID = fmt.Sprintf("dbg-%d", time.Now().UnixNano())
	}
	if ev.UID <= 0 {
		ev.UID = 90001
	}
	if strings.TrimSpace(ev.Uname) == "" {
		ev.Uname = "测试观众"
	}
	snap := s.opts.OnDebugDanmu(game.DanmuEvent{
		ID:    ev.ID,
		Kind:  "danmu",
		UID:   ev.UID,
		Uname: ev.Uname,
		Face:  ev.Face,
		Text:  ev.Text,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": snap})
}

func (s *Server) staticHandler(staticFS fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(staticFS))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		clean := path.Clean("/" + r.URL.Path)
		if clean == "/overlay" || clean == "/control" || clean == "/" {
			s.serveIndex(w, staticFS)
			return
		}
		trimmed := strings.TrimPrefix(clean, "/")
		if f, err := staticFS.Open(trimmed); err == nil {
			_ = f.Close()
			if strings.HasPrefix(clean, "/assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				w.Header().Set("Cache-Control", "no-store")
			}
			fileServer.ServeHTTP(w, r)
			return
		}
		s.serveIndex(w, staticFS)
	})
}

func (s *Server) serveIndex(w http.ResponseWriter, staticFS fs.FS) {
	data, err := fs.ReadFile(staticFS, "index.html")
	if err != nil {
		http.Error(w, "index.html not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}
