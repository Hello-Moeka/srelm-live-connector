package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigureRuntimeStateRecoversFromPrevBackup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "runtime-state.json")

	// Save count=12, then count=34 so .prev.bak holds count=12.
	runtimeStore.configure(path)
	st.SetCount(12)
	runtimeStore.schedule()
	if err := runtimeStore.flush(false); err != nil {
		t.Fatal(err)
	}
	st.SetCount(34)
	runtimeStore.schedule()
	if err := runtimeStore.flush(false); err != nil {
		t.Fatal(err)
	}

	// Corrupt primary file -> should recover count=12 from .prev.bak and keep it hidden/unlocked.
	if err := os.WriteFile(path, []byte(`{broken`), 0600); err != nil {
		t.Fatal(err)
	}
	count, err := configureRuntimeState(path)
	if err != nil {
		t.Fatalf("expected recovery from .prev.bak, got err=%v", err)
	}
	if count != 12 {
		t.Fatalf("recovered count = %d, want 12", count)
	}
	gotCount, locked, hidden := st.Snapshot()
	if gotCount != 12 || locked || !hidden {
		t.Fatalf("unexpected restored state: count=%d locked=%v hidden=%v", gotCount, locked, hidden)
	}
}
