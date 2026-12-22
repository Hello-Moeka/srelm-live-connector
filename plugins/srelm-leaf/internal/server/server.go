package server

import (
	"compress/gzip"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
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

	"srelm-leaf-v2/internal/bridge"
	"srelm-leaf-v2/internal/storage"
)

const (
	eventBufferTTL        = 5 * time.Minute
	eventBufferMax        = 256
	undeliveredReplayTTL  = 2 * time.Minute
	clientQueueCapacity   = 256
	maxSSEClients         = 32
	maxWriteReadDeadline  = 15 * time.Second
	leafTokenCookiePrefix = "srelm_leaf_session_"
	leafTokenCookieMaxAge = 30 * 24 * 3600
)

var gzipWriterPool = sync.Pool{
	New: func() any {
		return gzip.NewWriter(io.Discard)
	},
}

func isCompressibleExt(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".html", ".js", ".mjs", ".css", ".svg", ".json", ".txt", ".map":
		return true
	default:
		return false
	}
}

type gzipResponseWriter struct {
	http.ResponseWriter
	gz          *gzip.Writer
	wroteHeader bool
	useGzip     bool
}

func (w *gzipResponseWriter) WriteHeader(code int) {
	if w.wroteHeader {
		return
	}
	w.wroteHeader = true
	if code == http.StatusOK {
		w.useGzip = true
		w.Header().Del("Content-Length")
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Add("Vary", "Accept-Encoding")
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *gzipResponseWriter) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	if w.useGzip {
		return w.gz.Write(p)
	}
	return w.ResponseWriter.Write(p)
}

type Options struct {
	Port                int
	Version             string
	Mode                string
	WebDir              string
	AccessToken         string
	Store               *storage.Store
	EnableDebugEndpoint bool
	OnClientsChange     func(clients int)
	OnSaveChange        func(save json.RawMessage)
	OnDebugEvent        func(ev bridge.LeafEvent)
	OnWarn              func(msg string)
}

type bufferedEvent struct {
	seq       uint64
	frame     []byte
	ts        time.Time
	delivered bool
}

type Server struct {
	opts       Options
	writeToken string
	bootID     string
	httpSrv    *http.Server
	listener   net.Listener
	actualPort int
	now        func() time.Time

	mu              sync.Mutex
	clients         map[chan []byte]struct{}
	history         []bufferedEvent
	pending         []storage.PendingEventRecord
	pendingDirty    bool
	pendingTimer    *time.Timer
	pendingMaxTimer *time.Timer
	pendingClosed   bool
	pendingWriteMu  sync.Mutex
	pendingStopCh   chan struct{}
	pendingDoneCh   chan struct{}
	nextSeq         uint64
	memResetRev     int64
	closed          bool
	shuttingDown    atomic.Bool
	notifyMu        sync.Mutex
}

func newBootID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err == nil {
		return hex.EncodeToString(b)
	}
	return fmt.Sprintf("%x", time.Now().UnixNano())
}

func (s *Server) sessionCookieName() string {
	return leafTokenCookiePrefix + strconv.Itoa(s.ActualPort())
}

