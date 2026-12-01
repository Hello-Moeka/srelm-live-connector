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
	if view.Events == nil {
		t.Fatal("empty event history must serialize as an empty array")
	}

	payload, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(payload), `"events":[]`) {
		t.Fatalf("empty event history did not serialize as an array: %s", payload)
	}
	if snapshot := app.snapshot(); snapshot.Live.Events == nil {
		t.Fatal("snapshot event history must serialize as an empty array")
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
	supervisor, err := live.NewSupervisor(live.SupervisorOptions{
		ClientOptions: live.ClientOptions{Room: "123"},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(supervisor.Stop)
	app := &App{
		cfg: config.Config{
			Live: config.LiveConfig{Room: "123"},
		},
		liveGeneration: 7,
		liveSupervisor: supervisor,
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
	if view.State != string(live.ConnectionDisconnected) || app.liveGeneration != 8 {
		t.Fatalf("disconnect view=%+v generation=%d", view, app.liveGeneration)
	}
	if app.liveSupervisor != nil {
		t.Fatal("live supervisor was not released")
	}
}

func TestConnectLiveRequiresBilibiliLogin(t *testing.T) {
	app := &App{}
	_, err := app.ConnectLive("123")
	if err == nil || !strings.Contains(err.Error(), "登录") {
		t.Fatalf("connect without auth error = %v", err)
	}
}

func TestNormalizeLiveRoom(t *testing.T) {
	tests := []struct {
		name       string
		room       string
		allowEmpty bool
		want       string
		wantErr    bool
	}{
		{name: "short room", room: " 123 ", want: "123"},
		{name: "real room", room: "23617630", want: "23617630"},
		{name: "empty disabled", room: "", allowEmpty: true, want: ""},
		{name: "empty required", room: "", wantErr: true},
		{name: "letters", room: "123a", wantErr: true},
		{name: "zero", room: "0", wantErr: true},
		{name: "too long", room: "123456789012345678901", wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := normalizeLiveRoom(test.room, test.allowEmpty)
			if test.wantErr {
				if err == nil {
					t.Fatalf("normalizeLiveRoom(%q) accepted invalid room", test.room)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != test.want {
				t.Fatalf("normalizeLiveRoom(%q) = %q, want %q", test.room, got, test.want)
			}
		})
	}
}

func TestLiveViewStatusDescribesStartupAutoConnect(t *testing.T) {
	enabled := liveViewStatus(LiveView{
		CredentialConfigured: true,
		Enabled:              true,
		Room:                 "123",
	})
	if !strings.Contains(enabled, "下次启动") || !strings.Contains(enabled, "自动连接") {
		t.Fatalf("enabled status = %q", enabled)
	}
	disabled := liveViewStatus(LiveView{
		CredentialConfigured: true,
		Room:                 "123",
	})
	if !strings.Contains(disabled, "自动连接未启用") {
		t.Fatalf("disabled status = %q", disabled)
	}
}

func TestAutoConnectTargetRequiresEnabledRoom(t *testing.T) {
	app := &App{cfg: config.Config{
		Live: config.LiveConfig{Enabled: true, Room: " 123 "},
	}}
	room, enabled := app.autoConnectTarget()
	if !enabled || room != "123" {
		t.Fatalf("auto-connect target = %q/%v, want 123/true", room, enabled)
	}
	app.cfg.Live.Enabled = false
	room, enabled = app.autoConnectTarget()
	if enabled || room != "123" {
		t.Fatalf("disabled auto-connect target = %q/%v, want 123/false", room, enabled)
	}
}

func TestLiveStatePreservesLastEventDiagnostics(t *testing.T) {
	supervisor, err := live.NewSupervisor(live.SupervisorOptions{})
	if err != nil {
		t.Fatal(err)
	}
	app := &App{
		liveGeneration: 4,
		liveSupervisor: supervisor,
		liveStatus: live.ConnectionStatus{
			State:         live.ConnectionAuthenticated,
			Room:          "123",
			LastEventKind: "gift",
			LastEventAt:   "2026-11-03T08:00:00Z",
		},
	}

	app.onLiveState(4, live.ConnectionStatus{
		State:        live.ConnectionAuthenticated,
		Room:         "123",
		Popularity:   2500,
		StatusDetail: "弹幕连接已认证",
	})
	if app.liveStatus.LastEventKind != "gift" ||
		app.liveStatus.LastEventAt != "2026-11-03T08:00:00Z" {
		t.Fatalf("last event diagnostics were overwritten: %+v", app.liveStatus)
	}
	if app.liveStatus.Popularity != 2500 {
		t.Fatalf("popularity was not updated: %+v", app.liveStatus)
	}
}
