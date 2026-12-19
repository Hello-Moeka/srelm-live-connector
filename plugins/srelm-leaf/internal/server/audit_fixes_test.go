package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"srelm-leaf-v2/internal/bridge"
	"srelm-leaf-v2/internal/storage"
)

func TestCookieIsReadOnlyAndCrossPortSameSiteBlockedOnAPI(t *testing.T) {
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	srv, err := New(Options{Port: 0, Version: "1.0.10", Mode: "test", Store: store})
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

	// 1. 外部文档顶层导航 GET /?token=... 应放行并下发只读派生 Cookie
	navReq, _ := http.NewRequest(http.MethodGet, baseURL+"/?token="+srv.AccessToken(), nil)
	navReq.Header.Set("Sec-Fetch-Site", "cross-site")
	navReq.Header.Set("Sec-Fetch-Mode", "navigate")
	navResp, err := http.DefaultClient.Do(navReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = navResp.Body.Close()
	if navResp.StatusCode != http.StatusOK {
		t.Fatalf("cross-site navigate with explicit token status = %d, want 200", navResp.StatusCode)
	}
	var roCookie *http.Cookie
	for _, c := range navResp.Cookies() {
		if c.Name == srv.sessionCookieName() {
			roCookie = c
			break
		}
	}
	if roCookie == nil || roCookie.Value == srv.AccessToken() {
		t.Fatalf("expected derived read-only cookie distinct from writeToken, got %+v", roCookie)
	}

	// 2. 仅凭 Cookie 调用 GET /api/state 不得泄露明文 writeToken
	getReq, _ := http.NewRequest(http.MethodGet, baseURL+"/api/state", nil)
	getReq.AddCookie(roCookie)
	getResp, err := http.DefaultClient.Do(getReq)
	if err != nil {
		t.Fatal(err)
	}
	defer getResp.Body.Close()
	if getResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/state with cookie status = %d, want 200", getResp.StatusCode)
	}
	if getResp.Header.Get("X-Srelm-Write-Token") != "" {
		t.Fatal("cookie-only GET /api/state must not emit X-Srelm-Write-Token header")
	}
	var stateBody map[string]any
	if err := json.NewDecoder(getResp.Body).Decode(&stateBody); err != nil {
		t.Fatal(err)
	}
	if _, leaked := stateBody["writeToken"]; leaked {
		t.Fatalf("cookie-only GET /api/state leaked writeToken: %+v", stateBody)
	}

	// 3. 跨端口同机请求（Sec-Fetch-Site: same-site / Origin 端口不符）在 /api/* 必须被拒
	ssReq, _ := http.NewRequest(http.MethodGet, baseURL+"/api/health?token="+srv.AccessToken(), nil)
	ssReq.Header.Set("Sec-Fetch-Site", "same-site")
	ssResp, err := http.DefaultClient.Do(ssReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = ssResp.Body.Close()
	if ssResp.StatusCode != http.StatusForbidden {
		t.Fatalf("same-site /api/health status = %d, want 403", ssResp.StatusCode)
	}

	badOriginReq, _ := http.NewRequest(http.MethodGet, baseURL+"/api/health?token="+srv.AccessToken(), nil)
	badOriginReq.Header.Set("Origin", "http://127.0.0.1:1")
	badOriginResp, err := http.DefaultClient.Do(badOriginReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = badOriginResp.Body.Close()
	if badOriginResp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-port origin /api/health status = %d, want 403", badOriginResp.StatusCode)
	}

	// 4. 只读 Cookie 不能用于写接口
	putReq, _ := http.NewRequest(http.MethodPut, baseURL+"/api/state", bytes.NewBufferString(`{"save":{"v":3}}`))
	putReq.Header.Set("X-Srelm-Token", roCookie.Value)
	putResp, err := http.DefaultClient.Do(putReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = putResp.Body.Close()
	if putResp.StatusCode != http.StatusForbidden {
		t.Fatalf("PUT with read-only cookie token status = %d, want 403", putResp.StatusCode)
	}
}

func TestSSEReplayIgnoresStaleBootIDAndMarksDeliveredByActualSend(t *testing.T) {
	srv, err := New(Options{Port: 0, Version: "1.0.10", Mode: "test"})
	if err != nil {
		t.Fatal(err)
	}
	// 添加一个已满队列的客户端，验证广播丢帧时不会误标 delivered=true
	fullCh := make(chan []byte, 1)
	fullCh <- []byte("busy")
	srv.mu.Lock()
	srv.clients[fullCh] = struct{}{}
	srv.mu.Unlock()

	srv.BroadcastLeafEvent(bridge.LeafEvent{ID: "boot-new-1", Kind: "gift", Price: 5})
	srv.mu.Lock()
	if len(srv.history) != 1 || srv.history[0].delivered {
		t.Fatalf("expected undelivered history entry when all client queues were full, got %+v", srv.history)
	}
	srv.mu.Unlock()

	// 模拟重启后携带旧 bootID 的 Last-Event-ID
	ch, replay, ok := srv.subscribeClient(0, false)
	if !ok {
		t.Fatal("subscribeClient failed")
	}
	defer srv.removeClient(ch)
	if len(replay) != 1 || !strings.Contains(string(replay[0]), "boot-new-1") {
		t.Fatalf("expected undelivered event replay after full queue, got %d frames", len(replay))
	}
	if !strings.Contains(string(replay[0]), "id: "+srv.bootID+":1\n") {
		t.Fatalf("expected bootID-prefixed SSE id, got %q", string(replay[0]))
	}
}

func TestHandleEventsReplaysAfterStaleBootIDLastEventID(t *testing.T) {
	srv, err := New(Options{Port: 0, Version: "1.0.10", Mode: "test"})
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

	srv.BroadcastLeafEvent(bridge.LeafEvent{ID: "after-restart-1", Kind: "gift", Price: 12})

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+"/api/events?token="+srv.AccessToken(), nil)
	req.Header.Set("Last-Event-ID", "oldboot999:999")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	sc := bufio.NewScanner(resp.Body)
	var sawReplay bool
	for sc.Scan() {
		if strings.Contains(sc.Text(), "after-restart-1") {
			sawReplay = true
			break
		}
	}
	if !sawReplay {
		t.Fatal("expected handleEvents to replay undelivered event when Last-Event-ID bootID mismatches")
	}
}