func (s *Server) cookieToken() string {
	mac := hmac.New(sha256.New, []byte(s.writeToken))
	mac.Write([]byte("leaf-cookie-ro:"))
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
			writeToken = fmt.Sprintf("srelm-%d", time.Now().UnixNano())
		}
	}

	s := &Server{
		opts:          opts,
		writeToken:    writeToken,
		bootID:        newBootID(),
		now:           time.Now,
		clients:       make(map[chan []byte]struct{}),
		pendingStopCh: make(chan struct{}),
		pendingDoneCh: make(chan struct{}),
	}

	if opts.Store != nil {
		if loaded, err := opts.Store.LoadPendingEvents(s.now()); err != nil {
			if opts.OnWarn != nil {
				opts.OnWarn("load pending-events failed: " + err.Error())
			}
		} else if len(loaded) > 0 {
			s.pending = loaded
			for _, rec := range loaded {
				s.nextSeq++
				frame := []byte(fmt.Sprintf("id: %s:%d\nevent: leaf_event\ndata: %s\n\n", s.bootID, s.nextSeq, rec.Payload))
				s.history = append(s.history, bufferedEvent{
					seq:       s.nextSeq,
					frame:     frame,
					ts:        rec.TS,
					delivered: false,
				})
			}
		}
		go s.runPendingCheckpointLoop()
	} else {
		close(s.pendingDoneCh)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/events", s.handleEvents)
	mux.HandleFunc("GET /api/state", s.handleGetState)
	mux.HandleFunc("PUT /api/state", s.handlePutState)
	mux.HandleFunc("GET /api/drops", s.handleListDrops)
	mux.HandleFunc("GET /api/drops/{id}", s.handleGetDrop)
	mux.HandleFunc("PUT /api/drops/{id}", s.handlePutDrop)
	mux.HandleFunc("DELETE /api/drops/{id}", s.handleDeleteDrop)
	if opts.EnableDebugEndpoint || opts.Mode == "standalone" || opts.Mode == "test" {
		mux.HandleFunc("POST /api/debug/event", s.handleDebugEvent)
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

func (s *Server) AccessToken() string {
	return s.writeToken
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

func (s *Server) validateToken(r *http.Request) (valid bool, explicit bool) {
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
			// API endpoints reject both cross-site and cross-port same-site requests.
			if site != "" && site != "same-origin" && site != "none" {
				http.Error(w, "forbidden cross-site request", http.StatusForbidden)
				return
			}
		} else if site == "cross-site" {
			// Allow opening the entry page from external links/docs when carrying explicit ?token=.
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
			// Mutations strictly require explicit writeToken; read-only session cookies are rejected.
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
			valid, explicit := s.validateToken(r)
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
					MaxAge:   leafTokenCookieMaxAge,
					HttpOnly: true,
					SameSite: http.SameSiteLaxMode,
				})
			}
		}
		next.ServeHTTP(w, r)
	})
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

func (s *Server) ActualPort() int {
	if s.actualPort > 0 {
		return s.actualPort
	}
	return s.opts.Port
}

func (s *Server) Addr() string {
	if s.listener == nil {
		return fmt.Sprintf("127.0.0.1:%d", s.opts.Port)
	}
	return s.listener.Addr().String()
}

func (s *Server) ClientCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.clients)
}

func (s *Server) pruneHistoryLocked(now time.Time) {
	cutoff := now.Add(-eventBufferTTL)
	keep := 0
	for keep < len(s.history) && s.history[keep].ts.Before(cutoff) {
		keep++
	}
	if keep > 0 {
		s.history = append([]bufferedEvent(nil), s.history[keep:]...)
	}
	if len(s.history) > eventBufferMax {
		s.history = append([]bufferedEvent(nil), s.history[len(s.history)-eventBufferMax:]...)
	}
}

func (s *Server) runPendingCheckpointLoop() {
	defer close(s.pendingDoneCh)
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			s.flushPendingEvents(false)
		case <-s.pendingStopCh:
			return
		}
	}
}

func (s *Server) schedulePendingFlushLocked() {
	if s.opts.Store == nil || s.pendingClosed {
		return
	}
	s.pendingDirty = true
	if s.pendingTimer == nil {
		s.pendingTimer = time.AfterFunc(200*time.Millisecond, func() {
			s.flushPendingEvents(false)
		})
	}
	if s.pendingMaxTimer == nil {
		s.pendingMaxTimer = time.AfterFunc(1*time.Second, func() {
			s.flushPendingEvents(false)
		})
	}
}

// FlushPendingEvents synchronously persists any pending offline leaf events.
func (s *Server) FlushPendingEvents() {
	s.flushPendingEvents(false)
}

func (s *Server) flushPendingEvents(closeAfter bool) {
	if s.opts.Store == nil {
		return
	}
	s.pendingWriteMu.Lock()
	defer s.pendingWriteMu.Unlock()

	s.mu.Lock()
	if closeAfter {
		s.pendingClosed = true
	}
	if s.pendingTimer != nil {
		s.pendingTimer.Stop()
		s.pendingTimer = nil
	}
	if s.pendingMaxTimer != nil {
		s.pendingMaxTimer.Stop()
		s.pendingMaxTimer = nil
	}
	if !s.pendingDirty {
		s.mu.Unlock()
		return
	}
	snapshot := append([]storage.PendingEventRecord(nil), s.pending...)
	s.pendingDirty = false
	s.mu.Unlock()

	if err := s.opts.Store.SavePendingEvents(snapshot, s.now()); err != nil {
		s.mu.Lock()
		s.pendingDirty = true
		s.mu.Unlock()
		if s.opts.OnWarn != nil {
			s.opts.OnWarn("save pending-events failed: " + err.Error())
		}
	}
}

