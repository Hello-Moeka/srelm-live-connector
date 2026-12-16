package main

import (
	"strings"
	"time"

	"lockchain-base/internal/events"
)

const maxLiveEventRows = 30

const (
	liveEventDedupWindow = 2 * time.Minute
	liveEventDedupMax    = 1024
)

type liveEventSeen struct {
	id string
	at time.Time
}

type liveEventDeduper struct {
	seen  map[string]time.Time
	order []liveEventSeen
}

func (d *liveEventDeduper) Accept(id string, now time.Time) bool {
	if id == "" {
		return true
	}
	if d.seen == nil {
		d.seen = make(map[string]time.Time)
	}
	cutoff := now.Add(-liveEventDedupWindow)
	for len(d.order) > 0 && d.order[0].at.Before(cutoff) {
		delete(d.seen, d.order[0].id)
		d.order = d.order[1:]
	}
	if _, exists := d.seen[id]; exists {
		return false
	}
	d.seen[id] = now
	d.order = append(d.order, liveEventSeen{id: id, at: now})
	for len(d.order) > liveEventDedupMax {
		delete(d.seen, d.order[0].id)
		d.order = d.order[1:]
	}
	return true
}

func (d *liveEventDeduper) Reset() {
	d.seen = nil
	d.order = nil
}

type LiveEventView struct {
	SchemaVersion int            `json:"schemaVersion"`
	ID            string         `json:"id"`
	Kind          string         `json:"kind"`
	TS            string         `json:"ts"`
	UID           int64          `json:"uid"`
	Uname         string         `json:"uname"`
	Face          string         `json:"face,omitempty"`
	Data          map[string]any `json:"data"`
}

func liveEventView(event events.Event) LiveEventView {
	view := LiveEventView{
		SchemaVersion: event.SchemaVersion,
		ID:            safeConnectionText(event.ID, 120),
		Kind:          safeConnectionText(event.Kind, 32),
		TS:            safeConnectionText(event.TS, 64),
		Data:          map[string]any{},
	}
	if view.TS == "" {
		view.TS = time.Now().UTC().Format(time.RFC3339)
	}
	if event.User != nil {
		view.UID = event.User.UID
		view.Uname = strings.TrimSpace(safeConnectionText(event.User.Uname, 80))
		if strings.HasPrefix(event.User.Face, "http://") || strings.HasPrefix(event.User.Face, "https://") {
			view.Face = event.User.Face
		}
	}

	switch event.Kind {
	case "danmu":
		copyLiveEventText(view.Data, event.Data, "text")
	case "gift":
		copyLiveEventText(view.Data, event.Data, "giftName")
		copyLiveEventText(view.Data, event.Data, "blindGiftName")
		copyLiveEventNumber(view.Data, event.Data, "unitPrice")
		copyLiveEventNumber(view.Data, event.Data, "quantity")
	case "guard":
		copyLiveEventNumber(view.Data, event.Data, "guardLevel")
		copyLiveEventNumber(view.Data, event.Data, "quantity")
	case "superchat":
		copyLiveEventText(view.Data, event.Data, "text")
		copyLiveEventNumber(view.Data, event.Data, "amount")
	case "interact":
		copyLiveEventNumber(view.Data, event.Data, "msgType")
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
	value, ok := numericValue(source[key])
	if ok && value >= 0 {
		target[key] = value
	}
}
