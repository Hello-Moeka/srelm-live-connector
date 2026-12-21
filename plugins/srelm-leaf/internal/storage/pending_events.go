package storage

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	PendingEventsFileName = "pending-events.json"
	MaxPendingEvents      = 256
	PendingEventsTTL      = 24 * time.Hour
)

type PendingEventRecord struct {
	ID      string          `json:"id"`
	TS      time.Time       `json:"ts"`
	Payload json.RawMessage `json:"payload"`
}

type pendingEventsDoc struct {
	SchemaVersion int                  `json:"schemaVersion"`
	Events        []PendingEventRecord `json:"events"`
	UpdatedAt     string               `json:"updatedAt"`
}

// LoadPendingEvents reads non-expired offline leaf events from pending-events.json.
// If the primary file is corrupted, it isolates the file as .corrupt-*.bak and falls back to .prev.bak.
func (s *Store) LoadPendingEvents(now time.Time) ([]PendingEventRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	path := filepath.Join(s.dir, PendingEventsFileName)
	events, err := readPendingEventsFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		backup := fmt.Sprintf("%s.corrupt-%d.bak", path, time.Now().UnixNano())
		_ = renameWithRetry(path, backup)
		prevRaw, prevErr := os.ReadFile(path + ".prev.bak")
		if prevErr != nil {
			return nil, err
		}
		prevEvents, prevErr := readPendingEventsFile(path + ".prev.bak")
		if prevErr != nil {
			return nil, err
		}
		_ = writeFileAtomic(path, bytes.TrimPrefix(prevRaw, []byte{0xEF, 0xBB, 0xBF}), 0o600)
		events = prevEvents
	}
	return prunePendingEvents(events, now), nil
}

// SavePendingEvents persists the pending offline leaf event queue atomically with .prev.bak backup.
func (s *Store) SavePendingEvents(events []PendingEventRecord, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	pruned := prunePendingEvents(events, now)
	doc := pendingEventsDoc{
		SchemaVersion: 1,
		Events:        pruned,
		UpdatedAt:     now.UTC().Format(time.RFC3339),
	}
	encoded, err := json.Marshal(doc)
	if err != nil {
		return fmt.Errorf("storage: encode pending events: %w", err)
	}
	path := filepath.Join(s.dir, PendingEventsFileName)
	return writeFileAtomicWithBackup(path, encoded, 0o600)
}

// ClearPendingEvents removes pending-events.json and its .prev.bak backup.
func (s *Store) ClearPendingEvents() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.clearPendingEventsLocked()
}

func (s *Store) clearPendingEventsLocked() error {
	path := filepath.Join(s.dir, PendingEventsFileName)
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("storage: remove pending events: %w", err)
	}
	if err := os.Remove(path + ".prev.bak"); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("storage: remove pending events backup: %w", err)
	}
	return nil
}

func readPendingEventsFile(path string) ([]PendingEventRecord, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, nil
	}
	var doc pendingEventsDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	if doc.SchemaVersion != 0 && doc.SchemaVersion != 1 {
		return nil, fmt.Errorf("storage: unsupported pending events schema %d", doc.SchemaVersion)
	}
	return doc.Events, nil
}

func prunePendingEvents(events []PendingEventRecord, now time.Time) []PendingEventRecord {
	if len(events) == 0 {
		return []PendingEventRecord{}
	}
	cutoff := now.Add(-PendingEventsTTL)
	out := make([]PendingEventRecord, 0, len(events))
	for _, ev := range events {
		if ev.ID == "" || len(ev.Payload) == 0 {
			continue
		}
		if !ev.TS.IsZero() && ev.TS.Before(cutoff) {
			continue
		}
		out = append(out, ev)
	}
	if len(out) > MaxPendingEvents {
		out = append([]PendingEventRecord(nil), out[len(out)-MaxPendingEvents:]...)
	}
	return out
}
