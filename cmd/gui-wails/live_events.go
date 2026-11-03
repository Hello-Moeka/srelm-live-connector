package main

import (
	"strings"
	"time"

	"lockchain-base/internal/events"
)

const maxLiveEventRows = 30

type LiveEventView struct {
	ID    string         `json:"id"`
	Kind  string         `json:"kind"`
	TS    string         `json:"ts"`
	UID   int64          `json:"uid"`
	Uname string         `json:"uname"`
	Text  string         `json:"text"`
	Data  map[string]any `json:"data"`
}

func liveEventView(event events.Event) LiveEventView {
	view := LiveEventView{
		ID:   safeConnectionText(event.ID, 120),
		Kind: safeConnectionText(event.Kind, 32),
		TS:   safeConnectionText(event.TS, 64),
		Text: safeConnectionText(event.Text, 240),
		Data: map[string]any{},
	}
	if view.TS == "" {
		view.TS = time.Now().UTC().Format(time.RFC3339)
	}
	if event.User != nil {
		view.UID = event.User.UID
		view.Uname = strings.TrimSpace(safeConnectionText(event.User.Uname, 80))
	}

	switch event.Kind {
	case "gift":
		copyLiveEventText(view.Data, event.Data, "giftName")
		copyLiveEventNumber(view.Data, event.Data, "price")
		copyLiveEventNumber(view.Data, event.Data, "num")
	case "guard":
		copyLiveEventNumber(view.Data, event.Data, "guard_level")
		copyLiveEventNumber(view.Data, event.Data, "num")
	case "superchat":
		copyLiveEventNumber(view.Data, event.Data, "price")
	case "interact":
		copyLiveEventNumber(view.Data, event.Data, "msg_type")
	case "system":
		copyLiveEventText(view.Data, event.Data, "command")
		if unknown, ok := event.Data["unknown"].(bool); ok {
			view.Data["unknown"] = unknown
		}
	}
	return view
}

func copyLiveEventText(target, source map[string]any, key string) {
	value, _ := source[key].(string)
	value = strings.TrimSpace(safeConnectionText(value, 120))
	if value != "" {
		target[key] = value
	}
}

func copyLiveEventNumber(target, source map[string]any, key string) {
	value, ok := source[key].(float64)
	if ok && value >= 0 {
		target[key] = value
	}
}
