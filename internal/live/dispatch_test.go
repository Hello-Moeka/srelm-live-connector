package live

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"lockchain-base/internal/events"
)

func TestDispatchSendGift(t *testing.T) {
	event := dispatchFixture(t, "op5_send_gift.json")
	if event.Kind != "gift" {
		t.Fatalf("kind = %q, want gift", event.Kind)
	}
	if giftName, _ := event.Data["giftName"].(string); giftName == "" {
		t.Fatal("giftName is empty")
	}
	price, ok := event.Data["unitPrice"].(float64)
	if !ok || price != 1 {
		t.Fatalf("unitPrice = %#v, want numeric 1", event.Data["unitPrice"])
	}
	if quantity, ok := event.Data["quantity"].(float64); !ok || quantity != 1 {
		t.Fatalf("quantity = %#v, want numeric 1", event.Data["quantity"])
	}
	if _, exists := event.Data["raw"]; exists {
		t.Fatal("gift event must not carry the raw packet")
	}
}

func TestDispatchSendGiftV2Protobuf(t *testing.T) {
	event := dispatchFixture(t, "op5_send_gift_v2.json")
	if event.Kind != "gift" {
		t.Fatalf("kind = %q, want gift", event.Kind)
	}
	if event.User == nil || event.User.UID != 10001 || event.User.Uname != "测试用户" {
		t.Fatalf("gift V2 user = %#v", event.User)
	}
	if event.Data["giftName"] != "你真好看" {
		t.Fatalf("giftName = %#v", event.Data["giftName"])
	}
	if quantity, ok := event.Data["quantity"].(float64); !ok || quantity != 1 {
		t.Fatalf("quantity = %#v, want 1", event.Data["quantity"])
	}
	if price, ok := event.Data["unitPrice"].(float64); !ok || price != 1 {
		t.Fatalf("unitPrice = %#v, want unit price 1 yuan", event.Data["unitPrice"])
	}
	if _, exists := event.Data["pb"]; exists {
		t.Fatal("gift V2 event must not expose protobuf payload")
	}
}

func TestDispatchSendGiftV2BatchProtobuf(t *testing.T) {
	event := dispatchFixture(t, "op5_send_gift_v2_batch.json")
	if event.Kind != "gift" || event.Data["giftName"] != "人气票" {
		t.Fatalf("unexpected gift V2 batch: %+v", event)
	}
	if quantity, ok := event.Data["quantity"].(float64); !ok || quantity != 2 {
		t.Fatalf("quantity = %#v, want 2", event.Data["quantity"])
	}
	if price, ok := event.Data["unitPrice"].(float64); !ok || price != 0.1 {
		t.Fatalf("unitPrice = %#v, want unit price 0.1 yuan", event.Data["unitPrice"])
	}
}

func TestDispatchSendGiftV2BlindBoxEmitsEveryItem(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("testdata", "op5_send_gift_v2_blind.json"))
	if err != nil {
		t.Fatal(err)
	}
	normalized, err := DispatchOp5Events(body, "123456")
	if err != nil {
		t.Fatal(err)
	}
	if len(normalized) != 2 {
		t.Fatalf("blind box event count = %d, want 2", len(normalized))
	}
	names := map[string]bool{}
	ids := map[string]bool{}
	for _, event := range normalized {
		name, _ := event.Data["giftName"].(string)
		names[name] = true
		if event.Data["blindGiftName"] != "心动盲盒" {
			t.Fatalf("blindGiftName = %#v", event.Data["blindGiftName"])
		}
		if event.Kind != "gift" || event.User == nil || event.User.UID != 10001 {
			t.Fatalf("unexpected blind item: %+v", event)
		}
		ids[event.ID] = true
	}
	if !names["爱心抱枕"] || !names["小花花"] {
		t.Fatalf("blind result names = %#v", names)
	}
	if len(ids) != 2 {
		t.Fatalf("blind result IDs are not unique: %#v", ids)
	}
}

