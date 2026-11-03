package main

import (
	"encoding/json"
	"strings"
	"testing"

	"lockchain-base/internal/config"
	"lockchain-base/internal/live"
)

func TestLiveViewRedactionAndConnectionFields(t *testing.T) {
	app := &App{
		cfg: config.Config{
			Live: config.LiveConfig{Enabled: true, Room: "123"},
		},
		liveStatus: live.ConnectionStatus{
			State:        live.ConnectionAuthenticated,
			Room:         "123",
			RealRoom:     456,
			AnchorUID:    789,
			StatusDetail: "弹幕连接已认证",
			Popularity:   2500,
		},
	}

	view := app.liveConnectionView()
	if view.State != string(live.ConnectionAuthenticated) ||
		view.Room != "123" ||
		view.RealRoom != 456 ||
		view.AnchorUID != 789 {
		t.Fatalf("unexpected live view: %+v", view)
	}

	payload, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{
		"secret-cookie",
		"secret-token",
		"qrcode_key",
		"SESSDATA",
		"bili_jct",
		"wss://",
	} {
		if strings.Contains(string(payload), forbidden) {
			t.Fatalf("live view leaked %q: %s", forbidden, payload)
		}
	}
}

func TestDisconnectCancelsSession(t *testing.T) {
	client, err := live.NewClient(live.ClientOptions{Room: "123"})
	if err != nil {
		t.Fatal(err)
	}
	app := &App{
		cfg: config.Config{
			Live: config.LiveConfig{Room: "123"},
		},
		liveGeneration: 7,
		liveConn:       client,
		liveStatus: live.ConnectionStatus{
			State:        live.ConnectionAuthenticated,
			Room:         "123",
			RealRoom:     456,
			StatusDetail: "弹幕连接已认证",
		},
	}

	view, err := app.DisconnectLive()
	if err != nil {
		t.Fatal(err)
	}
	if view.State != string(live.ConnectionIdle) || app.liveGeneration != 8 {
		t.Fatalf("disconnect view=%+v generation=%d", view, app.liveGeneration)
	}
	if app.liveConn != nil {
		t.Fatal("live client was not released")
	}
}

func TestConnectLiveRequiresBilibiliLogin(t *testing.T) {
	app := &App{}
	_, err := app.ConnectLive("123")
	if err == nil || !strings.Contains(err.Error(), "登录") {
		t.Fatalf("connect without auth error = %v", err)
	}
}
