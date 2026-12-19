package main

import (
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"lockchain-base/internal/config"
	"lockchain-base/internal/eventrules"
	"lockchain-base/internal/events"
	"lockchain-base/internal/live"
	"lockchain-base/internal/plugin"
)

func TestLiveDispatchGift(t *testing.T) {
	manifest, running := startGoEchoPlugin(t, "gift-plugin", []string{"gift"})
	actions := make(chan string, 1)
	running.OnAction = func(_ string, messageID string, _ []byte) {
		actions <- messageID
	}

	app := newDispatchTestApp(
		map[string]plugin.Manifest{manifest.Name: manifest},
		map[string]*plugin.Running{manifest.Name: running},
	)
	event := liveDispatchFixture(t, "../../internal/live/testdata/op5_send_gift.json")
	targets, failures := app.dispatchEventToPlugins(event)
	if len(failures) != 0 {
		t.Fatalf("dispatch failures = %+v", failures)
	}
	if len(targets) != 1 || targets[0] != manifest.Name {
		t.Fatalf("targets = %v", targets)
	}
	select {
	case messageID := <-actions:
		if messageID == "" {
			t.Fatal("plugin returned an empty action id")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for the plugin to receive gift")
	}
	if event.Kind != "gift" || event.Data["giftName"] == "" {
		t.Fatalf("unexpected normalized event: %+v", event)
	}
	if got := eventrules.ApplyRules(giftRuleDoc("小心心", 10), event, 0); got != 10 {
		t.Fatalf("chain gift value = %d, want 10", got)
	}
}

func TestLiveDispatchGiftV2DrivesChainRules(t *testing.T) {
	body, err := os.ReadFile("../../internal/live/testdata/op5_send_gift_v2.json")
	if err != nil {
		t.Fatal(err)
	}
	event, err := live.DispatchOp5(body, "123456")
	if err != nil {
		t.Fatal(err)
	}
	if got := eventrules.ApplyRules(giftRuleDoc(event.Data["giftName"].(string), 10), event, 0); got != 10 {
		t.Fatalf("chain gift V2 value = %d, want 10", got)
	}
}

func TestLiveDispatchInteractV2ShareReachesHistory(t *testing.T) {
	supervisor, err := live.NewSupervisor(live.SupervisorOptions{})
	if err != nil {
		t.Fatal(err)
	}
	app := &App{
		liveGeneration: 9,
		liveSupervisor: supervisor,
		liveStatus: live.ConnectionStatus{
			State:        live.ConnectionAuthenticated,
			Room:         "123456",
			StatusDetail: "弹幕连接已认证",
		},
	}
	body, err := os.ReadFile("../../internal/live/testdata/op5_interact_v2_share.json")
	if err != nil {
		t.Fatal(err)
	}
	event, err := live.DispatchOp5(body, "123456")
	if err != nil {
		t.Fatal(err)
	}
	app.dispatchLiveEvent(9, event)
	view := app.liveConnectionView()
	if len(view.Events) != 1 {
		t.Fatalf("share event count = %d, want 1", len(view.Events))
	}
	got := view.Events[0]
	if got.Kind != "interact" || got.UID != 10001 || got.Uname != "测试用户" {
		t.Fatalf("unexpected share event: %+v", got)
	}
	if got.Data["msgType"] != float64(events.InteractShareMsgType) {
		t.Fatalf("share msgType = %#v", got.Data["msgType"])
	}
}

func TestDispatchFiltersSubscriptions(t *testing.T) {
	manifest, running := startGoEchoPlugin(t, "danmu-plugin", []string{"danmu"})
	actions := make(chan string, 2)
	running.OnAction = func(_ string, messageID string, _ []byte) {
		actions <- messageID
	}
	app := newDispatchTestApp(
		map[string]plugin.Manifest{manifest.Name: manifest},
		map[string]*plugin.Running{manifest.Name: running},
	)

	gift := liveDispatchFixture(t, "../../internal/live/testdata/op5_send_gift.json")
	targets, failures := app.dispatchEventToPlugins(gift)
	if len(targets) != 0 || len(failures) != 0 {
		t.Fatalf("gift dispatch targets=%v failures=%+v", targets, failures)
	}
	select {
	case <-actions:
		t.Fatal("danmu-only plugin received gift")
	case <-time.After(150 * time.Millisecond):
	}

	danmu := liveDispatchFixture(t, "../../internal/live/testdata/op5_danmu.json")
	targets, failures = app.dispatchEventToPlugins(danmu)
	if len(targets) != 1 || len(failures) != 0 {
		t.Fatalf("danmu dispatch targets=%v failures=%+v", targets, failures)
	}
	select {
	case <-actions:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for danmu")
	}
}

func TestDispatchContinuesAfterPluginExit(t *testing.T) {
	deadManifest, dead := startGoEchoPlugin(t, "a-dead", []string{"gift"})
	dead.Stop()
	liveManifest, livePlugin := startGoEchoPlugin(t, "b-live", []string{"gift"})
	actions := make(chan string, 1)
	livePlugin.OnAction = func(_ string, messageID string, _ []byte) {
		actions <- messageID
	}
	app := newDispatchTestApp(
		map[string]plugin.Manifest{
			deadManifest.Name: deadManifest,
			liveManifest.Name: liveManifest,
		},
		map[string]*plugin.Running{
			deadManifest.Name: dead,
			liveManifest.Name: livePlugin,
		},
	)

	event := liveDispatchFixture(t, "../../internal/live/testdata/op5_send_gift.json")
	targets, failures := app.dispatchEventToPlugins(event)
	if len(targets) != 1 || targets[0] != liveManifest.Name {
		t.Fatalf("targets = %v", targets)
	}
	if len(failures) != 1 || failures[0].plugin != deadManifest.Name || failures[0].category != "plugin_stopped" {
		t.Fatalf("failures = %+v", failures)
	}
	select {
	case <-actions:
	case <-time.After(3 * time.Second):
		t.Fatal("healthy plugin did not receive event")
	}
}

func TestLiveDispatchGenerationAndFailureLogAreRedacted(t *testing.T) {
	manifest, running := startGoEchoPlugin(t, "stopped-plugin", []string{"gift"})
	running.Stop()
	app := newDispatchTestApp(
		map[string]plugin.Manifest{manifest.Name: manifest},
		map[string]*plugin.Running{manifest.Name: running},
	)
	app.liveGeneration = 9
	supervisor, err := live.NewSupervisor(live.SupervisorOptions{})
	if err != nil {
		t.Fatal(err)
	}
	app.liveSupervisor = supervisor
	event := liveDispatchFixture(t, "../../internal/live/testdata/op5_send_gift.json")

	app.dispatchLiveEvent(8, event)
	if logs := app.logSnapshot(); len(logs) != 0 {
		t.Fatalf("stale generation dispatched: %v", logs)
	}

	app.dispatchLiveEvent(9, event)
	logs := strings.Join(app.logSnapshot(), "\n")
	if !strings.Contains(logs, "plugin_stopped") {
		t.Fatalf("expected redacted failure category, logs=%q", logs)
	}
	if app.liveStatus.LastEventKind != "gift" || app.liveStatus.LastEventAt == "" {
		t.Fatalf("last event diagnostics were not recorded: %+v", app.liveStatus)
	}
	for _, forbidden := range []string{"测试用户", "小心心", "fixture-token", "\"raw\""} {
		if strings.Contains(logs, forbidden) {
			t.Fatalf("dispatch log leaked %q: %s", forbidden, logs)
		}
	}
}

func TestLiveDispatchReleasesConnectionLockBeforePluginWrite(t *testing.T) {
	supervisor, err := live.NewSupervisor(live.SupervisorOptions{})
	if err != nil {
		t.Fatal(err)
	}
	writer := newBlockingWriteCloser()
	running := &plugin.Running{Stdin: writer}
	manifest := plugin.Manifest{Name: "blocked-plugin", Subscribe: []string{"gift"}}
	app := newDispatchTestApp(
		map[string]plugin.Manifest{manifest.Name: manifest},
		map[string]*plugin.Running{manifest.Name: running},
	)
	app.liveGeneration = 9
	app.liveSupervisor = supervisor
	app.liveStatus = live.ConnectionStatus{
		State:        live.ConnectionAuthenticated,
		Room:         "123456",
		StatusDetail: "弹幕连接已认证",
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		app.dispatchLiveEvent(9, liveDispatchFixture(t, "../../internal/live/testdata/op5_send_gift.json"))
	}()

	select {
	case <-writer.started:
	case <-time.After(2 * time.Second):
		t.Fatal("plugin write did not start")
	}

	lockAcquired := make(chan struct{})
	go func() {
		app.liveMu.Lock()
		close(lockAcquired)
		app.liveMu.Unlock()
	}()
	select {
	case <-lockAcquired:
	case <-time.After(300 * time.Millisecond):
		t.Fatal("live connection lock remained held during plugin write")
	}

	close(writer.release)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("dispatch did not finish after plugin write was released")
	}
}

