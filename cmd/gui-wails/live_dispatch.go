package main

import (
	"context"
	"errors"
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
		onError := func(err error) {
			a.appendLog(fmt.Sprintf(
				"直播事件 %s 异步分发失败：%s（%s）",
				event.ID,
				target.name,
				dispatchErrorCategory(err),
			))
		}
		if err := target.running.EnqueueEventWithHandler(event, onError); err != nil {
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

func (a *App) startEventDispatcher() {
	a.dispatchMu.Lock()
	defer a.dispatchMu.Unlock()
	if a.dispatchActive.Load() {
		return
	}
	if a.dispatchQueue == nil {
		a.dispatchQueue = make(chan events.Event, 256)
	}
	stopCh := make(chan struct{})
	doneCh := make(chan struct{})
	queue := a.dispatchQueue
	a.dispatchStop = stopCh
	a.dispatchDone = doneCh
	a.dispatchActive.Store(true)
	go func() {
		defer func() {
			a.dispatchActive.Store(false)
			close(doneCh)
		}()
		for {
			select {
			case event := <-queue:
				a.dispatchAndLog(event)
			case <-stopCh:
				return
			}
		}
	}()
}

func (a *App) stopEventDispatcher() {
	a.dispatchMu.Lock()
	if !a.dispatchActive.Load() {
		a.dispatchMu.Unlock()
		return
	}
	stopCh := a.dispatchStop
	doneCh := a.dispatchDone
	a.dispatchStop = nil
	a.dispatchDone = nil
	a.dispatchMu.Unlock()

	if stopCh != nil {
		close(stopCh)
	}
	if doneCh != nil {
		select {
		case <-doneCh:
		case <-time.After(2 * time.Second):
		}
	}
}

func (a *App) enqueueDispatch(event events.Event) {
	a.dispatchMu.Lock()
	queue := a.dispatchQueue
	stopCh := a.dispatchStop
	a.dispatchMu.Unlock()

	if queue == nil {
		a.dispatchAndLog(event)
		return
	}
	if stopCh == nil {
		return
	}
	select {
	case <-stopCh:
		return
	case queue <- event:
	default:
		a.appendLog("直播事件 " + event.Kind + " 分发队列已满，已丢弃")
	}
}

func (a *App) dispatchAndLog(event events.Event) {
	_, failures := a.dispatchEventToPlugins(event)
	for _, failure := range failures {
		a.appendLog(fmt.Sprintf(
			"直播事件 %s 分发失败：%s（%s）",
			event.ID,
			failure.plugin,
			failure.category,
		))
	}
}

func (a *App) dispatchLiveEvent(generation uint64, event events.Event) {
	configuredRoom := a.savedLiveRoom()
	now := time.Now()
	a.liveMu.Lock()
	if generation != a.liveGeneration || a.liveSupervisor == nil {
		a.liveMu.Unlock()
		return
	}
	if !a.liveDeduper.Accept(event.ID, now) {
		a.liveMu.Unlock()
		return
	}
	a.liveMu.Unlock()

	event = a.enrichEventAvatar(event)

	a.liveMu.Lock()
	if generation != a.liveGeneration || a.liveSupervisor == nil {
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
	a.liveMu.Unlock()

	a.enqueueDispatch(event)
	if businessEvent {
		a.emit("live:state", view)
	}
}

func (a *App) enrichEventAvatar(event events.Event) events.Event {
	if a.avatarResolver == nil || event.User == nil || event.User.UID <= 0 {
		return event
	}
	if event.User.Face != "" {
		a.avatarResolver.Observe(event.User.UID, event.User.Face)
		return event
	}
	switch event.Kind {
	case "gift", "guard", "superchat", "danmu":
	default:
		return event
	}
	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer cancel()
	face := a.avatarResolver.Resolve(ctx, event.User.UID)
	if face == "" {
		return event
	}
	userCopy := *event.User
	userCopy.Face = face
	event.User = &userCopy
	return event
}

func dispatchErrorCategory(err error) string {
	switch {
	case errors.Is(err, plugin.ErrQueueFull):
		return "queue_full"
	case errors.Is(err, plugin.ErrWriteTimeout):
		return "write_timeout"
	case errors.Is(err, plugin.ErrPluginStopped):
		return "plugin_stopped"
	case errors.Is(err, plugin.ErrPluginCrashed):
		return "plugin_crashed"
	default:
		message := strings.ToLower(err.Error())
		if strings.Contains(message, "停止") || strings.Contains(message, "closed") {
			return "plugin_stopped"
		}
		if strings.Contains(message, "崩溃") || strings.Contains(message, "crashed") {
			return "plugin_crashed"
		}
		return "write_failed"
	}
}
