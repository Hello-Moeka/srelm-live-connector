package storage

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestStoreLeaderLeaseBlocksPassiveOverwrite(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	s.nowFn = func() time.Time { return now }

	// OBS 端在无活跃主控时可以正常存档
	_, err = s.PatchState(StatePatch{
		ClientID: "obs-client",
		Save:     RawPatchField{Set: true, Raw: json.RawMessage(`{"v":3,"leaves":1}`)},
	})
	if err != nil {
		t.Fatalf("passive save without leader should succeed: %v", err)
	}

	// 主播浏览器端交互写入，取得 30s 租约
	doc, err := s.PatchState(StatePatch{
		ClientID:    "host-browser",
		Interactive: true,
		Save:        RawPatchField{Set: true, Raw: json.RawMessage(`{"v":3,"leaves":5}`)},
	})
	if err != nil {
		t.Fatalf("interactive save should succeed: %v", err)
	}
	if doc.LeaderClientID != "host-browser" {
		t.Fatalf("leaderClientId = %q, want host-browser", doc.LeaderClientID)
	}

	// 租约未过期时，OBS 端被动后台存档被 409 拒绝
	_, err = s.PatchState(StatePatch{
		ClientID: "obs-client",
		Save:     RawPatchField{Set: true, Raw: json.RawMessage(`{"v":3,"leaves":2}`)},
	})
	if !errors.Is(err, ErrRevisionConflict) {
		t.Fatalf("expected ErrRevisionConflict for passive save while leader active, got %v", err)
	}

	// 租约过期（+31s）后，其他端可恢复存档
	now = now.Add(LeaderLeaseTTL + time.Second)
	if _, err := s.PatchState(StatePatch{
		ClientID: "obs-client",
		Save:     RawPatchField{Set: true, Raw: json.RawMessage(`{"v":3,"leaves":6}`)},
	}); err != nil {
		t.Fatalf("passive save after leader lease expiry should succeed, got %v", err)
	}
}

func TestStoreRejectsICOContentTypeWithoutDimensionValidation(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// Minimal ICO magic header: 00 00 01 00 01 00 ...
	ico := []byte{0x00, 0x00, 0x01, 0x00, 0x01, 0x00, 0x10, 0x10, 0x00, 0x00, 0x01, 0x00, 0x20, 0x00, 0x00, 0x00}
	if _, err := s.PutDrop("bad-ico", "image/x-icon", ico); !errors.Is(err, ErrInvalidImage) {
		t.Fatalf("expected ErrInvalidImage for image/x-icon, got %v", err)
	}
}

func TestStorePruneOrphanDrops(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	s.nowFn = func() time.Time { return now }

	// Minimal valid 1x1 PNG
	pngBytes := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
		0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4, 0x89,
		0x00, 0x00, 0x00, 0x0a, 0x49, 0x44, 0x41, 0x54,
		0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00, 0x05, 0x00, 0x01,
		0x0d, 0x0a, 0x2d, 0xb4, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae, 0x42, 0x60, 0x82,
	}
	if _, err := s.PutDrop("keep-meta", "image/png", pngBytes); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutDrop("keep-board", "image/png", pngBytes); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutDrop("orphan-1", "image/png", pngBytes); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PatchState(StatePatch{
		ClientID:    "host",
		CustomDrops: RawPatchField{Set: true, Raw: json.RawMessage(`[{"id":"keep-meta"}]`)},
		Save:        RawPatchField{Set: true, Raw: json.RawMessage(`{"board":{"dropIds":["keep-board"]}}`)},
	}); err != nil {
		t.Fatal(err)
	}

	// 新鲜上传未超龄时不得被误删
	if pruned, err := s.PruneOrphanDrops(5 * time.Minute); err != nil || pruned != 0 {
		t.Fatalf("fresh orphan should not be pruned, pruned=%d err=%v", pruned, err)
	}
	// 超龄孤儿被清理，被引用的 meta 与 board 贴图均保留
	now = now.Add(10 * time.Minute)
	pruned, err := s.PruneOrphanDrops(5 * time.Minute)
	if err != nil || pruned != 1 {
		t.Fatalf("expected 1 orphan pruned, got %d err=%v", pruned, err)
	}
	list, err := s.ListDrops()
	if err != nil || len(list) != 2 {
		t.Fatalf("expected 2 drops kept, got %+v err=%v", list, err)
	}
}
