package server

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"srelm-leaf-v2/internal/bridge"
	"srelm-leaf-v2/internal/storage"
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

func TestServerSSEReplayAndDebugModeGuard(t *testing.T) {
	srv, err := New(Options{
		Port:    0,
		Version: "1.0.2",
		Mode:    "plugin",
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

	// 1. Plugin mode must NOT expose POST /api/debug/event
	dbgResp, err := http.Post(baseURL+"/api/debug/event", "application/json", strings.NewReader(`{"price":10}`))
	if err != nil {
		t.Fatalf("debug post: %v", err)
	}
	_ = dbgResp.Body.Close()
	if dbgResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for debug endpoint in plugin mode, got %d", dbgResp.StatusCode)
	}

	// 2. Broadcast while no client connected -> first client gets undelivered replay with id
	srv.BroadcastLeafEvent(bridge.LeafEvent{ID: "early-1", Kind: "gift", Price: 5, GiftName: "小花花"})

	ctx1, cancel1 := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel1()
	req1, _ := http.NewRequestWithContext(ctx1, http.MethodGet, baseURL+"/api/events", nil)
	resp1, err := http.DefaultClient.Do(req1)
	if err != nil {
		t.Fatalf("SSE 1: %v", err)
	}
	defer resp1.Body.Close()
	sc1 := bufio.NewScanner(resp1.Body)
	var firstReplayID string
	var gotEarly bool
	for sc1.Scan() {
		line := sc1.Text()
		if strings.HasPrefix(line, "id: ") {
			firstReplayID = strings.TrimPrefix(line, "id: ")
		}
		if strings.HasPrefix(line, "data: ") && strings.Contains(line, "early-1") {
			gotEarly = true
			break
		}
	}
	if !gotEarly || firstReplayID == "" {
		t.Fatalf("expected early-1 replay with id, gotEarly=%v id=%q", gotEarly, firstReplayID)
	}
	cancel1()

	// 3. Second fresh client without Last-Event-ID does not get already-delivered early-1,
	//    but a reconnecting client with Last-Event-ID gets only newer events.
	srv.BroadcastLeafEvent(bridge.LeafEvent{ID: "later-2", Kind: "gift", Price: 12, GiftName: "打call"})

	ctx2, cancel2 := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel2()
	req2, _ := http.NewRequestWithContext(ctx2, http.MethodGet, baseURL+"/api/events", nil)
	req2.Header.Set("Last-Event-ID", firstReplayID)
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatalf("SSE 2: %v", err)
	}
	defer resp2.Body.Close()
	sc2 := bufio.NewScanner(resp2.Body)
	var sawEarlyAgain, sawLater bool
	for sc2.Scan() {
		line := sc2.Text()
		if strings.Contains(line, "early-1") {
			sawEarlyAgain = true
		}
		if strings.HasPrefix(line, "data: ") && strings.Contains(line, "later-2") {
			sawLater = true
			break
		}
	}
	if sawEarlyAgain || !sawLater {
		t.Fatalf("Last-Event-ID replay mismatch: sawEarlyAgain=%v sawLater=%v", sawEarlyAgain, sawLater)
	}
}

func TestServerStateAndDropsAPI(t *testing.T) {
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatalf("New store: %v", err)
	}
	srv, err := New(Options{
		Port:    0,
		Version: "1.0.2",
		Mode:    "standalone",
		Store:   store,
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

	// Standalone allows /api/debug/event
	dbgResp, err := http.Post(baseURL+"/api/debug/event", "application/json", strings.NewReader(`{"price":10}`))
	if err != nil {
		t.Fatal(err)
	}
	_ = dbgResp.Body.Close()
	if dbgResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 in standalone mode, got %d", dbgResp.StatusCode)
	}

	// PUT + GET /api/state
	putReq, _ := http.NewRequest(http.MethodPut, baseURL+"/api/state", strings.NewReader(`{"save":{"version":3,"gold":"88","pp":1},"settings":{"masterVolume":55}}`))
	putResp, err := http.DefaultClient.Do(putReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = putResp.Body.Close()
	if putResp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /api/state status=%d", putResp.StatusCode)
	}

	getResp, err := http.Get(baseURL + "/api/state")
	if err != nil {
		t.Fatal(err)
	}
	var stateBody map[string]any
	if err := json.NewDecoder(getResp.Body).Decode(&stateBody); err != nil {
		t.Fatal(err)
	}
	_ = getResp.Body.Close()
	if stateBody["enabled"] != true || stateBody["hasState"] != true {
		t.Fatalf("unexpected GET /api/state body: %+v", stateBody)
	}

	// PUT + GET + LIST + DELETE /api/drops/{id}
	png := []byte{
		0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A,
		0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4,
		0x89, 0x00, 0x00, 0x00, 0x0A, 0x49, 0x44, 0x41,
		0x54, 0x78, 0x9C, 0x63, 0x00, 0x01, 0x00, 0x00,
		0x05, 0x00, 0x01, 0x0D, 0x0A, 0x2D, 0xB4, 0x00,
		0x00, 0x00, 0x00, 0x49, 0x45, 0x4E, 0x44, 0xAE,
		0x42, 0x60, 0x82,
	}
	putDropReq, _ := http.NewRequest(http.MethodPut, baseURL+"/api/drops/custom-1", bytes.NewReader(png))
	putDropReq.Header.Set("Content-Type", "image/png")
	putDropResp, err := http.DefaultClient.Do(putDropReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = putDropResp.Body.Close()
	if putDropResp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /api/drops status=%d", putDropResp.StatusCode)
	}

	getDropResp, err := http.Get(baseURL + "/api/drops/custom-1")
	if err != nil {
		t.Fatal(err)
	}
	gotDrop, _ := io.ReadAll(getDropResp.Body)
	_ = getDropResp.Body.Close()
	if getDropResp.StatusCode != http.StatusOK || !bytes.Equal(gotDrop, png) {
		t.Fatalf("GET /api/drops mismatch: status=%d len=%d", getDropResp.StatusCode, len(gotDrop))
	}

	delReq, _ := http.NewRequest(http.MethodDelete, baseURL+"/api/drops/custom-1", nil)
	delResp, err := http.DefaultClient.Do(delReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = delResp.Body.Close()
	if delResp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE /api/drops status=%d", delResp.StatusCode)
	}

	afterDelResp, err := http.Get(baseURL + "/api/drops/custom-1")
	if err != nil {
		t.Fatal(err)
	}
	_ = afterDelResp.Body.Close()
	if afterDelResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 after delete, got %d", afterDelResp.StatusCode)
	}
}

func TestServerPortConflictFallback(t *testing.T) {
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("occupy port: %v", err)
	}
	defer occupied.Close()
	occupiedPort := occupied.Addr().(*net.TCPAddr).Port

	srv, err := New(Options{
		Port:    occupiedPort,
		Version: "1.0.2",
		Mode:    "plugin",
	})
	if err != nil {
		t.Fatalf("New server: %v", err)
	}
	addr, err := srv.Start()
	if err != nil {
		t.Fatalf("Start fallback: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Close(ctx)
	}()

	if srv.ActualPort() == occupiedPort || srv.ActualPort() <= occupiedPort {
		t.Fatalf("expected fallback port > %d, got %d (addr=%s)", occupiedPort, srv.ActualPort(), addr)
	}
	resp, err := http.Get("http://" + addr + "/api/health")
	if err != nil {
		t.Fatalf("health GET on fallback port: %v", err)
	}
	var health map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&health); err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if health["port"] != float64(srv.ActualPort()) {
		t.Fatalf("expected health port=%d, got %v", srv.ActualPort(), health["port"])
	}
}
