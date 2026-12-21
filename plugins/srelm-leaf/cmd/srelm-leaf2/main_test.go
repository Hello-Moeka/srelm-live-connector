package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"srelm-leaf-v2/internal/dedup"
	"srelm-leaf-v2/internal/ipc"
	"srelm-leaf-v2/internal/pluginconfig"
	"srelm-leaf-v2/internal/server"
	"srelm-leaf-v2/internal/storage"
)

func reserveTestPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func TestPluginProcessContract(t *testing.T) {
	port := reserveTestPort(t)
	dataDir := t.TempDir()

	cmd := exec.Command("go", "run", ".", "--port", fmt.Sprintf("%d", port))
	cmd.Env = append(os.Environ(), "SRELM_PLUGIN_DATA_DIR="+dataDir)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start plugin process: %v", err)
	}
	defer func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	}()

	reader := bufio.NewReader(stdout)

	readFrame := func(timeout time.Duration) (map[string]any, error) {
		ch := make(chan string, 1)
		errCh := make(chan error, 1)
		go func() {
			line, err := reader.ReadString('\n')
			if err != nil {
				errCh <- err
				return
			}
			ch <- line
		}()
		select {
		case line := <-ch:
			var m map[string]any
			if err := json.Unmarshal([]byte(strings.TrimSpace(line)), &m); err != nil {
				return nil, err
			}
			return m, nil
		case err := <-errCh:
			return nil, err
		case <-time.After(timeout):
			return nil, io.ErrNoProgress
		}
	}

	readUntil := func(timeout time.Duration, match func(map[string]any) bool) (map[string]any, error) {
		deadline := time.Now().Add(timeout)
		for {
			rem := time.Until(deadline)
			if rem <= 0 {
				return nil, io.ErrNoProgress
			}
			frame, err := readFrame(rem)
			if err != nil {
				return nil, err
			}
			if match(frame) {
				return frame, nil
			}
		}
	}

	// 1. Expect ready within 10s (go run compile)
	f1, err := readFrame(10 * time.Second)
	if err != nil {
		t.Fatalf("read ready: %v", err)
	}
	if f1["type"] != "ready" {
		t.Fatalf("expected ready frame, got %+v", f1)
	}

	// Consume initial status action frame
	f2, err := readFrame(3 * time.Second)
	if err != nil || f2["type"] != "action" {
		t.Fatalf("expected initial status action, got %+v err=%v", f2, err)
	}
	initPayload, _ := f2["payload"].(map[string]any)
	browserURL, _ := initPayload["browserSourceUrl"].(string)
	parsedBrowserURL, parseErr := url.Parse(browserURL)
	urlToken := ""
	if parseErr == nil {
		urlToken = parsedBrowserURL.Query().Get("token")
	}
	wantPrefix := fmt.Sprintf("http://127.0.0.1:%d/?token=", port)
	if !strings.HasPrefix(browserURL, wantPrefix) || len(urlToken) < 16 {
		t.Fatalf("expected browserSourceUrl with persistent token (%q...), got %+v", wantPrefix, initPayload)
	}

	// 2. Send hello (v1.2.12) + ping -> expect pong with matching id
	_, _ = io.WriteString(stdin, `{"v":1,"type":"hello","id":"hello-1","payload":{"base":"1.2.12","protocol":1}}`+"\n")
	_, _ = io.WriteString(stdin, `{"v":1,"type":"ping","id":"ping-42"}`+"\n")

	f3, err := readFrame(3 * time.Second)
	if err != nil || f3["type"] != "pong" || f3["id"] != "ping-42" {
		t.Fatalf("expected pong ping-42, got %+v err=%v", f3, err)
	}

	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)

	// 3. Verify unauthenticated GET is rejected with 401, then connect SSE with persistent token
	unauthResp, err := http.Get(baseURL + "/api/state")
	if err != nil {
		t.Fatalf("unauth GET /api/state: %v", err)
	}
	_ = unauthResp.Body.Close()
	if unauthResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", unauthResp.StatusCode)
	}

	sseCtx, sseCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer sseCancel()
	sseReq, _ := http.NewRequestWithContext(sseCtx, http.MethodGet, baseURL+"/api/events?token="+url.QueryEscape(urlToken), nil)
	sseResp, err := http.DefaultClient.Do(sseReq)
	if err != nil {
		t.Fatalf("connect SSE: %v", err)
	}
	defer sseResp.Body.Close()

	// Drain status-clients action frame emitted when SSE connected
	_, err = readUntil(3*time.Second, func(m map[string]any) bool {
		return m["type"] == "action" && m["id"] == "status-clients"
	})
	if err != nil {
		t.Fatalf("expected status-clients frame: %v", err)
	}

	// 4. Send gift event carrying user.face and future unknown fields -> must NOT be discarded
	_, _ = io.WriteString(stdin, `{"v":1,"type":"event","id":"ev-frame-1","payload":{"schemaVersion":1,"id":"bili-100","kind":"gift","source":"bilibili","ts":"2026-12-15T00:00:00Z","futureTop":"x","user":{"uid":1,"uname":"观众甲","face":"https://i0.hdslb.com/bfs/face/test.jpg"},"data":{"giftName":"警告","quantity":1,"unitPrice":10,"futureData":true}}}`+"\n")

	evStatus, err := readUntil(3*time.Second, func(m map[string]any) bool {
		return m["type"] == "action" && m["id"] == "status-event"
	})
	if err != nil {
		t.Fatalf("expected status-event action after gift: %v", err)
	}
	payload, _ := evStatus["payload"].(map[string]any)
	if payload["events"] != float64(1) || payload["discarded"] != float64(0) || payload["lastEvent"] != "gift" || payload["browserSourceUrl"] != browserURL {
		t.Fatalf("gift with user.face was not accepted cleanly: payload=%+v", payload)
	}

	// Verify SSE delivered the leaf_event
	sseCh := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(sseResp.Body)
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "data: ") && strings.Contains(line, "bili-100") {
				sseCh <- line
				return
			}
		}
	}()
	select {
	case gotSSE := <-sseCh:
		if !strings.Contains(gotSSE, `"giftName":"警告"`) {
			t.Fatalf("unexpected SSE payload: %s", gotSSE)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("SSE client did not receive gift with user.face")
	}
	sseCancel()

	// 4b. Send burst of future-base gift events rapidly; throttler coalesces and reports final count 4, discarded 0
	for i := 2; i <= 4; i++ {
		_, _ = io.WriteString(stdin, fmt.Sprintf(`{"v":1,"type":"event","id":"ev-burst-%d","payload":{"schemaVersion":1,"id":"bili-burst-%d","kind":"gift","source":"bilibili","ts":"2026-12-15T00:00:0%dZ","futureBurst":%d,"user":{"uid":2,"uname":"观众乙","face":"https://i0.hdslb.com/bfs/face/u2.jpg","badge":{"level":5}},"data":{"giftName":"小花花","quantity":1,"unitPrice":0.1,"extra":"ok"}}}`, i, i, i, i)+"\n")
	}
	burstStatus, err := readUntil(3*time.Second, func(m map[string]any) bool {
		if m["type"] != "action" || m["id"] != "status-event" {
			return false
		}
		p, _ := m["payload"].(map[string]any)
		return p["events"] == float64(4)
	})
	if err != nil {
		t.Fatalf("expected burst trailing status-event with events=4: %v", err)
	}
	burstPayload, _ := burstStatus["payload"].(map[string]any)
	if burstPayload["discarded"] != float64(0) {
		t.Fatalf("expected discarded=0 after burst, got %+v", burstPayload)
	}

	// 5. Fetch writeToken from /api/state, verify plugin mode still disables POST /api/debug/event (404)
	stateTokResp, err := http.Get(baseURL + "/api/state?token=" + url.QueryEscape(urlToken))
	if err != nil {
		t.Fatalf("GET /api/state for token failed: %v", err)
	}
	var tokDoc map[string]any
	_ = json.NewDecoder(stateTokResp.Body).Decode(&tokDoc)
	_ = stateTokResp.Body.Close()
	writeTok, _ := tokDoc["writeToken"].(string)
	if writeTok == "" || writeTok != urlToken {
		t.Fatalf("expected writeToken == persistent urlToken (%q), got %+v", urlToken, tokDoc)
	}

	dbgReq, _ := http.NewRequest(http.MethodPost, baseURL+"/api/debug/event", strings.NewReader(`{"price":10}`))
	dbgReq.Header.Set("Content-Type", "application/json")
	dbgReq.Header.Set("X-Srelm-Token", writeTok)
	dbgResp, err := http.DefaultClient.Do(dbgReq)
	if err != nil {
		t.Fatalf("debug post failed: %v", err)
	}
	_ = dbgResp.Body.Close()
	if dbgResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 on /api/debug/event in plugin mode, got %d", dbgResp.StatusCode)
	}

	// 6. Verify /api/state persists to SRELM_PLUGIN_DATA_DIR
	putReq, _ := http.NewRequest(http.MethodPut, baseURL+"/api/state", strings.NewReader(`{"save":{"version":3,"gold":"256","pp":2}}`))
	putReq.Header.Set("X-Srelm-Token", writeTok)
	putResp, err := http.DefaultClient.Do(putReq)
	if err != nil {
		t.Fatalf("PUT /api/state failed: %v", err)
	}
	_ = putResp.Body.Close()
	if putResp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /api/state expected 200, got %d", putResp.StatusCode)
	}

	getResp, err := http.Get(baseURL + "/api/state?token=" + url.QueryEscape(urlToken))
	if err != nil {
		t.Fatalf("GET /api/state failed: %v", err)
	}
	var stateDoc map[string]any
	if err := json.NewDecoder(getResp.Body).Decode(&stateDoc); err != nil {
		t.Fatal(err)
	}
	_ = getResp.Body.Close()
	if stateDoc["enabled"] != true || stateDoc["hasState"] != true {
		t.Fatalf("expected persisted state enabled=true hasState=true, got %+v", stateDoc)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "game-state.json")); err != nil {
		t.Fatalf("expected game-state.json in SRELM_PLUGIN_DATA_DIR: %v", err)
	}

	// 7. Verify HTTP health endpoint
	resp, err := http.Get(baseURL + "/api/health?token=" + url.QueryEscape(urlToken))
	if err != nil {
		t.Fatalf("HTTP health check failed: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on health, got %d", resp.StatusCode)
	}

	// 8. Send reload-config command -> expect action with matching id
	_, _ = io.WriteString(stdin, `{"v":1,"type":"command","id":"reload-config","payload":{"cmd":"reload-config"}}`+"\n")
	f5, err := readUntil(3*time.Second, func(m map[string]any) bool {
		return m["type"] == "action" && m["id"] == "reload-config"
	})
	if err != nil {
		t.Fatalf("expected reload-config action: %v", err)
	}
	_ = f5

	// 9. Send shutdown -> expect clean exit within 3s
	_, _ = io.WriteString(stdin, `{"v":1,"type":"shutdown","id":"bye"}`+"\n")
	waitCh := make(chan error, 1)
	go func() { waitCh <- cmd.Wait() }()
	select {
	case err := <-waitCh:
		if err != nil {
			t.Fatalf("plugin exited with error: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("plugin did not exit promptly after shutdown")
	}

	// 10. Restart with same SRELM_PLUGIN_DATA_DIR -> browserSourceUrl & token must remain identical
	port2 := reserveTestPort(t)
	cmd2 := exec.Command("go", "run", ".", "--port", fmt.Sprintf("%d", port2))
	cmd2.Env = append(os.Environ(), "SRELM_PLUGIN_DATA_DIR="+dataDir)
	stdin2, err := cmd2.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout2, err := cmd2.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd2.Start(); err != nil {
		t.Fatalf("restart plugin process: %v", err)
	}
	defer func() {
		if cmd2.Process != nil {
			_ = cmd2.Process.Kill()
		}
	}()
	reader2 := bufio.NewReader(stdout2)
	readFrame2 := func(timeout time.Duration) (map[string]any, error) {
		ch := make(chan string, 1)
		errCh := make(chan error, 1)
		go func() {
			line, err := reader2.ReadString('\n')
			if err != nil {
				errCh <- err
				return
			}
			ch <- line
		}()
		select {
		case line := <-ch:
			var m map[string]any
			if err := json.Unmarshal([]byte(strings.TrimSpace(line)), &m); err != nil {
				return nil, err
			}
			return m, nil
		case err := <-errCh:
			return nil, err
		case <-time.After(timeout):
			return nil, io.ErrNoProgress
		}
	}
	if _, err := readFrame2(10 * time.Second); err != nil {
		t.Fatalf("restart ready: %v", err)
	}
	fInit2, err := readFrame2(3 * time.Second)
	if err != nil {
		t.Fatalf("restart status-init: %v", err)
	}
	p2, _ := fInit2["payload"].(map[string]any)
	u2, _ := p2["browserSourceUrl"].(string)
	parsed2, err := url.Parse(u2)
	if err != nil || parsed2.Query().Get("token") != urlToken {
		t.Fatalf("expected persisted token %q after restart, got %q (err=%v)", urlToken, u2, err)
	}
	_, _ = io.WriteString(stdin2, `{"v":1,"type":"shutdown","id":"bye2"}`+"\n")
	_ = cmd2.Wait()
}

func TestEventFloodDoesNotDropCommands(t *testing.T) {
	port := reserveTestPort(t)
	dataDir := t.TempDir()
	t.Setenv("SRELM_PLUGIN_DATA_DIR", dataDir)

	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	errCh := make(chan error, 1)
	go func() {
		errCh <- runPlugin(inR, outW, port, "")
		_ = outW.Close()
	}()

	reader := bufio.NewReader(outR)
	readUntil := func(timeout time.Duration, match func(map[string]any) bool) (map[string]any, error) {
		deadline := time.Now().Add(timeout)
		for {
			rem := time.Until(deadline)
			if rem <= 0 {
				return nil, io.ErrNoProgress
			}
			lineCh := make(chan string, 1)
			rErrCh := make(chan error, 1)
			go func() {
				line, err := reader.ReadString('\n')
				if err != nil {
					rErrCh <- err
					return
				}
				lineCh <- line
			}()
			select {
			case line := <-lineCh:
				var m map[string]any
				if err := json.Unmarshal([]byte(strings.TrimSpace(line)), &m); err != nil {
					return nil, err
				}
				if match(m) {
					return m, nil
				}
			case err := <-rErrCh:
				return nil, err
			case <-time.After(rem):
				return nil, io.ErrNoProgress
			}
		}
	}

	if _, err := readUntil(5*time.Second, func(m map[string]any) bool { return m["type"] == "ready" }); err != nil {
		t.Fatalf("wait ready: %v", err)
	}

	var b strings.Builder
	for i := 0; i < 320; i++ {
		fmt.Fprintf(&b, `{"v":1,"type":"event","id":"ev-flood-%d","payload":{"schemaVersion":1,"id":"flood-%d","kind":"gift","source":"bilibili","ts":"2026-12-15T00:00:00Z","user":{"uid":1,"uname":"u"},"data":{"giftName":"小花花","quantity":1,"unitPrice":0.1}}}`+"\n", i, i)
		if i == 100 || i == 250 || i == 319 {
			fmt.Fprintf(&b, `{"v":1,"type":"command","id":"cmd-flood-%d","payload":{"cmd":"reload-config"}}`+"\n", i)
		}
	}
	writeErrCh := make(chan error, 1)
	go func() {
		_, werr := io.WriteString(inW, b.String())
		writeErrCh <- werr
	}()

	want := map[string]bool{"cmd-flood-100": false, "cmd-flood-250": false, "cmd-flood-319": false}
	remaining := len(want)
	_, err := readUntil(5*time.Second, func(m map[string]any) bool {
		if m["type"] == "action" {
			id, _ := m["id"].(string)
			if seen, ok := want[id]; ok && !seen {
				want[id] = true
				remaining--
			}
		}
		return remaining == 0
	})
	if werr := <-writeErrCh; werr != nil {
		t.Fatalf("write flood: %v", werr)
	}
	_, _ = io.WriteString(inW, `{"v":1,"type":"shutdown","id":"bye"}`+"\n")
	_ = inW.Close()
	if err != nil {
		t.Fatalf("commands dropped under event flood: want=%+v err=%v", want, err)
	}
	drainDone := make(chan struct{})
	go func() {
		defer close(drainDone)
		_, _ = io.Copy(io.Discard, reader)
	}()
	select {
	case runErr := <-errCh:
		if runErr != nil {
			t.Fatalf("runPlugin error: %v", runErr)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("runPlugin did not shut down promptly")
	}
	<-drainDone
}

func TestHandlePluginEventIgnoresLikesAndFreeGifts(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	srv, err := server.New(server.Options{Port: 0, AccessToken: "tok-like-test-1234", Store: store})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.Close(ctx)
	}()

	dedupWin := dedup.NewEventWindow(time.Minute, 64)
	status := &pluginStatus{}
	warnCount := 0
	warnFn := func(string, string) { warnCount++ }

	nonBillables := []string{
		`{"schemaVersion":1,"id":"like-1","kind":"interact","source":"bilibili","ts":"2026-12-21T00:00:00Z","user":{"uid":1,"uname":"u"},"data":{"msgType":6}}`,
		`{"schemaVersion":1,"id":"enter-1","kind":"interact","source":"bilibili","ts":"2026-12-21T00:00:00Z","user":{"uid":1,"uname":"u"},"data":{"msgType":1}}`,
		`{"schemaVersion":1,"id":"dm-1","kind":"danmu","source":"bilibili","ts":"2026-12-21T00:00:00Z","user":{"uid":1,"uname":"u"},"data":{"text":"666"}}`,
		`{"schemaVersion":1,"id":"sys-1","kind":"system","source":"bilibili","ts":"2026-12-21T00:00:00Z","data":{"command":"UNKNOWN","unknown":true}}`,
		`{"schemaVersion":1,"id":"free-1","kind":"gift","source":"bilibili","ts":"2026-12-21T00:00:00Z","user":{"uid":1,"uname":"u"},"data":{"giftName":"辣条","quantity":3,"unitPrice":0}}`,
	}
	for _, raw := range nonBillables {
		if emitted := handlePluginEvent(json.RawMessage(raw), dedupWin, srv, status, warnFn); emitted {
			t.Fatalf("expected non-billable event to be silently ignored: %s", raw)
		}
	}
	snap := status.snapshot()
	if snap["events"] != int64(0) || snap["discarded"] != int64(0) || warnCount != 0 {
		t.Fatalf("non-billable events mutated status: snap=%+v warns=%d", snap, warnCount)
	}

	// Paid gift should count and emit.
	paidGift := `{"schemaVersion":1,"id":"paid-1","kind":"gift","source":"bilibili","ts":"2026-12-21T00:00:01Z","user":{"uid":2,"uname":"老板"},"data":{"giftName":"小心心","quantity":2,"unitPrice":0.1}}`
	if emitted := handlePluginEvent(json.RawMessage(paidGift), dedupWin, srv, status, warnFn); !emitted {
		t.Fatal("expected paid gift to emit")
	}
	snap = status.snapshot()
	if snap["events"] != int64(1) || snap["lastEvent"] != "gift" {
		t.Fatalf("unexpected status after paid gift: %+v", snap)
	}
}

func TestHandlePluginCommandOpenBrowserAndResetAll(t *testing.T) {
	dir := t.TempDir()
	tok, err := pluginconfig.EnsureBrowserToken(dir)
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	srv, err := server.New(server.Options{
		Port:        0,
		Version:     pluginVersion,
		Mode:        "plugin",
		AccessToken: tok,
		Store:       store,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.Close(ctx)
	}()

	activePort := srv.ActualPort()
	dedupWin := dedup.NewEventWindow(time.Minute, 64)
	status := &pluginStatus{browserPort: activePort, browserToken: tok}

	// 1. open-browser invokes openBrowserFn with mode=control and token.
	var openedURL string
	prevOpen := openBrowserFn
	openBrowserFn = func(target string) error {
		openedURL = target
		return nil
	}
	defer func() { openBrowserFn = prevOpen }()

	var out bytes.Buffer
	writer := ipc.NewWriter(&out)
	handlePluginCommand("cmd-open", json.RawMessage(`{"cmd":"open-browser"}`), activePort, tok, dir, srv, dedupWin, status, writer)
	wantControl := buildControlURL(activePort, tok)
	if openedURL != wantControl || !strings.Contains(openedURL, "mode=control") {
		t.Fatalf("open-browser got %q, want %q", openedURL, wantControl)
	}

	// 2. Seed event + persisted state, then execute reset-all-data.
	paidGift := `{"schemaVersion":1,"id":"paid-reset-1","kind":"gift","source":"bilibili","ts":"2026-12-21T00:00:01Z","user":{"uid":2,"uname":"老板"},"data":{"giftName":"小心心","quantity":2,"unitPrice":0.1}}`
	handlePluginEvent(json.RawMessage(paidGift), dedupWin, srv, status, func(string, string) {})
	status.recordDiscarded("duplicate")
	var p storage.StatePatch
	if err := json.Unmarshal([]byte(`{"clientId":"c1","save":{"version":3,"gold":"999"},"settings":{"hudFontScale":140}}`), &p); err != nil {
		t.Fatal(err)
	}
	if _, err := store.PatchState(p); err != nil {
		t.Fatal(err)
	}

	out.Reset()
	handlePluginCommand("cmd-reset", json.RawMessage(`{"cmd":"reset-all-data"}`), activePort, tok, dir, srv, dedupWin, status, writer)

	snap := status.snapshot()
	if snap["events"] != int64(0) || snap["discarded"] != int64(0) || snap["lastEvent"] != "" {
		t.Fatalf("expected counters cleared after reset-all-data, got %+v", snap)
	}
	if snap["controlUrl"] != wantControl {
		t.Fatalf("expected controlUrl preserved in snapshot, got %+v", snap["controlUrl"])
	}
	if !dedupWin.MarkIfNew("paid-reset-1") {
		t.Fatal("expected dedup window cleared after reset-all-data")
	}

	// Check config.json token is still intact.
	cfg, err := pluginconfig.Load(dir)
	if err != nil || cfg.BrowserToken != tok {
		t.Fatalf("expected browserToken preserved after reset-all-data, got %+v err=%v", cfg, err)
	}

	// Check action response frame includes ok:true and events:0.
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	var foundAction bool
	for _, line := range lines {
		var frame map[string]any
		if json.Unmarshal([]byte(line), &frame) == nil && frame["type"] == "action" && frame["id"] == "cmd-reset" {
			payload, _ := frame["payload"].(map[string]any)
			if payload["ok"] != true || payload["events"] != float64(0) || payload["controlUrl"] != wantControl {
				t.Fatalf("unexpected reset action frame payload: %+v", payload)
			}
			foundAction = true
		}
	}
	if !foundAction {
		t.Fatalf("did not find cmd-reset action frame in output: %s", out.String())
	}
}
