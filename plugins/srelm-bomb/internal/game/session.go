package game

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"srelm-bomb/internal/fsutil"
)

const (
	SessionFileName      = "session.json"
	SessionSchemaVersion = 1
	maxSessionSeenIDs    = 512
)

// SessionSnapshot captures the single-player game progress independently from settings.json.
type SessionSnapshot struct {
	SchemaVersion      int            `json:"schemaVersion"`
	Phase              string         `json:"phase"`
	Round              int            `json:"round"`
	Rows               int            `json:"rows"`
	Cols               int            `json:"cols"`
	Cells              []Cell         `json:"cells"`
	ActiveBombs        []int          `json:"activeBombs"`
	Players            []Player       `json:"players"`
	CurrentTurnIndex   int            `json:"currentTurnIndex"`
	History            []HistoryEntry `json:"history,omitempty"`
	LastExplodedPlayer string         `json:"lastExplodedPlayer,omitempty"`
	DiagToggle         int            `json:"diagToggle,omitempty"`
	SeenEventIDs       []string       `json:"seenEventIds,omitempty"`
	UpdatedAt          int64          `json:"updatedAt"`
}

func validateSessionBytes(raw []byte) error {
	if len(bytes.TrimSpace(raw)) == 0 {
		return fmt.Errorf("empty session file")
	}
	var s SessionSnapshot
	if err := json.Unmarshal(raw, &s); err != nil {
		return err
	}
	if s.SchemaVersion != SessionSchemaVersion {
		return fmt.Errorf("unsupported session schemaVersion %d", s.SchemaVersion)
	}
	switch s.Phase {
	case PhaseIdle, PhaseSignup, PhasePlaying, PhaseExploded:
	default:
		return fmt.Errorf("invalid phase %q", s.Phase)
	}
	return nil
}

// LoadSession reads session.json with BOM stripping and .prev.bak recovery.
// Returns (nil, false, "", nil) when no session file exists yet.
func LoadSession(dir string) (sess *SessionSnapshot, recoveredFromPrev bool, corruptBackup string, err error) {
	if strings.TrimSpace(dir) == "" {
		return nil, false, "", nil
	}
	target := filepath.Join(dir, SessionFileName)
	raw, recovered, bak, rerr := fsutil.ReadFileWithRecovery(target, validateSessionBytes)
	if rerr != nil {
		if os.IsNotExist(rerr) {
			return nil, false, "", nil
		}
		return nil, false, bak, rerr
	}
	var s SessionSnapshot
	if uerr := json.Unmarshal(raw, &s); uerr != nil {
		return nil, false, bak, uerr
	}
	return &s, recovered, bak, nil
}

// SaveSession atomically writes session.json while preserving the previous valid copy as .prev.bak.
func SaveSession(dir string, s SessionSnapshot) error {
	if strings.TrimSpace(dir) == "" {
		return nil
	}
	s.SchemaVersion = SessionSchemaVersion
	if len(s.SeenEventIDs) > maxSessionSeenIDs {
		s.SeenEventIDs = append([]string(nil), s.SeenEventIDs[len(s.SeenEventIDs)-maxSessionSeenIDs:]...)
	}
	if s.UpdatedAt <= 0 {
		s.UpdatedAt = time.Now().UnixMilli()
	}
	encoded, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("game: encode %s: %w", SessionFileName, err)
	}
	encoded = append(encoded, '\n')
	return fsutil.WriteFileAtomicWithBackup(filepath.Join(dir, SessionFileName), encoded)
}

func (s SessionSnapshot) Summary() string {
	remaining := 0
	for _, c := range s.Cells {
		if !c.Eliminated {
			remaining++
		}
	}
	return fmt.Sprintf("阶段=%s，第 %d 局，剩余 %d 格，玩家 %d 位", PhaseDisplayName(s.Phase), s.Round, remaining, len(s.Players))
}
