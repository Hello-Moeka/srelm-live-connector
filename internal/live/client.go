package live

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"lockchain-base/internal/events"
)

const (
	defaultHTTPTimeout       = 12 * time.Second
	defaultAuthTimeout       = 8 * time.Second
	defaultHeartbeatInterval = 30 * time.Second
	defaultPongWait          = 75 * time.Second
	defaultWriteTimeout      = 5 * time.Second
	maxFrameSize             = 16 << 20
)

type ConnectionState string

const (
	ConnectionIdle          ConnectionState = "idle"
	ConnectionConnecting    ConnectionState = "connecting"
	ConnectionAuthenticated ConnectionState = "authenticated"
	ConnectionReconnecting  ConnectionState = "reconnecting"
	ConnectionDisconnected  ConnectionState = "disconnected"
	ConnectionError         ConnectionState = "error"
)

type ConnectionStatus struct {
	State           ConnectionState `json:"state"`
	Room            string          `json:"room"`
	RealRoom        int64           `json:"realRoom"`
	AnchorUID       int64           `json:"anchorUid"`
	LastConnectedAt string          `json:"lastConnectedAt"`
	LastErrorCode   string          `json:"lastErrorCode"`
	StatusDetail    string          `json:"statusDetail"`
	Popularity      uint32          `json:"popularity"`
	ReconnectCount  int             `json:"reconnectCount"`
	Terminal        bool            `json:"terminal"`
	LastEventKind   string          `json:"lastEventKind"`
	LastEventAt     string          `json:"lastEventAt"`
}

type DanmuHost struct {
	Host    string `json:"host"`
	Port    int    `json:"port"`
	WSSPort int    `json:"wss_port"`
	WSPort  int    `json:"ws_port"`
}

type DanmuInfo struct {
	Token      string
	BusinessID int
	Hosts      []DanmuHost
}

type danmuInfoResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		Token      string      `json:"token"`
		BusinessID int         `json:"business_id"`
		HostList   []DanmuHost `json:"host_list"`
	} `json:"data"`
}

type ClientOptions struct {
	HTTPClient        *http.Client
	Dialer            *websocket.Dialer
	RoomEndpoint      string
	DanmuEndpoint     string
	Room              string
	UID               int64
	ImgURL            string
	SubURL            string
	Buvid             string
	Cookies           []*http.Cookie
	HostOffset        int
	HeartbeatInterval time.Duration
	PingInterval      time.Duration
	PongWait          time.Duration
	ReadTimeout       time.Duration
	AuthTimeout       time.Duration
	Now               func() time.Time
	OnState           func(ConnectionStatus)
	OnEvent           func(events.Event)
	OnError           func(error)
}

type Client struct {
	options ClientOptions

	mu          sync.RWMutex
	status      ConnectionStatus
	started     bool
	manual      bool
	cancel      context.CancelFunc
	conn        *websocket.Conn
	runDone     chan struct{}
	eventErrors uint64

	writeMu sync.Mutex
}

func NewClient(options ClientOptions) (*Client, error) {
	if options.HTTPClient == nil {
		options.HTTPClient = &http.Client{Timeout: defaultHTTPTimeout}
	}
	if options.Dialer == nil {
		options.Dialer = websocket.DefaultDialer
	}
	if options.RoomEndpoint == "" {
		options.RoomEndpoint = DefaultRoomEndpoint()
	}
	if options.DanmuEndpoint == "" {
		options.DanmuEndpoint = "https://api.live.bilibili.com/xlive/web-room/v1/index/getDanmuInfo"
	}
	if options.AuthTimeout <= 0 {
		options.AuthTimeout = defaultAuthTimeout
	}
	if options.PongWait <= 0 {
		if options.ReadTimeout > 0 {
			options.PongWait = options.ReadTimeout
		} else {
			options.PongWait = defaultPongWait
		}
	}
	if options.ReadTimeout <= 0 {
		options.ReadTimeout = options.PongWait
	}
	if options.PingInterval <= 0 {
		if options.HeartbeatInterval > 0 {
			options.PingInterval = options.HeartbeatInterval
		} else {
			options.PingInterval = defaultHeartbeatInterval
		}
	}
	if options.HeartbeatInterval <= 0 {
		options.HeartbeatInterval = options.PingInterval
	}
	if options.Now == nil {
		options.Now = time.Now
	}
	return &Client{
		options: options,
		status: ConnectionStatus{
			State:        ConnectionIdle,
			Room:         strings.TrimSpace(options.Room),
			StatusDetail: "尚未连接",
		},
	}, nil
}

