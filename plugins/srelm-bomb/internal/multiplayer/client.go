package multiplayer

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"srelm-bomb/internal/game"
	"srelm-bomb/internal/roomserver"
)

type Callbacks struct {
	OnState  func(snap game.StateSnapshot)
	OnStatus func(mp game.MultiplayerState)
	OnError  func(msg string)
}

type pendingReq struct {
	ch chan roomserver.Envelope
}

type Client struct {
	cb      Callbacks
	mu      sync.Mutex
	conn    *websocket.Conn
	writeMu sync.Mutex

	active             bool
	connected          bool
	connecting         bool
	serverURL          string
	roomCode           string
	streamerName       string
	secret             string
	allowAudienceDanmu bool
	sharedControl      bool
	lastState          *game.StateSnapshot
	lastStatus         game.MultiplayerState
	manualDisconnect   bool
	reconnecting       bool
	stopCh             chan struct{}

	reqSeq  uint64
	pending map[string]*pendingReq
}

func NewClient(cb Callbacks) *Client {
	return &Client{
		cb:      cb,
		pending: make(map[string]*pendingReq),
	}
}

// NormalizeServerURL accepts ws://host:port, ws://host:port/ws, wss://..., or bare host:port.
func NormalizeServerURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("请先填写联机服务器地址")
	}
	if !strings.Contains(s, "://") {
		s = "ws://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", fmt.Errorf("联机服务器地址无效：%w", err)
	}
	switch strings.ToLower(u.Scheme) {
	case "http":
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	case "ws", "wss":
	default:
		return "", fmt.Errorf("仅支持 ws:// 或 wss:// 协议")
	}
	if u.Host == "" {
		return "", fmt.Errorf("联机服务器地址缺少主机名")
	}
	if u.Path == "" || u.Path == "/" {
		u.Path = "/ws"
	}
	return u.String(), nil
}

// PublicWebURL converts a ws:// or wss:// room server endpoint to its public https:// or http:// web base URL.
func PublicWebURL(serverURL string) string {
	wsURL, err := NormalizeServerURL(serverURL)
	if err != nil {
		return ""
	}
	u, err := url.Parse(wsURL)
	if err != nil {
		return ""
	}
	if strings.EqualFold(u.Scheme, "wss") {
		u.Scheme = "https"
	} else {
		u.Scheme = "http"
	}
	u.Path = ""
	u.RawQuery = ""
	u.Fragment = ""
	return strings.TrimRight(u.String(), "/")
}

func (c *Client) IsActive() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.active
}

func (c *Client) Status() game.MultiplayerState {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastStatus
}

func (c *Client) LastState() *game.StateSnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.lastState == nil {
		return nil
	}
	cp := *c.lastState
	return &cp
}

func (c *Client) emitStatus(mp game.MultiplayerState) {
	c.mu.Lock()
	c.lastStatus = mp
	c.mu.Unlock()
	if c.cb.OnStatus != nil {
		c.cb.OnStatus(mp)
	}
}

func (c *Client) emitError(msg string) {
	if c.cb.OnError != nil {
		c.cb.OnError(msg)
	}
}

func (c *Client) dial(wsURL string) (*websocket.Conn, error) {
	d := websocket.Dialer{
		HandshakeTimeout: 8 * time.Second,
	}
	conn, _, err := d.Dial(wsURL, nil)
	if err != nil {
		return nil, err
	}
	conn.SetReadLimit(128 * 1024)
	return conn, nil
}

