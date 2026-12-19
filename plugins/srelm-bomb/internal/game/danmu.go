package game

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

// DanmuEvent is parsed with tolerant reading (no DisallowUnknownFields).
type DanmuEvent struct {
	ID    string
	Kind  string
	Room  string
	UID   int64
	Uname string
	Face  string
	Text  string
}

type rawEventEnvelope struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Room string `json:"room"`
	User struct {
		UID   int64  `json:"uid"`
		Uname string `json:"uname"`
		Face  string `json:"face"`
	} `json:"user"`
	Data struct {
		Text string `json:"text"`
	} `json:"data"`
}

// ParseDanmuEvent decodes a normalized Srelm event payload tolerantly.
// Returns handled=false when the event is not a danmu event.
func ParseDanmuEvent(raw json.RawMessage) (DanmuEvent, bool, error) {
	var env rawEventEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return DanmuEvent{}, false, err
	}
	if env.Kind != "danmu" {
		return DanmuEvent{}, false, nil
	}
	text := strings.TrimSpace(env.Data.Text)
	if text == "" {
		return DanmuEvent{}, false, nil
	}
	name := strings.TrimSpace(env.User.Uname)
	if name == "" && env.User.UID > 0 {
		name = "观众" + strconv.FormatInt(env.User.UID, 10)
	}
	return DanmuEvent{
		ID:    strings.TrimSpace(env.ID),
		Kind:  env.Kind,
		Room:  strings.TrimSpace(env.Room),
		UID:   env.User.UID,
		Uname: name,
		Face:  strings.TrimSpace(env.User.Face),
		Text:  text,
	}, true, nil
}

// NormalizeFullwidthDigits converts fullwidth digits ０-９ into ASCII 0-9.
func NormalizeFullwidthDigits(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r >= '０' && r <= '９' {
			b.WriteRune('0' + (r - '０'))
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

var (
	digitsRe        = regexp.MustCompile(`\d+`)
	naturalNumberRe = regexp.MustCompile(`^(?:选|猜|数字|报数|点|来个|我要|我选|我猜|#)?\s*(\d{1,4})\s*(?:号)?$`)
)

// ExtractGuessNumber extracts a single unambiguous integer guess from danmu text.
func ExtractGuessNumber(text string) (int, bool) {
	norm := strings.TrimSpace(NormalizeFullwidthDigits(text))
	if norm == "" {
		return 0, false
	}
	matches := digitsRe.FindAllString(norm, -1)
	if len(matches) == 0 {
		return 0, false
	}
	// Reject ambiguous messages mentioning multiple distinct numbers ("50还是60").
	first := matches[0]
	for _, m := range matches[1:] {
		if m != first {
			return 0, false
		}
	}
	sub := naturalNumberRe.FindStringSubmatch(norm)
	if len(sub) != 2 {
		return 0, false
	}
	val, err := strconv.Atoi(sub[1])
	if err != nil {
		return 0, false
	}
	return val, true
}

// MatchJoinKeyword checks exact case-insensitive match against configured signup keywords.
func MatchJoinKeyword(text string, keywords []string) bool {
	norm := strings.ToLower(strings.TrimSpace(NormalizeFullwidthDigits(text)))
	if norm == "" {
		return false
	}
	for _, kw := range keywords {
		target := strings.ToLower(strings.TrimSpace(NormalizeFullwidthDigits(kw)))
		if target != "" && norm == target {
			return true
		}
	}
	return false
}