func (c *Client) Run(ctx context.Context) error {
	c.mu.Lock()
	if c.started {
		c.mu.Unlock()
		return errors.New("直播连接已启动")
	}
	c.started = true
	c.manual = false
	runCtx, cancel := context.WithCancel(ctx)
	c.cancel = cancel
	c.runDone = make(chan struct{})
	runDone := c.runDone
	c.mu.Unlock()
	defer func() {
		cancel()
		c.mu.Lock()
		if c.runDone == runDone {
			c.cancel = nil
		}
		c.mu.Unlock()
		close(runDone)
	}()

	c.setState(ConnectionStatus{
		State:        ConnectionConnecting,
		Room:         strings.TrimSpace(c.options.Room),
		StatusDetail: "正在解析直播间",
	})
	room, err := ResolveRoom(runCtx, c.options.HTTPClient, c.options.RoomEndpoint, c.options.Room)
	if err != nil {
		return c.finishWithError(err)
	}
	c.updateRoom(room)

	mixinKey, err := BuildMixinKey(c.options.ImgURL, c.options.SubURL)
	if err != nil {
		return c.finishWithError(NewLiveError(CodeWbiInvalid, err.Error(), true))
	}
	danmu, err := GetDanmuInfo(
		runCtx,
		c.options.HTTPClient,
		c.options.DanmuEndpoint,
		room.RoomID,
		c.options.Cookies,
		mixinKey,
		c.options.Now(),
	)
	if err != nil {
		return c.finishWithError(err)
	}
	wssURL, err := SelectWSSURLAt(danmu.Hosts, c.options.HostOffset)
	if err != nil {
		return c.finishWithError(err)
	}
	c.setStatusDetail("正在建立弹幕连接")

	headers := http.Header{}
	headers.Set("User-Agent", browserUserAgent())
	headers.Set("Origin", "https://live.bilibili.com")
	if cookie := cookieHeader(c.options.Cookies); cookie != "" {
		headers.Set("Cookie", cookie)
	}
	conn, _, err := c.options.Dialer.DialContext(runCtx, wssURL, headers)
	if err != nil {
		return c.finishWithError(NewLiveError(CodeNetwork, "弹幕连接失败，请检查网络", false))
	}
	conn.SetReadLimit(maxFrameSize)
	pongWait := c.effectivePongWait()
	_ = conn.SetReadDeadline(time.Now().Add(pongWait))
	conn.SetPongHandler(func(string) error {
		_ = conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})
	conn.SetPingHandler(func(appData string) error {
		_ = conn.SetReadDeadline(time.Now().Add(pongWait))
		c.writeMu.Lock()
		_ = conn.SetWriteDeadline(time.Now().Add(defaultWriteTimeout))
		err := conn.WriteControl(websocket.PongMessage, []byte(appData), time.Now().Add(defaultWriteTimeout))
		c.writeMu.Unlock()
		return err
	})
	c.mu.Lock()
	if c.manual {
		c.mu.Unlock()
		_ = conn.Close()
		return context.Canceled
	}
	c.conn = conn
	c.mu.Unlock()
	defer func() {
		_ = conn.Close()
		c.mu.Lock()
		if c.conn == conn {
			c.conn = nil
		}
		c.mu.Unlock()
	}()

	authResult := make(chan error, 1)
	authReady := make(chan struct{})
	var authReadyOnce sync.Once
	releaseAuthReady := func() {
		authReadyOnce.Do(func() { close(authReady) })
	}
	defer releaseAuthReady()
	readDone := make(chan error, 1)
	readFinished := make(chan struct{})
	go func() {
		readDone <- c.readLoop(runCtx, conn, room.RoomID, authResult, authReady)
		close(readFinished)
	}()
	go func() {
		select {
		case <-runCtx.Done():
			_ = conn.Close()
		case <-readFinished:
		}
	}()

	if err := c.writePacket(conn, EncodePacket(1, 7, AuthBody(
		c.options.UID,
		room.RoomID,
		c.options.Buvid,
		danmu.Token,
	))); err != nil {
		return c.finishWithError(NewLiveError(CodeNetwork, "无法发送弹幕认证包", false))
	}

	timer := time.NewTimer(c.options.AuthTimeout)
	defer timer.Stop()
	select {
	case err := <-authResult:
		if err != nil {
			return c.finishWithError(err)
		}
	case <-timer.C:
		return c.finishWithError(NewLiveError(CodeWSSAuth, "弹幕认证超时", false))
	case <-runCtx.Done():
		return runCtx.Err()
	}

	now := c.options.Now().UTC().Format(time.RFC3339)
	c.setState(ConnectionStatus{
		State:           ConnectionAuthenticated,
		Room:            c.options.Room,
		RealRoom:        room.RoomID,
		AnchorUID:       room.AnchorUID,
		LastConnectedAt: now,
		StatusDetail:    "弹幕连接已认证",
	})
	releaseAuthReady()

	heartbeatCtx, stopHeartbeat := context.WithCancel(runCtx)
	heartbeatDone := make(chan struct{})
	go c.heartbeatLoop(heartbeatCtx, conn, heartbeatDone)
	err = <-readDone
	stopHeartbeat()
	<-heartbeatDone
	if c.isManual() || runCtx.Err() != nil {
		return runCtx.Err()
	}
	if err == nil {
		err = NewLiveError(CodeNetwork, "弹幕连接已断开", false)
	}
	return c.finishWithError(err)
}

