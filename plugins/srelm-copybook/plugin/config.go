package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	defaultBrowserPort = 17892
	minBrowserPort     = 1024
	maxBrowserPort     = 65535
)

type PluginConfig struct {
	BrowserPort    int            `json:"-"`
	AutoOpenWindow bool           `json:"-"`
	Raw            map[string]any `json:"-"`
}

func defaultPluginConfig() PluginConfig {
	return PluginConfig{
		BrowserPort:    defaultBrowserPort,
		AutoOpenWindow: true,
		Raw: map[string]any{
			"browserPort":    strconv.Itoa(defaultBrowserPort),
			"autoOpenWindow": true,
		},
	}
}

func loadPluginConfig(dataDir string) (PluginConfig, []string) {
	cfg := defaultPluginConfig()
	if strings.TrimSpace(dataDir) == "" {
		return cfg, nil
	}
	path := filepath.Join(dataDir, "config.json")
	rawBytes, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, []string{fmt.Sprintf("读取 config.json 失败，使用默认配置: %v", err)}
	}
	rawBytes = trimUTF8BOM(rawBytes)
	trimmed := strings.TrimSpace(string(rawBytes))
	if trimmed == "" {
		return cfg, nil
	}

	var raw map[string]any
	if err := json.Unmarshal(rawBytes, &raw); err != nil || raw == nil {
		var warnings []string
		if bak, berr := backupCorruptFile(path); berr == nil && bak != "" {
			warnings = append(warnings, fmt.Sprintf("config.json 已损坏，已备份至 %s 并回退默认配置: %v", filepath.Base(bak), err))
		} else {
			warnings = append(warnings, fmt.Sprintf("config.json 解析失败，回退默认配置: %v", err))
		}
		return cfg, warnings
	}

	cfg.Raw = raw
	if portVal, ok := parsePortAny(raw["browserPort"]); ok {
		cfg.BrowserPort = portVal
	}
	if autoVal, ok := parseBoolAny(raw["autoOpenWindow"]); ok {
		cfg.AutoOpenWindow = autoVal
	}
	return cfg, nil
}

func persistBrowserPortConfig(dataDir string, actualPort int) error {
	if strings.TrimSpace(dataDir) == "" {
		return nil
	}
	if actualPort < minBrowserPort || actualPort > maxBrowserPort {
		return fmt.Errorf("invalid browser port %d", actualPort)
	}
	path := filepath.Join(dataDir, "config.json")
	raw := make(map[string]any)
	if existing, err := os.ReadFile(path); err == nil {
		existing = trimUTF8BOM(existing)
		if len(strings.TrimSpace(string(existing))) > 0 {
			if err := json.Unmarshal(existing, &raw); err != nil || raw == nil {
				_, _ = backupCorruptFile(path)
				raw = make(map[string]any)
			}
		}
	}
	raw["browserPort"] = strconv.Itoa(actualPort)
	if _, ok := raw["autoOpenWindow"]; !ok {
		raw["autoOpenWindow"] = true
	}
	encoded, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, append(encoded, '\n'), 0o644)
}

func parsePortAny(v any) (int, bool) {
	switch val := v.(type) {
	case string:
		p, err := strconv.Atoi(strings.TrimSpace(val))
		if err == nil && p >= minBrowserPort && p <= maxBrowserPort {
			return p, true
		}
	case float64:
		p := int(val)
		if p >= minBrowserPort && p <= maxBrowserPort {
			return p, true
		}
	case int:
		if val >= minBrowserPort && val <= maxBrowserPort {
			return val, true
		}
	}
	return 0, false
}

func parseBoolAny(v any) (bool, bool) {
	switch val := v.(type) {
	case bool:
		return val, true
	case string:
		b, err := strconv.ParseBool(strings.TrimSpace(val))
		if err == nil {
			return b, true
		}
	}
	return false, false
}
