package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"lockchain-base/internal/events"
	"lockchain-base/internal/live"
)

type LiveConnectionView struct {
	State           string          `json:"state"`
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
	Events          []LiveEventView `json:"events"`
}

func (a *App) ConnectLive(room string) (LiveConnectionView, error) {
	a.liveLifecycleMu.Lock()
	defer a.liveLifecycleMu.Unlock()

	if a.closing.Load() {
		return a.liveConnectionView(), fmt.Errorf("应用正在关闭")
	}
	if a.auth == nil {
		return a.liveConnectionView(), fmt.Errorf("B站登录组件未初始化")
	}
	auth := a.auth.AuthStatus()
	if auth.Phase != live.QrPhaseSuccess {
		return a.liveConnectionView(), fmt.Errorf("请先扫码登录 B站账号")
	}
	nav := a.auth.NavData()
	if !nav.IsLogin || nav.UID <= 0 || nav.ImgURL == "" || nav.SubURL == "" {
		return a.liveConnectionView(), fmt.Errorf("B站账号会话信息不完整，请重新登录")
	}
	room, err := normalizeLiveRoom(room, false)
	if err != nil {
		return a.liveConnectionView(), err
	}
	cookies := a.auth.CookiesForURLs([]string{
		"https://api.live.bilibili.com/",
		"https://live.bilibili.com/",
	})
	configuredRoom := a.savedLiveRoom()

	a.liveMu.Lock()
	generation := a.liveGeneration + 1
	a.liveGeneration = generation
	old := a.liveSupervisor
	a.liveSupervisor = nil
	a.liveStatus = live.ConnectionStatus{
		State:        live.ConnectionConnecting,
		Room:         room,
		StatusDetail: "正在连接直播间",
	}
	a.liveEvents = nil
	a.liveDeduper.Reset()
	view := a.liveConnectionViewLocked(configuredRoom)
	a.liveMu.Unlock()

	if old != nil {
		old.Stop()
	}

	supervisor, err := live.NewSupervisor(live.SupervisorOptions{
		ClientOptions: live.ClientOptions{
			HTTPClient: &http.Client{Timeout: 12 * time.Second},
			Room:       room,
			UID:        nav.UID,
			ImgURL:     nav.ImgURL,
			SubURL:     nav.SubURL,
			Buvid:      sessionBuvid(cookies),
			Cookies:    cookies,
		},
		RefreshCredentials: func(ctx context.Context) (live.ClientOptions, error) {
			if a.auth == nil {
				return live.ClientOptions{}, fmt.Errorf("B站登录组件未初始化")
			}
			freshNav, rerr := a.auth.RefreshNav(ctx)
			if rerr != nil {
				return live.ClientOptions{}, rerr
			}
			freshCookies := a.auth.CookiesForURLs([]string{
				"https://api.live.bilibili.com/",
				"https://live.bilibili.com/",
			})
			return live.ClientOptions{
				UID:     freshNav.UID,
				ImgURL:  freshNav.ImgURL,
				SubURL:  freshNav.SubURL,
				Cookies: freshCookies,
			}, nil
		},
		OnState: func(status live.ConnectionStatus) {
			a.onLiveState(generation, status)
		},
		OnEvent: func(event events.Event) {
			a.dispatchLiveEvent(generation, event)
		},
	})
	if err != nil {
		a.liveMu.Lock()
		if generation == a.liveGeneration {
			a.liveSupervisor = nil
			a.liveStatus = live.ConnectionStatus{
				State:         live.ConnectionError,
				Room:          room,
				LastErrorCode: "SUPERVISOR_INIT",
				StatusDetail:  "无法初始化直播连接",
				Terminal:      true,
			}
		}
		view = a.liveConnectionViewLocked(configuredRoom)
		a.liveMu.Unlock()
		a.emit("live:state", view)
		return view, fmt.Errorf("初始化直播连接失败：%w", err)
	}

	a.liveMu.Lock()
	if generation != a.liveGeneration || a.closing.Load() {
		view = a.liveConnectionViewLocked(configuredRoom)
		a.liveMu.Unlock()
		supervisor.Stop()
		a.emit("live:state", view)
		return view, fmt.Errorf("直播连接已被取消")
	}
	a.liveSupervisor = supervisor
	view = a.liveConnectionViewLocked(configuredRoom)
	a.liveMu.Unlock()

	a.emit("live:state", view)

	parent := a.ctxOrBackground()
	go func(supervisor *live.Supervisor, generation uint64) {
		err := supervisor.Run(parent)
		if err == nil || errors.Is(err, context.Canceled) || !a.liveGenerationIsCurrent(generation) {
			return
		}
		a.appendLog("直播会话终止：" + liveErrorCode(err))
	}(supervisor, generation)
	return view, nil
}