func (c *Client) Disconnect() {
	c.mu.Lock()
	c.manual = true
	cancel := c.cancel
	conn := c.conn
	runDone := c.runDone
	c.status = ConnectionStatus{
		State:        ConnectionIdle,
		StatusDetail: "已断开",
	}
	status := c.status
	callback := c.options.OnState
	c.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if conn != nil {
		_ = conn.Close()
	}
	if callback != nil {
		callback(status)
	}
	if runDone != nil {
		select {
		case <-runDone:
		case <-time.After(2 * time.Second):
		}
	}
}

func (c *Client) Status() ConnectionStatus {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.status
}

func (c *Client) EventErrors() uint64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.eventErrors
}

func GetDanmuInfo(
	ctx context.Context,
	client *http.Client,
	endpoint string,
	roomID int64,
	cookies []*http.Cookie,
	mixinKey string,
	now time.Time,
) (DanmuInfo, error) {
	if roomID <= 0 {
		return DanmuInfo{}, NewLiveError(CodeRoomInvalid, "真实直播间号无效", true)
	}
	if endpoint == "" {
		endpoint = "https://api.live.bilibili.com/xlive/web-room/v1/index/getDanmuInfo"
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return DanmuInfo{}, NewLiveError(CodeDanmuInfo, "弹幕服务地址无效", true)
	}
	params := parsed.Query()
	params.Set("id", strconv.FormatInt(roomID, 10))
	params.Set("type", "0")
	signed, err := SignWbi(params, mixinKey, now.Unix())
	if err != nil {
		return DanmuInfo{}, NewLiveError(CodeWbiInvalid, "弹幕请求签名失败", true)
	}
	parsed.RawQuery = signed.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return DanmuInfo{}, NewLiveError(CodeDanmuInfo, "无法创建弹幕服务请求", true)
	}
	req.Header.Set("User-Agent", browserUserAgent())
	req.Header.Set("Referer", "https://live.bilibili.com/")
	for _, cookie := range cookies {
		if cookie != nil {
			req.AddCookie(cookie)
		}
	}

	resp, err := client.Do(req)
	if err != nil {
		return DanmuInfo{}, NewLiveError(CodeNetwork, "弹幕服务请求失败，请检查网络", false)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return DanmuInfo{}, NewLiveError(CodeDanmuInfo, "弹幕服务暂不可用", false)
	}
	var payload danmuInfoResponse
	if err := decodeLimitedJSON(resp.Body, &payload); err != nil {
		return DanmuInfo{}, NewLiveError(CodeDanmuInfo, "弹幕服务响应无效", false)
	}
	switch payload.Code {
	case 0:
	case -101:
		return DanmuInfo{}, NewLiveError(CodeLoginRequired, "B站登录已失效，请重新扫码", true)
	case -111:
		return DanmuInfo{}, NewLiveError(CodeLoginRequired, "B站登录校验失效，请重新扫码", true)
	case -403:
		return DanmuInfo{}, NewLiveError(CodeDanmuInfo, "无权访问该直播间弹幕服务", true)
	case -352:
		return DanmuInfo{}, NewLiveError(CodeRiskControl, "弹幕服务触发风控（WBI 或请求频控），将尝试刷新凭据重连", false)
	default:
		return DanmuInfo{}, NewLiveError(
			fmt.Sprintf("DANMU_%d", payload.Code),
			fmt.Sprintf("弹幕服务返回错误（%d），将重试连接", payload.Code),
			false,
		)
	}
	if payload.Data.Token == "" || len(payload.Data.HostList) == 0 {
		return DanmuInfo{}, NewLiveError(CodeDanmuInfo, "弹幕服务未返回可用参数", false)
	}
	return DanmuInfo{
		Token:      payload.Data.Token,
		BusinessID: payload.Data.BusinessID,
		Hosts:      append([]DanmuHost(nil), payload.Data.HostList...),
	}, nil
}