func (c *Client) CreateRoom(serverURL, streamerName, secret string, initial game.Settings, allowAudienceDanmu, sharedControl bool) (game.StateSnapshot, error) {
	wsURL, err := NormalizeServerURL(serverURL)
	if err != nil {
		return game.StateSnapshot{}, err
	}
	c.Leave()

	c.mu.Lock()
	c.manualDisconnect = false
	c.active = true
	c.connecting = true
	c.serverURL = wsURL
	c.streamerName = strings.TrimSpace(streamerName)
	c.secret = strings.TrimSpace(secret)
	c.allowAudienceDanmu = allowAudienceDanmu
	c.sharedControl = sharedControl
	stopCh := make(chan struct{})
	c.stopCh = stopCh
	c.mu.Unlock()

	c.emitStatus(game.MultiplayerState{
		Active:     true,
		Connecting: true,
		ServerURL:  wsURL,
	})

	conn, err := c.dial(wsURL)
	if err != nil {
		c.cleanupFailed(err.Error())
		return game.StateSnapshot{}, fmt.Errorf("连接联机服务器失败：%w", err)
	}

	c.attachConn(conn, stopCh)
	payload, _ := json.Marshal(map[string]any{
		"streamerName":       c.streamerName,
		"settings":           initial,
		"allowAudienceDanmu": allowAudienceDanmu,
		"sharedControl":      sharedControl,
		"secret":             c.secret,
	})
	resp, err := c.sendRequest("create_room", payload, 8*time.Second)
	if err != nil {
		c.cleanupFailed(err.Error())
		return game.StateSnapshot{}, err
	}
	if resp.Type == "error" {
		c.cleanupFailed(resp.Error)
		return game.StateSnapshot{}, fmt.Errorf("%s", resp.Error)
	}
	var snap game.StateSnapshot
	if err := json.Unmarshal(resp.Payload, &snap); err != nil {
		c.cleanupFailed("解析房间快照失败")
		return game.StateSnapshot{}, err
	}
	snap.Multiplayer.ServerURL = wsURL
	c.recordState(snap)
	return snap, nil
}

func (c *Client) JoinRoom(serverURL, roomCode, streamerName, secret string) (game.StateSnapshot, error) {
	wsURL, err := NormalizeServerURL(serverURL)
	if err != nil {
		return game.StateSnapshot{}, err
	}
	code := strings.ToUpper(strings.TrimSpace(roomCode))
	if code == "" {
		return game.StateSnapshot{}, fmt.Errorf("请输入房间码")
	}
	c.Leave()

	c.mu.Lock()
	c.manualDisconnect = false
	c.active = true
	c.connecting = true
	c.serverURL = wsURL
	c.roomCode = code
	c.streamerName = strings.TrimSpace(streamerName)
	c.secret = strings.TrimSpace(secret)
	stopCh := make(chan struct{})
	c.stopCh = stopCh
	c.mu.Unlock()

	c.emitStatus(game.MultiplayerState{
		Active:     true,
		Connecting: true,
		ServerURL:  wsURL,
		RoomCode:   code,
	})

	conn, err := c.dial(wsURL)
	if err != nil {
		c.cleanupFailed(err.Error())
		return game.StateSnapshot{}, fmt.Errorf("连接联机服务器失败：%w", err)
	}

	c.attachConn(conn, stopCh)
	payload, _ := json.Marshal(map[string]any{
		"roomCode":     code,
		"streamerName": c.streamerName,
		"secret":       c.secret,
	})
	resp, err := c.sendRequest("join_room", payload, 8*time.Second)
	if err != nil {
		c.cleanupFailed(err.Error())
		return game.StateSnapshot{}, err
	}
	if resp.Type == "error" {
		c.cleanupFailed(resp.Error)
		return game.StateSnapshot{}, fmt.Errorf("%s", resp.Error)
	}
	var snap game.StateSnapshot
	if err := json.Unmarshal(resp.Payload, &snap); err != nil {
		c.cleanupFailed("解析房间快照失败")
		return game.StateSnapshot{}, err
	}
	snap.Multiplayer.ServerURL = wsURL
	c.recordState(snap)
	return snap, nil
}

