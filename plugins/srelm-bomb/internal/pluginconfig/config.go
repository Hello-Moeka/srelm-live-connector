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

	"srelm-bomb/internal/fsutil"
)

const (
	FileName            = "config.json"
	DefaultBrowserPort  = 17884
	MinBrowserPort      = 1024
	MaxBrowserPort      = 65535
	DefaultHostName     = "主播"
	DefaultJoinKeywords = "加入,参加,1"
	DefaultServerURL    = "wss://bomb.app.srelm.cn/ws"
)

type Config struct {
	BrowserPort  int
	BrowserToken string
	HostName     string
	JoinKeywords string
	ServerURL    string
}

func Default() Config {
	return Config{
		BrowserPort:  DefaultBrowserPort,
		HostName:     DefaultHostName,
		JoinKeywords: DefaultJoinKeywords,
		ServerURL:    DefaultServerURL,
	}
}

func NewRandomBrowserToken() string {
	var raw [24]byte
	if _, err := rand.Read(raw[:]); err == nil {
		return base64.RawURLEncoding.EncodeToString(raw[:])
	}
	return fmt.Sprintf("srelm-bomb-%d", time.Now().UnixNano())
}

func IsValidBrowserToken(tok string) bool {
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
		if bak := fsutil.QuarantineCorrupt(target); bak != "" {
			return cfg, fmt.Errorf("pluginconfig: decode %s (backed up to %s): %w", FileName, filepath.Base(bak), err)
		}
		return cfg, fmt.Errorf("pluginconfig: decode %s: %w", FileName, err)
	}

	var firstErr error
	if portRaw, ok := values["browserPort"]; ok && len(bytes.TrimSpace(portRaw)) > 0 && !bytes.Equal(bytes.TrimSpace(portRaw), []byte("null")) {
		port, err := decodePort(portRaw)
		if err != nil {
			firstErr = err
		} else {
			cfg.BrowserPort = port
		}
	}
	if tokRaw, ok := values["browserToken"]; ok {
		var tok string
		if json.Unmarshal(tokRaw, &tok) == nil {
			tok = strings.TrimSpace(tok)
			if IsValidBrowserToken(tok) {
				cfg.BrowserToken = tok
			}
		}
	}
	if nameRaw, ok := values["hostName"]; ok {
		var s string
		if json.Unmarshal(nameRaw, &s) == nil {
			if s = strings.TrimSpace(s); s != "" {
				cfg.HostName = truncateRunes(s, 24)
			}
		}
	}
	if kwRaw, ok := values["joinKeywords"]; ok {
		var s string
		if json.Unmarshal(kwRaw, &s) == nil {
			if s = strings.TrimSpace(s); s != "" {
				cfg.JoinKeywords = truncateRunes(s, 120)
			}
		}
	}
	if srvRaw, ok := values["serverUrl"]; ok {
		var s string
		if json.Unmarshal(srvRaw, &s) == nil {
			if s = strings.TrimSpace(s); s != "" {
				cfg.ServerURL = truncateRunes(s, 256)
			}
		}
	}
	return cfg, firstErr
}

// ParseKeywords splits comma/Chinese-comma/newline separated keywords into a deduplicated slice.
func ParseKeywords(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '，' || r == ';' || r == '；' || r == '\n' || r == '\r'
	})
	seen := make(map[string]struct{}, len(parts))
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		k := strings.TrimSpace(p)
		if k == "" {
			continue
		}
		lower := strings.ToLower(k)
		if _, dup := seen[lower]; dup {
			continue
		}
		seen[lower] = struct{}{}
		out = append(out, k)
	}
	if len(out) == 0 {
		return []string{"加入", "参加", "1"}
	}
	return out
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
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

func updateConfigValues(dir string, mutate func(values map[string]any) error) error {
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
				if bak := fsutil.QuarantineCorrupt(target); bak == "" {
					return fmt.Errorf("pluginconfig: decode %s before save: %w", FileName, err)
				}
				values = make(map[string]any)
			}
			if values == nil {
				values = make(map[string]any)
			}
		}
	}
	if err := mutate(values); err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(values, "", "  ")
	if err != nil {
		return fmt.Errorf("pluginconfig: encode %s: %w", FileName, err)
	}
	encoded = append(encoded, '\n')
	return fsutil.WriteFileAtomic(target, encoded)
}

// EnsureBrowserToken loads an existing persistent browserToken from config.json,
// or generates a high-entropy random token and persists it atomically while preserving other fields.
func EnsureBrowserToken(dir string) (string, error) {
	if strings.TrimSpace(dir) == "" {
		return NewRandomBrowserToken(), nil
	}
	var resolved string
	err := updateConfigValues(dir, func(values map[string]any) error {
		if rawTok, ok := values["browserToken"].(string); ok {
			tok := strings.TrimSpace(rawTok)
			if IsValidBrowserToken(tok) {
				resolved = tok
				return nil
			}
		}
		resolved = NewRandomBrowserToken()
		values["browserToken"] = resolved
		return nil
	})
	if resolved == "" {
		resolved = NewRandomBrowserToken()
	}
	return resolved, err
}

func SaveBrowserPort(dir string, port int) error {
	validPort, err := ValidatePort(port)
	if err != nil {
		return err
	}
	return updateConfigValues(dir, func(values map[string]any) error {
		values["browserPort"] = strconv.Itoa(validPort)
		return nil
	})
}

func SaveBrowserToken(dir, token string) error {
	trimmedTok := strings.TrimSpace(token)
	if !IsValidBrowserToken(trimmedTok) {
		return fmt.Errorf("pluginconfig: invalid browserToken")
	}
	return updateConfigValues(dir, func(values map[string]any) error {
		values["browserToken"] = trimmedTok
		return nil
	})
}

func SaveFields(dir string, patch map[string]any) error {
	if len(patch) == 0 {
		return nil
	}
	return updateConfigValues(dir, func(values map[string]any) error {
		for k, v := range patch {
			values[k] = v
		}
		return nil
	})
}