func (a *App) DisconnectLive() (LiveConnectionView, error) {
	a.liveLifecycleMu.Lock()
	defer a.liveLifecycleMu.Unlock()

	configuredRoom := a.savedLiveRoom()
	a.liveMu.Lock()
	a.liveGeneration++
	supervisor := a.liveSupervisor
	a.liveSupervisor = nil
	a.liveStatus = live.ConnectionStatus{
		State:        live.ConnectionDisconnected,
		Room:         configuredRoom,
		StatusDetail: "已断开",
	}
	view := a.liveConnectionViewLocked(configuredRoom)
	a.liveMu.Unlock()

	if supervisor != nil {
		supervisor.Stop()
	}
	a.emit("live:state", view)
	return view, nil
}

func (a *App) GetLiveConnection() (LiveConnectionView, error) {
	return a.liveConnectionView(), nil
}

func (a *App) liveGenerationIsCurrent(generation uint64) bool {
	a.liveMu.RLock()
	defer a.liveMu.RUnlock()
	return generation == a.liveGeneration
}

func (a *App) onLiveState(generation uint64, status live.ConnectionStatus) {
	configuredRoom := a.savedLiveRoom()
	a.liveMu.Lock()
	if a.liveSupervisor == nil || generation != a.liveGeneration {
		a.liveMu.Unlock()
		return
	}
	previous := a.liveStatus.State
	view := LiveConnectionView{
		State:           string(status.State),
		Room:            status.Room,
		RealRoom:        status.RealRoom,
		AnchorUID:       status.AnchorUID,
		LastConnectedAt: status.LastConnectedAt,
		LastErrorCode:   safeLiveErrorCode(status.LastErrorCode),
		StatusDetail:    safeConnectionText(status.StatusDetail, 160),
		Popularity:      status.Popularity,
		ReconnectCount:  status.ReconnectCount,
		Terminal:        status.Terminal,
		LastEventKind:   status.LastEventKind,
		LastEventAt:     status.LastEventAt,
		Events:          cloneLiveEventViews(a.liveEvents),
	}
	if strings.TrimSpace(view.Room) == "" {
		view.Room = configuredRoom
	}
	if view.LastEventKind == "" {
		view.LastEventKind = a.liveStatus.LastEventKind
	}
	if view.LastEventAt == "" {
		view.LastEventAt = a.liveStatus.LastEventAt
	}
	a.liveStatus = live.ConnectionStatus{
		State:           live.ConnectionState(view.State),
		Room:            view.Room,
		RealRoom:        view.RealRoom,
		AnchorUID:       view.AnchorUID,
		LastConnectedAt: view.LastConnectedAt,
		LastErrorCode:   view.LastErrorCode,
		StatusDetail:    view.StatusDetail,
		Popularity:      view.Popularity,
		ReconnectCount:  view.ReconnectCount,
		Terminal:        view.Terminal,
		LastEventKind:   view.LastEventKind,
		LastEventAt:     view.LastEventAt,
	}
	a.liveMu.Unlock()

	if previous != live.ConnectionState(view.State) {
		switch live.ConnectionState(view.State) {
		case live.ConnectionAuthenticated:
			a.appendLog("直播连接已认证")
		case live.ConnectionError:
			a.appendLog("直播连接失败：" + view.LastErrorCode)
		}
	}
	a.emit("live:state", view)
}

func (a *App) liveConnectionView() LiveConnectionView {
	configuredRoom := a.savedLiveRoom()
	a.liveMu.RLock()
	defer a.liveMu.RUnlock()
	return a.liveConnectionViewLocked(configuredRoom)
}

func (a *App) liveConnectionViewLocked(configuredRoom string) LiveConnectionView {
	status := a.liveStatus
	room := strings.TrimSpace(status.Room)
	if room == "" {
		room = configuredRoom
	}
	return LiveConnectionView{
		State:           string(status.State),
		Room:            room,
		RealRoom:        status.RealRoom,
		AnchorUID:       status.AnchorUID,
		LastConnectedAt: status.LastConnectedAt,
		LastErrorCode:   safeLiveErrorCode(status.LastErrorCode),
		StatusDetail:    safeConnectionText(status.StatusDetail, 160),
		Popularity:      status.Popularity,
		ReconnectCount:  status.ReconnectCount,
		Terminal:        status.Terminal,
		LastEventKind:   status.LastEventKind,
		LastEventAt:     status.LastEventAt,
		Events:          cloneLiveEventViews(a.liveEvents),
	}
}

