package game

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSessionSaveRestoreAndPrevBackupRecovery(t *testing.T) {
	dir := t.TempDir()
	eng := NewEngine(DefaultSettings())
	eng.SetRNG(42)
	eng.StartSignup()
	eng.AddManualPlayer("观众甲")
	eng.AddManualPlayer("观众乙")
	snap, err := eng.StartGame()
	if err != nil {
		t.Fatal(err)
	}
	if snap.Phase != PhasePlaying || len(snap.Players) != 3 {
		t.Fatalf("unexpected game start snap: phase=%s players=%d", snap.Phase, len(snap.Players))
	}

	first := eng.ExportSession()
	first.SeenEventIDs = []string{"ev-1"}
	if err := SaveSession(dir, first); err != nil {
		t.Fatal(err)
	}
	// Make a second mutation so .prev.bak holds the previous valid snapshot.
	eng.SkipTurn()
	second := eng.ExportSession()
	second.SeenEventIDs = []string{"ev-1", "ev-2"}
	if err := SaveSession(dir, second); err != nil {
		t.Fatal(err)
	}

	// Clean reload preserves phase, bombs, players, and turn index.
	loaded, recovered, _, err := LoadSession(dir)
	if err != nil || recovered || loaded == nil {
		t.Fatalf("clean load failed: loaded=%v recovered=%v err=%v", loaded, recovered, err)
	}
	eng2 := NewEngine(DefaultSettings())
	if err := eng2.RestoreSession(*loaded); err != nil {
		t.Fatalf("RestoreSession failed: %v", err)
	}
	s2 := eng2.ExportSession()
	if s2.Phase != PhasePlaying || s2.CurrentTurnIndex != second.CurrentTurnIndex || len(s2.ActiveBombs) != len(second.ActiveBombs) {
		t.Fatalf("restored mismatch: got=%+v want=%+v", s2, second)
	}

	// Corrupt primary file -> should recover from .prev.bak and write back cleanly.
	if err := os.WriteFile(filepath.Join(dir, SessionFileName), []byte(`{corrupt`), 0o600); err != nil {
		t.Fatal(err)
	}
	rec, recovered, _, err := LoadSession(dir)
	if err != nil || !recovered || rec == nil {
		t.Fatalf("expected recovery from .prev.bak: rec=%v recovered=%v err=%v", rec, recovered, err)
	}
	if rec.CurrentTurnIndex != first.CurrentTurnIndex || len(rec.SeenEventIDs) != 1 {
		t.Fatalf("recovered wrong snapshot: %+v", rec)
	}
}
