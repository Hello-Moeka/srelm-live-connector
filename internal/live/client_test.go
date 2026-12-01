package live

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"lockchain-base/internal/events"
)

type liveTestService struct {
	httpServer *httptest.Server
	wssServer  *httptest.Server

	authPacket      chan testAuthBody
	heartbeatPacket chan struct{}
	pingReceived    chan struct{}
	postAuthFrames  [][]byte

	ignorePing       bool
	businessInterval time.Duration
	businessFrame    []byte
}

type testAuthBody struct {
	UID    int64  `json:"uid"`
	RoomID int64  `json:"roomid"`
	Key    string `json:"key"`
}

func newLiveTestService(t *testing.T, sendAuth bool, heartbeat bool) *liveTestService {
	t.Helper()
	service := &liveTestService{
		authPacket:      make(chan testAuthBody, 1),
		heartbeatPacket: make(chan struct{}, 16),
		pingReceived:    make(chan struct{}, 16),
	}

	upgrader := websocket.Upgrader{
		CheckOrigin: func(*http.Request) bool { return true },
	}
	service.wssServer = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()

		var serverWriteMu sync.Mutex
		serverWrite := func(messageType int, data []byte) error {
			serverWriteMu.Lock()
			defer serverWriteMu.Unlock()
			_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
			return conn.WriteMessage(messageType, data)
		}
		conn.SetPingHandler(func(appData string) error {
			select {
			case service.pingReceived <- struct{}{}:
			default:
			}
			if service.ignorePing {
				return nil
			}
			serverWriteMu.Lock()
			_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
			err := conn.WriteControl(websocket.PongMessage, []byte(appData), time.Now().Add(2*time.Second))
			serverWriteMu.Unlock()
			return err
		})

		messageType, frame, err := conn.ReadMessage()
		if err != nil || messageType != websocket.BinaryMessage {
			return
		}
		header, err := DecodeHeader(frame)
		if err != nil || header.Op != 7 {
			return
		}
		var body testAuthBody
		if err := json.Unmarshal(frame[HeaderLen:], &body); err != nil {
			return
		}
		service.authPacket <- body
		if sendAuth {
			if err := serverWrite(websocket.BinaryMessage, EncodePacket(1, 8, nil)); err != nil {
				return
			}
		}
		for _, frame := range service.postAuthFrames {
			if err := serverWrite(websocket.BinaryMessage, frame); err != nil {
				return
			}
		}

		stopPeriodic := make(chan struct{})
		defer close(stopPeriodic)
		if service.businessInterval > 0 && len(service.businessFrame) > 0 {
			go func() {
				ticker := time.NewTicker(service.businessInterval)
				defer ticker.Stop()
				for {
					select {
					case <-stopPeriodic:
						return
					case <-ticker.C:
						if err := serverWrite(websocket.BinaryMessage, service.businessFrame); err != nil {
							return
						}
					}
				}
			}()
		}

		for {
			_, payload, err := conn.ReadMessage()
			if err != nil {
				return
			}
			h, err := DecodeHeader(payload)
			if err != nil {
				return
			}
			if heartbeat && h.Op == 2 {
				select {
				case service.heartbeatPacket <- struct{}{}:
				default:
				}
				var popularity [4]byte
				popularity[2] = 0x04
				popularity[3] = 0xd2
				_ = serverWrite(websocket.BinaryMessage, EncodePacket(1, 3, popularity[:]))
			}
		}
	}))

	_, portText, err := net.SplitHostPort(service.wssServer.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	wssPort, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}

	httpMux := http.NewServeMux()
	httpMux.HandleFunc("/room", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":0,"data":{"room_id":456,"short_id":123,"uid":789,"live_status":1}}`))
	})
	httpMux.HandleFunc("/danmu", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("w_rid") == "" || r.URL.Query().Get("wts") == "" {
			http.Error(w, "missing signature", http.StatusBadRequest)
			return
		}
		if cookie, err := r.Cookie("SESSDATA"); err != nil || cookie.Value != "secret-cookie" {
			http.Error(w, "missing cookie", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code": 0,
			"data": map[string]any{
				"token":       "secret-token",
				"business_id": 7,
				"host_list": []map[string]any{{
					"host":     "127.0.0.1",
					"wss_port": wssPort,
				}},
			},
		})
	})
	service.httpServer = httptest.NewServer(httpMux)
	t.Cleanup(func() {
		service.httpServer.Close()
		service.wssServer.Close()
	})
	return service
}

