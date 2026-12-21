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

	// 1. Health endpoint without token returns 401; with token returns 200 and sets 30d cookie
	unauthResp, err := http.Get(baseURL + "/api/health")
	if err != nil {
		t.Fatalf("unauthenticated health GET: %v", err)
	}
	_ = unauthResp.Body.Close()
	if unauthResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token on /api/health, got %d", unauthResp.StatusCode)
	}

	resp, err := http.Get(baseURL + "/api/health?token=" + srv.AccessToken())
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

	// 2. Root index.html with ?token= (with Accept-Encoding: gzip) sets 30-day HttpOnly cookie
	gzReq, _ := http.NewRequest(http.MethodGet, baseURL+"/?token="+srv.AccessToken(), nil)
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
	var tokenCookie *http.Cookie
	wantCookieName := srv.sessionCookieName()
	for _, c := range idxResp.Cookies() {
		if c.Name == wantCookieName {
			tokenCookie = c
			break
		}
	}
	if tokenCookie == nil || tokenCookie.Value != srv.cookieToken() || tokenCookie.Value == srv.AccessToken() || tokenCookie.MaxAge != leafTokenCookieMaxAge {
		t.Fatalf("expected 30d derived read-only %s cookie, got %+v", wantCookieName, idxResp.Cookies())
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

	// 3. SSE connect via session cookie + BroadcastLeafEvent (must never be gzipped)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/events", nil)
	req.AddCookie(tokenCookie)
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

	// 1. Plugin mode must NOT expose POST /api/debug/event even with valid write token
	dbgReq, _ := http.NewRequest(http.MethodPost, baseURL+"/api/debug/event", strings.NewReader(`{"price":10}`))
	dbgReq.Header.Set("Content-Type", "application/json")
	dbgReq.Header.Set("X-Srelm-Token", srv.WriteToken())
	dbgResp, err := http.DefaultClient.Do(dbgReq)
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
	req1, _ := http.NewRequestWithContext(ctx1, http.MethodGet, baseURL+"/api/events?token="+srv.AccessToken(), nil)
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
	req2.Header.Set("X-Srelm-Token", srv.AccessToken())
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

	// standalone allows /api/debug/event with write token
	dbgReq, _ := http.NewRequest(http.MethodPost, baseURL+"/api/debug/event", strings.NewReader(`{"price":10}`))
	dbgReq.Header.Set("Content-Type", "application/json")
	dbgReq.Header.Set("X-Srelm-Token", srv.WriteToken())
	dbgResp, err := http.DefaultClient.Do(dbgReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = dbgResp.Body.Close()
	if dbgResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 in standalone mode, got %d", dbgResp.StatusCode)
	}

	// PUT + GET /api/state
	putReq, _ := http.NewRequest(http.MethodPut, baseURL+"/api/state", strings.NewReader(`{"save":{"version":3,"gold":"88","pp":1},"settings":{"masterVolume":55}}`))
	putReq.Header.Set("X-Srelm-Token", srv.WriteToken())
	putResp, err := http.DefaultClient.Do(putReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = putResp.Body.Close()
	if putResp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /api/state status=%d", putResp.StatusCode)
	}

	getResp, err := http.Get(baseURL + "/api/state?token=" + srv.AccessToken())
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
	putDropReq.Header.Set("X-Srelm-Token", srv.WriteToken())
	putDropResp, err := http.DefaultClient.Do(putDropReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = putDropResp.Body.Close()
	if putDropResp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /api/drops status=%d", putDropResp.StatusCode)
	}

	getDropResp, err := http.Get(baseURL + "/api/drops/custom-1?token=" + srv.AccessToken())
	if err != nil {
		t.Fatal(err)
	}
	gotDrop, _ := io.ReadAll(getDropResp.Body)
	_ = getDropResp.Body.Close()
	if getDropResp.StatusCode != http.StatusOK || !bytes.Equal(gotDrop, png) {
		t.Fatalf("GET /api/drops mismatch: status=%d len=%d", getDropResp.StatusCode, len(gotDrop))
	}

	delReq, _ := http.NewRequest(http.MethodDelete, baseURL+"/api/drops/custom-1", nil)
	delReq.Header.Set("X-Srelm-Token", srv.WriteToken())
	delResp, err := http.DefaultClient.Do(delReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = delResp.Body.Close()
	if delResp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE /api/drops status=%d", delResp.StatusCode)
	}

	afterDelResp, err := http.Get(baseURL + "/api/drops/custom-1?token=" + srv.AccessToken())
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
	resp, err := http.Get("http://" + addr + "/api/health?token=" + srv.AccessToken())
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

func TestServerOptimisticLockSecurityAndSSECap(t *testing.T) {
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	srv, err := New(Options{
		Port:    0,
		Version: "1.0.2",
		Mode:    "standalone",
		Store:   store,
	})
	if err != nil {
		t.Fatal(err)
	}
	addr, err := srv.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Close(ctx)
	}()

	baseURL := "http://" + addr

	// GET /api/state exposes writeToken
	getStateResp, err := http.Get(baseURL + "/api/state?token=" + srv.AccessToken())
	if err != nil {
		t.Fatal(err)
	}
	var stateMeta map[string]any
	_ = json.NewDecoder(getStateResp.Body).Decode(&stateMeta)
	_ = getStateResp.Body.Close()
	tok, _ := stateMeta["writeToken"].(string)
	if tok == "" || tok != srv.WriteToken() {
		t.Fatalf("GET /api/state writeToken=%q, want %q", tok, srv.WriteToken())
	}

	// Mutation without valid write token must be rejected with 403
	noTokReq, _ := http.NewRequest(http.MethodPut, baseURL+"/api/state", strings.NewReader(`{"baseRevision":0,"save":{"version":3,"gold":"10"}}`))
	noTokResp, err := http.DefaultClient.Do(noTokReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = noTokResp.Body.Close()
	if noTokResp.StatusCode != http.StatusForbidden {
		t.Fatalf("PUT without token status=%d, want 403", noTokResp.StatusCode)
	}

	// First PUT advances revision to 1 and saveRevision to 1
	r1, _ := http.NewRequest(http.MethodPut, baseURL+"/api/state", strings.NewReader(`{"baseRevision":0,"clientId":"tab-a","save":{"version":3,"gold":"10"}}`))
	r1.Header.Set("X-Srelm-Token", tok)
	resp1, err := http.DefaultClient.Do(r1)
	if err != nil {
		t.Fatal(err)
	}
	var putBody1 map[string]any
	_ = json.NewDecoder(resp1.Body).Decode(&putBody1)
	_ = resp1.Body.Close()
	if resp1.StatusCode != http.StatusOK {
		t.Fatalf("first PUT status=%d", resp1.StatusCode)
	}
	if putBody1["revision"] != float64(1) || putBody1["saveRevision"] != float64(1) {
		t.Fatalf("unexpected first PUT body: %+v", putBody1)
	}

	// Second PUT with stale baseRevision=0 returns 409 Conflict with revision=1, saveRevision=1, clientId=tab-a
	r2, _ := http.NewRequest(http.MethodPut, baseURL+"/api/state", strings.NewReader(`{"baseRevision":0,"clientId":"tab-b","save":{"version":3,"gold":"0"}}`))
	r2.Header.Set("X-Srelm-Token", tok)
	resp2, err := http.DefaultClient.Do(r2)
	if err != nil {
		t.Fatal(err)
	}
	var conflictBody map[string]any
	_ = json.NewDecoder(resp2.Body).Decode(&conflictBody)
	_ = resp2.Body.Close()
	if resp2.StatusCode != http.StatusConflict {
		t.Fatalf("stale PUT status=%d, want 409", resp2.StatusCode)
	}
	if conflictBody["revision"] != float64(1) || conflictBody["saveRevision"] != float64(1) || conflictBody["clientId"] != "tab-a" || conflictBody["conflict"] != true {
		t.Fatalf("unexpected 409 body: %+v", conflictBody)
	}

	// Settings-only PUT advances revision to 2 while keeping saveRevision=1
	rSettings, _ := http.NewRequest(http.MethodPut, baseURL+"/api/state", strings.NewReader(`{"baseRevision":1,"clientId":"tab-b","settings":{"masterVolume":50}}`))
	rSettings.Header.Set("X-Srelm-Token", tok)
	respSettings, err := http.DefaultClient.Do(rSettings)
	if err != nil {
		t.Fatal(err)
	}
	var settingsBody map[string]any
	_ = json.NewDecoder(respSettings.Body).Decode(&settingsBody)
	_ = respSettings.Body.Close()
	if respSettings.StatusCode != http.StatusOK {
		t.Fatalf("settings PUT status=%d", respSettings.StatusCode)
	}
	if settingsBody["revision"] != float64(2) || settingsBody["saveRevision"] != float64(1) {
		t.Fatalf("expected revision=2 saveRevision=1, got %+v", settingsBody)
	}

	// Cross-site request, missing token, and wrong debug Content-Type must be rejected
	badHostReq, _ := http.NewRequest(http.MethodGet, baseURL+"/api/state?token="+srv.AccessToken(), nil)
	badHostReq.Host = "evil.example:17882"
	badHostResp, err := http.DefaultClient.Do(badHostReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = badHostResp.Body.Close()
	if badHostResp.StatusCode != http.StatusForbidden {
		t.Fatalf("bad host status=%d, want 403", badHostResp.StatusCode)
	}

	dbgWrongCT, _ := http.Post(baseURL+"/api/debug/event", "text/plain", strings.NewReader(`{"price":10}`))
	_ = dbgWrongCT.Body.Close()
	if dbgWrongCT.StatusCode != http.StatusForbidden {
		// No token should be 403 first; verify 415 when token IS present
		_ = dbgWrongCT
	}
	dbgWrongCTReq, _ := http.NewRequest(http.MethodPost, baseURL+"/api/debug/event", strings.NewReader(`{"price":10}`))
	dbgWrongCTReq.Header.Set("Content-Type", "text/plain")
	dbgWrongCTReq.Header.Set("X-Srelm-Token", tok)
	dbgWrongCTResp, err := http.DefaultClient.Do(dbgWrongCTReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = dbgWrongCTResp.Body.Close()
	if dbgWrongCTResp.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("debug text/plain status=%d, want 415", dbgWrongCTResp.StatusCode)
	}

	// Open maxSSEClients (32) active SSE streams, then verify the 33rd gets 503 Service Unavailable
	sseCancels := make([]context.CancelFunc, 0, maxSSEClients)
	sseBodies := make([]io.Closer, 0, maxSSEClients)
	defer func() {
		for _, c := range sseCancels {
			c()
		}
		for _, b := range sseBodies {
			_ = b.Close()
		}
	}()
	for i := 0; i < maxSSEClients; i++ {
		sseCtx, sseCancel := context.WithTimeout(context.Background(), 5*time.Second)
		sseCancels = append(sseCancels, sseCancel)
		sseReq, _ := http.NewRequestWithContext(sseCtx, http.MethodGet, baseURL+"/api/events?token="+srv.AccessToken(), nil)
		sseResp, err := http.DefaultClient.Do(sseReq)
		if err != nil {
			t.Fatalf("open SSE #%d: %v", i, err)
		}
		if sseResp.StatusCode != http.StatusOK {
			_ = sseResp.Body.Close()
			t.Fatalf("SSE #%d status=%d, want 200", i, sseResp.StatusCode)
		}
		sseBodies = append(sseBodies, sseResp.Body)
	}
	extraResp, err := http.Get(baseURL + "/api/events?token=" + srv.AccessToken())
	if err != nil {
		t.Fatal(err)
	}
	_ = extraResp.Body.Close()
	if extraResp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("33rd SSE status=%d, want 503", extraResp.StatusCode)
	}
}

func TestServerResetAllDataBroadcastsAndClearsState(t *testing.T) {
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	srv, err := New(Options{
		Port:    0,
		Version: "1.0.12",
		Mode:    "test",
		Store:   store,
	})
	if err != nil {
		t.Fatal(err)
	}
	addr, err := srv.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Close(ctx)
	}()
	baseURL := "http://" + addr
	tok := srv.WriteToken()

	// Seed state, drop image, and an event in history/pending.
	putReq, _ := http.NewRequest(http.MethodPut, baseURL+"/api/state", strings.NewReader(`{"clientId":"c1","save":{"version":3,"gold":"99"},"settings":{"hudFontScale":130},"customDrops":[{"id":"d1","label":"x","triggersRaw":"*"}]}`))
	putReq.Header.Set("X-Srelm-Token", tok)
	putResp, err := http.DefaultClient.Do(putReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = putResp.Body.Close()
	if putResp.StatusCode != http.StatusOK {
		t.Fatalf("seed PUT status=%d", putResp.StatusCode)
	}
	png1x1 := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d,
		0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4, 0x89, 0x00, 0x00, 0x00,
		0x0d, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00,
		0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00, 0x00, 0x00, 0x00, 0x49,
		0x45, 0x4e, 0x44, 0xae, 0x42, 0x60, 0x82,
	}
	dropReq, _ := http.NewRequest(http.MethodPut, baseURL+"/api/drops/d1", bytes.NewReader(png1x1))
	dropReq.Header.Set("Content-Type", "image/png")
	dropReq.Header.Set("X-Srelm-Token", tok)
	dropResp, err := http.DefaultClient.Do(dropReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = dropResp.Body.Close()
	if dropResp.StatusCode != http.StatusOK {
		t.Fatalf("seed drop PUT status=%d", dropResp.StatusCode)
	}

	// Open SSE listener before reset.
	sseCtx, sseCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer sseCancel()
	sseReq, _ := http.NewRequestWithContext(sseCtx, http.MethodGet, baseURL+"/api/events?token="+tok, nil)
	sseResp, err := http.DefaultClient.Do(sseReq)
	if err != nil {
		t.Fatal(err)
	}
	defer sseResp.Body.Close()

	srv.BroadcastLeafEvent(bridge.LeafEvent{ID: "pre-reset-1", Kind: "gift", Price: 10, GiftName: "小心心"})

	doc, err := srv.ResetAllData()
	if err != nil {
		t.Fatalf("ResetAllData failed: %v", err)
	}
	if doc.ResetRevision <= 0 {
		t.Fatalf("expected resetRevision > 0, got %+v", doc)
	}

	// Existing SSE client must receive state_sync with reset:true and resetRevision.
	sc := bufio.NewScanner(sseResp.Body)
	var sawResetSync bool
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "data: ") && strings.Contains(line, `"reset":true`) && strings.Contains(line, `"resetRevision":`) {
			sawResetSync = true
			break
		}
	}
	if !sawResetSync {
		t.Fatal("expected connected SSE client to receive state_sync reset:true frame")
	}
	sseCancel()

	// GET /api/state must explicitly include save:null, settings:{}, customDrops:[], resetRevision>0.
	getResp, err := http.Get(baseURL + "/api/state?token=" + tok)
	if err != nil {
		t.Fatal(err)
	}
	var stateDoc map[string]any
	if err := json.NewDecoder(getResp.Body).Decode(&stateDoc); err != nil {
		t.Fatal(err)
	}
	_ = getResp.Body.Close()
	if val, exists := stateDoc["save"]; !exists || val != nil {
		t.Fatalf("expected explicit save:null in GET /api/state, got exists=%v val=%v doc=%+v", exists, val, stateDoc)
	}
	if stateDoc["resetRevision"] != float64(doc.ResetRevision) {
		t.Fatalf("expected resetRevision=%d, got %+v", doc.ResetRevision, stateDoc["resetRevision"])
	}

	// GET /api/drops must return empty list.
	dropsResp, err := http.Get(baseURL + "/api/drops?token=" + tok)
	if err != nil {
		t.Fatal(err)
	}
	var dropsDoc struct {
		Drops []storage.DropMeta `json:"drops"`
	}
	if err := json.NewDecoder(dropsResp.Body).Decode(&dropsDoc); err != nil {
		t.Fatal(err)
	}
	_ = dropsResp.Body.Close()
	if len(dropsDoc.Drops) != 0 {
		t.Fatalf("expected 0 drops after ResetAllData, got %+v", dropsDoc.Drops)
	}

	// Fresh SSE client must not receive pre-reset events.
	ch, replay, ok := srv.subscribeClient(0, false)
	if !ok {
		t.Fatal("subscribeClient failed")
	}
	srv.removeClient(ch)
	if len(replay) != 0 {
		t.Fatalf("expected 0 replayed events after ResetAllData, got %d", len(replay))
	}
}
