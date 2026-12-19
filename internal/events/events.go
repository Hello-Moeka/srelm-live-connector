package events

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"
)

const SchemaVersion = 1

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
	SchemaVersion int            `json:"schemaVersion"`
	ID            string         `json:"id"`
	Kind          string         `json:"kind"`
	Source        string         `json:"source"`
	TS            string         `json:"ts"`
	Room          string         `json:"room,omitempty"`
	User          *User          `json:"user,omitempty"`
	Data          map[string]any `json:"data"`
}

type User struct {
	UID   int64  `json:"uid"`
	Uname string `json:"uname"`
	Face  string `json:"face,omitempty"`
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
	if e.SchemaVersion != SchemaVersion {
		return fmt.Errorf("unsupported schemaVersion: %d", e.SchemaVersion)
	}
	if strings.TrimSpace(e.ID) == "" {
		return fmt.Errorf("missing id")
	}
	if !ValidKind(e.Kind) {
		return fmt.Errorf("bad kind: %s", e.Kind)
	}
	if e.Source != "sim" && e.Source != "bilibili" {
		return fmt.Errorf("bad source: %s", e.Source)
	}
	if _, err := time.Parse(time.RFC3339, e.TS); err != nil {
		return fmt.Errorf("bad ts: %w", err)
	}
	if e.User != nil {
		if e.User.UID <= 0 {
			return fmt.Errorf("user.uid must be positive")
		}
		if strings.TrimSpace(e.User.Uname) == "" {
			return fmt.Errorf("user.uname must not be empty")
		}
		if err := validateUserFace(e.User.Face); err != nil {
			return err
		}
	}
	if e.Data == nil {
		return fmt.Errorf("missing data")
	}
	return validateData(e.Kind, e.Data)
}

func validateUserFace(raw string) error {
	if raw == "" {
		return nil
	}
	if len(raw) > 512 {
		return fmt.Errorf("user.face exceeds max length 512")
	}
	for _, r := range raw {
		if r <= 0x20 || r == 0x7f {
			return fmt.Errorf("user.face must not contain whitespace or control characters")
		}
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed == nil {
		return fmt.Errorf("user.face must be a valid URL")
	}
	scheme := strings.ToLower(parsed.Scheme)
	if (scheme != "http" && scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("user.face must be an http/https URL with non-empty host")
	}
	return nil
}

func validateData(kind string, data map[string]any) error {
	allowed := map[string]bool{}
	switch kind {
	case "danmu":
		allowed["text"] = true
		if _, err := requireText(data, "text", false); err != nil {
			return err
		}
	case "gift":
		allowed["giftName"] = true
		allowed["blindGiftName"] = true
		allowed["quantity"] = true
		allowed["unitPrice"] = true
		if _, err := requireText(data, "giftName", false); err != nil {
			return err
		}
		if _, exists := data["blindGiftName"]; exists {
			if _, err := requireText(data, "blindGiftName", false); err != nil {
				return err
			}
		}
		if err := requirePositiveInteger(data, "quantity"); err != nil {
			return err
		}
		if err := requireNonNegativeNumber(data, "unitPrice"); err != nil {
			return err
		}
	case "guard":
		allowed["guardLevel"] = true
		allowed["quantity"] = true
		if err := requireRangeInteger(data, "guardLevel", 0, 3); err != nil {
			return err
		}
		if err := requirePositiveInteger(data, "quantity"); err != nil {
			return err
		}
	case "superchat":
		allowed["text"] = true
		allowed["amount"] = true
		if _, err := requireText(data, "text", false); err != nil {
			return err
		}
		if err := requireNonNegativeNumber(data, "amount"); err != nil {
			return err
		}
	case "interact":
		allowed["msgType"] = true
		if err := requireRangeInteger(data, "msgType", 1, 6); err != nil {
			return err
		}
	case "system":
		allowed["command"] = true
		allowed["unknown"] = true
		if _, err := requireText(data, "command", false); err != nil {
			return err
		}
		unknown, err := requireBool(data, "unknown")
		if err != nil {
			return err
		}
		if !unknown {
			return fmt.Errorf("system data.unknown must be true")
		}
	}
	for key := range data {
		if !allowed[key] {
			return fmt.Errorf("unexpected data field for %s: %s", kind, key)
		}
	}
	return nil
}

func requireText(data map[string]any, key string, allowEmpty bool) (string, error) {
	value, ok := data[key]
	if !ok {
		return "", fmt.Errorf("missing data.%s", key)
	}
	text, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("data.%s must be a string", key)
	}
	text = strings.TrimSpace(text)
	if !allowEmpty && text == "" {
		return "", fmt.Errorf("data.%s must not be empty", key)
	}
	return text, nil
}

func requireBool(data map[string]any, key string) (bool, error) {
	value, ok := data[key]
	if !ok {
		return false, fmt.Errorf("missing data.%s", key)
	}
	typed, ok := value.(bool)
	if !ok {
		return false, fmt.Errorf("data.%s must be a boolean", key)
	}
	return typed, nil
}

func requirePositiveInteger(data map[string]any, key string) error {
	return requireRangeInteger(data, key, 1, math.MaxInt32)
}

func requireRangeInteger(data map[string]any, key string, minimum, maximum int64) error {
	value, ok := numberValue(data[key])
	if !ok || math.Trunc(value) != value {
		return fmt.Errorf("data.%s must be an integer", key)
	}
	if value < float64(minimum) || value > float64(maximum) {
		return fmt.Errorf("data.%s is out of range", key)
	}
	return nil
}

func requireNonNegativeNumber(data map[string]any, key string) error {
	value, ok := numberValue(data[key])
	if !ok || math.IsNaN(value) || math.IsInf(value, 0) || value < 0 {
		return fmt.Errorf("data.%s must be a non-negative number", key)
	}
	return nil
}

func numberValue(value any) (float64, bool) {
	switch typed := value.(type) {
	case json.Number:
		number, err := typed.Float64()
		return number, err == nil
	case float64:
		return typed, true
	case float32:
		return float64(typed), true
	case int:
		return float64(typed), true
	case int64:
		return float64(typed), true
	default:
		return 0, false
	}
}

func NewSim(kind, id, text string) Event {
	event := Event{
		SchemaVersion: SchemaVersion,
		ID:            id,
		Kind:          kind,
		Source:        "sim",
		TS:            time.Now().UTC().Format(time.RFC3339),
		Data:          map[string]any{},
	}
	if kind != "system" {
		event.User = &User{UID: 10001, Uname: "模拟用户"}
	}
	switch kind {
	case "danmu":
		event.Data["text"] = text
	case "gift":
		event.Data["giftName"] = text
		event.Data["quantity"] = float64(1)
		event.Data["unitPrice"] = float64(1)
	case "guard":
		event.Data["guardLevel"] = float64(3)
		event.Data["quantity"] = float64(1)
	case "superchat":
		event.Data["text"] = text
		event.Data["amount"] = float64(30)
	case "interact":
		event.Data["msgType"] = float64(InteractFollowMsgType)
	case "system":
		event.Data["command"] = text
		event.Data["unknown"] = true
	}
	return event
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