func (c *Client) Leave() {
	c.mu.Lock()
	c.manualDisconnect = true
	c.active = false
	c.connected = false
	c.connecting = false
	c.roomCode = ""
	c.lastState = nil
	conn := c.conn
	c.conn = nil
	stopCh := c.stopCh
	c.stopCh = nil
	pend := c.pending
	c.pending = make(map[string]*pendingReq)
	c.mu.Unlock()

	if stopCh != nil {
		select {
		case <-stopCh:
		default:
			close(stopCh)
		}
	}
	if conn != nil {
		c.writeMu.Lock()
		_ = conn.SetWriteDeadline(time.Now().Add(500 * time.Millisecond))
		_ = conn.WriteJSON(roomserver.Envelope{Type: "leave_room"})
		c.writeMu.Unlock()
		_ = conn.Close()
	}
	for _, p := range pend {
		select {
		case p.ch <- roomserver.Envelope{Type: "error", Error: "已断开联机"}:
		default:
		}
	}
	c.emitStatus(game.MultiplayerState{})
}

func (c *Client) cleanupFailed(errMsg string) {
	c.mu.Lock()
	conn := c.conn
	c.conn = nil
	c.active = false
	c.connected = false
	c.connecting = false
	c.lastState = nil
	stopCh := c.stopCh
	c.stopCh = nil
	c.mu.Unlock()
	if stopCh != nil {
		select {
		case <-stopCh:
		default:
			close(stopCh)
		}
	}
	if conn != nil {
		_ = conn.Close()
	}
	c.emitStatus(game.MultiplayerState{Error: errMsg})
}

func (c *Client) SendAction(actionType string, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	wrapped, _ := json.Marshal(map[string]any{
		"actionType": actionType,
		"payload":    json.RawMessage(raw),
	})
	resp, err := c.sendRequest("action", wrapped, 6*time.Second)
	if err != nil {
		return err
	}
	if resp.Type == "error" {
		return fmt.Errorf("%s", resp.Error)
	}
	return nil
}

func (c *Client) ForwardDanmu(ev game.DanmuEvent) {
	c.mu.Lock()
	conn := c.conn
	connected := c.connected
	c.mu.Unlock()
	if conn == nil || !connected {
		return
	}
	raw, _ := json.Marshal(map[string]any{
		"uid":     ev.UID,
		"uname":   ev.Uname,
		"face":    ev.Face,
		"text":    ev.Text,
		"eventId": ev.ID,
	})
	c.writeMu.Lock()
	_ = conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
	_ = conn.WriteJSON(roomserver.Envelope{Type: "danmu", Payload: raw})
	c.writeMu.Unlock()
}

func (c *Client) sendRequest(msgType string, payload json.RawMessage, timeout time.Duration) (roomserver.Envelope, error) {
	c.mu.Lock()
	conn := c.conn
	if conn == nil {
		c.mu.Unlock()
		return roomserver.Envelope{}, fmt.Errorf("未连接至联机服务器")
	}
	c.reqSeq++
	reqID := fmt.Sprintf("req-%d", c.reqSeq)
	pr := &pendingReq{ch: make(chan roomserver.Envelope, 1)}
	c.pending[reqID] = pr
	c.mu.Unlock()

	defer func() {
		c.mu.Lock()
		delete(c.pending, reqID)
		c.mu.Unlock()
	}()

	c.writeMu.Lock()
	_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	err := conn.WriteJSON(roomserver.Envelope{Type: msgType, ReqID: reqID, Payload: payload})
	c.writeMu.Unlock()
	if err != nil {
		return roomserver.Envelope{}, err
	}

	// For fire-and-update actions, the server broadcasts room_state rather than echoing reqId on success.
	if msgType == "action" {
		select {
		case resp := <-pr.ch:
			return resp, nil
		case <-time.After(120 * time.Millisecond):
			return roomserver.Envelope{Type: "ok"}, nil
		}
	}

	select {
	case resp := <-pr.ch:
		return resp, nil
	case <-time.After(timeout):
		return roomserver.Envelope{}, fmt.Errorf("等待房间服务器响应超时")
	}
}

func (c *Client) attachConn(conn *websocket.Conn, stopCh chan struct{}) {
	c.mu.Lock()
	c.conn = conn
	c.mu.Unlock()

	go c.readLoop(conn, stopCh)
}

