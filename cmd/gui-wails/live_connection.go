package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"lockchain-base/internal/events"
	"lockchain-base/internal/live"
)

type LiveConnectionView struct {
	State           string `json:"state"`
	Room            string `json:"room"`
	RealRoom        int64  `json:"realRoom"`
	AnchorUID       int64  `json:"anchorUid"`
	LastConnectedAt string `json:"lastConnectedAt"`
	LastErrorCode   string `json:"lastErrorCode"`
	StatusDetail    string `json:"statusDetail"`
	Popularity      uint32 `json:"popularity"`
	ReconnectCount  int    `json:"reconnectCount"`
}

func (a *App) ConnectLive(room string) (LiveConnectionView, error) {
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
	room = strings.TrimSpace(room)
	if room == "" {
		return a.liveConnectionView(), fmt.Errorf("请先填写直播间号")
	}
	cookies := a.auth.CookiesForURLs([]string{
		"https://api.live.bilibili.com/",
		"https://live.bilibili.com/",
	})
	configuredRoom := a.savedLiveRoom()

	a.liveMu.Lock()
	generation := a.liveGeneration + 1
	client, err := live.NewClient(live.ClientOptions{
		HTTPClient: &http.Client{Timeout: 12 * time.Second},
		Room:       room,
		UID:        nav.UID,
		ImgURL:     nav.ImgURL,
		SubURL:     nav.SubURL,
		Buvid:      sessionBuvid(cookies),
		Cookies:    cookies,
		OnState: func(status live.ConnectionStatus) {
			a.onLiveState(generation, status)
		},
		OnEvent: func(event events.Event) {
			a.dispatchLiveEvent(generation, event)
		},
	})
	if err != nil {
		a.liveMu.Unlock()
		return a.liveConnectionView(), fmt.Errorf("初始化直播连接失败：%w", err)
	}
	a.liveGeneration = generation
	old := a.liveConn
	a.liveConn = client
	a.liveStatus = live.ConnectionStatus{
		State:        live.ConnectionConnecting,
		Room:         room,
		StatusDetail: "正在连接直播间",
	}
	view := a.liveConnectionViewLocked(configuredRoom)
	a.liveMu.Unlock()

	if old != nil && old != client {
		old.Disconnect()
	}
	a.emit("live:state", view)

	client = a.liveClientWithGeneration(generation)
	if client == nil {
		return view, fmt.Errorf("直播连接已被取消")
	}
	go func(client *live.Client, generation uint64) {
		err := client.Run(a.ctxOrBackground())
		if err == nil || errors.Is(err, context.Canceled) || a.liveGenerationIsCurrent(generation) == false {
			return
		}
		a.appendLog("直播连接结束：" + err.Error())
	}(client, generation)
	return view, nil
}

func (a *App) DisconnectLive() (LiveConnectionView, error) {
	configuredRoom := a.savedLiveRoom()
	a.liveMu.Lock()
	a.liveGeneration++
	client := a.liveConn
	a.liveConn = nil
	a.liveStatus = live.ConnectionStatus{
		State:        live.ConnectionIdle,
		Room:         configuredRoom,
		StatusDetail: "已断开",
	}
	view := a.liveConnectionViewLocked(configuredRoom)
	a.liveMu.Unlock()

	if client != nil {
		client.Disconnect()
	}
	a.emit("live:state", view)
	return view, nil
}

func (a *App) GetLiveConnection() (LiveConnectionView, error) {
	return a.liveConnectionView(), nil
}

func (a *App) liveClientWithGeneration(generation uint64) *live.Client {
	a.liveMu.Lock()
	defer a.liveMu.Unlock()
	if generation != a.liveGeneration {
		return nil
	}
	return a.liveConn
}

func (a *App) liveGenerationIsCurrent(generation uint64) bool {
	a.liveMu.Lock()
	defer a.liveMu.Unlock()
	return generation == a.liveGeneration
}

func (a *App) onLiveState(generation uint64, status live.ConnectionStatus) {
	configuredRoom := a.savedLiveRoom()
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
	}

	a.liveMu.Lock()
	if a.liveConn == nil || generation != a.liveGeneration {
		a.liveMu.Unlock()
		return
	}
	previous := a.liveStatus.State
	if strings.TrimSpace(view.Room) == "" {
		view.Room = configuredRoom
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
	a.liveMu.Lock()
	defer a.liveMu.Unlock()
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
	}
}

func (a *App) savedLiveRoom() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.cfg.Live.Room
}

func (a *App) stopLive() {
	a.liveMu.Lock()
	a.liveGeneration++
	client := a.liveConn
	a.liveConn = nil
	a.liveStatus = live.ConnectionStatus{
		State:        live.ConnectionIdle,
		Room:         "",
		StatusDetail: "已断开",
	}
	a.liveMu.Unlock()
	if client != nil {
		client.Disconnect()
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
	if limit > 0 && len(value) > limit {
		cut := limit
		for cut > 0 && value[cut]&0xc0 == 0x80 {
			cut--
		}
		value = value[:cut]
	}
	return value
}