func TestDispatchKnownAndUnknownCommands(t *testing.T) {
	tests := []struct {
		file    string
		kind    string
		text    string
		number  string
		wantNum float64
		uid     int64
		uname   string
		unknown bool
	}{
		{file: "op5_danmu.json", kind: "danmu", text: "这是一条测试弹幕", uid: 10001, uname: "测试用户"},
		{file: "op5_send_gift.json", kind: "gift", number: "unitPrice", wantNum: 1, uid: 10001, uname: "测试用户"},
		{file: "op5_send_gift_v2.json", kind: "gift", number: "unitPrice", wantNum: 1, uid: 10001, uname: "测试用户"},
		{file: "op5_guard.json", kind: "guard", number: "guardLevel", wantNum: 3, uid: 10001, uname: "测试用户"},
		{file: "op5_guard_toast_v2.json", kind: "guard", number: "guardLevel", wantNum: 3, uid: 10001, uname: "测试用户"},
		{file: "op5_superchat.json", kind: "superchat", text: "这是一条测试醒目留言", number: "amount", wantNum: 30, uid: 10001, uname: "测试用户"},
		{file: "op5_interact.json", kind: "interact", number: "msgType", wantNum: 2, uid: 10001, uname: "测试用户"},
		{file: "op5_like.json", kind: "interact", number: "msgType", wantNum: events.InteractLikeMsgType, uid: 10001, uname: "测试用户"},
		{file: "op5_unknown.json", kind: "system", unknown: true},
	}

	for _, test := range tests {
		t.Run(test.file, func(t *testing.T) {
			event := dispatchFixture(t, test.file)
			if event.Kind != test.kind {
				t.Fatalf("kind = %q, want %q", event.Kind, test.kind)
			}
			if event.SchemaVersion != events.SchemaVersion {
				t.Fatalf("schemaVersion = %d", event.SchemaVersion)
			}
			if test.text != "" && event.Data["text"] != test.text {
				t.Fatalf("text = %q, want %q", event.Data["text"], test.text)
			}
			if test.number != "" {
				number, ok := event.Data[test.number].(float64)
				if !ok || number != test.wantNum {
					t.Fatalf("%s = %#v, want %v", test.number, event.Data[test.number], test.wantNum)
				}
			}
			if test.unknown {
				if unknown, _ := event.Data["unknown"].(bool); !unknown {
					t.Fatal("unknown marker missing")
				}
			}
			if test.uid > 0 {
				if event.User == nil || event.User.UID != test.uid || event.User.Uname != test.uname {
					t.Fatalf("user = %#v, want uid=%d uname=%q", event.User, test.uid, test.uname)
				}
				assertStandardUserJSON(t, event)
			} else if event.User != nil {
				t.Fatalf("unexpected user: %#v", event.User)
			}
			if err := events.Validate(event); err != nil {
				t.Fatalf("Validate() error = %v", err)
			}
		})
	}
}

