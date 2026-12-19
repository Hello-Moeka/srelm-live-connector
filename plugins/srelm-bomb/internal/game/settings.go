package game

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"srelm-bomb/internal/fsutil"
)

const SettingsFileName = "settings.json"

func LoadSettings(dir string) (Settings, error) {
	def := DefaultSettings()
	if strings.TrimSpace(dir) == "" {
		return def, nil
	}
	target := filepath.Join(dir, SettingsFileName)
	raw, err := os.ReadFile(target)
	if err != nil {
		if os.IsNotExist(err) {
			return def, nil
		}
		return def, fmt.Errorf("game: read %s: %w", SettingsFileName, err)
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	var s Settings
	// Start from defaults so missing fields in older settings.json inherit cleanly.
	s = def
	if err := json.Unmarshal(raw, &s); err != nil {
		if bak := fsutil.QuarantineCorrupt(target); bak != "" {
			return def, fmt.Errorf("game: decode %s (backed up to %s): %w", SettingsFileName, filepath.Base(bak), err)
		}
		return def, fmt.Errorf("game: decode %s: %w", SettingsFileName, err)
	}
	return SanitizeSettings(s), nil
}

func SaveSettings(dir string, s Settings) error {
	if strings.TrimSpace(dir) == "" {
		return nil
	}
	clean := SanitizeSettings(s)
	encoded, err := json.MarshalIndent(clean, "", "  ")
	if err != nil {
		return fmt.Errorf("game: encode %s: %w", SettingsFileName, err)
	}
	encoded = append(encoded, '\n')
	return fsutil.WriteFileAtomic(filepath.Join(dir, SettingsFileName), encoded)
}