func TestLiveDispatchQueueDoesNotBlockWebSocketCallback(t *testing.T) {
	supervisor, err := live.NewSupervisor(live.SupervisorOptions{})
	if err != nil {
		t.Fatal(err)
	}
	writer := newBlockingWriteCloser()
	running := &plugin.Running{Stdin: writer}
	manifest := plugin.Manifest{Name: "blocked-plugin", Subscribe: []string{"gift"}}
	app := newDispatchTestApp(
		map[string]plugin.Manifest{manifest.Name: manifest},
		map[string]*plugin.Running{manifest.Name: running},
	)
	app.liveGeneration = 9
	app.liveSupervisor = supervisor
	app.liveStatus = live.ConnectionStatus{
		State:        live.ConnectionAuthenticated,
		Room:         "123456",
		StatusDetail: "弹幕连接已认证",
	}
	app.startEventDispatcher()
	defer app.stopEventDispatcher()

	startedAt := time.Now()
	app.dispatchLiveEvent(9, liveDispatchFixture(t, "../../internal/live/testdata/op5_send_gift.json"))
	if elapsed := time.Since(startedAt); elapsed > 250*time.Millisecond {
		t.Fatalf("websocket callback blocked for %s", elapsed)
	}

	select {
	case <-writer.started:
	case <-time.After(2 * time.Second):
		t.Fatal("queued plugin write did not start")
	}
	close(writer.release)
}

