package events

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestValidateKinds(t *testing.T) {
	for _, k := range Kinds {
		e := NewSim(k, "x", "t")
		if err := Validate(e); err != nil {
			t.Fatalf("%s: %v", k, err)
		}
		body, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(body), `"text":"t"`) && k != "danmu" && k != "superchat" {
			t.Fatalf("%s kept text outside data: %s", k, body)
		}
		var envelope map[string]any
		if err := json.Unmarshal(body, &envelope); err != nil {
			t.Fatal(err)
		}
		if envelope["schemaVersion"] != float64(SchemaVersion) {
			t.Fatalf("%s schemaVersion = %#v", k, envelope["schemaVersion"])
		}
		if _, exists := envelope["text"]; exists {
			t.Fatalf("%s emitted legacy top-level text", k)
		}
	}
	if err := Validate(NewSim("bad", "x", "t")); err == nil {
		t.Fatal("want error for bad kind")
	}
}

func TestValidateRejectsLegacyAndDuplicateIdentityFields(t *testing.T) {
	event := NewSim("gift", "g1", "小心心")
	event.Data["price"] = 1.0
	if err := Validate(event); err == nil {
		t.Fatal("legacy gift price was accepted")
	}

	event = NewSim("gift", "g1", "小心心")
	event.Data["uid"] = float64(10001)
	if err := Validate(event); err == nil {
		t.Fatal("duplicate user identity in data was accepted")
	}

	event = NewSim("danmu", "d1", "hello")
	event.SchemaVersion = 0
	if err := Validate(event); err == nil {
		t.Fatal("missing schema version was accepted")
	}
}

func TestValidateUserFace(t *testing.T) {
	valid := NewSim("gift", "g-face-1", "小心心")
	valid.User.Face = "https://i0.hdslb.com/bfs/face/member/noface.jpg"
	if err := Validate(valid); err != nil {
		t.Fatalf("valid face rejected: %v", err)
	}

	invalidCases := []string{
		"javascript:alert(1)",
		"ftp://i0.hdslb.com/a.jpg",
		"https://i0.hdslb.com/has space.jpg",
		"https:///no-host.jpg",
		"https://i0.hdslb.com/" + strings.Repeat("a", 512),
	}
	for _, raw := range invalidCases {
		bad := NewSim("danmu", "d-face-bad", "hi")
		bad.User.Face = raw
		if err := Validate(bad); err == nil {
			t.Fatalf("invalid face %q should be rejected", raw)
		}
	}
}

func TestMapBilibiliCmd(t *testing.T) {
	cases := map[string]string{
		"DANMU_MSG": "danmu", "SEND_GIFT": "gift", "SEND_GIFT_V2": "gift", "GUARD_BUY": "guard",
		"USER_TOAST_MSG": "guard", "USER_TOAST_MSG_V2": "guard",
		"SUPER_CHAT_MESSAGE": "superchat", "INTERACT_WORD": "interact", "INTERACT_WORD_V2": "interact", "WELCOME": "interact",
		"WELCOME_GUARD": "interact", "LIKE_INFO_V3_CLICK": "interact",
		"GIFT_STAR_PROCESS": "system", "UNKNOWN_XYZ": "system",
	}
	for cmd, want := range cases {
		if got := MapBilibiliCmd(cmd); got != want {
			t.Fatalf("%s got %s want %s", cmd, got, want)
		}
	}
}