func TestLiveHandshakeRequiresRoomAuthResponse(t *testing.T) {
	t.Run("authenticated", func(t *testing.T) {
		service := newLiveTestService(t, true, false)
		states := make(chan ConnectionStatus, 32)
		client, err := NewClient(ClientOptions{
			HTTPClient:    service.httpServer.Client(),
			Dialer:        testWSSDialer(),
			RoomEndpoint:  service.httpServer.URL + "/room",
			DanmuEndpoint: service.httpServer.URL + "/danmu",
			Room:          "123",
			UID:           42,
			ImgURL:        "https://i0.hdslb.com/bfs/wbi/7cd084941338484aae1ad9425b84077c.png",
			SubURL:        "https://i0.hdslb.com/bfs/wbi/4932caff0ff746eab6f01bf08b70ac45.png",
			Cookies:       []*http.Cookie{{Name: "SESSDATA", Value: "secret-cookie"}},
			AuthTimeout:   500 * time.Millisecond,
			OnState: func(status ConnectionStatus) {
				states <- status
			},
		})
		if err != nil {
			t.Fatal(err)
		}

		ctx, cancel := context.WithCancel(context.Background())
		runDone := make(chan error, 1)
		go func() { runDone <- client.Run(ctx) }()

		authenticated := waitForState(t, states, ConnectionAuthenticated)
		if authenticated.RealRoom != 456 || authenticated.AnchorUID != 789 {
			t.Fatalf("authenticated status = %+v", authenticated)
		}
		if strings.Contains(fmt.Sprint(authenticated), "secret-token") ||
			strings.Contains(fmt.Sprint(authenticated), "secret-cookie") {
			t.Fatalf("credential leaked in status: %+v", authenticated)
		}

		select {
		case body := <-service.authPacket:
			if body.UID != 42 || body.RoomID != 456 || body.Key != "secret-token" {
				t.Fatalf("auth body = %+v", body)
			}
		case <-time.After(time.Second):
			t.Fatal("server did not receive op=7")
		}

		client.Disconnect()
		cancel()
		select {
		case <-runDone:
		case <-time.After(2 * time.Second):
			t.Fatal("Run did not stop after Disconnect")
		}
		if client.Status().State != ConnectionIdle {
			t.Fatalf("status after disconnect = %+v", client.Status())
		}
	})

	t.Run("without op8", func(t *testing.T) {
		service := newLiveTestService(t, false, false)
		states := make(chan ConnectionStatus, 32)
		client, err := NewClient(ClientOptions{
			HTTPClient:    service.httpServer.Client(),
			Dialer:        testWSSDialer(),
			RoomEndpoint:  service.httpServer.URL + "/room",
			DanmuEndpoint: service.httpServer.URL + "/danmu",
			Room:          "123",
			UID:           42,
			ImgURL:        "https://i0.hdslb.com/bfs/wbi/7cd084941338484aae1ad9425b84077c.png",
			SubURL:        "https://i0.hdslb.com/bfs/wbi/4932caff0ff746eab6f01bf08b70ac45.png",
			Cookies:       []*http.Cookie{{Name: "SESSDATA", Value: "secret-cookie"}},
			AuthTimeout:   150 * time.Millisecond,
			OnState: func(status ConnectionStatus) {
				states <- status
			},
		})
		if err != nil {
			t.Fatal(err)
		}

		err = client.Run(context.Background())
		var liveErr *LiveError
		if !errors.As(err, &liveErr) || liveErr.Code != CodeWSSAuth {
			t.Fatalf("error = %v", err)
		}
		if hasState(states, ConnectionAuthenticated) {
			t.Fatal("client became authenticated without op=8")
		}
		if client.Status().State != ConnectionError {
			t.Fatalf("status = %+v", client.Status())
		}
	})
}

