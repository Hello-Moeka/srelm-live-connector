package pluginconfig

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	FileName           = "config.json"
	DefaultBrowserPort = 17882
	MinBrowserPort     = 1024
	MaxBrowserPort     = 65535
)

type Config struct {
	BrowserPort int
}

func Default() Config {
	return Config{BrowserPort: DefaultBrowserPort}
}

func Load(dir string) (Config, error) {
	cfg := Default()
	if strings.TrimSpace(dir) == "" {
		return cfg, nil
	}
	raw, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("pluginconfig: read %s: %w", FileName, err)
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	var values map[string]json.RawMessage
	if err := json.Unmarshal(raw, &values); err != nil {
		return cfg, fmt.Errorf("pluginconfig: decode %s: %w", FileName, err)
	}
	portRaw, ok := values["browserPort"]
	if !ok || len(bytes.TrimSpace(portRaw)) == 0 || bytes.Equal(bytes.TrimSpace(portRaw), []byte("null")) {
		return cfg, nil
	}

	port, err := decodePort(portRaw)
	if err != nil {
		return cfg, err
	}
	cfg.BrowserPort = port
	return cfg, nil
}

func decodePort(raw json.RawMessage) (int, error) {
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		port, convErr := strconv.Atoi(strings.TrimSpace(text))
		if convErr != nil {
			return 0, fmt.Errorf("pluginconfig: browserPort must be an integer")
		}
		return ValidatePort(port)
	}

	var number json.Number
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&number); err != nil {
		return 0, fmt.Errorf("pluginconfig: browserPort must be a string or integer")
	}
	port, err := strconv.Atoi(number.String())
	if err != nil {
		return 0, fmt.Errorf("pluginconfig: browserPort must be an integer")
	}
	return ValidatePort(port)
}

func ValidatePort(port int) (int, error) {
	if port < MinBrowserPort || port > MaxBrowserPort {
		return 0, fmt.Errorf("pluginconfig: browserPort %d outside %d-%d", port, MinBrowserPort, MaxBrowserPort)
	}
	return port, nil
}
