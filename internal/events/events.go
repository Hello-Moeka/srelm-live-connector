package events

import (
	"fmt"
	"time"
)

var Kinds = []string{"danmu", "gift", "guard", "superchat", "interact", "system"}

const (
	InteractEnterMsgType         = 1
	InteractFollowMsgType        = 2
	InteractShareMsgType         = 3
	InteractSpecialFollowMsgType = 4
	InteractMutualFollowMsgType  = 5
	InteractLikeMsgType          = 6
)

type Event struct {
	ID     string         `json:"id"`
	Kind   string         `json:"kind"`
	Source string         `json:"source"`
	TS     string         `json:"ts"`
	Room   string         `json:"room,omitempty"`
	User   *User          `json:"user,omitempty"`
	Text   string         `json:"text,omitempty"`
	Data   map[string]any `json:"data,omitempty"`
}

type User struct {
	UID   int64  `json:"uid"`
	Uname string `json:"uname"`
}

func ValidKind(k string) bool {
	for _, x := range Kinds {
		if x == k {
			return true
		}
	}
	return false
}

func Validate(e Event) error {
	if e.ID == "" {
		return fmt.Errorf("missing id")
	}
	if !ValidKind(e.Kind) {
		return fmt.Errorf("bad kind: %s", e.Kind)
	}
	if e.Source != "sim" && e.Source != "bilibili" {
		return fmt.Errorf("bad source: %s", e.Source)
	}
	return nil
}

func NewSim(kind, id, text string) Event {
	return Event{ID: id, Kind: kind, Source: "sim", TS: time.Now().UTC().Format(time.RFC3339), Text: text}
}

// MapBilibiliCmd 把 B站 cmd 映射到归一化 kind，未知事件进入 system。
func MapBilibiliCmd(cmd string) string {
	switch cmd {
	case "DANMU_MSG":
		return "danmu"
	case "SEND_GIFT", "SEND_GIFT_V2":
		return "gift"
	case "GUARD_BUY", "USER_TOAST_MSG", "USER_TOAST_MSG_V2":
		return "guard"
	case "SUPER_CHAT_MESSAGE":
		return "superchat"
	case "INTERACT_WORD", "INTERACT_WORD_V2", "WELCOME", "WELCOME_GUARD", "LIKE_INFO_V3_CLICK":
		return "interact"
	default:
		return "system"
	}
}