func TestHeartbeatAfterAuthentication(t *testing.T) {
	service := newLiveTestService(t, true, true)
	states := make(chan ConnectionStatus, 32)
	client, err := NewClient(ClientOptions{
		HTTPClient:        service.httpServer.Client(),
		Dialer:            testWSSDialer(),
		RoomEndpoint:      service.httpServer.URL + "/room",
		DanmuEndpoint:     service.httpServer.URL + "/danmu",
		Room:              "123",
		UID:               42,
		ImgURL:            "https://i0.hdslb.com/bfs/wbi/7cd084941338484aae1ad9425b84077c.png",
		SubURL:            "https://i0.hdslb.com/bfs/wbi/4932caff0ff746eab6f01bf08b70ac45.png",
		Cookies:           []*http.Cookie{{Name: "SESSDATA", Value: "secret-cookie"}},
		AuthTimeout:       500 * time.Millisecond,
		HeartbeatInterval: 20 * time.Millisecond,
		OnState: func(status ConnectionStatus) {
			states <- status
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	runDone := make(chan error, 1)
	go func() {
		runDone <- client.Run(context.Background())
	}()
	waitForState(t, states, ConnectionAuthenticated)

	select {
	case <-service.heartbeatPacket:
	case <-time.After(time.Second):
		t.Fatal("server did not receive op=2 heartbeat")
	}

	client.Disconnect()
	select {
	case <-runDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop after heartbeat test")
	}
}

func TestIsolatedMalformedPacketDoesNotCloseLiveConnection(t *testing.T) {
	service := newLiveTestService(t, true, false)
	body, err := os.ReadFile("testdata/op5_danmu.json")
	if err != nil {
		t.Fatal(err)
	}
	service.postAuthFrames = [][]byte{
		{0, 0, 0, 1},
		EncodePacket(1, 5, []byte("{")),
		EncodePacket(1, 5, body),
	}
	eventsReceived := make(chan events.Event, 1)
	errorsReceived := make(chan error, 1)
	client, err := NewClient(ClientOptions{
		HTTPClient:    service.httpServer.Client(),
		Dialer:        testWSSDialer(),
		RoomEndpoint:  service.httpServer.URL + "/room",
		DanmuEndpoint: service.httpServer.URL + "/danmu",
		Room:          "123",
		UID:           42,
		ImgURL:        "https://i0.hdslb.com/bfs/wbi/7cd084941338484aae1ad9425b84077c.png",
		SubURL:        "https://i0.hdslb.com/bfs/wbi/4932caff0ff746eab6f01bf08b70ac45.png",
		Cookies:       []*http.Cookie{{Name: "SESSDATA", Value: "secret-cookie"}},
		AuthTimeout:   500 * time.Millisecond,
		OnEvent: func(event events.Event) {
			eventsReceived <- event
		},
		OnError: func(err error) {
			errorsReceived <- err
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	runDone := make(chan error, 1)
	go func() { runDone <- client.Run(context.Background()) }()
	select {
	case event := <-eventsReceived:
		if event.Kind != "danmu" {
			t.Fatalf("event kind = %q, want danmu", event.Kind)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("valid packet after one malformed packet was not delivered")
	}
	if client.Status().State != ConnectionAuthenticated {
		t.Fatalf("status = %+v, want authenticated", client.Status())
	}
	if client.EventErrors() != 1 {
		t.Fatalf("EventErrors = %d, want 1", client.EventErrors())
	}
	select {
	case err := <-errorsReceived:
		if err == nil {
			t.Fatal("OnError received nil")
		}
	case <-time.After(time.Second):
		t.Fatal("OnError was not called for malformed op=5")
	}

	client.Disconnect()
	select {
	case <-runDone:
	case <-time.After(2 * time.Second):
		t.Fatal("client did not stop")
	}
}

func TestConsecutiveMalformedPacketsCloseLiveConnection(t *testing.T) {
	service := newLiveTestService(t, true, false)
	service.postAuthFrames = [][]byte{
		{0, 0, 0, 1},
		{0, 0, 0, 1},
		{0, 0, 0, 1},
	}
	client, err := NewClient(ClientOptions{
		HTTPClient:    service.httpServer.Client(),
		Dialer:        testWSSDialer(),
		RoomEndpoint:  service.httpServer.URL + "/room",
		DanmuEndpoint: service.httpServer.URL + "/danmu",
		Room:          "123",
		UID:           42,
		ImgURL:        "https://i0.hdslb.com/bfs/wbi/7cd084941338484aae1ad9425b84077c.png",
		SubURL:        "https://i0.hdslb.com/bfs/wbi/4932caff0ff746eab6f01bf08b70ac45.png",
		Cookies:       []*http.Cookie{{Name: "SESSDATA", Value: "secret-cookie"}},
		AuthTimeout:   500 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}

	err = client.Run(context.Background())
	var liveErr *LiveError
	if !errors.As(err, &liveErr) || liveErr.Code != CodeProtocol {
		t.Fatalf("Run error = %v, want protocol error", err)
	}
}

func TestWatchdogSendsPing(t *testing.T) {
	service := newLiveTestService(t, true, true)
	states := make(chan ConnectionStatus, 32)
	client, err := NewClient(ClientOptions{
		HTTPClient:        service.httpServer.Client(),
		Dialer:            testWSSDialer(),
		RoomEndpoint:      service.httpServer.URL + "/room",
		DanmuEndpoint:     service.httpServer.URL + "/danmu",
		Room:              "123",
		UID:               42,
		ImgURL:            "https://i0.hdslb.com/bfs/wbi/7cd084941338484aae1ad9425b84077c.png",
		SubURL:            "https://i0.hdslb.com/bfs/wbi/4932caff0ff746eab6f01bf08b70ac45.png",
		Cookies:           []*http.Cookie{{Name: "SESSDATA", Value: "secret-cookie"}},
		AuthTimeout:       2 * time.Second,
		HeartbeatInterval: 20 * time.Millisecond,
		PongWait:          2 * time.Second,
		OnState: func(status ConnectionStatus) {
			states <- status
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	runDone := make(chan error, 1)
	go func() {
		runDone <- client.Run(context.Background())
	}()
	waitForState(t, states, ConnectionAuthenticated)

	select {
	case <-service.pingReceived:
	case <-time.After(3 * time.Second):
		t.Fatal("server did not receive websocket ping")
	}

	select {
	case <-service.heartbeatPacket:
	case <-time.After(3 * time.Second):
		t.Fatal("server did not receive op=2 heartbeat alongside ping")
	}

	client.Disconnect()
	select {
	case <-runDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop after watchdog ping test")
	}
}

func TestWatchdogReadTimeoutWhenSilent(t *testing.T) {
	service := newLiveTestService(t, true, false)
	service.ignorePing = true
	client, err := NewClient(ClientOptions{
		HTTPClient:    service.httpServer.Client(),
		Dialer:        testWSSDialer(),
		RoomEndpoint:  service.httpServer.URL + "/room",
		DanmuEndpoint: service.httpServer.URL + "/danmu",
		Room:          "123",
		UID:           42,
		ImgURL:        "https://i0.hdslb.com/bfs/wbi/7cd084941338484aae1ad9425b84077c.png",
		SubURL:        "https://i0.hdslb.com/bfs/wbi/4932caff0ff746eab6f01bf08b70ac45.png",
		Cookies:       []*http.Cookie{{Name: "SESSDATA", Value: "secret-cookie"}},
		AuthTimeout:   2 * time.Second,
		PongWait:      150 * time.Millisecond,
		PingInterval:  20 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}

	err = client.Run(context.Background())
	var liveErr *LiveError
	if !errors.As(err, &liveErr) {
		t.Fatalf("Run error = %v, want LiveError", err)
	}
	if liveErr.Code != CodeNetwork {
		t.Fatalf("Run error code = %q, want %q", liveErr.Code, CodeNetwork)
	}
	if liveErr.Terminal {
		t.Fatal("read timeout must be non-terminal so Supervisor rebuilds")
	}
	lowered := strings.ToLower(liveErr.Message)
	if !strings.Contains(lowered, "\u8d85\u65f6") && !strings.Contains(lowered, "timeout") {
		t.Fatalf("timeout message should be explicit, got %q", liveErr.Message)
	}
	if client.Status().State != ConnectionError {
		t.Fatalf("status = %+v, want error after read timeout", client.Status())
	}
}

func TestWatchdogBusinessMessagesKeepAlive(t *testing.T) {
	service := newLiveTestService(t, true, false)
	service.ignorePing = true
	var popularity [4]byte
	popularity[2] = 0x04
	popularity[3] = 0xd2
	service.businessFrame = EncodePacket(1, 3, popularity[:])
	service.businessInterval = 30 * time.Millisecond
	states := make(chan ConnectionStatus, 32)
	client, err := NewClient(ClientOptions{
		HTTPClient:    service.httpServer.Client(),
		Dialer:        testWSSDialer(),
		RoomEndpoint:  service.httpServer.URL + "/room",
		DanmuEndpoint: service.httpServer.URL + "/danmu",
		Room:          "123",
		UID:           42,
		ImgURL:        "https://i0.hdslb.com/bfs/wbi/7cd084941338484aae1ad9425b84077c.png",
		SubURL:        "https://i0.hdslb.com/bfs/wbi/4932caff0ff746eab6f01bf08b70ac45.png",
		Cookies:       []*http.Cookie{{Name: "SESSDATA", Value: "secret-cookie"}},
		AuthTimeout:   2 * time.Second,
		PongWait:      300 * time.Millisecond,
		PingInterval:  40 * time.Millisecond,
		OnState: func(status ConnectionStatus) {
			states <- status
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	runDone := make(chan error, 1)
	go func() {
		runDone <- client.Run(context.Background())
	}()
	waitForState(t, states, ConnectionAuthenticated)

	select {
	case err := <-runDone:
		t.Fatalf("client exited early despite business keepalive: %v", err)
	case <-time.After(900 * time.Millisecond):
	}

	if client.Status().State != ConnectionAuthenticated {
		t.Fatalf("status = %+v, want authenticated while business messages flow", client.Status())
	}

	client.Disconnect()
	select {
	case <-runDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop after business keepalive test")
	}
}

func TestWatchdogPongKeepsAlive(t *testing.T) {
	service := newLiveTestService(t, true, false)
	states := make(chan ConnectionStatus, 32)
	client, err := NewClient(ClientOptions{
		HTTPClient:    service.httpServer.Client(),
		Dialer:        testWSSDialer(),
		RoomEndpoint:  service.httpServer.URL + "/room",
		DanmuEndpoint: service.httpServer.URL + "/danmu",
		Room:          "123",
		UID:           42,
		ImgURL:        "https://i0.hdslb.com/bfs/wbi/7cd084941338484aae1ad9425b84077c.png",
		SubURL:        "https://i0.hdslb.com/bfs/wbi/4932caff0ff746eab6f01bf08b70ac45.png",
		Cookies:       []*http.Cookie{{Name: "SESSDATA", Value: "secret-cookie"}},
		AuthTimeout:   2 * time.Second,
		PongWait:      300 * time.Millisecond,
		PingInterval:  40 * time.Millisecond,
		OnState: func(status ConnectionStatus) {
			states <- status
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	runDone := make(chan error, 1)
	go func() {
		runDone <- client.Run(context.Background())
	}()
	waitForState(t, states, ConnectionAuthenticated)

	select {
	case <-service.pingReceived:
	case <-time.After(3 * time.Second):
		t.Fatal("server did not receive ping for pong keepalive")
	}

	select {
	case err := <-runDone:
		t.Fatalf("client exited early despite pong keepalive: %v", err)
	case <-time.After(900 * time.Millisecond):
	}

	if client.Status().State != ConnectionAuthenticated {
		t.Fatalf("status = %+v, want authenticated while pong refreshes deadline", client.Status())
	}

	client.Disconnect()
	select {
	case <-runDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop after pong keepalive test")
	}
}

func testWSSDialer() *websocket.Dialer {
	return &websocket.Dialer{
		HandshakeTimeout: 2 * time.Second,
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true,
		},
	}
}

func waitForState(
	t *testing.T,
	states <-chan ConnectionStatus,
	want ConnectionState,
) ConnectionStatus {
	t.Helper()
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	for {
		select {
		case status := <-states:
			if status.State == want {
				return status
			}
		case <-timer.C:
			t.Fatalf("state %s not received", want)
		}
	}
}

func hasState(states <-chan ConnectionStatus, want ConnectionState) bool {
	for {
		select {
		case status := <-states:
			if status.State == want {
				return true
			}
		default:
			return false
		}
	}
}
