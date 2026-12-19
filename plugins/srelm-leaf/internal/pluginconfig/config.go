package pluginconfig

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	FileName           = "config.json"
	DefaultBrowserPort = 17882
	MinBrowserPort     = 1024
	MaxBrowserPort     = 65535
)

type Config struct {
	BrowserPort  int
	BrowserToken string
}

func Default() Config {
	return Config{BrowserPort: DefaultBrowserPort}
}

func NewRandomBrowserToken() string {
	var raw [24]byte
	if _, err := rand.Read(raw[:]); err == nil {
		return base64.RawURLEncoding.EncodeToString(raw[:])
	}
	return fmt.Sprintf("srelm-%d", time.Now().UnixNano())
}

func isValidBrowserToken(tok string) bool {
	if len(tok) < 16 {
		return false
	}
	for _, r := range tok {
		if unicode.IsSpace(r) {
			return false
		}
	}
	return true
}

func quarantineCorruptConfig(path string) string {
	backup := fmt.Sprintf("%s.corrupt-%d.bak", path, time.Now().UnixNano())
	if err := os.Rename(path, backup); err == nil {
		return backup
	}
	return ""
}

func Load(dir string) (Config, error) {
	cfg := Default()
	if strings.TrimSpace(dir) == "" {
		return cfg, nil
	}
	target := filepath.Join(dir, FileName)
	raw, err := os.ReadFile(target)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("pluginconfig: read %s: %w", FileName, err)
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	var values map[string]json.RawMessage
	if err := json.Unmarshal(raw, &values); err != nil {
		if bak := quarantineCorruptConfig(target); bak != "" {
			return cfg, fmt.Errorf("pluginconfig: decode %s (backed up to %s): %w", FileName, filepath.Base(bak), err)
		}
		return cfg, fmt.Errorf("pluginconfig: decode %s: %w", FileName, err)
	}
	if portRaw, ok := values["browserPort"]; ok && len(bytes.TrimSpace(portRaw)) > 0 && !bytes.Equal(bytes.TrimSpace(portRaw), []byte("null")) {
		port, err := decodePort(portRaw)
		if err != nil {
			return cfg, err
		}
		cfg.BrowserPort = port
	}

	if tokRaw, ok := values["browserToken"]; ok && len(bytes.TrimSpace(tokRaw)) > 0 && !bytes.Equal(bytes.TrimSpace(tokRaw), []byte("null")) {
		var tok string
		if err := json.Unmarshal(tokRaw, &tok); err == nil {
			tok = strings.TrimSpace(tok)
			if isValidBrowserToken(tok) {
				cfg.BrowserToken = tok
			}
		}
	}
	return cfg, nil
}

// EnsureBrowserToken loads an existing persistent browserToken from config.json,
// or generates a high-entropy random token and persists it atomically while preserving other fields.
func EnsureBrowserToken(dir string) (string, error) {
	if strings.TrimSpace(dir) == "" {
		return NewRandomBrowserToken(), nil
	}
	target := filepath.Join(dir, FileName)
	values := make(map[string]any)
	raw, err := os.ReadFile(target)
	if err != nil {
		if !os.IsNotExist(err) {
			return NewRandomBrowserToken(), fmt.Errorf("pluginconfig: read %s: %w", FileName, err)
		}
	} else {
		trimmed := bytes.TrimSpace(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}))
		if len(trimmed) > 0 {
			if err := json.Unmarshal(trimmed, &values); err != nil {
				bak := quarantineCorruptConfig(target)
				values = make(map[string]any)
				if bak != "" {
					// 已隔离损坏文件，后续可安全写入新 Token 恢复。
					_ = bak
				} else {
					return NewRandomBrowserToken(), fmt.Errorf("pluginconfig: decode %s before save token: %w", FileName, err)
				}
			}
			if values == nil {
				values = make(map[string]any)
			}
		}
	}

	if rawTok, ok := values["browserToken"].(string); ok {
		tok := strings.TrimSpace(rawTok)
		if isValidBrowserToken(tok) {
			return tok, nil
		}
	}

	tok := NewRandomBrowserToken()
	values["browserToken"] = tok
	if err := saveConfigValuesAtomic(dir, values); err != nil {
		return tok, err
	}
	return tok, nil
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
// unrelated fields. Corrupt config files are quarantined as .corrupt-*.bak before healing.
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
				if bak := quarantineCorruptConfig(target); bak == "" {
					return fmt.Errorf("pluginconfig: decode %s before save: %w", FileName, err)
				}
				values = make(map[string]any)
			}
			if values == nil {
				values = make(map[string]any)
			}
		}
	}

	values["browserPort"] = strconv.Itoa(validPort)
	return saveConfigValuesAtomic(dir, values)
}

// SaveBrowserToken persists the active browserToken into config.json atomically
// while preserving unrelated fields (used by reload-config after corrupt-file recovery).
func SaveBrowserToken(dir, token string) error {
	trimmedTok := strings.TrimSpace(token)
	if !isValidBrowserToken(trimmedTok) {
		return fmt.Errorf("pluginconfig: invalid browserToken")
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
				if bak := quarantineCorruptConfig(target); bak == "" {
					return fmt.Errorf("pluginconfig: decode %s before save token: %w", FileName, err)
				}
				values = make(map[string]any)
			}
			if values == nil {
				values = make(map[string]any)
			}
		}
	}
	values["browserToken"] = trimmedTok
	return saveConfigValuesAtomic(dir, values)
}

func saveConfigValuesAtomic(dir string, values map[string]any) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("pluginconfig: create dir: %w", err)
	}
	target := filepath.Join(dir, FileName)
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
