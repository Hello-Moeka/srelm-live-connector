package config

import (
	"encoding/json"
	"os"
	"path/filepath"

	"lockchain-base/internal/fsutil"
)

type Config struct {
	PluginsDir string          `json:"pluginsDir"`
	Enabled    map[string]bool `json:"enabled"`
	Live       LiveConfig      `json:"live"`
}

type LiveConfig struct {
	Enabled bool   `json:"enabled"`
	Room    string `json:"room"`
}

func Default(dir string) Config {
	return Config{
		PluginsDir: filepath.Join(dir, "plugins"),
		Enabled:    map[string]bool{},
		Live:       LiveConfig{},
	}
}

func Load(path string) (Config, error) {
	var c Config
	b, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, err
	}
	if c.PluginsDir == "" {
		c.PluginsDir = "plugins"
	}
	if c.Enabled == nil {
		c.Enabled = map[string]bool{}
	}
	return c, nil
}

func Save(path string, c Config) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(path, b, 0644)
}