func assertStandardUserJSON(t *testing.T, event events.Event) {
	t.Helper()
	body, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		User map[string]any `json:"user"`
		Data map[string]any `json:"data"`
		Text any            `json:"text"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.User == nil {
		t.Fatal("standard user object missing")
	}
	if payload.Text != nil {
		t.Fatal("legacy top-level text must not be present")
	}
	if _, ok := payload.User["uid"]; !ok {
		t.Fatal("standard user.uid missing")
	}
	if _, ok := payload.User["uname"]; !ok {
		t.Fatal("standard user.uname missing")
	}
	for _, key := range []string{"uid", "uname", "username"} {
		if _, exists := payload.Data[key]; exists {
			t.Fatalf("user identity duplicated in data.%s", key)
		}
	}
}

func TestDispatchUnknownOmitsRawPayload(t *testing.T) {
	event := dispatchFixture(t, "op5_unknown.json")
	if _, exists := event.Data["raw"]; exists {
		t.Fatal("unknown event must not carry the raw packet")
	}
	if event.Data["command"] != "UNKNOWN_XYZ" {
		t.Fatalf("command = %#v", event.Data["command"])
	}
}

func TestDispatchBatchGiftKeepsQuantityOnce(t *testing.T) {
	event := dispatchFixture(t, "op5_send_gift_batch.json")
	if event.Kind != "gift" || event.Data["giftName"] != "小电视飞船" {
		t.Fatalf("unexpected batch gift: %+v", event)
	}
	if event.User == nil || event.User.UID != 10001 || event.User.Uname != "测试用户" {
		t.Fatalf("batch gift user = %#v", event.User)
	}
	if quantity, ok := event.Data["quantity"].(float64); !ok || quantity != 10 {
		t.Fatalf("quantity = %#v, want 10", event.Data["quantity"])
	}
	if price, ok := event.Data["unitPrice"].(float64); !ok || price != 100 {
		t.Fatalf("unitPrice = %#v, want numeric 100", event.Data["unitPrice"])
	}
	if _, exists := event.Data["text"]; exists {
		t.Fatalf("gift data duplicated text: %#v", event.Data["text"])
	}
}

func TestDispatchIgnoresBatchDisplayDuplicates(t *testing.T) {
	comboBody, err := os.ReadFile(filepath.Join("testdata", "op5_combo_send.json"))
	if err != nil {
		t.Fatal(err)
	}
	packets := map[string][]byte{
		"COMBO_SEND":          comboBody,
		"COMBO_END":           []byte(`{"cmd":"COMBO_END","data":{}}`),
		"GIFT_STAR_PROCESS":   []byte(`{"cmd":"GIFT_STAR_PROCESS","data":{}}`),
		"LIKE_INFO_V3_UPDATE": []byte(`{"cmd":"LIKE_INFO_V3_UPDATE","data":{}}`),
	}
	for command, body := range packets {
		t.Run(command, func(t *testing.T) {
			if _, err := DispatchOp5(body, "123456"); !errors.Is(err, ErrIgnoredEvent) {
				t.Fatalf("%s error = %v, want ErrIgnoredEvent", command, err)
			}
		})
	}
}

func TestDispatchAcceptsSuffixedDanmuCommand(t *testing.T) {
	event, err := DispatchOp5(
		[]byte(`{"cmd":"DANMU_MSG:4:0:2:2:2:0","info":[[], "带参数的弹幕", []]}`),
		"123456",
	)
	if err != nil {
		t.Fatal(err)
	}
	if event.Kind != "danmu" || event.Data["text"] != "带参数的弹幕" {
		t.Fatalf("unexpected suffixed command event: %+v", event)
	}
}

func TestDispatchEventIDIsStableForSamePacket(t *testing.T) {
	body := []byte(`{"cmd":"DANMU_MSG","info":[[], "重复测试", [10001, "测试用户"]]}`)
	first, err := DispatchOp5(body, "123456")
	if err != nil {
		t.Fatal(err)
	}
	second, err := DispatchOp5(body, "123456")
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != second.ID {
		t.Fatalf("same packet produced different IDs: %q != %q", first.ID, second.ID)
	}
	otherRoom, err := DispatchOp5(body, "654321")
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == otherRoom.ID {
		t.Fatal("event ID must include the room")
	}
}

func TestDispatchInteractionTypesAndIdentity(t *testing.T) {
	for msgType := events.InteractEnterMsgType; msgType <= events.InteractMutualFollowMsgType; msgType++ {
		t.Run(fmt.Sprintf("type-%d", msgType), func(t *testing.T) {
			body := []byte(fmt.Sprintf(
				`{"cmd":"INTERACT_WORD","data":{"uid":10001,"uname":"测试用户","msg_type":%d}}`,
				msgType,
			))
			event, err := DispatchOp5(body, "123456")
			if err != nil {
				t.Fatal(err)
			}
			assertInteractionFields(t, event, msgType)
		})
	}

	like := dispatchFixture(t, "op5_like.json")
	assertInteractionFields(t, like, events.InteractLikeMsgType)
}

func TestDispatchInteractV2Share(t *testing.T) {
	event := dispatchFixture(t, "op5_interact_v2_share.json")
	assertInteractionFields(t, event, events.InteractShareMsgType)
	if event.TS != "2026-11-03T09:10:00Z" {
		t.Fatalf("interact V2 timestamp = %q", event.TS)
	}
}

func TestLegacyAndV2ShareProduceSemanticEventID(t *testing.T) {
	legacy, err := DispatchOp5(
		[]byte(`{"cmd":"INTERACT_WORD","data":{"uid":10001,"uname":"测试用户","msg_type":3,"timestamp":1793697000}}`),
		"123456",
	)
	if err != nil {
		t.Fatal(err)
	}
	v2 := dispatchFixture(t, "op5_interact_v2_share.json")
	if legacy.ID != v2.ID {
		t.Fatalf("share variants produced different IDs: %q != %q", legacy.ID, v2.ID)
	}
}

func TestGuardVariantsShareSemanticEventID(t *testing.T) {
	guardBuy := dispatchFixture(t, "op5_guard.json")
	toastV2 := dispatchFixture(t, "op5_guard_toast_v2.json")
	if guardBuy.ID != toastV2.ID {
		t.Fatalf("guard variants produced different IDs: %q != %q", guardBuy.ID, toastV2.ID)
	}
	if toastV2.TS != "2023-11-14T22:13:20Z" {
		t.Fatalf("guard toast timestamp = %q", toastV2.TS)
	}
}

func TestSuperChatUsesMessageIDForDeduplication(t *testing.T) {
	first := dispatchFixture(t, "op5_superchat.json")
	second := dispatchFixture(t, "op5_superchat.json")
	if first.ID != second.ID {
		t.Fatalf("same super chat produced different IDs: %q != %q", first.ID, second.ID)
	}
	if first.TS != "2026-11-03T05:50:00Z" {
		t.Fatalf("super chat timestamp = %q", first.TS)
	}
}

func assertInteractionFields(t *testing.T, event events.Event, wantType int) {
	t.Helper()
	if event.Kind != "interact" || event.Data["msgType"] != float64(wantType) {
		t.Fatalf("unexpected interaction type: %+v", event)
	}
	if event.User == nil || event.User.UID != 10001 || event.User.Uname != "测试用户" {
		t.Fatalf("interaction user = %#v", event.User)
	}
}

func TestDispatchRejectsInvalidBusinessPackets(t *testing.T) {
	if _, err := DispatchOp5(nil, "1"); err == nil {
		t.Fatal("empty packet accepted")
	}
	if _, err := DispatchOp5([]byte(`{"data":{}}`), "1"); err == nil {
		t.Fatal("packet without cmd accepted")
	}
	if _, err := DispatchOp5([]byte(`{"cmd":"DANMU_MSG"}{}`), "1"); err == nil {
		t.Fatal("trailing JSON accepted")
	}
	tooLarge := []byte(`{"cmd":"DANMU_MSG","pad":"` + strings.Repeat("x", maxOp5BodyBytes) + `"}`)
	if _, err := DispatchOp5(tooLarge, "1"); err == nil {
		t.Fatal("oversized packet accepted")
	}
}

func dispatchFixture(t *testing.T, name string) events.Event {
	t.Helper()
	path := filepath.Join("testdata", name)
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	event, err := DispatchOp5(body, "123456")
	if err != nil {
		t.Fatal(err)
	}
	return event
}

func TestDispatchExtractsAndNormalizesUserFace(t *testing.T) {
	danmu := []byte(`{"cmd":"DANMU_MSG","info":[[0,1,25,16777215,1793685000,0,0,"",0,0,0,"",0,{},{},{"user":{"uid":10001,"base":{"name":"测试用户","face":"http://i0.hdslb.com/bfs/face/danmu.jpg"}}}],"带头像弹幕",[10001,"测试用户",0,0,0,0]]}`)
	ev, err := DispatchOp5(danmu, "123456")
	if err != nil {
		t.Fatal(err)
	}
	if ev.User == nil || ev.User.Face != "https://i0.hdslb.com/bfs/face/danmu.jpg" {
		t.Fatalf("danmu face = %#v", ev.User)
	}

	gift := []byte(`{"cmd":"SEND_GIFT","data":{"uid":10002,"uname":"礼物老板","face":"//i1.hdslb.com/bfs/face/gift.jpg","giftName":"摩天轮","num":1,"total_coin":1000,"coin_type":"gold"}}`)
	giftEv, err := DispatchOp5(gift, "123456")
	if err != nil {
		t.Fatal(err)
	}
	if giftEv.User == nil || giftEv.User.Face != "https://i1.hdslb.com/bfs/face/gift.jpg" {
		t.Fatalf("gift face = %#v", giftEv.User)
	}

	sc := []byte(`{"cmd":"SUPER_CHAT_MESSAGE","data":{"id":99,"ts":1793685000,"message":"你好","price":30,"uid":10003,"user_info":{"uname":"醒目老板","face":"http://i2.hdslb.com/bfs/face/sc.jpg"}}}`)
	scEv, err := DispatchOp5(sc, "123456")
	if err != nil {
		t.Fatal(err)
	}
	if scEv.User == nil || scEv.User.Face != "https://i2.hdslb.com/bfs/face/sc.jpg" {
		t.Fatalf("superchat face = %#v", scEv.User)
	}

	guard := []byte(`{"cmd":"USER_TOAST_MSG_V2","data":{"sender_uinfo":{"uid":10004,"base":{"name":"舰长老板","face":"https://i0.hdslb.com/bfs/face/guard.jpg"}},"guard_info":{"guard_level":3,"start_time":1700000000},"pay_info":{"num":1,"payflow_id":"pf-1"}}}`)
	guardEv, err := DispatchOp5(guard, "123456")
	if err != nil {
		t.Fatal(err)
	}
	if guardEv.User == nil || guardEv.User.Face != "https://i0.hdslb.com/bfs/face/guard.jpg" {
		t.Fatalf("guard face = %#v", guardEv.User)
	}
}
