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
	"strings"
	"sync"
	"time"

	"srelm-leaf-v2/internal/bridge"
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
	Port            int
	Version         string
	Mode            string
	WebDir          string
	OnClientsChange func(clients int)
	OnDebugEvent    func(ev bridge.LeafEvent)
}

type Server struct {
	opts     Options
	httpSrv  *http.Server
	listener net.Listener

	mu      sync.Mutex
	clients map[chan []byte]struct{}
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
		clients: make(map[chan []byte]struct{}),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/events", s.handleEvents)
	mux.HandleFunc("POST /api/debug/event", s.handleDebugEvent)
	mux.Handle("/", s.staticHandler(staticFS))

	s.httpSrv = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	return s, nil
}

func (s *Server) Start() (string, error) {
	addr := fmt.Sprintf("127.0.0.1:%d", s.opts.Port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return "", fmt.Errorf("server: listen %s: %w", addr, err)
	}
	s.listener = ln
	go func() {
		_ = s.httpSrv.Serve(ln)
	}()
	return ln.Addr().String(), nil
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

func (s *Server) BroadcastLeafEvent(ev bridge.LeafEvent) {
	payload, err := json.Marshal(ev)
	if err != nil {
		return
	}
	frame := []byte(fmt.Sprintf("event: leaf_event\ndata: %s\n\n", payload))
	s.mu.Lock()
	defer s.mu.Unlock()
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

func (s *Server) addClient() (chan []byte, bool) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil, false
	}
	ch := make(chan []byte, 64)
	s.clients[ch] = struct{}{}
	count := len(s.clients)
	s.mu.Unlock()
	if s.opts.OnClientsChange != nil {
		s.opts.OnClientsChange(count)
	}
	return ch, true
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
		"port":    s.opts.Port,
		"clients": s.ClientCount(),
	})
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	ch, ok := s.addClient()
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