func (s *Server) ackPendingEventIDs(seenIDs []string) {
	if s.opts.Store == nil || len(seenIDs) == 0 {
		return
	}
	seenSet := make(map[string]struct{}, len(seenIDs))
	for _, id := range seenIDs {
		if id != "" {
			seenSet[id] = struct{}{}
		}
	}
	if len(seenSet) == 0 {
		return
	}
	s.mu.Lock()
	if len(s.pending) == 0 {
		s.mu.Unlock()
		return
	}
	filtered := make([]storage.PendingEventRecord, 0, len(s.pending))
	removed := 0
	for _, rec := range s.pending {
		if _, ok := seenSet[rec.ID]; ok {
			removed++
			continue
		}
		filtered = append(filtered, rec)
	}
	if removed > 0 {
		s.pending = filtered
		s.schedulePendingFlushLocked()
	}
	s.mu.Unlock()
}

func (s *Server) BroadcastLeafEvent(ev bridge.LeafEvent) {
	payload, err := json.Marshal(ev)
	if err != nil {
		return
	}
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()

	s.nextSeq++
	seq := s.nextSeq
	frame := []byte(fmt.Sprintf("id: %s:%d\nevent: leaf_event\ndata: %s\n\n", s.bootID, seq, payload))

	sent := 0
	for ch := range s.clients {
		select {
		case ch <- frame:
			sent++
		default:
			// Slow client drops frame rather than stalling stdin loop
		}
	}

	if ev.ID != "" {
		exists := false
		for _, rec := range s.pending {
			if rec.ID == ev.ID {
				exists = true
				break
			}
		}
		if !exists {
			s.pending = append(s.pending, storage.PendingEventRecord{
				ID:      ev.ID,
				TS:      now,
				Payload: append(json.RawMessage(nil), payload...),
			})
			if len(s.pending) > storage.MaxPendingEvents {
				s.pending = append([]storage.PendingEventRecord(nil), s.pending[len(s.pending)-storage.MaxPendingEvents:]...)
			}
			s.schedulePendingFlushLocked()
		}
	}

	s.pruneHistoryLocked(now)
	s.history = append(s.history, bufferedEvent{
		seq:       seq,
		frame:     frame,
		ts:        now,
		delivered: sent > 0,
	})
	if len(s.history) > eventBufferMax {
		s.history = append([]bufferedEvent(nil), s.history[len(s.history)-eventBufferMax:]...)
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

func (s *Server) Close(ctx context.Context) error {
	s.shuttingDown.Store(true)
	if s.opts.Store != nil {
		select {
		case <-s.pendingStopCh:
		default:
			close(s.pendingStopCh)
		}
		<-s.pendingDoneCh
		s.flushPendingEvents(true)
	}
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

func (s *Server) BroadcastStateSync(clientID string, doc storage.StateDoc) {
	msg := map[string]any{
		"clientId":     clientID,
		"revision":     doc.Revision,
		"saveRevision": doc.SaveRevision,
		"updatedAt":    doc.UpdatedAt,
	}
	if doc.ResetRevision > 0 {
		msg["resetRevision"] = doc.ResetRevision
	}
	if clientID == "server-reset" {
		msg["reset"] = true
	}
	if doc.LeaderClientID != "" {
		msg["leaderClientId"] = doc.LeaderClientID
	}
	payload, err := json.Marshal(msg)
	if err != nil {
		return
	}
	frame := []byte(fmt.Sprintf("event: state_sync\ndata: %s\n\n", payload))
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	for ch := range s.clients {
		select {
		case ch <- frame:
		default:
		}
	}
}

// ResetAllData clears pending/history event queues in memory, wipes persistent store data
// while advancing resetRevision, and broadcasts a reset state_sync event to all clients.
func (s *Server) ResetAllData() (storage.StateDoc, error) {
	s.pendingWriteMu.Lock()
	s.mu.Lock()
	if s.pendingTimer != nil {
		s.pendingTimer.Stop()
		s.pendingTimer = nil
	}
	if s.pendingMaxTimer != nil {
		s.pendingMaxTimer.Stop()
		s.pendingMaxTimer = nil
	}
	s.pending = nil
	s.pendingDirty = false
	s.history = nil
	s.mu.Unlock()

	var doc storage.StateDoc
	var err error
	if s.opts.Store != nil {
		doc, err = s.opts.Store.ResetAll()
		if err != nil {
			s.pendingWriteMu.Unlock()
			return storage.StateDoc{}, err
		}
	} else {
		s.mu.Lock()
		s.memResetRev++
		rev := s.memResetRev
		s.mu.Unlock()
		doc = storage.StateDoc{
			Revision:      rev,
			SaveRevision:  rev,
			ResetRevision: rev,
			LastClientID:  "server-reset",
			Save:          nil,
			Settings:      json.RawMessage("{}"),
			CustomDrops:   json.RawMessage("[]"),
			UpdatedAt:     s.now().UTC().Format(time.RFC3339),
		}
	}
	s.pendingWriteMu.Unlock()

	s.BroadcastStateSync("server-reset", doc)
	return doc, nil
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
	seenReplay := make(map[string]struct{})
	for i := range s.history {
		item := &s.history[i]
		shouldReplay := false
		if hasLastSeq {
			shouldReplay = item.seq > lastSeq
		} else if !item.delivered && now.Sub(item.ts) <= undeliveredReplayTTL {
			shouldReplay = true
		}
		if shouldReplay {
			replay = append(replay, item.frame)
			item.delivered = true
			seenReplay[string(item.frame)] = struct{}{}
		}
	}
	if !hasLastSeq && len(s.pending) > 0 {
		cutoff := now.Add(-storage.PendingEventsTTL)
		for _, rec := range s.pending {
			if !rec.TS.IsZero() && rec.TS.Before(cutoff) {
				continue
			}
			frame := []byte(fmt.Sprintf("id: %s:pending-%s\nevent: leaf_event\ndata: %s\n\n", s.bootID, rec.ID, rec.Payload))
			if _, dup := seenReplay[string(frame)]; dup {
				continue
			}
			// 避免与刚刚已放入 history 的同 payload 事件重复补发
			payloadMarker := string(rec.Payload)
			alreadySent := false
			for existing := range seenReplay {
				if strings.Contains(existing, payloadMarker) {
					alreadySent = true
					break
				}
			}
			if !alreadySent {
				replay = append(replay, frame)
				seenReplay[string(frame)] = struct{}{}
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

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":      true,
		"version": s.opts.Version,
		"mode":    s.opts.Mode,
		"port":    s.ActualPort(),
		"clients": s.ClientCount(),
	})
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
			// Mismatched bootID means this Last-Event-ID came from a previous process;
			// treat as fresh reconnect so undelivered events from this boot replay.
		} else if parsed, err := strconv.ParseUint(lastIDStr, 10, 64); err == nil && parsed > 0 {
			lastSeq = parsed
			hasLastSeq = true
		}
	}

	ch, replay, ok := s.subscribeClient(lastSeq, hasLastSeq)
	if !ok {
		http.Error(w, "server closing", http.StatusServiceUnavailable)
		return
	}
	defer s.removeClient(ch)

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	_, _ = io.WriteString(w, "event: connected\ndata: {\"ok\":true}\n\n")
	for _, frame := range replay {
		if _, err := w.Write(frame); err != nil {
			return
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

func (s *Server) handleDebugEvent(w http.ResponseWriter, r *http.Request) {
	ct := strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]))
	if ct != "application/json" {
		http.Error(w, "content-type must be application/json", http.StatusUnsupportedMediaType)
		return
	}
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(maxWriteReadDeadline))
	var ev bridge.LeafEvent
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := dec.Decode(&ev); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	if ev.ID == "" {
		ev.ID = fmt.Sprintf("dbg-%d", time.Now().UnixNano())
	}
	if ev.Kind == "" {
		ev.Kind = "gift"
	}
	if ev.Price <= 0 {
		http.Error(w, "price must be > 0", http.StatusBadRequest)
		return
	}
	s.BroadcastLeafEvent(ev)
	if s.opts.OnDebugEvent != nil {
		s.opts.OnDebugEvent(ev)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "id": ev.ID})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func stateDocResponse(base map[string]any, doc storage.StateDoc) map[string]any {
	base["revision"] = doc.Revision
	base["saveRevision"] = doc.SaveRevision
	if doc.ResetRevision > 0 {
		base["resetRevision"] = doc.ResetRevision
	}
	if doc.LastClientID != "" {
		base["clientId"] = doc.LastClientID
	}
	if doc.LeaderClientID != "" {
		base["leaderClientId"] = doc.LeaderClientID
	}
	if len(doc.Save) > 0 {
		base["save"] = doc.Save
	} else if doc.SaveRevision > 0 {
		base["save"] = nil
	}
	if len(doc.Settings) > 0 {
		base["settings"] = doc.Settings
	}
	if len(doc.CustomDrops) > 0 {
		base["customDrops"] = doc.CustomDrops
	}
	if doc.UpdatedAt != "" {
		base["updatedAt"] = doc.UpdatedAt
	}
	return base
}

func (s *Server) handleGetState(w http.ResponseWriter, r *http.Request) {
	// Only echo writeToken when the caller explicitly presented valid writeToken;
	// cookie-only sessions remain read-only so cross-port cookies cannot leak write access.
	explicitWrite := s.hasValidExplicitWriteToken(r)
	if explicitWrite {
		w.Header().Set("X-Srelm-Write-Token", s.writeToken)
	}
	if s.opts.Store == nil {
		resp := map[string]any{
			"enabled":  false,
			"hasState": false,
		}
		if explicitWrite {
			resp["writeToken"] = s.writeToken
		}
		writeJSON(w, http.StatusOK, resp)
		return
	}
	doc, hasState, err := s.opts.Store.LoadState()
	if err != nil {
		if s.opts.OnWarn != nil {
			s.opts.OnWarn("load game-state failed: " + err.Error())
		}
		if errors.Is(err, storage.ErrCorruptState) {
			resp := map[string]any{
				"enabled":  true,
				"hasState": false,
				"corrupt":  true,
				"revision": 0,
			}
			if explicitWrite {
				resp["writeToken"] = s.writeToken
			}
			writeJSON(w, http.StatusOK, resp)
			return
		}
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	doc.LeaderClientID = s.opts.Store.ActiveLeader()
	payload := map[string]any{
		"enabled":  true,
		"hasState": hasState,
	}
	if explicitWrite {
		payload["writeToken"] = s.writeToken
	}
	resp := stateDocResponse(payload, doc)
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handlePutState(w http.ResponseWriter, r *http.Request) {
	if s.opts.Store == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled":   false,
			"persisted": false,
		})
		return
	}
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(maxWriteReadDeadline))
	r.Body = http.MaxBytesReader(w, r.Body, storage.MaxStateBytes+1)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			http.Error(w, storage.ErrStateTooLarge.Error(), http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "failed to read body", http.StatusBadRequest)
		return
	}
	if len(body) > storage.MaxStateBytes {
		http.Error(w, storage.ErrStateTooLarge.Error(), http.StatusRequestEntityTooLarge)
		return
	}
	var patch storage.StatePatch
	if err := json.Unmarshal(body, &patch); err != nil {
		http.Error(w, "invalid state json", http.StatusBadRequest)
		return
	}
	doc, err := s.opts.Store.PatchState(patch)
	if err != nil {
		var conflict *storage.RevisionConflictError
		switch {
		case errors.As(err, &conflict):
			resp := stateDocResponse(map[string]any{
				"enabled":   true,
				"persisted": false,
				"conflict":  true,
			}, conflict.Current)
			writeJSON(w, http.StatusConflict, resp)
		case errors.Is(err, storage.ErrStateTooLarge):
			http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
		case errors.Is(err, storage.ErrInvalidJSON):
			http.Error(w, err.Error(), http.StatusBadRequest)
		default:
			if s.opts.OnWarn != nil {
				s.opts.OnWarn("save game-state failed: " + err.Error())
			}
			http.Error(w, "internal server error", http.StatusInternalServerError)
		}
		return
	}
	if patch.Save.Set && len(patch.Save.Raw) > 0 {
		var saveMeta struct {
			SeenEventIDs []string `json:"seenEventIds"`
		}
		if json.Unmarshal(patch.Save.Raw, &saveMeta) == nil && len(saveMeta.SeenEventIDs) > 0 {
			s.ackPendingEventIDs(saveMeta.SeenEventIDs)
		}
	}
	if patch.CustomDrops.Set || (patch.Save.Set && patch.Save.Raw == nil) {
		_, _ = s.opts.Store.PruneOrphanDrops(1 * time.Minute)
	}
	s.BroadcastStateSync(patch.ClientID, doc)
	if patch.Save.Set && s.opts.OnSaveChange != nil {
		s.opts.OnSaveChange(doc.Save)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled":        true,
		"persisted":      true,
		"revision":       doc.Revision,
		"saveRevision":   doc.SaveRevision,
		"leaderClientId": doc.LeaderClientID,
		"updatedAt":      doc.UpdatedAt,
	})
}