func SelectWSSURL(hosts []DanmuHost) (string, error) {
	return SelectWSSURLAt(hosts, 0)
}

// SelectWSSURLAt rotates across valid TLS hosts while preserving deterministic
// selection for the first connection.
func SelectWSSURLAt(hosts []DanmuHost, offset int) (string, error) {
	candidates := make([]string, 0, len(hosts))
	for _, host := range hosts {
		if host.WSSPort <= 0 || host.WSSPort > 65535 {
			continue
		}
		hostname := strings.TrimSpace(host.Host)
		if hostname == "" || strings.ContainsAny(hostname, "/\\?#") {
			continue
		}
		if strings.Contains(hostname, ":") {
			if net.ParseIP(strings.Trim(hostname, "[]")) == nil {
				continue
			}
		}
		candidates = append(candidates, (&url.URL{
			Scheme: "wss",
			Host:   net.JoinHostPort(strings.Trim(hostname, "[]"), strconv.Itoa(host.WSSPort)),
			Path:   "/sub",
		}).String())
	}
	if len(candidates) == 0 {
		return "", NewLiveError(CodeHostUnavailable, "弹幕服务未返回 TLS 主机", false)
	}
	if offset < 0 {
		offset = 0
	}
	return candidates[offset%len(candidates)], nil
}

func (c *Client) readLoop(
	ctx context.Context,
	conn *websocket.Conn,
	roomID int64,
	authResult chan<- error,
	authReady <-chan struct{},
) error {
	const maxConsecutiveProtocolFailures = 3
	protocolFailures := 0
	pongWait := c.effectivePongWait()
	refreshDeadline := func() {
		_ = conn.SetReadDeadline(time.Now().Add(pongWait))
	}
	for {
		messageType, frame, err := conn.ReadMessage()
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			var liveErr *LiveError
			if isReadTimeout(err) {
				liveErr = NewLiveError(CodeNetwork, "弹幕连接读超时，请检查网络", false)
			} else {
				liveErr = NewLiveError(CodeNetwork, "弹幕连接读取失败", false)
			}
			select {
			case authResult <- liveErr:
			default:
			}
			return liveErr
		}
		if messageType != websocket.BinaryMessage {
			refreshDeadline()
			continue
		}
		bodies, headers, err := SplitPackets(frame)
		if err != nil {
			protocolFailures++
			if protocolFailures < maxConsecutiveProtocolFailures {
				continue
			}
			liveErr := NewLiveError(CodeProtocol, "弹幕协议连续无法解码", true)
			select {
			case authResult <- liveErr:
			default:
			}
			return liveErr
		}
		protocolFailures = 0
		refreshDeadline()
		for index, body := range bodies {
			switch headers[index].Op {
			case 8:
				var authErr error
				if len(bytes.TrimSpace(body)) > 0 {
					var authResp struct {
						Code int `json:"code"`
					}
					if uerr := json.Unmarshal(body, &authResp); uerr == nil && authResp.Code != 0 {
						authErr = NewLiveError(
							CodeWSSAuth,
							fmt.Sprintf("弹幕认证被拒绝（code=%d）", authResp.Code),
							false,
						)
					}
				}
				select {
				case authResult <- authErr:
				default:
				}
				if authErr != nil {
					return authErr
				}
				select {
				case <-authReady:
				case <-ctx.Done():
					return ctx.Err()
				}
			case 3:
				if popularity, err := HeartbeatPopularity(body); err == nil {
					c.updatePopularity(popularity)
				}
			case 5:
				normalized, err := DispatchOp5Events(body, strconv.FormatInt(roomID, 10))
				if err != nil {
					if !errors.Is(err, ErrIgnoredEvent) {
						c.reportEventError(err)
					}
					continue
				}
				if c.options.OnEvent == nil {
					continue
				}
				for _, event := range normalized {
					c.options.OnEvent(event)
				}
			}
		}
	}
}

func (c *Client) reportEventError(err error) {
	c.mu.Lock()
	c.eventErrors++
	c.mu.Unlock()
	if c.options.OnError != nil {
		c.options.OnError(fmt.Errorf("op=5 业务包处理失败: %w", err))
	}
}

func (c *Client) effectivePongWait() time.Duration {
	if c.options.PongWait > 0 {
		return c.options.PongWait
	}
	if c.options.ReadTimeout > 0 {
		return c.options.ReadTimeout
	}
	return defaultPongWait
}

