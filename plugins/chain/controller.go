package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type pluginConfig struct {
	Mode         string `json:"mode"`
	UnlockKey    string `json:"unlockKey"`
	EmergencyKey string `json:"emergencyKey"`
	OverlayPort  string `json:"overlayPort"`
	OverlayToken string `json:"overlayToken"`
	TargetTitle  string `json:"targetTitle"`
}

func defaultPluginConfig() pluginConfig {
	return pluginConfig{
		Mode:         "fullscreen",
		UnlockKey:    "Space",
		EmergencyKey: "F12",
		OverlayPort:  "17880",
		OverlayToken: "chain",
	}
}

var (
	cfgMu sync.RWMutex
	cfg   = defaultPluginConfig()
)

func configSnapshot() pluginConfig {
	cfgMu.RLock()
	defer cfgMu.RUnlock()
	return cfg
}

func pluginDataPath(name string) string {
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), name)
	}
	return name
}

func normalizePluginConfig(c pluginConfig) (pluginConfig, error) {
	defaults := defaultPluginConfig()
	if strings.TrimSpace(c.Mode) == "" {
		c.Mode = defaults.Mode
	}
	if strings.TrimSpace(c.UnlockKey) == "" {
		c.UnlockKey = defaults.UnlockKey
	}
	if strings.TrimSpace(c.EmergencyKey) == "" {
		c.EmergencyKey = defaults.EmergencyKey
	}
	if strings.TrimSpace(c.OverlayPort) == "" {
		c.OverlayPort = defaults.OverlayPort
	}
	if strings.TrimSpace(c.OverlayToken) == "" {
		c.OverlayToken = defaults.OverlayToken
	}

	switch c.Mode {
	case "fullscreen", "window", "browser":
	default:
		return c, fmt.Errorf("unsupported mode %q", c.Mode)
	}
	port, err := strconv.Atoi(c.OverlayPort)
	if err != nil || port < 1 || port > 65535 {
		return c, fmt.Errorf("invalid overlayPort %q", c.OverlayPort)
	}
	if _, err := ParseVK(c.UnlockKey); err != nil {
		return c, err
	}
	if _, err := ParseVK(c.EmergencyKey); err != nil {
		return c, err
	}
	return c, nil
}

func readPluginConfig(path string) (pluginConfig, error) {
	c := defaultPluginConfig()
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return c, nil
		}
		return c, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, err
	}
	return normalizePluginConfig(c)
}

func applyPluginConfig(c pluginConfig) {
	cfgMu.Lock()
	cfg = c
	cfgMu.Unlock()

	unlock, _ := ParseVK(c.UnlockKey)
	emergency, _ := ParseVK(c.EmergencyKey)
	vkUnlock.Store(unlock)
	vkEmergency.Store(emergency)
	hookFullscreen.Store(captureInputForMode(c.Mode))
}

func loadPluginConfig() (pluginConfig, error) {
	c, err := readPluginConfig(pluginDataPath("config.json"))
	if err != nil {
		return c, err
	}
	applyPluginConfig(c)
	return c, nil
}

func syncHooks() {
	_, locked, hidden := st.Snapshot()
	hooksOn.Store(hooksActiveForRound(locked, hidden))
	hookFullscreen.Store(captureInputForMode(configSnapshot().Mode))
}

func hooksActiveForRound(locked, hidden bool) bool {
	return locked && !hidden
}

func captureInputForMode(mode string) bool {
	return mode == "fullscreen"
}

func startController() {
	hookUnlock = func() {
		st.PressUnlock()
		syncHooks()
	}
	hookPanic = func() {
		st.Emergency()
		hooksOn.Store(false)
	}
	go hookThread()
	go overlayThread()
	go func() {
		for range time.Tick(250 * time.Millisecond) {
			syncHooks()
		}
	}()
}

func writeStatus(port string) {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	b, _ := json.Marshal(map[string]any{"pid": os.Getpid(), "port": port, "at": time.Now().Unix()})
	_ = os.WriteFile(filepath.Join(filepath.Dir(exe), "status.json"), b, 0644)
}