func (s *Server) handleListDrops(w http.ResponseWriter, _ *http.Request) {
	if s.opts.Store == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled": false,
			"drops":   []storage.DropMeta{},
		})
		return
	}
	drops, err := s.opts.Store.ListDrops()
	if err != nil {
		if s.opts.OnWarn != nil {
			s.opts.OnWarn("list drops failed: " + err.Error())
		}
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	if drops == nil {
		drops = []storage.DropMeta{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled": true,
		"drops":   drops,
	})
}

func (s *Server) handleGetDrop(w http.ResponseWriter, r *http.Request) {
	if s.opts.Store == nil {
		http.NotFound(w, r)
		return
	}
	id := r.PathValue("id")
	data, ct, err := s.opts.Store.GetDrop(id)
	if err != nil {
		switch {
		case errors.Is(err, storage.ErrInvalidDropID):
			http.Error(w, err.Error(), http.StatusBadRequest)
		case errors.Is(err, storage.ErrDropNotFound):
			http.NotFound(w, r)
		default:
			if s.opts.OnWarn != nil {
				s.opts.OnWarn("get drop failed: " + err.Error())
			}
			http.Error(w, "internal server error", http.StatusInternalServerError)
		}
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handlePutDrop(w http.ResponseWriter, r *http.Request) {
	if s.opts.Store == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled":   false,
			"persisted": false,
		})
		return
	}
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(maxWriteReadDeadline))
	id := r.PathValue("id")
	r.Body = http.MaxBytesReader(w, r.Body, storage.MaxDropBytes+1)
	data, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			http.Error(w, storage.ErrDropTooLarge.Error(), http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "failed to read body", http.StatusBadRequest)
		return
	}
	if len(data) > storage.MaxDropBytes {
		http.Error(w, storage.ErrDropTooLarge.Error(), http.StatusRequestEntityTooLarge)
		return
	}
	meta, err := s.opts.Store.PutDrop(id, r.Header.Get("Content-Type"), data)
	if err != nil {
		switch {
		case errors.Is(err, storage.ErrInvalidDropID), errors.Is(err, storage.ErrInvalidImage):
			http.Error(w, err.Error(), http.StatusBadRequest)
		case errors.Is(err, storage.ErrDropTooLarge):
			http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
		case errors.Is(err, storage.ErrTooManyDrops):
			http.Error(w, err.Error(), http.StatusConflict)
		default:
			if s.opts.OnWarn != nil {
				s.opts.OnWarn("save drop failed: " + err.Error())
			}
			http.Error(w, "internal server error", http.StatusInternalServerError)
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled":   true,
		"persisted": true,
		"drop":      meta,
	})
}