func cloneLiveEventViews(source []LiveEventView) []LiveEventView {
	events := make([]LiveEventView, len(source))
	copy(events, source)
	return events
}

func (a *App) savedLiveRoom() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.cfg.Live.Room
}

func (a *App) autoConnectSavedLive() {
	if a.closing.Load() {
		return
	}
	room, enabled := a.autoConnectTarget()
	if !enabled || room == "" {
		return
	}
	if a.auth == nil {
		a.appendLog("自动连接已跳过：B站登录组件未初始化")
		return
	}
	if a.auth.AuthStatus().Phase != live.QrPhaseSuccess {
		a.appendLog("自动连接已跳过：B站账号尚未登录")
		return
	}
	a.appendLog("正在按默认设置自动连接直播间 " + room)
	if _, err := a.ConnectLive(room); err != nil {
		a.appendLog("自动连接直播间失败：" + err.Error())
	}
}

func (a *App) autoConnectTarget() (string, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	enabled := a.cfg.Live.Enabled
	room := strings.TrimSpace(a.cfg.Live.Room)
	return room, enabled
}

func (a *App) stopLive() {
	a.liveMu.Lock()
	a.liveGeneration++
	supervisor := a.liveSupervisor
	a.liveSupervisor = nil
	a.liveStatus = live.ConnectionStatus{
		State:        live.ConnectionIdle,
		Room:         "",
		StatusDetail: "已断开",
	}
	a.liveEvents = nil
	a.liveDeduper.Reset()
	a.liveMu.Unlock()
	if supervisor != nil {
		supervisor.Stop()
	}
}

func sessionBuvid(cookies []*http.Cookie) string {
	for _, name := range []string{"_uuid", "buvid3"} {
		for _, cookie := range cookies {
			if cookie != nil && cookie.Name == name && strings.TrimSpace(cookie.Value) != "" {
				return strings.TrimSpace(cookie.Value)
			}
		}
	}
	return ""
}

func normalizeLiveRoom(room string, allowEmpty bool) (string, error) {
	room = strings.TrimSpace(room)
	if room == "" {
		if allowEmpty {
			return "", nil
		}
		return "", fmt.Errorf("请先填写直播间号")
	}
	if len(room) > 20 {
		return "", fmt.Errorf("直播间号格式不正确")
	}
	for _, character := range room {
		if character < '0' || character > '9' {
			return "", fmt.Errorf("直播间号只能包含数字")
		}
	}
	value, err := strconv.ParseUint(room, 10, 64)
	if err != nil || value == 0 {
		return "", fmt.Errorf("直播间号格式不正确")
	}
	return room, nil
}

func safeLiveErrorCode(code string) string {
	code = strings.TrimSpace(code)
	if len(code) > 64 {
		return "LIVE_ERROR"
	}
	for _, character := range code {
		if (character < 'A' || character > 'Z') &&
			(character < '0' || character > '9') &&
			character != '_' {
			return "LIVE_ERROR"
		}
	}
	return code
}

func safeConnectionText(value string, limit int) string {
	value = strings.TrimSpace(strings.ToValidUTF8(value, ""))
	value = sensitiveConnectionPattern.ReplaceAllString(value, "$1=[REDACTED]")
	value = connectionURLPattern.ReplaceAllString(value, "[链接已隐藏]")
	if limit > 0 && len(value) > limit {
		cut := limit
		for cut > 0 && value[cut]&0xc0 == 0x80 {
			cut--
		}
		value = value[:cut]
	}
	return value
}

var (
	sensitiveConnectionPattern = regexp.MustCompile(
		`(?i)(SESSDATA|bili_jct|DedeUserID|qrcode_key|token|key|cookie)\s*[=:]\s*[^&\s,;]+`,
	)
	connectionURLPattern = regexp.MustCompile(`(?i)\b(?:wss|https?)://\S+`)
)

func liveErrorCode(err error) string {
	var liveErr *live.LiveError
	if errors.As(err, &liveErr) {
		return safeLiveErrorCode(liveErr.Code)
	}
	return "LIVE_ERROR"
}
