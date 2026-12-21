package storage

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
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

func TestStoreRevisionConflictCorruptBackupAndImageBounds(t *testing.T) {
	dir := t.TempDir()
	s, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}

	var p1 StatePatch
	_ = json.Unmarshal([]byte(`{"save":{"version":3,"gold":"10"}}`), &p1)
	doc1, err := s.PatchState(p1)
	if err != nil || doc1.Revision != 1 {
		t.Fatalf("p1 doc=%+v err=%v", doc1, err)
	}

	// Stale baseRevision=0 must fail with RevisionConflictError
	var pStale StatePatch
	_ = json.Unmarshal([]byte(`{"baseRevision":0,"save":{"version":3,"gold":"5"}}`), &pStale)
	if _, err := s.PatchState(pStale); !errors.Is(err, ErrRevisionConflict) {
		t.Fatalf("expected ErrRevisionConflict, got %v", err)
	}

	// Corrupt state file must be quarantined to .corrupt-*.bak on LoadState
	if err := os.WriteFile(filepath.Join(dir, StateFileName), []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.LoadState(); !errors.Is(err, ErrCorruptState) {
		t.Fatalf("expected ErrCorruptState, got %v", err)
	}
	baks, _ := filepath.Glob(filepath.Join(dir, StateFileName+".corrupt-*.bak"))
	if len(baks) != 1 {
		t.Fatalf("expected 1 corrupt backup, got %v", baks)
	}

	// Oversized image dimensions (>4096) must be rejected cleanly
	img := image.NewNRGBA(image.Rect(0, 0, MaxDropDimension+1, 1))
	img.Set(0, 0, color.NRGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutDrop("huge-dims", "image/png", buf.Bytes()); !errors.Is(err, ErrInvalidImage) {
		t.Fatalf("expected ErrInvalidImage for oversized dimensions, got %v", err)
	}

	// AVIF ispe dimension check (valid vs oversized)
	makeAVIF := func(w, h uint32) []byte {
		var ispe [20]byte
		binary.BigEndian.PutUint32(ispe[0:4], 20)
		copy(ispe[4:8], "ispe")
		binary.BigEndian.PutUint32(ispe[12:16], w)
		binary.BigEndian.PutUint32(ispe[16:20], h)

		ipco := make([]byte, 8+len(ispe))
		binary.BigEndian.PutUint32(ipco[0:4], uint32(len(ipco)))
		copy(ipco[4:8], "ipco")
		copy(ipco[8:], ispe[:])

		iprp := make([]byte, 8+len(ipco))
		binary.BigEndian.PutUint32(iprp[0:4], uint32(len(iprp)))
		copy(iprp[4:8], "iprp")
		copy(iprp[8:], ipco)

		meta := make([]byte, 12+len(iprp))
		binary.BigEndian.PutUint32(meta[0:4], uint32(len(meta)))
		copy(meta[4:8], "meta")
		copy(meta[12:], iprp)

		ftyp := []byte{0, 0, 0, 20, 'f', 't', 'y', 'p', 'a', 'v', 'i', 'f', 0, 0, 0, 0, 'm', 'i', 'f', '1'}
		return append(ftyp, meta...)
	}

	if _, err := s.PutDrop("ok-avif", "image/avif", makeAVIF(128, 128)); err != nil {
		t.Fatalf("expected valid AVIF PutDrop to succeed, got %v", err)
	}
	metaNoCT, err := s.PutDrop("ok-avif-no-ct", "", makeAVIF(128, 128))
	if err != nil {
		t.Fatalf("expected valid AVIF PutDrop without content-type to succeed, got %v", err)
	}
	if metaNoCT.ContentType != "image/avif" {
		t.Fatalf("expected sniffed content-type image/avif, got %q", metaNoCT.ContentType)
	}
	if _, err := s.PutDrop("huge-avif", "image/avif", makeAVIF(MaxDropDimension+10, 128)); !errors.Is(err, ErrInvalidImage) {
		t.Fatalf("expected ErrInvalidImage for huge AVIF, got %v", err)
	}
}

func TestStoreSaveRevisionAndClientIDTracking(t *testing.T) {
	dir := t.TempDir()
	s, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}

	var pSave StatePatch
	if err := json.Unmarshal([]byte(`{"clientId":"client-a","save":{"version":3,"gold":"42"}}`), &pSave); err != nil {
		t.Fatal(err)
	}
	doc1, err := s.PatchState(pSave)
	if err != nil {
		t.Fatal(err)
	}
	if doc1.Revision != 1 || doc1.SaveRevision != 1 || doc1.LastClientID != "client-a" {
		t.Fatalf("unexpected doc1 after save patch: %+v", doc1)
	}

	// Patching only settings increments Revision but keeps SaveRevision unchanged
	var pSettings StatePatch
	if err := json.Unmarshal([]byte(`{"baseRevision":1,"clientId":"client-b","settings":{"masterVolume":65}}`), &pSettings); err != nil {
		t.Fatal(err)
	}
	doc2, err := s.PatchState(pSettings)
	if err != nil {
		t.Fatal(err)
	}
	if doc2.Revision != 2 || doc2.SaveRevision != 1 || doc2.LastClientID != "client-b" {
		t.Fatalf("expected SaveRevision=1 after settings-only patch, got %+v", doc2)
	}

	// Patching save again advances SaveRevision to match Revision
	var pSave2 StatePatch
	if err := json.Unmarshal([]byte(`{"baseRevision":2,"clientId":"client-a","save":{"version":3,"gold":"84"}}`), &pSave2); err != nil {
		t.Fatal(err)
	}
	doc3, err := s.PatchState(pSave2)
	if err != nil {
		t.Fatal(err)
	}
	if doc3.Revision != 3 || doc3.SaveRevision != 3 || doc3.LastClientID != "client-a" {
		t.Fatalf("unexpected doc3 after second save patch: %+v", doc3)
	}

	// Repeated LoadState hits cache consistently, and external corruption still invalidates cache
	loaded1, has1, err := s.LoadState()
	if err != nil || !has1 || loaded1.Revision != 3 || !bytes.Contains(loaded1.Save, []byte(`"gold":"84"`)) {
		t.Fatalf("unexpected cached load: doc=%+v has=%v err=%v", loaded1, has1, err)
	}
	if err := os.WriteFile(filepath.Join(dir, StateFileName), []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Primary corrupt -> automatically recovers previous valid snapshot (.prev.bak) and writes it back
	rec1, hasRec1, err := s.LoadState()
	if err != nil || !hasRec1 || rec1.Revision != 2 {
		t.Fatalf("expected recovery from .prev.bak (rev=2), got doc=%+v has=%v err=%v", rec1, hasRec1, err)
	}
	rec2, hasRec2, err := s.LoadState()
	if err != nil || !hasRec2 || rec2.Revision != 2 {
		t.Fatalf("expected repeated load to keep recovered state (rev=2), got doc=%+v has=%v err=%v", rec2, hasRec2, err)
	}
	// When both primary and .prev.bak are corrupt, LoadState returns ErrCorruptState
	if err := os.WriteFile(filepath.Join(dir, StateFileName+".prev.bak"), []byte("{corrupt-prev"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, StateFileName), []byte("{corrupt-again"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.LoadState(); !errors.Is(err, ErrCorruptState) {
		t.Fatalf("expected ErrCorruptState when both primary and .prev.bak are corrupt, got %v", err)
	}
}

func TestStoreResetAll(t *testing.T) {
	dir := t.TempDir()
	s, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	s.nowFn = func() time.Time { return now }

	// Seed save, settings, customDrops, .prev.bak, pending-events, and drop image files.
	var p1 StatePatch
	if err := json.Unmarshal([]byte(`{"clientId":"ctrl-1","interactive":true,"save":{"version":3,"gold":"123"},"settings":{"masterVolume":40},"customDrops":[{"id":"drop1","label":"d","triggersRaw":"*"}]}`), &p1); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PatchState(p1); err != nil {
		t.Fatal(err)
	}
	var p2 StatePatch
	if err := json.Unmarshal([]byte(`{"baseRevision":1,"clientId":"ctrl-1","interactive":true,"save":{"version":3,"gold":"456"}}`), &p2); err != nil {
		t.Fatal(err)
	}
	doc2, err := s.PatchState(p2)
	if err != nil {
		t.Fatal(err)
	}
	if s.ActiveLeader() != "ctrl-1" {
		t.Fatalf("expected active leader ctrl-1, got %q", s.ActiveLeader())
	}
	if err := s.SavePendingEvents([]PendingEventRecord{{ID: "pend-1", TS: now, Payload: json.RawMessage(`{"id":"pend-1","price":5}`)}}, now); err != nil {
		t.Fatal(err)
	}
	if err := s.SavePendingEvents([]PendingEventRecord{{ID: "pend-2", TS: now, Payload: json.RawMessage(`{"id":"pend-2","price":6}`)}}, now); err != nil {
		t.Fatal(err)
	}
	png1x1 := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d,
		0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4, 0x89, 0x00, 0x00, 0x00,
		0x0d, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00,
		0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00, 0x00, 0x00, 0x00, 0x49,
		0x45, 0x4e, 0x44, 0xae, 0x42, 0x60, 0x82,
	}
	if _, err := s.PutDrop("drop1", "image/png", png1x1); err != nil {
		t.Fatal(err)
	}

	resetDoc, err := s.ResetAll()
	if err != nil {
		t.Fatalf("ResetAll failed: %v", err)
	}
	wantRev := doc2.Revision + 1
	if resetDoc.Revision != wantRev || resetDoc.SaveRevision != wantRev || resetDoc.ResetRevision != wantRev {
		t.Fatalf("unexpected reset revisions: got %+v want %d", resetDoc, wantRev)
	}
	if resetDoc.LastClientID != "server-reset" || len(resetDoc.Save) != 0 || string(resetDoc.Settings) != "{}" || string(resetDoc.CustomDrops) != "[]" {
		t.Fatalf("unexpected reset doc contents: %+v", resetDoc)
	}
	if s.ActiveLeader() != "" {
		t.Fatalf("expected active leader cleared after ResetAll, got %q", s.ActiveLeader())
	}
	for _, removed := range []string{
		filepath.Join(dir, StateFileName+".prev.bak"),
		filepath.Join(dir, PendingEventsFileName),
		filepath.Join(dir, PendingEventsFileName+".prev.bak"),
	} {
		if _, err := os.Stat(removed); !os.IsNotExist(err) {
			t.Fatalf("expected %s removed after ResetAll, stat err=%v", removed, err)
		}
	}
	drops, err := s.ListDrops()
	if err != nil || len(drops) != 0 {
		t.Fatalf("expected 0 drops after ResetAll, got %+v err=%v", drops, err)
	}

	// Subsequent PatchState must preserve ResetRevision.
	var pAfter StatePatch
	if err := json.Unmarshal([]byte(fmt.Sprintf(`{"baseRevision":%d,"clientId":"ctrl-2","save":{"version":3,"gold":"7"}}`, wantRev)), &pAfter); err != nil {
		t.Fatal(err)
	}
	afterDoc, err := s.PatchState(pAfter)
	if err != nil {
		t.Fatal(err)
	}
	if afterDoc.ResetRevision != wantRev || afterDoc.Revision != wantRev+1 {
		t.Fatalf("expected ResetRevision=%d preserved after PatchState, got %+v", wantRev, afterDoc)
	}
}
