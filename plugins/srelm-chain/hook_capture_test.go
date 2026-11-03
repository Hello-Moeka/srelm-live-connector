package main

import (
	"testing"
	"time"
)

func TestHookKeysCaptureAllowedByMode(t *testing.T) {
	savedCfg := configSnapshot()
	savedFullscreen := hookFullscreen.Load()
	defer func() {
		applyPluginConfig(savedCfg)
		hookFullscreen.Store(savedFullscreen)
		hookTargetHwnd.Store(0)
	}()
	hookTargetHwnd.Store(0)

	applyPluginConfig(pluginConfig{
		Mode: "fullscreen", UnlockKey: "Space", EmergencyKey: "F12",
		OverlayPort: "17880", OverlayToken: "srelm-chain",
	})
	if !hookKeysCaptureAllowed() {
		t.Fatal("fullscreen must capture globally")
	}

	applyPluginConfig(pluginConfig{
		Mode: "browser", UnlockKey: "Space", EmergencyKey: "F12",
		OverlayPort: "17880", OverlayToken: "srelm-chain",
	})
	if hookKeysCaptureAllowed() {
		t.Fatal("browser mode must never capture keys globally")
	}

	applyPluginConfig(pluginConfig{
		Mode: "window", UnlockKey: "Space", EmergencyKey: "F12",
		OverlayPort: "17880", OverlayToken: "srelm-chain", TargetTitle: "Some Game",
	})
	// No resolved target handle: fail closed, never swallow global keys.
	if hookKeysCaptureAllowed() {
		t.Fatal("window mode without a resolved foreground target must not capture")
	}
}

func TestWaitNativeReadyTimeout(t *testing.T) {
	// Drain any stale readiness signals so the timeout path is deterministic.
	for {
		select {
		case <-hookReady:
		case <-overlayReady:
		default:
			goto drained
		}
	}
drained:
	if err := waitNativeReady(20 * time.Millisecond); err == nil {
		t.Fatal("waitNativeReady must time out when native threads never report")
	}
}

func TestWaitNativeReadySuccess(t *testing.T) {
	signalHookReady(nil)
	signalOverlayReady(nil)
	if err := waitNativeReady(2 * time.Second); err != nil {
		t.Fatalf("waitNativeReady with both signals: %v", err)
	}
}
