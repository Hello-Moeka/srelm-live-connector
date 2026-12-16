package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func runtimeStateTestDir(t *testing.T) string {
	t.Helper()
	return t.TempDir()
}

func TestRuntimeStateStoreCoalescesAndFlushesOnClose(t *testing.T) {
	st.EndRound()
	t.Cleanup(func() { st.EndRound() })
	st.SetCount(3)

	path := filepath.Join(runtimeStateTestDir(t), "runtime-state.json")
	store := &runtimeStateStore{path: path, debounce: 200 * time.Millisecond}
	store.schedule()
	time.Sleep(20 * time.Millisecond)
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("runtime state must wait for the debounce, stat error = %v", err)
	}

	st.SetCount(9)
	store.schedule()
	if err := store.flushAndClose(); err != nil {
		t.Fatalf("flush runtime state: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read runtime state: %v", err)
	}
	var saved persistedRuntimeState
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatalf("decode runtime state: %v", err)
	}
	if saved.SchemaVersion != runtimeStateSchemaVersion || saved.Count != 9 {
		t.Fatalf("saved state = %+v, want schema 1 count 9", saved)
	}
	if saved.Hidden {
		t.Fatal("visible state must be written with hidden=false")
	}
	temps, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".runtime-state.json.tmp-*"))
	if len(temps) != 0 {
		t.Fatalf("atomic write left temporary files: %v", temps)
	}
}

func TestRuntimeStateScheduleDoesNotPostponePendingWrite(t *testing.T) {
	path := filepath.Join(runtimeStateTestDir(t), "runtime-state.json")
	store := &runtimeStateStore{path: path, debounce: time.Hour}
	store.schedule()
	store.mu.Lock()
	firstTimer := store.timer
	store.mu.Unlock()

	store.schedule()
	store.mu.Lock()
	secondTimer := store.timer
	store.mu.Unlock()
	if firstTimer == nil || firstTimer != secondTimer {
		t.Fatal("subsequent state changes must not postpone an already scheduled write")
	}
	if err := store.flushAndClose(); err != nil {
		t.Fatalf("flush runtime state: %v", err)
	}
}

func TestReadRuntimeStateRejectsUnknownSchema(t *testing.T) {
	path := filepath.Join(runtimeStateTestDir(t), "runtime-state.json")
	if err := os.WriteFile(path, []byte(`{"schemaVersion":2,"count":4}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readRuntimeState(path); err == nil {
		t.Fatal("unknown runtime state schema must be rejected")
	}
}

func TestRuntimeStatePathUsesPluginDataDir(t *testing.T) {
	dir := runtimeStateTestDir(t)
	t.Setenv("SRELM_PLUGIN_DATA_DIR", dir)
	want := filepath.Join(dir, "runtime-state.json")
	if got := pluginDataPath("runtime-state.json"); got != want {
		t.Fatalf("runtime state path = %q, want %q", got, want)
	}
}

func TestConfigureRuntimeStateRestoresPositiveCountAsHidden(t *testing.T) {
	path := filepath.Join(runtimeStateTestDir(t), "runtime-state.json")
	if err := os.WriteFile(path, []byte(`{"schemaVersion":1,"count":14,"hidden":false}`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		runtimeStore.configure("")
		st.EndRound()
	})
	if count, err := configureRuntimeState(path); err != nil || count != 14 {
		t.Fatalf("configureRuntimeState = %d, %v; want 14, nil", count, err)
	}
	if c, l, h := st.Snapshot(); c != 14 || l || !h {
		t.Fatalf("restored state = %d/%v/%v, want 14/false/true", c, l, h)
	}
}

func TestRuntimeStateRestoresSeenEventIDs(t *testing.T) {
	path := filepath.Join(runtimeStateTestDir(t), "runtime-state.json")
	savedStore := runtimeStore
	runtimeStore = &runtimeStateStore{path: path, debounce: time.Millisecond}
	resetSeenEventIDs()
	st.EndRound()
	t.Cleanup(func() {
		runtimeStore = savedStore
		resetSeenEventIDs()
		st.EndRound()
	})

	if seenEventID("evt-dedupe") {
		t.Fatal("first event ID must not be a replay")
	}
	if err := runtimeStore.flushAndClose(); err != nil {
		t.Fatalf("flush runtime state: %v", err)
	}

	runtimeStore = &runtimeStateStore{debounce: time.Millisecond}
	if _, err := configureRuntimeState(path); err != nil {
		t.Fatalf("configure runtime state: %v", err)
	}
	if !seenEventID("evt-dedupe") {
		t.Fatal("persisted event ID was not restored")
	}
	if seenEventID("evt-new") {
		t.Fatal("unseen event ID must not be treated as a replay")
	}
	if err := runtimeStore.flushAndClose(); err != nil {
		t.Fatalf("flush restored event IDs: %v", err)
	}
}

func TestConfigureRuntimeStateBacksUpCorruptAndUnknownSchema(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{name: "corrupt json", raw: `{"schemaVersion":1,"count":`},
		{name: "unknown schema", raw: `{"schemaVersion":99,"count":12,"seenEventIDs":["evt-1"]}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := runtimeStateTestDir(t)
			path := filepath.Join(dir, "runtime-state.json")
			if err := os.WriteFile(path, []byte(tc.raw), 0600); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				runtimeStore.configure("")
				resetSeenEventIDs()
				st.EndRound()
			})

			count, err := configureRuntimeState(path)
			if err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
			if count != 0 {
				t.Fatalf("count = %d, want 0", count)
			}
			if c, l, h := st.Snapshot(); c != 0 || l || h {
				t.Fatalf("state after corrupt fallback = %d/%v/%v, want 0/false/false", c, l, h)
			}
			if seenEventID("evt-1") {
				t.Fatal("seen event window should be reset after corrupt state")
			}

			backups, gerr := filepath.Glob(filepath.Join(dir, "runtime-state.json.corrupt-*.bak"))
			if gerr != nil || len(backups) != 1 {
				t.Fatalf("expected 1 backup file, got %v (err=%v)", backups, gerr)
			}
			gotBackup, rerr := os.ReadFile(backups[0])
			if rerr != nil {
				t.Fatalf("read backup: %v", rerr)
			}
			if string(gotBackup) != tc.raw {
				t.Fatalf("backup content = %q, want %q", string(gotBackup), tc.raw)
			}
		})
	}
}
