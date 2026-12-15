package main

import (
	"testing"

	"lockchain-base/internal/plugin"
)

func TestBuildSimulatorEvent(t *testing.T) {
	tests := []struct {
		name    string
		request SimulatorRequest
		check   func(t *testing.T, eventData map[string]any)
	}{
		{
			name:    "danmu",
			request: SimulatorRequest{Kind: "danmu", Text: "测试弹幕"},
			check: func(t *testing.T, data map[string]any) {
				if data["text"] != "测试弹幕" {
					t.Fatalf("text = %v", data["text"])
				}
			},
		},
		{
			name: "gift",
			request: SimulatorRequest{
				Kind: "gift", GiftName: "小心心", Quantity: 3, UnitPrice: 2.5,
			},
			check: func(t *testing.T, data map[string]any) {
				if data["giftName"] != "小心心" || data["quantity"] != int64(3) || data["unitPrice"] != 2.5 {
					t.Fatalf("unexpected gift data: %+v", data)
				}
			},
		},
		{
			name:    "guard",
			request: SimulatorRequest{Kind: "guard", GuardLevel: 2, Quantity: 1},
			check: func(t *testing.T, data map[string]any) {
				if data["guardLevel"] != 2 {
					t.Fatalf("guardLevel = %v", data["guardLevel"])
				}
			},
		},
		{
			name:    "superchat",
			request: SimulatorRequest{Kind: "superchat", Text: "测试 SC", Amount: 88},
			check: func(t *testing.T, data map[string]any) {
				if data["text"] != "测试 SC" || data["amount"] != float64(88) {
					t.Fatalf("unexpected superchat data: %+v", data)
				}
			},
		},
		{
			name:    "interact",
			request: SimulatorRequest{Kind: "interact", InteractType: 6},
			check: func(t *testing.T, data map[string]any) {
				if data["msgType"] != 6 {
					t.Fatalf("msgType = %v", data["msgType"])
				}
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			event, err := buildSimulatorEvent(test.request)
			if err != nil {
				t.Fatal(err)
			}
			if event.User == nil || event.User.UID != 10001 || event.User.Uname != "模拟用户" {
				t.Fatalf("unexpected simulator user: %+v", event.User)
			}
			test.check(t, event.Data)
		})
	}
}

func TestBuildSimulatorEventUsesCustomUserAndRejectsInvalidValues(t *testing.T) {
	event, err := buildSimulatorEvent(SimulatorRequest{
		Kind: "interact", UID: 12345, Uname: "测试用户", Face: "https://i0.hdslb.com/bfs/face/u.jpg", InteractType: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if event.User == nil || event.User.UID != 12345 || event.User.Uname != "测试用户" || event.User.Face != "https://i0.hdslb.com/bfs/face/u.jpg" {
		t.Fatalf("unexpected custom user: %+v", event.User)
	}

	giftEv, err := buildSimulatorEvent(SimulatorRequest{
		Kind: "gift", UID: 888, Uname: "老板", Face: "https://i0.hdslb.com/bfs/face/boss.jpg", GiftName: "爱心抱枕", BlindGiftName: "心动盲盒", Quantity: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if giftEv.Data["blindGiftName"] != "心动盲盒" || giftEv.User.Face != "https://i0.hdslb.com/bfs/face/boss.jpg" {
		t.Fatalf("unexpected gift event: %+v", giftEv)
	}

	if _, err := buildSimulatorEvent(SimulatorRequest{Kind: "guard", GuardLevel: 4}); err == nil {
		t.Fatal("guardLevel=4 should be rejected")
	}
	if _, err := buildSimulatorEvent(SimulatorRequest{Kind: "unknown"}); err == nil {
		t.Fatal("unknown event kind should be rejected")
	}
}

func TestSendSimulatorReportsWhenNoPluginAcceptsEvent(t *testing.T) {
	app := newDispatchTestApp(
		map[string]plugin.Manifest{},
		map[string]*plugin.Running{},
	)
	if _, err := app.SendSimulator(SimulatorRequest{Kind: "danmu", Text: "测试"}); err == nil {
		t.Fatal("simulator should return an error when no plugin receives the event")
	}
}
