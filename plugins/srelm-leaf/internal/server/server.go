package server

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"srelm-leaf-v2/internal/bridge"
	"srelm-leaf-v2/internal/storage"
)

const (
	eventBufferTTL       = 5 * time.Minute
	eventBufferMax       = 256
	undeliveredReplayTTL = 2 * time.Minute
	clientQueueCapacity  = 256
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
	Store               *storage.Store
	EnableDebugEndpoint bool
	OnClientsChange     func(clients int)
	OnDebugEvent        func(ev bridge.LeafEvent)
}

type bufferedEvent struct {
	seq       uint64
	frame     []byte
	ts        time.Time
	delivered bool
}

type Server struct {
	opts       Options
	httpSrv    *http.Server
	listener   net.Listener
	actualPort int
	now        func() time.Time

	mu      sync.Mutex
	clients map[chan []byte]struct{}
	history []bufferedEvent
	nextSeq uint64
	closed  bool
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

	s := &Server{
		opts:    opts,
		now:     time.Now,
		clients: make(map[chan []byte]struct{}),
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
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	return s, nil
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
	frame := []byte(fmt.Sprintf("id: %d\nevent: leaf_event\ndata: %s\n\n", seq, payload))
	delivered := len(s.clients) > 0

	s.pruneHistoryLocked(now)
	s.history = append(s.history, bufferedEvent{
		seq:       seq,
		frame:     frame,
		ts:        now,
		delivered: delivered,
	})
	if len(s.history) > eventBufferMax {
		s.history = append([]bufferedEvent(nil), s.history[len(s.history)-eventBufferMax:]...)
	}

	for ch := range s.clients {
		select {
		case ch <- frame:
		default:
			// Slow client drops frame rather than stalling stdin loop
		}
	}
}

func (s *Server) Close(ctx context.Context) error {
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
		s.opts.OnClientsChange(0)
	}
	return s.httpSrv.Shutdown(ctx)
}

func (s *Server) subscribeClient(lastSeq uint64, hasLastSeq bool) (chan []byte, [][]byte, bool) {
	now := s.now()
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil, nil, false
	}

	s.pruneHistoryLocked(now)
	var replay [][]byte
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
		}
	}

	ch := make(chan []byte, clientQueueCapacity)
	s.clients[ch] = struct{}{}
	count := len(s.clients)
	s.mu.Unlock()
	if s.opts.OnClientsChange != nil {
		s.opts.OnClientsChange(count)
	}
	return ch, replay, true
}

func (s *Server) removeClient(ch chan []byte) {
	s.mu.Lock()
	if _, ok := s.clients[ch]; ok {
		delete(s.clients, ch)
		close(ch)
	}
	count := len(s.clients)
	s.mu.Unlock()
	if s.opts.OnClientsChange != nil {
		s.opts.OnClientsChange(count)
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
		if parsed, err := strconv.ParseUint(lastIDStr, 10, 64); err == nil && parsed > 0 {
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
	var ev bridge.LeafEvent
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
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

func (s *Server) handleGetState(w http.ResponseWriter, _ *http.Request) {
	if s.opts.Store == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled":  false,
			"hasState": false,
		})
		return
	}
	doc, hasState, err := s.opts.Store.LoadState()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	resp := map[string]any{
		"enabled":  true,
		"hasState": hasState,
	}
	if len(doc.Save) > 0 {
		resp["save"] = doc.Save
	}
	if len(doc.Settings) > 0 {
		resp["settings"] = doc.Settings
	}
	if len(doc.CustomDrops) > 0 {
		resp["customDrops"] = doc.CustomDrops
	}
	if doc.UpdatedAt != "" {
		resp["updatedAt"] = doc.UpdatedAt
	}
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
	body, err := io.ReadAll(io.LimitReader(r.Body, storage.MaxStateBytes+1))
	if err != nil {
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
		switch {
		case errors.Is(err, storage.ErrStateTooLarge):
			http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
		case errors.Is(err, storage.ErrInvalidJSON):
			http.Error(w, err.Error(), http.StatusBadRequest)
		default:
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled":   true,
		"persisted": true,
		"updatedAt": doc.UpdatedAt,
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
		http.Error(w, err.Error(), http.StatusInternalServerError)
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
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}
	w.Header().Set("Content-Type", ct)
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
	id := r.PathValue("id")
	data, err := io.ReadAll(io.LimitReader(r.Body, storage.MaxDropBytes+1))
	if err != nil {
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
			http.Error(w, err.Error(), http.StatusInternalServerError)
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
		http.Error(w, err.Error(), http.StatusInternalServerError)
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
