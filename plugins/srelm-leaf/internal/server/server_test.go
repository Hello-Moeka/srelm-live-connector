package server

import (
	"bufio"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"srelm-leaf-v2/internal/bridge"
)

func TestServerHealthStaticAndSSE(t *testing.T) {
	srv, err := New(Options{
		Port:    0,
		Version: "1.0",
		Mode:    "test",
	})
	if err != nil {
		t.Fatalf("New server: %v", err)
	}
	addr, err := srv.Start()
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Close(ctx)
	}()

	baseURL := "http://" + addr

	// 1. Health endpoint
	resp, err := http.Get(baseURL + "/api/health")
	if err != nil {
		t.Fatalf("health GET: %v", err)
	}
	var health map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&health); err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if health["ok"] != true {
		t.Fatalf("expected health ok=true, got %+v", health)
	}

	// 2. Root index.html (with Accept-Encoding: gzip)
	gzReq, _ := http.NewRequest(http.MethodGet, baseURL+"/", nil)
	gzReq.Header.Set("Accept-Encoding", "gzip")
	tr := &http.Transport{DisableCompression: true}
	defer tr.CloseIdleConnections()
	rawClient := &http.Client{Transport: tr}
	idxResp, err := rawClient.Do(gzReq)
	if err != nil {
		t.Fatalf("index GET: %v", err)
	}
	if idxResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /, got %d", idxResp.StatusCode)
	}
	if idxResp.Header.Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected gzip Content-Encoding on /, got %q", idxResp.Header.Get("Content-Encoding"))
	}
	gzReader, err := gzip.NewReader(idxResp.Body)
	if err != nil {
		t.Fatalf("gzip NewReader: %v", err)
	}
	htmlBytes, err := io.ReadAll(gzReader)
	_ = gzReader.Close()
	_ = idxResp.Body.Close()
	if err != nil || !strings.Contains(string(htmlBytes), "<html") {
		t.Fatalf("expected valid gzipped html, err=%v", err)
	}

	// 3. SSE connect + BroadcastLeafEvent (must never be gzipped)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/events", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	sseResp, err := rawClient.Do(req)
	if err != nil {
		t.Fatalf("SSE connect: %v", err)
	}
	defer sseResp.Body.Close()
	if sseResp.Header.Get("Content-Encoding") != "" {
		t.Fatalf("SSE should not be compressed, got %q", sseResp.Header.Get("Content-Encoding"))
	}

	scanner := bufio.NewScanner(sseResp.Body)
	// Read initial connected event
	var gotConnected bool
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "event: connected") {
			gotConnected = true
			break
		}
	}
	if !gotConnected {
		t.Fatalf("did not receive initial connected SSE event")
	}

	srv.BroadcastLeafEvent(bridge.LeafEvent{
		ID:       "sse-1",
		Kind:     "gift",
		Price:    10,
		GiftName: "警告",
		UserName: "测试",
	})

	var gotData string
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "data: ") && strings.Contains(line, "sse-1") {
			gotData = line
			break
		}
	}
	if gotData == "" {
		t.Fatalf("did not receive broadcasted leaf_event")
	}
}
