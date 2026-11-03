package events

import "testing"

func TestValidateKinds(t *testing.T) {
	for _, k := range Kinds {
		e := NewSim(k, "x", "t")
		if err := Validate(e); err != nil {
			t.Fatalf("%s: %v", k, err)
		}
	}
	if err := Validate(NewSim("bad", "x", "t")); err == nil {
		t.Fatal("want error for bad kind")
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
