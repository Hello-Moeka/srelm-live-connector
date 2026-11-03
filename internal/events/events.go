package events

import (
  "fmt"
  "time"
)

var Kinds = []string{"danmu", "gift", "guard", "superchat", "interact", "system"}

type Event struct {
  ID     string         `json:"id"`
  Kind   string         `json:"kind"`
  Source string         `json:"source"`
  TS     string         `json:"ts"`
  Room   string         `json:"room,omitempty"`
  User   map[string]any `json:"user,omitempty"`
  Text   string         `json:"text,omitempty"`
  Data   map[string]any `json:"data,omitempty"`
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

// MapBilibiliCmd 把 B站 cmd 映射到归一化 kind，未知进 system 保留原包。
func MapBilibiliCmd(cmd string) string {
  switch cmd {
  case "DANMU_MSG":
    return "danmu"
  case "SEND_GIFT", "GIFT_STAR_PROCESS":
    return "gift"
  case "GUARD_BUY":
    return "guard"
  case "SUPER_CHAT_MESSAGE":
    return "superchat"
  case "INTERACT_WORD", "WELCOME", "WELCOME_GUARD":
    return "interact"
  default:
    return "system"
  }
}