func (c *Client) effectivePingInterval() time.Duration {
	if c.options.PingInterval > 0 {
		return c.options.PingInterval
	}
	if c.options.HeartbeatInterval > 0 {
		return c.options.HeartbeatInterval
	}
	return defaultHeartbeatInterval
}

func isReadTimeout(err error) bool {
	if err == nil {
		return false
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "i/o timeout") || strings.Contains(msg, "read timeout")
}

func (c *Client) writePacket(conn *websocket.Conn, payload []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_ = conn.SetWriteDeadline(time.Now().Add(defaultWriteTimeout))
	return conn.WriteMessage(websocket.BinaryMessage, payload)
}

func (c *Client) writePing(conn *websocket.Conn) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	deadline := time.Now().Add(defaultWriteTimeout)
	_ = conn.SetWriteDeadline(deadline)
	return conn.WriteControl(websocket.PingMessage, nil, deadline)
}

func (c *Client) heartbeatLoop(ctx context.Context, conn *websocket.Conn, done chan<- struct{}) {
	defer close(done)
	interval := c.effectivePingInterval()
	if interval <= 0 {
		interval = defaultHeartbeatInterval
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := c.writePing(conn); err != nil {
				_ = conn.Close()
				return
			}
			if err := c.writePacket(conn, EncodePacket(1, 2, nil)); err != nil {
				_ = conn.Close()
				return
			}
		}
	}
}

func (c *Client) finishWithError(err error) error {
	if c.isManual() {
		return context.Canceled
	}
	liveErr, ok := err.(*LiveError)
	if !ok {
		if errors.Is(err, context.Canceled) {
			return err
		}
		liveErr = NewLiveError(CodeProtocol, "直播连接发生未知错误", true)
	}
	c.setState(ConnectionStatus{
		State:         ConnectionError,
		LastErrorCode: liveErr.Code,
		StatusDetail:  liveErr.Message,
	})
	return liveErr
}

func (c *Client) setState(status ConnectionStatus) {
	c.mu.Lock()
	if c.manual {
		c.mu.Unlock()
		return
	}
	if status.RealRoom == 0 {
		status.RealRoom = c.status.RealRoom
	}
	if status.Room == "" {
		status.Room = c.status.Room
	}
	if status.AnchorUID == 0 {
		status.AnchorUID = c.status.AnchorUID
	}
	if status.LastConnectedAt == "" {
		status.LastConnectedAt = c.status.LastConnectedAt
	}
	if status.Popularity == 0 {
		status.Popularity = c.status.Popularity
	}
	status.ReconnectCount = c.status.ReconnectCount
	if status.LastEventKind == "" {
		status.LastEventKind = c.status.LastEventKind
	}
	if status.LastEventAt == "" {
		status.LastEventAt = c.status.LastEventAt
	}
	c.status = status
	snapshot := c.status
	callback := c.options.OnState
	c.mu.Unlock()
	if callback != nil {
		callback(snapshot)
	}
}

func (c *Client) updateRoom(room RoomInfo) {
	c.mu.Lock()
	if c.manual {
		c.mu.Unlock()
		return
	}
	c.status.RealRoom = room.RoomID
	c.status.AnchorUID = room.AnchorUID
	c.status.StatusDetail = "正在获取弹幕认证"
	snapshot := c.status
	callback := c.options.OnState
	c.mu.Unlock()
	if callback != nil {
		callback(snapshot)
	}
}

func (c *Client) updatePopularity(popularity uint32) {
	c.mu.Lock()
	if c.manual {
		c.mu.Unlock()
		return
	}
	c.status.Popularity = popularity
	snapshot := c.status
	callback := c.options.OnState
	c.mu.Unlock()
	if callback != nil {
		callback(snapshot)
	}
}

func (c *Client) setStatusDetail(detail string) {
	c.mu.Lock()
	if c.manual {
		c.mu.Unlock()
		return
	}
	c.status.StatusDetail = detail
	snapshot := c.status
	callback := c.options.OnState
	c.mu.Unlock()
	if callback != nil {
		callback(snapshot)
	}
}

func (c *Client) isManual() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.manual
}

func cookieHeader(cookies []*http.Cookie) string {
	if len(cookies) == 0 {
		return ""
	}
	var builder strings.Builder
	for _, cookie := range cookies {
		if cookie == nil || cookie.Name == "" || cookie.Value == "" {
			continue
		}
		if builder.Len() > 0 {
			builder.WriteString("; ")
		}
		builder.WriteString(cookie.Name)
		builder.WriteByte('=')
		builder.WriteString(cookie.Value)
	}
	return builder.String()
}
