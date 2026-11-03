package main

import (
	"crypto/rand"
	"encoding/hex"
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
		OverlayToken: newRandomOverlayToken(),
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
	if dir := strings.TrimSpace(os.Getenv("SRELM_PLUGIN_DATA_DIR")); dir != "" {
		return filepath.Join(dir, name)
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), name)
	}
	return name
}

// newRandomOverlayToken generates a 128-bit browser-source token. The token
// is an internal runtime value and is not exposed as an editable setting.
func newRandomOverlayToken() string {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return fmt.Sprintf("srelm-%d", time.Now().UnixNano())
	}
	return "srelm-" + hex.EncodeToString(raw[:])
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
	if strings.TrimSpace(c.OverlayToken) == "" || c.OverlayToken == "srelm-chain" {
		c.OverlayToken = newRandomOverlayToken()
	}

	switch c.Mode {
	case "fullscreen", "window", "browser":
	default:
		return c, fmt.Errorf("unsupported mode %q", c.Mode)
	}
	port, err := strconv.Atoi(c.OverlayPort)
	if err != nil || port < 1024 || port > 65535 {
		return c, fmt.Errorf("invalid overlayPort %q (want 1024-65535)", c.OverlayPort)
	}
	unlock, err := ParseVK(c.UnlockKey)
	if err != nil {
		return c, err
	}
	emergency, err := ParseVK(c.EmergencyKey)
	if err != nil {
		return c, err
	}
	if unlock == emergency {
		return c, fmt.Errorf("unlockKey and emergencyKey must be different keys")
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

func savePluginConfig(path string, c pluginConfig) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if dir := filepath.Dir(path); dir != "" {
		_ = os.MkdirAll(dir, 0755)
	}
	return os.WriteFile(path, append(b, '\n'), 0600)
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

// loadPluginConfigOrFallback never fails the process on a corrupt config.
// It returns usedFallback=true when the on-disk file was unreadable: the
// broken file is preserved next to the original with a .corrupt-*.bak suffix
// and a fresh default (with a random overlay token) is applied and persisted
// on a best-effort basis. Callers must surface the returned error to the user
// with an actionable message instead of exiting.
func loadPluginConfigOrFallback() (pluginConfig, bool, error) {
	path := pluginDataPath("config.json")
	c, err := readPluginConfig(path)
	if err == nil {
		if _, statErr := os.Stat(path); os.IsNotExist(statErr) {
			applyPluginConfig(c)
			if saveErr := savePluginConfig(path, c); saveErr != nil {
				return c, false, fmt.Errorf("write default config: %w", saveErr)
			}
			return c, false, nil
		}
		applyPluginConfig(c)
		if saveErr := savePluginConfig(path, c); saveErr != nil {
			return c, false, fmt.Errorf("persist normalized config: %w", saveErr)
		}
		return c, false, nil
	}
	if b, rerr := os.ReadFile(path); rerr == nil {
		backup := fmt.Sprintf("%s.corrupt-%d.bak", path, time.Now().UnixNano())
		_ = os.WriteFile(backup, b, 0600)
	}
	fresh := defaultPluginConfig()
	fresh.OverlayToken = newRandomOverlayToken()
	applyPluginConfig(fresh)
	_ = savePluginConfig(path, fresh)
	return fresh, true, err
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
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for range ticker.C {
			syncHooks()
		}
	}()
}

// waitNativeReady blocks until both the hook thread and the overlay thread
// report their initialization result, or the timeout elapses. A nil return
// means both layers are up; any error means the process must exit before
// emitting ready so the base never shows a running plugin that is half dead.
func waitNativeReady(timeout time.Duration) error {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	var hookErr, overlayErr error
	gotHook, gotOverlay := false, false
	for !(gotHook && gotOverlay) {
		select {
		case err := <-hookReady:
			hookErr = err
			gotHook = true
		case err := <-overlayReady:
			overlayErr = err
			gotOverlay = true
		case <-timer.C:
			return fmt.Errorf("native layer init timeout (hooks=%v overlay=%v)", gotHook, gotOverlay)
		}
	}
	if hookErr != nil {
		return fmt.Errorf("input hooks: %w", hookErr)
	}
	if overlayErr != nil {
		return fmt.Errorf("overlay: %w", overlayErr)
	}
	return nil
}

// writeStatus records the overlay port under the user data directory (not the
// install directory) and reports failures so the base can show them.
func writeStatus(port string) error {
	b, err := json.Marshal(map[string]any{"pid": os.Getpid(), "port": port, "at": time.Now().Unix()})
	if err != nil {
		return err
	}
	return os.WriteFile(pluginDataPath("status.json"), b, 0600)
}
