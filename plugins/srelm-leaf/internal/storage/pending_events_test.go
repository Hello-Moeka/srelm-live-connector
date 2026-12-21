package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStoreStatePrevBackupRecovery(t *testing.T) {
	dir := t.TempDir()
	store, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.PatchState(StatePatch{
		Save: RawPatchField{Set: true, Raw: json.RawMessage(`{"version":3,"gold":"10"}`)},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.PatchState(StatePatch{
		Save: RawPatchField{Set: true, Raw: json.RawMessage(`{"version":3,"gold":"25"}`)},
	}); err != nil {
		t.Fatal(err)
	}
	// Corrupt primary file; store should quarantine it and recover gold=10 from .prev.bak
	statePath := filepath.Join(dir, StateFileName)
	if err := os.WriteFile(statePath, []byte(`{broken`), 0o600); err != nil {
		t.Fatal(err)
	}
	store2, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	doc, hasState, err := store2.LoadState()
	if err != nil {
		t.Fatalf("expected recovery from .prev.bak, got err=%v", err)
	}
	if !hasState || string(doc.Save) != `{"version":3,"gold":"10"}` {
		t.Fatalf("recovered doc = %+v (hasState=%v)", doc, hasState)
	}
}

func TestPendingEventsPersistenceAndTTL(t *testing.T) {
	dir := t.TempDir()
	store, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	recs := []PendingEventRecord{
		{ID: "old-1", TS: now.Add(-25 * time.Hour), Payload: json.RawMessage(`{"id":"old-1","kind":"gift","price":1}`)},
		{ID: "fresh-1", TS: now.Add(-5 * time.Minute), Payload: json.RawMessage(`{"id":"fresh-1","kind":"gift","price":10}`)},
	}
	if err := store.SavePendingEvents(recs, now); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.LoadPendingEvents(now)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded) != 1 || loaded[0].ID != "fresh-1" {
		t.Fatalf("loaded pending events = %+v, want only fresh-1", loaded)
	}
}
