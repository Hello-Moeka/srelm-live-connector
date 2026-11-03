package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lockchain-base/internal/events"
	"lockchain-base/internal/live"
	"lockchain-base/internal/plugin"
	"lockchain-base/plugins/chain/rules"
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
	if delta := rules.Apply(rules.Default(), event); delta != 10 {
		t.Fatalf("chain gift delta = %d, want 10", delta)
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
	manifest := plugin.Manifest{
		Name:      name,
		Version:   "test",
		Entry:     plugin.Entry{Command: []string{"go", "run", "./plugins/_echo-go"}},
		Subscribe: subscribe,
		Dir:       root,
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
