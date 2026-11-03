package live

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const (
	CodeRoomInvalid     = "ROOM_INVALID"
	CodeRoomUnavailable = "ROOM_UNAVAILABLE"
	CodeRoomEncrypted   = "ROOM_ENCRYPTED"
	CodeRoomLocked      = "ROOM_LOCKED"
	CodeNetwork         = "NETWORK"
	CodeLoginRequired   = "LOGIN_REQUIRED"
	CodeRiskControl     = "RISK_CONTROL"
	CodeWbiInvalid      = "WBI_INVALID"
	CodeDanmuInfo       = "DANMU_INFO"
	CodeHostUnavailable = "HOST_UNAVAILABLE"
	CodeWSSAuth         = "WSS_AUTH"
	CodeProtocol        = "PROTOCOL"
)

type LiveError struct {
	Code     string
	Message  string
	Terminal bool
}

func (e *LiveError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

func NewLiveError(code, message string, terminal bool) *LiveError {
	return &LiveError{
		Code:     code,
		Message:  safeText(message, 160),
		Terminal: terminal,
	}
}

type RoomInfo struct {
	RoomID      int64
	ShortID     int64
	AnchorUID   int64
	LiveStatus  int
	IsHidden    bool
	IsLocked    bool
	IsEncrypted bool
	PwdVerified bool
}

type roomInitResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		RoomID      int64 `json:"room_id"`
		ShortID     int64 `json:"short_id"`
		UID         int64 `json:"uid"`
		LiveStatus  int   `json:"live_status"`
		IsHidden    bool  `json:"is_hidden"`
		IsLocked    bool  `json:"is_locked"`
		Encrypted   bool  `json:"encrypted"`
		PwdVerified bool  `json:"pwd_verified"`
	} `json:"data"`
}

func DefaultRoomEndpoint() string {
	return "https://api.live.bilibili.com/room/v1/Room/room_init"
}

func ResolveRoom(
	ctx context.Context,
	client *http.Client,
	endpoint string,
	room string,
) (RoomInfo, error) {
	room = strings.TrimSpace(room)
	roomID, err := strconv.ParseInt(room, 10, 64)
	if err != nil || roomID <= 0 {
		return RoomInfo{}, NewLiveError(CodeRoomInvalid, "直播间号必须是正整数", true)
	}
	if endpoint == "" {
		endpoint = DefaultRoomEndpoint()
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return RoomInfo{}, NewLiveError(CodeRoomInvalid, "直播间解析地址无效", true)
	}
	query := parsed.Query()
	query.Set("id", strconv.FormatInt(roomID, 10))
	parsed.RawQuery = query.Encode()

	if client == nil {
		client = &http.Client{Timeout: defaultHTTPTimeout}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return RoomInfo{}, NewLiveError(CodeRoomInvalid, "无法创建直播间请求", true)
	}
	req.Header.Set("User-Agent", browserUserAgent())
	req.Header.Set("Referer", "https://live.bilibili.com/")

	resp, err := client.Do(req)
	if err != nil {
		return RoomInfo{}, NewLiveError(CodeNetwork, "直播间信息请求失败，请检查网络", false)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return RoomInfo{}, NewLiveError(CodeRoomUnavailable, "直播间信息服务暂不可用", false)
	}
	var payload roomInitResponse
	if err := decodeLimitedJSON(resp.Body, &payload); err != nil {
		return RoomInfo{}, NewLiveError(CodeRoomUnavailable, "直播间信息响应无效", false)
	}
	if payload.Code != 0 {
		return RoomInfo{}, NewLiveError(
			fmt.Sprintf("ROOM_%d", payload.Code),
			fmt.Sprintf("直播间不可用（%d）", payload.Code),
			true,
		)
	}
	if payload.Data.RoomID <= 0 || payload.Data.UID <= 0 {
		return RoomInfo{}, NewLiveError(CodeRoomUnavailable, "直播间信息不完整", true)
	}

	info := RoomInfo{
		RoomID:      payload.Data.RoomID,
		ShortID:     payload.Data.ShortID,
		AnchorUID:   payload.Data.UID,
		LiveStatus:  payload.Data.LiveStatus,
		IsHidden:    payload.Data.IsHidden,
		IsLocked:    payload.Data.IsLocked,
		IsEncrypted: payload.Data.Encrypted,
		PwdVerified: payload.Data.PwdVerified,
	}
	if info.IsEncrypted && !info.PwdVerified {
		return info, NewLiveError(CodeRoomEncrypted, "直播间需要密码，当前版本无法连接", true)
	}
	if info.IsLocked {
		return info, NewLiveError(CodeRoomLocked, "直播间已锁定，暂时无法连接", true)
	}
	return info, nil
}
