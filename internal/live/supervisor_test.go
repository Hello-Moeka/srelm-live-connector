package live

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"lockchain-base/internal/events"
)

func TestSupervisorReconnectRotatesHostAndDropsStaleGeneration(t *testing.T) {
	eventBody := readSupervisorFixture(t, "testdata/op5_danmu.json")
	firstConnections := atomic.Int32{}
	secondConnections := atomic.Int32{}

	first := newSupervisorWSS(t, &firstConnections, func(conn *websocket.Conn) {
		if err := conn.WriteMessage(websocket.BinaryMessage, EncodePacket(1, 8, nil)); err != nil {
			return
		}
	})
	second := newSupervisorWSS(t, &secondConnections, func(conn *websocket.Conn) {
		if err := conn.WriteMessage(websocket.BinaryMessage, EncodePacket(1, 8, nil)); err != nil {
			return
		}
		if err := conn.WriteMessage(websocket.BinaryMessage, EncodePacket(1, 5, eventBody)); err != nil {
			return
		}
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	})

	httpServer, danmuRequests := newSupervisorHTTPServer(
		t,
		[]int{wssPort(t, first), wssPort(t, second)},
		0,
	)
	states := make(chan ConnectionStatus, 64)
	received := make(chan events.Event, 8)
	supervisor, err := NewSupervisor(SupervisorOptions{
		ClientOptions: supervisorClientOptions(httpServer.URL, "123", &http.Client{Timeout: time.Second}),
		Backoff:       []time.Duration{10 * time.Millisecond},
		OnState: func(status ConnectionStatus) {
			states <- status
		},
		OnEvent: func(event events.Event) {
			received <- event
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	supervisor.options.ClientOptions.Dialer = testWSSDialer()

	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() { runDone <- supervisor.Run(ctx) }()

	var event events.Event
	select {
	case event = <-received:
	case <-time.After(3 * time.Second):
		t.Fatalf(
			"second connection did not deliver an event: first=%d second=%d danmu=%d status=%+v",
			firstConnections.Load(),
			secondConnections.Load(),
			danmuRequests.Load(),
			supervisor.Status(),
		)
	}
	if event.Kind != "danmu" {
		t.Fatalf("event kind = %q", event.Kind)
	}
	if firstConnections.Load() != 1 || secondConnections.Load() != 1 {
		t.Fatalf(
			"connections first=%d second=%d, want host rotation",
			firstConnections.Load(),
			secondConnections.Load(),
		)
	}
	if danmuRequests.Load() < 2 {
		t.Fatalf("danmu requests = %d, want reconnect request", danmuRequests.Load())
	}
	status := supervisor.Status()
	if status.State != ConnectionAuthenticated || status.ReconnectCount != 1 {
		t.Fatalf("status after reconnect = %+v", status)
	}

	supervisor.mu.RLock()
	staleGeneration := supervisor.generation - 1
	supervisor.mu.RUnlock()
	supervisor.acceptEvent(staleGeneration, events.Event{
		ID:     "stale",
		Kind:   "gift",
		Source: "bilibili",
	})
	select {
	case stale := <-received:
		if stale.ID == "stale" {
			t.Fatal("stale generation was dispatched")
		}
	case <-time.After(80 * time.Millisecond):
	}

	cancel()
	select {
	case err := <-runDone:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Run error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop after cancellation")
	}
	firstCount := firstConnections.Load()
	secondCount := secondConnections.Load()
	time.Sleep(80 * time.Millisecond)
	if firstConnections.Load() != firstCount || secondConnections.Load() != secondCount {
		t.Fatal("connection retried after cancellation")
	}
}

func TestSupervisorCancelStopsRetryAndDiscardsEvents(t *testing.T) {
	connections := atomic.Int32{}
	server := newSupervisorWSS(t, &connections, func(conn *websocket.Conn) {
		if err := conn.WriteMessage(websocket.BinaryMessage, EncodePacket(1, 8, nil)); err != nil {
			return
		}
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	})
	httpServer, _ := newSupervisorHTTPServer(t, []int{wssPort(t, server)}, 0)
	states := make(chan ConnectionStatus, 32)
	received := make(chan events.Event, 4)
	supervisor, err := NewSupervisor(SupervisorOptions{
		ClientOptions: supervisorClientOptions(httpServer.URL, "123", &http.Client{Timeout: time.Second}),
		Backoff:       []time.Duration{5 * time.Millisecond},
		OnState: func(status ConnectionStatus) {
			states <- status
		},
		OnEvent: func(event events.Event) {
			received <- event
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	supervisor.options.ClientOptions.Dialer = testWSSDialer()

	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() { runDone <- supervisor.Run(ctx) }()
	if _, ok := waitSupervisorState(states, ConnectionAuthenticated, 3*time.Second); !ok {
		t.Fatalf("authenticated state not received: connections=%d status=%+v", connections.Load(), supervisor.Status())
	}

	supervisor.mu.RLock()
	generation := supervisor.generation
	supervisor.mu.RUnlock()
	cancel()
	select {
	case err := <-runDone:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Run error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop after cancellation")
	}

	supervisor.acceptEvent(generation, events.Event{
		ID:     "late",
		Kind:   "danmu",
		Source: "bilibili",
	})
	select {
	case <-received:
		t.Fatal("event was dispatched after cancellation")
	case <-time.After(50 * time.Millisecond):
	}

	count := connections.Load()
	time.Sleep(80 * time.Millisecond)
	if connections.Load() != count {
		t.Fatal("connection retried after cancellation")
	}
}

func TestSupervisorTerminalErrorStopsReconnect(t *testing.T) {
	var danmuRequests atomic.Int32
	httpServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/room":
			_, _ = w.Write([]byte(`{"code":0,"data":{"room_id":456,"uid":789}}`))
		case "/danmu":
			danmuRequests.Add(1)
			_, _ = w.Write([]byte(`{"code":-101,"message":"login required"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(httpServer.Close)

	states := make(chan ConnectionStatus, 16)
	supervisor, err := NewSupervisor(SupervisorOptions{
		ClientOptions: supervisorClientOptions(httpServer.URL, "123", httpServer.Client()),
		Backoff:       []time.Duration{5 * time.Millisecond},
		OnState: func(status ConnectionStatus) {
			states <- status
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	err = supervisor.Run(context.Background())
	var liveErr *LiveError
	if !errors.As(err, &liveErr) || liveErr.Code != CodeLoginRequired {
		t.Fatalf("Run error = %v", err)
	}
	status := supervisor.Status()
	if status.State != ConnectionError || !status.Terminal || status.LastErrorCode != CodeLoginRequired {
		t.Fatalf("terminal status = %+v", status)
	}
	if danmuRequests.Load() != 1 {
		t.Fatalf("danmu requests = %d, want one", danmuRequests.Load())
	}
	select {
	case state := <-states:
		if state.State == ConnectionReconnecting {
			t.Fatal("terminal error entered reconnect")
		}
	default:
	}
}

func TestSupervisorInvalidRoomIsTerminal(t *testing.T) {
	supervisor, err := NewSupervisor(SupervisorOptions{
		ClientOptions: ClientOptions{Room: "not-a-room"},
		Backoff:       []time.Duration{5 * time.Millisecond},
	})
	if err != nil {
		t.Fatal(err)
	}

	err = supervisor.Run(context.Background())
	var liveErr *LiveError
	if !errors.As(err, &liveErr) || liveErr.Code != CodeRoomInvalid {
		t.Fatalf("Run error = %v", err)
	}
	if status := supervisor.Status(); !status.Terminal {
		t.Fatalf("status = %+v", status)
	}
}

func TestSupervisorStopBeforeRunDoesNotConnect(t *testing.T) {
	supervisor, err := NewSupervisor(SupervisorOptions{})
	if err != nil {
		t.Fatal(err)
	}
	supervisor.Stop()
	done := make(chan error, 1)
	go func() { done <- supervisor.Run(context.Background()) }()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Run error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("stopped supervisor started running")
	}
}

func newSupervisorWSS(
	t *testing.T,
	connections *atomic.Int32,
	afterAuth func(*websocket.Conn),
) *httptest.Server {
	t.Helper()
	upgrader := websocket.Upgrader{
		CheckOrigin: func(*http.Request) bool { return true },
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		connections.Add(1)
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		messageType, frame, err := conn.ReadMessage()
		if err != nil || messageType != websocket.BinaryMessage {
			return
		}
		header, err := DecodeHeader(frame)
		if err != nil || header.Op != 7 {
			return
		}
		_ = conn.SetReadDeadline(time.Time{})
		afterAuth(conn)
	}))
	t.Cleanup(server.Close)
	return server
}

func newSupervisorHTTPServer(
	t *testing.T,
	wssPorts []int,
	danmuCode int,
) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	requests := atomic.Int32{}
	hosts := make([]map[string]any, 0, len(wssPorts))
	for _, port := range wssPorts {
		hosts = append(hosts, map[string]any{
			"host":     "127.0.0.1",
			"wss_port": port,
		})
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/room":
			_, _ = w.Write([]byte(`{"code":0,"data":{"room_id":456,"short_id":123,"uid":789}}`))
		case "/danmu":
			requests.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": danmuCode,
				"data": map[string]any{
					"token":       "fixture-token",
					"business_id": 7,
					"host_list":   hosts,
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server, &requests
}

func supervisorClientOptions(
	baseURL string,
	room string,
	httpClient *http.Client,
) ClientOptions {
	return ClientOptions{
		HTTPClient:    httpClient,
		Dialer:        &websocket.Dialer{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
		RoomEndpoint:  baseURL + "/room",
		DanmuEndpoint: baseURL + "/danmu",
		Room:          room,
		UID:           42,
		ImgURL:        "https://i0.hdslb.com/bfs/wbi/7cd084941338484aae1ad9425b84077c.png",
		SubURL:        "https://i0.hdslb.com/bfs/wbi/4932caff0ff746eab6f01bf08b70ac45.png",
		AuthTimeout:   500 * time.Millisecond,
	}
}

func wssPort(t *testing.T, server *httptest.Server) int {
	t.Helper()
	_, portText, err := net.SplitHostPort(server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}
	return port
}

func readSupervisorFixture(t *testing.T, path string) []byte {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func waitSupervisorState(
	states <-chan ConnectionStatus,
	want ConnectionState,
	timeout time.Duration,
) (ConnectionStatus, bool) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case status := <-states:
			if status.State == want {
				return status, true
			}
		case <-timer.C:
			return ConnectionStatus{}, false
		}
	}
}

func TestSupervisorStopPreventsTerminalStatusOverwrite(t *testing.T) {
	s, err := NewSupervisor(SupervisorOptions{
		ClientOptions: ClientOptions{Room: "123", UID: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	s.running = true
	s.mu.Unlock()
	s.Stop()
	_ = s.finishTerminal(NewLiveError(CodeLoginRequired, "login required", true))
	s.setReconnecting(1, time.Second, NewLiveError(CodeNetwork, "net", false))
	if got := s.Status().State; got != ConnectionDisconnected {
		t.Fatalf("state after Stop = %s, want %s", got, ConnectionDisconnected)
	}
}

func TestSupervisorOnStateSerializedWithStop(t *testing.T) {
	var (
		inFlight atomic.Int32
		overlap  atomic.Bool
		mu       sync.Mutex
		history  []ConnectionState
	)
	entered := make(chan struct{}, 4)
	s, err := NewSupervisor(SupervisorOptions{
		ClientOptions: ClientOptions{Room: "123", UID: 1},
		OnState: func(status ConnectionStatus) {
			if inFlight.Add(1) > 1 {
				overlap.Store(true)
			}
			defer inFlight.Add(-1)
			select {
			case entered <- struct{}{}:
			default:
			}
			time.Sleep(30 * time.Millisecond)
			mu.Lock()
			history = append(history, status.State)
			mu.Unlock()
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	s.running = true
	gen := s.generation + 1
	s.generation = gen
	s.mu.Unlock()

	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		s.acceptState(gen, ConnectionStatus{State: ConnectionAuthenticated, Room: "123"})
	}()
	go func() {
		defer wg.Done()
		s.setReconnecting(1, time.Second, NewLiveError(CodeNetwork, "net", false))
	}()
	go func() {
		defer wg.Done()
		_ = s.finishTerminal(NewLiveError(CodeLoginRequired, "login required", true))
	}()

	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("OnState was not entered")
	}
	s.Stop()
	wg.Wait()

	if overlap.Load() {
		t.Fatal("OnState callbacks ran concurrently")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(history) == 0 || history[len(history)-1] != ConnectionDisconnected {
		t.Fatalf("last OnState = %v, want %s", history, ConnectionDisconnected)
	}
}
