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
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

type liveTestService struct {
	httpServer *httptest.Server
	wssServer  *httptest.Server

	authPacket      chan testAuthBody
	heartbeatPacket chan struct{}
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
		heartbeatPacket: make(chan struct{}, 4),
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
			_ = conn.WriteMessage(websocket.BinaryMessage, EncodePacket(1, 8, nil))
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
				_ = conn.WriteMessage(websocket.BinaryMessage, EncodePacket(1, 3, popularity[:]))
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