func (s *Server) handleDeleteDrop(w http.ResponseWriter, r *http.Request) {
	if s.opts.Store == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled":   false,
			"persisted": false,
		})
		return
	}
	id := r.PathValue("id")
	if err := s.opts.Store.DeleteDrop(id); err != nil {
		if errors.Is(err, storage.ErrInvalidDropID) {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if s.opts.OnWarn != nil {
			s.opts.OnWarn("delete drop failed: " + err.Error())
		}
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled":   true,
		"persisted": true,
	})
}

func (s *Server) staticHandler(root fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(root))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		clean := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if clean == "" || clean == "." {
			clean = "index.html"
		}
		servePath := clean
		isFallback := false
		if _, err := fs.Stat(root, clean); err != nil {
			if errors.Is(err, fs.ErrNotExist) && !strings.HasPrefix(clean, "assets/") {
				servePath = "index.html"
				isFallback = true
			} else {
				http.NotFound(w, r)
				return
			}
		}

		if strings.HasPrefix(clean, "assets/") && !isFallback {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}

		shouldGzip := r.Method == http.MethodGet &&
			isCompressibleExt(servePath) &&
			r.Header.Get("Range") == "" &&
			strings.Contains(r.Header.Get("Accept-Encoding"), "gzip")

		if !shouldGzip {
			if isFallback {
				r2 := r.Clone(r.Context())
				r2.URL.Path = "/"
				fileServer.ServeHTTP(w, r2)
				return
			}
			fileServer.ServeHTTP(w, r)
			return
		}

		gz := gzipWriterPool.Get().(*gzip.Writer)
		gz.Reset(w)
		grw := &gzipResponseWriter{ResponseWriter: w, gz: gz}
		defer func() {
			if grw.useGzip {
				_ = gz.Close()
			}
			gz.Reset(io.Discard)
			gzipWriterPool.Put(gz)
		}()

		if isFallback {
			r2 := r.Clone(r.Context())
			r2.URL.Path = "/"
			fileServer.ServeHTTP(grw, r2)
			return
		}
		fileServer.ServeHTTP(grw, r)
	})
}