func (c *Client) readLoop(conn *websocket.Conn, stopCh chan struct{}) {
	defer func() {
		c.handleDisconnect(conn, stopCh)
	}()
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		var env roomserver.Envelope
		if err := json.Unmarshal(data, &env); err != nil {
			continue
		}
		if env.ReqID != "" {
			c.mu.Lock()
			pr, ok := c.pending[env.ReqID]
			c.mu.Unlock()
			if ok {
				select {
				case pr.ch <- env:
				default:
				}
				if env.Type == "error" || env.Type == "room_joined" || env.Type == "room_left" || env.Type == "pong" {
					continue
				}
			}
		}
		switch env.Type {
		case "room_joined", "room_state":
			var snap game.StateSnapshot
			if json.Unmarshal(env.Payload, &snap) == nil {
				c.mu.Lock()
				snap.Multiplayer.ServerURL = c.serverURL
				c.mu.Unlock()
				c.recordState(snap)
			}
		case "error":
			if env.Error != "" {
				c.emitError(env.Error)
			}
		}
	}
}

func (c *Client) recordState(snap game.StateSnapshot) {
	c.mu.Lock()
	c.connected = true
	c.connecting = false
	c.roomCode = snap.Multiplayer.RoomCode
	cp := snap
	c.lastState = &cp
	c.lastStatus = snap.Multiplayer
	c.mu.Unlock()
	if c.cb.OnState != nil {
		c.cb.OnState(snap)
	}
}

func (c *Client) handleDisconnect(conn *websocket.Conn, stopCh chan struct{}) {
	c.mu.Lock()
	if c.conn != conn {
		c.mu.Unlock()
		return
	}
	c.conn = nil
	c.connected = false
	manual := c.manualDisconnect || !c.active
	alreadyReconnecting := c.reconnecting
	serverURL := c.serverURL
	roomCode := c.roomCode
	streamerName := c.streamerName
	secret := c.secret
	c.mu.Unlock()

	if manual || roomCode == "" {
		return
	}
	c.emitStatus(game.MultiplayerState{
		Active:     true,
		Connected:  false,
		Connecting: true,
		ServerURL:  serverURL,
		RoomCode:   roomCode,
		Error:      "连接已断开，正在尝试自动重连…",
	})
	if alreadyReconnecting {
		return
	}
	c.mu.Lock()
	c.reconnecting = true
	c.mu.Unlock()

	go c.reconnectLoop(stopCh, serverURL, roomCode, streamerName, secret)
}

func (c *Client) reconnectLoop(stopCh chan struct{}, serverURL, roomCode, streamerName, secret string) {
	defer func() {
		c.mu.Lock()
		c.reconnecting = false
		c.mu.Unlock()
	}()
	delays := []time.Duration{1 * time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 8 * time.Second}
	for attempt, d := range delays {
		select {
		case <-stopCh:
			return
		case <-time.After(d):
		}
		c.mu.Lock()
		stillActive := c.active && !c.manualDisconnect
		c.mu.Unlock()
		if !stillActive {
			return
		}
		conn, err := c.dial(serverURL)
		if err != nil {
			c.emitStatus(game.MultiplayerState{
				Active:     true,
				Connecting: attempt < len(delays)-1,
				ServerURL:  serverURL,
				RoomCode:   roomCode,
				Error:      fmt.Sprintf("第 %d 次重连失败：%v", attempt+1, err),
			})
			continue
		}
		c.attachConn(conn, stopCh)
		payload, _ := json.Marshal(map[string]any{
			"roomCode":     roomCode,
			"streamerName": streamerName,
			"secret":       secret,
		})
		resp, err := c.sendRequest("join_room", payload, 8*time.Second)
		if err == nil && resp.Type == "room_joined" {
			var snap game.StateSnapshot
			if json.Unmarshal(resp.Payload, &snap) == nil {
				snap.Multiplayer.ServerURL = serverURL
				c.recordState(snap)
				return
			}
		}
		_ = conn.Close()
		if err == nil && resp.Type == "error" && strings.Contains(resp.Error, "不存在") {
			c.cleanupFailed("房间已关闭：" + resp.Error)
			return
		}
	}
	c.cleanupFailed("重连失败，已回到单机模式")
}