func TestSlowPluginDoesNotBlockHealthyPlugin(t *testing.T) {
	slowWriter := newBlockingWriteCloser()
	slowRunning := &plugin.Running{Stdin: slowWriter}
	slowManifest := plugin.Manifest{Name: "a-slow", Subscribe: []string{"gift"}}
	fastManifest, fastRunning := startGoEchoPlugin(t, "b-fast", []string{"gift"})
	actions := make(chan string, 1)
	fastRunning.OnAction = func(_ string, messageID string, _ []byte) {
		actions <- messageID
	}
	app := newDispatchTestApp(
		map[string]plugin.Manifest{
			slowManifest.Name: slowManifest,
			fastManifest.Name: fastManifest,
		},
		map[string]*plugin.Running{
			slowManifest.Name: slowRunning,
			fastManifest.Name: fastRunning,
		},
	)

	event := liveDispatchFixture(t, "../../internal/live/testdata/op5_send_gift.json")
	targets, failures := app.dispatchEventToPlugins(event)
	if len(failures) != 0 || len(targets) != 2 {
		t.Fatalf("dispatch targets=%v failures=%+v", targets, failures)
	}
	select {
	case <-actions:
	case <-time.After(2 * time.Second):
		t.Fatal("healthy plugin was blocked by slow plugin")
	}
	close(slowWriter.release)
	slowRunning.Stop()
}

func TestLiveEventHistoryKeepsIdentityAndWhitelistsFields(t *testing.T) {
	supervisor, err := live.NewSupervisor(live.SupervisorOptions{})
	if err != nil {
		t.Fatal(err)
	}
	app := &App{
		liveGeneration: 9,
		liveSupervisor: supervisor,
		liveStatus: live.ConnectionStatus{
			State:        live.ConnectionAuthenticated,
			Room:         "123456",
			StatusDetail: "弹幕连接已认证",
		},
	}
	event := liveDispatchFixture(t, "../../internal/live/testdata/op5_send_gift.json")
	event.Data["raw"] = map[string]any{"cookie": "fixture-cookie"}
	event.Data["token"] = "fixture-token"
	event.Data["blindGiftName"] = "心动盲盒"

	app.dispatchLiveEvent(9, event)
	view := app.liveConnectionView()
	if len(view.Events) != 1 {
		t.Fatalf("event count = %d, want 1", len(view.Events))
	}
	got := view.Events[0]
	if got.Kind != "gift" || got.UID != 10001 || got.Uname != "测试用户" {
		t.Fatalf("unexpected event identity: %+v", got)
	}
	if got.Data["giftName"] != "小心心" || got.Data["unitPrice"] != float64(1) || got.Data["quantity"] != float64(1) {
		t.Fatalf("unexpected business fields: %+v", got.Data)
	}
	if got.Data["blindGiftName"] != "心动盲盒" {
		t.Fatalf("blind gift name missing: %+v", got.Data)
	}
	payload, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"fixture-cookie", "fixture-token", "\"raw\"", "total_coin"} {
		if strings.Contains(string(payload), forbidden) {
			t.Fatalf("event history leaked %q: %s", forbidden, payload)
		}
	}
}

