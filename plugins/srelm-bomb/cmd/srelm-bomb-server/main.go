package main

import (
	"context"
	"flag"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"srelm-bomb/internal/roomserver"
	"srelm-bomb/internal/server"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:18082", "HTTP/WebSocket listen address")
	maxRooms := flag.Int("max-rooms", 200, "maximum concurrent rooms")
	idleTTL := flag.Duration("idle-ttl", 30*time.Minute, "idle empty room expiration")
	webDir := flag.String("web-dir", "", "optional directory to serve static web files instead of embedded assets")
	secret := flag.String("room-secret", os.Getenv("SRELM_BOMB_SERVER_SECRET"), "optional shared secret for creating/joining rooms")
	flag.Parse()

	var staticFS fs.FS
	if strings.TrimSpace(*webDir) != "" {
		staticFS = os.DirFS(*webDir)
	} else if sub, err := server.EmbeddedFS(); err == nil {
		staticFS = sub
	} else {
		fmt.Fprintf(os.Stderr, "warning: embedded web assets unavailable: %v\n", err)
	}

	srv := roomserver.New(roomserver.Options{
		MaxRooms:   *maxRooms,
		IdleTTL:    *idleTTL,
		RoomSecret: strings.TrimSpace(*secret),
		StaticFS:   staticFS,
	})
	defer srv.Close()

	httpSrv := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		fmt.Printf("srelm-bomb-server v%s listening on %s (secretRequired=%t, webUI=%t)\n",
			roomserver.Version, *addr, strings.TrimSpace(*secret) != "", staticFS != nil)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-errCh:
		fmt.Fprintf(os.Stderr, "server error: %v\n", err)
		os.Exit(1)
	case <-sigCh:
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(ctx)
		srv.Close()
	}
}
