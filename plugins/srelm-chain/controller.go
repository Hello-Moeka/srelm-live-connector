package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"srelm-chain/internal/fsutil"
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
	cfgMu                      sync.RWMutex
	cfg                        = defaultPluginConfig()
	configSaveMu               sync.Mutex
	overlayPortMergePending    bool
	overlayTokenFragmentRegexp = regexp.MustCompile(`"overlayToken"\s*:\s*"((?:\\.|[^"\\])*)"`)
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

func savePluginConfigDirect(path string, c pluginConfig) error {
	configSaveMu.Lock()
	defer configSaveMu.Unlock()
	c, err := normalizePluginConfig(c)
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if dir := filepath.Dir(path); dir != "" {
		_ = os.MkdirAll(dir, 0755)
	}
	if err := fsutil.WriteFileAtomic(path, append(b, '\n'), 0600); err != nil {
		return err
	}
	cfgMu.Lock()
	overlayPortMergePending = false
	cfgMu.Unlock()
	return nil
}

func readPluginConfigWithTokenFlag(path string) (pluginConfig, bool, error) {
	c := defaultPluginConfig()
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return c, false, nil
		}
		return c, false, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, false, err
	}
	hasDiskToken := strings.TrimSpace(c.OverlayToken) != "" && c.OverlayToken != "srelm-chain"
	norm, err := normalizePluginConfig(c)
	return norm, hasDiskToken, err
}

func readPluginConfig(path string) (pluginConfig, error) {
	c, _, err := readPluginConfigWithTokenFlag(path)
	return c, err
}

func savePluginConfig(path string, c pluginConfig) error {
	configSaveMu.Lock()
	defer configSaveMu.Unlock()

	cfgMu.RLock()
	mergeOverlayPort := overlayPortMergePending
	cfgMu.RUnlock()
	if mergeOverlayPort {
		// Port fallback is a narrow update. Re-read the current file and merge
		// only overlayPort so a concurrent settings edit cannot be overwritten
		// by the stale in-memory snapshot that triggered the fallback.
		current, err := readPluginConfig(path)
		if err != nil {
			return fmt.Errorf("读取现有配置以合并端口: %w", err)
		}
		current.OverlayPort = c.OverlayPort
		c = current
	}

	c, err := normalizePluginConfig(c)
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if dir := filepath.Dir(path); dir != "" {
		_ = os.MkdirAll(dir, 0755)
	}
	if err := fsutil.WriteFileAtomic(path, append(b, '\n'), 0600); err != nil {
		return err
	}
	cfgMu.Lock()
	if mergeOverlayPort {
		overlayPortMergePending = false
	}
	cfgMu.Unlock()
	return nil
}

func applyPluginConfig(c pluginConfig) {
	cfgMu.Lock()
	previous := cfg
	cfg = c
	overlayPortMergePending = onlyOverlayPortChanged(previous, c)
	cfgMu.Unlock()

	unlock, _ := ParseVK(c.UnlockKey)
	emergency, _ := ParseVK(c.EmergencyKey)
	vkUnlock.Store(unlock)
	vkEmergency.Store(emergency)
	hookFullscreen.Store(captureInputForMode(c.Mode))
	hookWindowCaptureAllowed.Store(c.Mode == "window" && strings.TrimSpace(c.TargetTitle) != "")
	hookEpoch.Add(1)
}

func onlyOverlayPortChanged(previous, next pluginConfig) bool {
	return previous.OverlayPort != next.OverlayPort &&
		previous.Mode == next.Mode &&
		previous.UnlockKey == next.UnlockKey &&
		previous.EmergencyKey == next.EmergencyKey &&
		previous.OverlayToken == next.OverlayToken &&
		previous.TargetTitle == next.TargetTitle
}

func recoverOverlayToken(raw []byte) string {
	var values map[string]json.RawMessage
	if err := json.Unmarshal(raw, &values); err == nil {
		if rawToken, ok := values["overlayToken"]; ok {
			var token string
			if json.Unmarshal(rawToken, &token) == nil &&
				strings.TrimSpace(token) != "" && token != "srelm-chain" {
				return token
			}
		}
	}

	// A truncated JSON object cannot be decoded normally. Recover a clearly
	// present token fragment so the OBS browser-source URL remains stable when
	// possible. If the fragment is absent or invalid, the caller generates a
	// fresh token as before.
	match := overlayTokenFragmentRegexp.FindSubmatch(raw)
	if len(match) != 2 {
		return ""
	}
	quoted := append([]byte{'"'}, match[1]...)
	quoted = append(quoted, '"')
	var token string
	if json.Unmarshal(quoted, &token) != nil ||
		strings.TrimSpace(token) == "" || token == "srelm-chain" {
		return ""
	}
	return token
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
	var corrupt []byte
	var rawParsed pluginConfig
	var rawDecoded bool
	if b, rerr := os.ReadFile(path); rerr == nil {
		corrupt = b
		if json.Unmarshal(b, &rawParsed) == nil {
			rawDecoded = true
		}
		backup := fmt.Sprintf("%s.corrupt-%d.bak", path, time.Now().UnixNano())
		if renErr := os.Rename(path, backup); renErr != nil {
			_ = os.WriteFile(backup, b, 0600)
		}
	}
	fresh := sanitizeFallbackConfig(rawParsed, rawDecoded, corrupt)
	applyPluginConfig(fresh)
	_ = savePluginConfig(path, fresh)
	return fresh, true, err
}

func sanitizeFallbackConfig(raw pluginConfig, decoded bool, corrupt []byte) pluginConfig {
	fresh := defaultPluginConfig()
	if decoded {
		switch raw.Mode {
		case "fullscreen", "window", "browser":
			fresh.Mode = raw.Mode
		}
		fresh.TargetTitle = raw.TargetTitle
		if port, err := strconv.Atoi(raw.OverlayPort); err == nil && port >= 1024 && port <= 65535 {
			fresh.OverlayPort = raw.OverlayPort
		}
		if uk, err := ParseVK(raw.UnlockKey); err == nil {
			if ek, err2 := ParseVK(fresh.EmergencyKey); err2 != nil || uk != ek {
				fresh.UnlockKey = raw.UnlockKey
			}
		}
		if ek, err := ParseVK(raw.EmergencyKey); err == nil {
			if uk, err2 := ParseVK(fresh.UnlockKey); err2 != nil || uk != ek {
				fresh.EmergencyKey = raw.EmergencyKey
			}
		}
	}
	if decoded && strings.TrimSpace(raw.OverlayToken) != "" && raw.OverlayToken != "srelm-chain" {
		fresh.OverlayToken = raw.OverlayToken
	} else if len(corrupt) != 0 {
		if token := recoverOverlayToken(corrupt); token != "" {
			fresh.OverlayToken = token
		}
	}
	return fresh
}

func syncHooks() {
	_, locked, hidden, revision := st.SnapshotWithRevision()
	mode := configSnapshot().Mode
	activeLock := !hookEmergencyPending.Load() && hooksActiveForRound(locked, hidden)
	hooksOn.Store(activeLock)
	hookFullscreen.Store(captureInputForMode(mode))
	updateUIPIBlockState(activeLock, mode)
	if overlayWakeRevision.Swap(revision) != revision {
		wakeOverlay()
	}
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
		scheduleRuntimeStateSave()
		syncHooks()
		wakeOverlay()
	}
	hookPanic = func() {
		st.Emergency()
		scheduleRuntimeStateSave()
		hooksOn.Store(false)
		wakeOverlay()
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
	return fsutil.WriteFileAtomic(pluginDataPath("status.json"), b, 0600)
}