func TestLiveDispatchDeduplicatesExactPacketsAndSkipsSystemHistory(t *testing.T) {
	supervisor, err := live.NewSupervisor(live.SupervisorOptions{})
	if err != nil {
		t.Fatal(err)
	}
	app := &App{
		liveGeneration: 9,
		liveSupervisor: supervisor,
		liveStatus: live.ConnectionStatus{
			State:        live.ConnectionAuthenticated,
			Room:         "123456",
			StatusDetail: "弹幕连接已认证",
		},
	}
	event := liveDispatchFixture(t, "../../internal/live/testdata/op5_send_gift_v2.json")

	app.dispatchLiveEvent(9, event)
	app.dispatchLiveEvent(9, event)
	view := app.liveConnectionView()
	if len(view.Events) != 1 {
		t.Fatalf("duplicate packet created %d rows, want 1", len(view.Events))
	}
	if view.LastEventKind != "gift" {
		t.Fatalf("last event kind = %q, want gift", view.LastEventKind)
	}

	app.dispatchLiveEvent(9, events.Event{
		SchemaVersion: events.SchemaVersion,
		ID:            "system-rank",
		Kind:          "system",
		Source:        "bilibili",
		TS:            "2026-11-03T09:10:08Z",
		Data:          map[string]any{"command": "ONLINE_RANK_V3", "unknown": true},
	})
	view = app.liveConnectionView()
	if len(view.Events) != 1 || view.Events[0].Kind != "gift" {
		t.Fatalf("system packet polluted business history: %+v", view.Events)
	}
	if view.LastEventKind != "gift" {
		t.Fatalf("system packet replaced last business event: %+v", view)
	}
}

func TestLiveStateHistoryAndSnapshotAreConcurrentSafe(t *testing.T) {
	supervisor, err := live.NewSupervisor(live.SupervisorOptions{})
	if err != nil {
		t.Fatal(err)
	}
	app := &App{
		cfg:            config.Config{Live: config.LiveConfig{Room: "123456"}},
		liveGeneration: 9,
		liveSupervisor: supervisor,
		liveStatus: live.ConnectionStatus{
			State:        live.ConnectionAuthenticated,
			Room:         "123456",
			StatusDetail: "弹幕连接已认证",
		},
	}
	event := liveDispatchFixture(t, "../../internal/live/testdata/op5_send_gift.json")

	var workers sync.WaitGroup
	for i := 0; i < 25; i++ {
		workers.Add(3)
		go func() {
			defer workers.Done()
			app.onLiveState(9, live.ConnectionStatus{
				State:        live.ConnectionAuthenticated,
				Room:         "123456",
				Popularity:   uint32(i + 1),
				StatusDetail: "弹幕连接已认证",
			})
		}()
		go func() {
			defer workers.Done()
			app.dispatchLiveEvent(9, event)
		}()
		go func() {
			defer workers.Done()
			_ = app.snapshot()
		}()
	}
	workers.Wait()

	view := app.liveConnectionView()
	if len(view.Events) == 0 {
		t.Fatal("concurrent events were not retained")
	}
	if view.Events == nil || app.snapshot().Live.Events == nil {
		t.Fatal("event history must remain a non-nil slice")
	}
}

func newDispatchTestApp(
	manifests map[string]plugin.Manifest,
	runnings map[string]*plugin.Running,
) *App {
	return &App{
		manifests: manifests,
		runnings:  runnings,
		lastError: map[string]string{},
		states:    map[string]map[string]any{},
	}
}

func startGoEchoPlugin(t *testing.T, name string, subscribe []string) (plugin.Manifest, *plugin.Running) {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	pluginDir := t.TempDir()
	binaryName := "echo-plugin.exe"
	binaryPath := filepath.Join(pluginDir, binaryName)
	build := exec.Command("go", "build", "-trimpath", "-o", binaryPath, ".")
	build.Dir = filepath.Join(root, "plugins", "_echo-go")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build echo plugin: %v\n%s", err, output)
	}
	manifest := plugin.Manifest{
		Name:      name,
		Version:   "test",
		Entry:     plugin.Entry{Command: []string{binaryName}},
		Subscribe: subscribe,
		Dir:       pluginDir,
	}
	running, err := plugin.Start(manifest)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(running.Stop)
	return manifest, running
}

func liveDispatchFixture(t *testing.T, path string) events.Event {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	event, err := live.DispatchOp5(body, "123456")
	if err != nil {
		t.Fatal(err)
	}
	return event
}

func giftRuleDoc(name string, value int64) eventrules.Document {
	return eventrules.Document{
		SchemaVersion: eventrules.SchemaVersion,
		Rules: []eventrules.Rule{{
			ID: "test-gift", Title: name, Enabled: true, Event: eventrules.EventGift,
			Match:  eventrules.Match{GiftName: name, MinQuantity: 1},
			Action: eventrules.Action{Type: eventrules.ActionAdd, Value: value},
		}},
	}
}

type blockingWriteCloser struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func newBlockingWriteCloser() *blockingWriteCloser {
	return &blockingWriteCloser{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
}

func (w *blockingWriteCloser) Write(payload []byte) (int, error) {
	w.once.Do(func() { close(w.started) })
	<-w.release
	return len(payload), nil
}

func (w *blockingWriteCloser) Close() error {
	return nil
}

var _ io.WriteCloser = (*blockingWriteCloser)(nil)
