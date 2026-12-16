package pluginconfig

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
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

// SaveBrowserPort updates browserPort in config.json atomically while preserving
// unrelated fields. Corrupt config files return an error rather than being overwritten.
func SaveBrowserPort(dir string, port int) error {
	validPort, err := ValidatePort(port)
	if err != nil {
		return err
	}
	if strings.TrimSpace(dir) == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("pluginconfig: create dir: %w", err)
	}

	target := filepath.Join(dir, FileName)
	values := make(map[string]any)
	raw, err := os.ReadFile(target)
	if err != nil {
		if !os.IsNotExist(err) {
			return fmt.Errorf("pluginconfig: read %s: %w", FileName, err)
		}
	} else {
		trimmed := bytes.TrimSpace(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}))
		if len(trimmed) > 0 {
			if err := json.Unmarshal(trimmed, &values); err != nil {
				return fmt.Errorf("pluginconfig: decode %s before save: %w", FileName, err)
			}
			if values == nil {
				return fmt.Errorf("pluginconfig: decode %s before save: expected object", FileName)
			}
		}
	}

	values["browserPort"] = strconv.Itoa(validPort)
	encoded, err := json.MarshalIndent(values, "", "  ")
	if err != nil {
		return fmt.Errorf("pluginconfig: encode %s: %w", FileName, err)
	}
	encoded = append(encoded, '\n')

	tmp, err := os.CreateTemp(dir, "."+FileName+".tmp-*")
	if err != nil {
		return fmt.Errorf("pluginconfig: temp %s: %w", FileName, err)
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}
	if err := tmp.Chmod(0o600); err != nil {
		cleanup()
		return err
	}
	if _, err := tmp.Write(encoded); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	var renameErr error
	for attempt := 0; attempt < 5; attempt++ {
		renameErr = os.Rename(tmpPath, target)
		if renameErr == nil {
			return nil
		}
		if attempt < 4 {
			time.Sleep(15 * time.Millisecond)
		}
	}
	_ = os.Remove(tmpPath)
	return fmt.Errorf("pluginconfig: replace %s: %w", FileName, renameErr)
}
