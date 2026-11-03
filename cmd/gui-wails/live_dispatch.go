package main

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"lockchain-base/internal/events"
	"lockchain-base/internal/plugin"
)

type dispatchTarget struct {
	name    string
	running *plugin.Running
}

type pluginDispatchFailure struct {
	plugin   string
	category string
}

func (a *App) dispatchEventToPlugins(event events.Event) ([]string, []pluginDispatchFailure) {
	if err := events.Validate(event); err != nil {
		return nil, []pluginDispatchFailure{{plugin: "event", category: "invalid_event"}}
	}

	a.mu.RLock()
	targetsToSend := make([]dispatchTarget, 0, len(a.runnings))
	for name, running := range a.runnings {
		manifest, ok := a.manifests[name]
		if !ok || running == nil || running.Crashed() || !subscribes(manifest.Subscribe, event.Kind) {
			continue
		}
		targetsToSend = append(targetsToSend, dispatchTarget{name: name, running: running})
	}
	a.mu.RUnlock()

	sort.Slice(targetsToSend, func(i, j int) bool {
		return targetsToSend[i].name < targetsToSend[j].name
	})
	targets := make([]string, 0, len(targetsToSend))
	failures := make([]pluginDispatchFailure, 0)
	for _, target := range targetsToSend {
		if err := target.running.SendEvent(event); err != nil {
			failures = append(failures, pluginDispatchFailure{
				plugin:   target.name,
				category: dispatchErrorCategory(err),
			})
			continue
		}
		targets = append(targets, target.name)
	}
	return targets, failures
}

func (a *App) dispatchLiveEvent(generation uint64, event events.Event) {
	configuredRoom := a.savedLiveRoom()
	a.liveMu.Lock()
	if generation != a.liveGeneration || a.liveSupervisor == nil {
		a.liveMu.Unlock()
		return
	}
	now := time.Now()
	if !a.liveDeduper.Accept(event.ID, now) {
		a.liveMu.Unlock()
		return
	}
	businessEvent := event.Kind != "system"
	if businessEvent {
		a.liveStatus.LastEventKind = event.Kind
		a.liveStatus.LastEventAt = event.TS
		if a.liveStatus.LastEventAt == "" {
			a.liveStatus.LastEventAt = now.UTC().Format(time.RFC3339)
		}
		a.liveEvents = append([]LiveEventView{liveEventView(event)}, a.liveEvents...)
		if len(a.liveEvents) > maxLiveEventRows {
			a.liveEvents = a.liveEvents[:maxLiveEventRows]
		}
	}
	view := a.liveConnectionViewLocked(configuredRoom)
	_, failures := a.dispatchEventToPlugins(event)
	a.liveMu.Unlock()

	if businessEvent {
		a.emit("live:state", view)
	}
	for _, failure := range failures {
		a.appendLog(fmt.Sprintf(
			"直播事件 %s 分发失败：%s（%s）",
			event.ID,
			failure.plugin,
			failure.category,
		))
	}
}

func dispatchErrorCategory(err error) string {
	message := strings.ToLower(err.Error())
	switch {
	case strings.Contains(message, "停止") || strings.Contains(message, "closed"):
		return "plugin_stopped"
	case strings.Contains(message, "崩溃") || strings.Contains(message, "crashed"):
		return "plugin_crashed"
	default:
		return "write_failed"
	}
}
