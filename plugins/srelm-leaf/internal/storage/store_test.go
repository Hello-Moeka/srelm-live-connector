package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"
)

// Minimal valid 1x1 PNG bytes
var samplePNG = []byte{
	0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A,
	0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4,
	0x89, 0x00, 0x00, 0x00, 0x0A, 0x49, 0x44, 0x41,
	0x54, 0x78, 0x9C, 0x63, 0x00, 0x01, 0x00, 0x00,
	0x05, 0x00, 0x01, 0x0D, 0x0A, 0x2D, 0xB4, 0x00,
	0x00, 0x00, 0x00, 0x49, 0x45, 0x4E, 0x44, 0xAE,
	0x42, 0x60, 0x82,
}

func TestStoreStatePatchAndReload(t *testing.T) {
	if s, err := New("   "); err != nil || s != nil {
		t.Fatalf("expected nil store for empty dir, got s=%v err=%v", s, err)
	}

	dir := t.TempDir()
	s, err := New(dir)
	if err != nil {
		t.Fatalf("New store: %v", err)
	}

	doc, has, err := s.LoadState()
	if err != nil || has || doc.HasAny() {
		t.Fatalf("expected empty initial state, doc=%+v has=%v err=%v", doc, has, err)
	}

	var p1 StatePatch
	if err := json.Unmarshal([]byte(`{"save":{"version":3,"gold":"100","pp":2},"settings":{"masterVolume":80}}`), &p1); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PatchState(p1); err != nil {
		t.Fatalf("PatchState p1: %v", err)
	}

	// Partial patch preserves save and settings while adding customDrops
	var p2 StatePatch
	if err := json.Unmarshal([]byte(`{"customDrops":[{"id":"drop_1","label":"花花","triggersRaw":"*"}]}`), &p2); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PatchState(p2); err != nil {
		t.Fatalf("PatchState p2: %v", err)
	}

	// Re-open store simulating plugin restart
	s2, err := New(dir)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	loaded, has, err := s2.LoadState()
	if err != nil || !has {
		t.Fatalf("expected state after reload, has=%v err=%v", has, err)
	}
	if !bytes.Contains(loaded.Save, []byte(`"gold":"100"`)) {
		t.Fatalf("save lost: %s", loaded.Save)
	}
	if !bytes.Contains(loaded.Settings, []byte(`"masterVolume":80`)) {
		t.Fatalf("settings lost: %s", loaded.Settings)
	}
	if !bytes.Contains(loaded.CustomDrops, []byte(`"drop_1"`)) {
		t.Fatalf("customDrops lost: %s", loaded.CustomDrops)
	}

	// Clearing save with null preserves settings and customDrops
	var pClear StatePatch
	if err := json.Unmarshal([]byte(`{"save":null}`), &pClear); err != nil {
		t.Fatal(err)
	}
	cleared, err := s2.PatchState(pClear)
	if err != nil {
		t.Fatalf("clear save: %v", err)
	}
	if len(cleared.Save) != 0 {
		t.Fatalf("expected save cleared, got %s", cleared.Save)
	}
	if !bytes.Contains(cleared.Settings, []byte(`"masterVolume":80`)) {
		t.Fatalf("expected settings preserved after save clear, got %s", cleared.Settings)
	}
}

func TestStoreDropsCRUDAndSecurity(t *testing.T) {
	dir := t.TempDir()
	s, err := New(dir)
	if err != nil {
		t.Fatalf("New store: %v", err)
	}

	// Reject path traversal & invalid IDs
	for _, badID := range []string{"", "../evil", "a/b", "a.b", "drop with spaces"} {
		if _, err := s.PutDrop(badID, "image/png", samplePNG); !errors.Is(err, ErrInvalidDropID) {
			t.Fatalf("expected ErrInvalidDropID for %q, got %v", badID, err)
		}
	}

	// Reject non-image payload even with fake image content-type
	if _, err := s.PutDrop("bad-html", "image/png", []byte("<html><script>alert(1)</script></html>")); !errors.Is(err, ErrInvalidImage) {
		t.Fatalf("expected ErrInvalidImage for html payload, got %v", err)
	}

	// Reject oversized payload
	huge := make([]byte, MaxDropBytes+1)
	copy(huge, samplePNG)
	if _, err := s.PutDrop("too-big", "image/png", huge); !errors.Is(err, ErrDropTooLarge) {
		t.Fatalf("expected ErrDropTooLarge, got %v", err)
	}

	meta, err := s.PutDrop("flower-1_a", "", samplePNG)
	if err != nil {
		t.Fatalf("PutDrop valid png: %v", err)
	}
	if meta.ContentType != "image/png" || meta.Size != int64(len(samplePNG)) {
		t.Fatalf("unexpected drop meta: %+v", meta)
	}

	gotBytes, gotCT, err := s.GetDrop("flower-1_a")
	if err != nil || gotCT != "image/png" || !bytes.Equal(gotBytes, samplePNG) {
		t.Fatalf("GetDrop mismatch: ct=%q len=%d err=%v", gotCT, len(gotBytes), err)
	}

	list, err := s.ListDrops()
	if err != nil || len(list) != 1 || list[0].ID != "flower-1_a" {
		t.Fatalf("ListDrops mismatch: list=%+v err=%v", list, err)
	}

	if err := s.DeleteDrop("flower-1_a"); err != nil {
		t.Fatalf("DeleteDrop: %v", err)
	}
	if _, _, err := s.GetDrop("flower-1_a"); !errors.Is(err, ErrDropNotFound) {
		t.Fatalf("expected ErrDropNotFound after delete, got %v", err)
	}
	// Idempotent delete
	if err := s.DeleteDrop("flower-1_a"); err != nil {
		t.Fatalf("idempotent DeleteDrop failed: %v", err)
	}
}
