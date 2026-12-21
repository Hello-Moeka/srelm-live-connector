package storage

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	StateFileName    = "game-state.json"
	DropsDirName     = "drops"
	MaxStateBytes    = 2 << 20
	MaxDropBytes     = 5 << 20
	MaxDropsCount    = 64
	MaxDropDimension = 4096
	MaxDropPixels    = 16 << 20
	LeaderLeaseTTL   = 30 * time.Second
)

var (
	validDropIDPattern  = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	ErrInvalidDropID    = errors.New("storage: invalid drop id")
	ErrDropNotFound     = errors.New("storage: drop not found")
	ErrDropTooLarge     = errors.New("storage: drop image exceeds 5 MiB limit")
	ErrTooManyDrops     = errors.New("storage: drop count exceeds limit")
	ErrInvalidImage     = errors.New("storage: data is not a supported image")
	ErrStateTooLarge    = errors.New("storage: state exceeds 2 MiB limit")
	ErrInvalidJSON      = errors.New("storage: invalid json payload")
	ErrRevisionConflict = errors.New("storage: revision conflict")
	ErrCorruptState     = errors.New("storage: state file corrupt")
)

type RevisionConflictError struct {
	Current StateDoc
}

func (e *RevisionConflictError) Error() string {
	return ErrRevisionConflict.Error()
}

func (e *RevisionConflictError) Unwrap() error {
	return ErrRevisionConflict
}

type StateDoc struct {
	Revision       int64           `json:"revision,omitempty"`
	SaveRevision   int64           `json:"saveRevision,omitempty"`
	ResetRevision  int64           `json:"resetRevision,omitempty"`
	LastClientID   string          `json:"clientId,omitempty"`
	LeaderClientID string          `json:"leaderClientId,omitempty"`
	Save           json.RawMessage `json:"save,omitempty"`
	Settings       json.RawMessage `json:"settings,omitempty"`
	CustomDrops    json.RawMessage `json:"customDrops,omitempty"`
	UpdatedAt      string          `json:"updatedAt,omitempty"`
}

func (d StateDoc) HasAny() bool {
	return d.Revision > 0 || d.ResetRevision > 0 || len(d.Save) > 0 || len(d.Settings) > 0 || len(d.CustomDrops) > 0
}

type RawPatchField struct {
	Set bool
	Raw json.RawMessage
}

func (f *RawPatchField) UnmarshalJSON(data []byte) error {
	f.Set = true
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		f.Raw = nil
		return nil
	}
	if !json.Valid(trimmed) {
		return ErrInvalidJSON
	}
	f.Raw = append([]byte(nil), trimmed...)
	return nil
}

type StatePatch struct {
	BaseRevision *int64        `json:"baseRevision,omitempty"`
	ClientID     string        `json:"clientId,omitempty"`
	Interactive  bool          `json:"interactive,omitempty"`
	Save         RawPatchField `json:"save"`
	Settings     RawPatchField `json:"settings"`
	CustomDrops  RawPatchField `json:"customDrops"`
}

type DropMeta struct {
	ID          string `json:"id"`
	ContentType string `json:"contentType"`
	Size        int64  `json:"size"`
	UpdatedAt   string `json:"updatedAt"`
}

type Store struct {
	mu               sync.Mutex
	dir              string
	dropsDir         string
	cachedValid      bool
	cachedModTime    time.Time
	cachedSize       int64
	cachedDoc        StateDoc
	cachedHasState   bool
	leaderClientID   string
	leaderLeaseUntil time.Time
	nowFn            func() time.Time
}

// New initializes a persistent store under dir.
// When dir is empty, nil is returned so callers can gracefully fall back to browser-only storage.
func New(dir string) (*Store, error) {
	trimmed := strings.TrimSpace(dir)
	if trimmed == "" {
		return nil, nil
	}
	absDir, err := filepath.Abs(trimmed)
	if err != nil {
		return nil, fmt.Errorf("storage: resolve dir: %w", err)
	}
	dropsDir := filepath.Join(absDir, DropsDirName)
	if err := os.MkdirAll(dropsDir, 0o755); err != nil {
		return nil, fmt.Errorf("storage: create drops dir: %w", err)
	}
	return &Store{
		dir:      absDir,
		dropsDir: dropsDir,
	}, nil
}

func (s *Store) LoadState() (StateDoc, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadStateLocked()
}

func (s *Store) loadStateLocked() (StateDoc, bool, error) {
	path := filepath.Join(s.dir, StateFileName)
	info, statErr := os.Stat(path)
	if statErr != nil {
		s.cachedValid = false
		if errors.Is(statErr, os.ErrNotExist) {
			return StateDoc{}, false, nil
		}
		return StateDoc{}, false, fmt.Errorf("storage: stat state: %w", statErr)
	}
	if s.cachedValid && info.ModTime().Equal(s.cachedModTime) && info.Size() == s.cachedSize {
		return s.cachedDoc, s.cachedHasState, nil
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		s.cachedValid = false
		if errors.Is(err, os.ErrNotExist) {
			return StateDoc{}, false, nil
		}
		return StateDoc{}, false, fmt.Errorf("storage: read state: %w", err)
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	if len(bytes.TrimSpace(raw)) == 0 {
		s.cachedValid = false
		return StateDoc{}, false, nil
	}
	var doc StateDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		s.cachedValid = false
		backup := fmt.Sprintf("%s.corrupt-%d.bak", path, time.Now().UnixNano())
		_ = renameWithRetry(path, backup)
		if prevDoc, prevRaw, ok := tryLoadPrevBackupState(path + ".prev.bak"); ok {
			hasAny := prevDoc.HasAny()
			if werr := writeFileAtomic(path, prevRaw, 0o600); werr == nil {
				if pInfo, statErr := os.Stat(path); statErr == nil {
					s.cachedValid = true
					s.cachedModTime = pInfo.ModTime()
					s.cachedSize = pInfo.Size()
					s.cachedDoc = prevDoc
					s.cachedHasState = hasAny
				}
			}
			return prevDoc, hasAny, nil
		}
		return StateDoc{}, false, fmt.Errorf("%w: %v", ErrCorruptState, err)
	}
	if bytes.Equal(bytes.TrimSpace(doc.Save), []byte("null")) {
		doc.Save = nil
	}
	if bytes.Equal(bytes.TrimSpace(doc.Settings), []byte("null")) {
		doc.Settings = nil
	}
	if bytes.Equal(bytes.TrimSpace(doc.CustomDrops), []byte("null")) {
		doc.CustomDrops = nil
	}
	hasAny := doc.HasAny()
	s.cachedValid = true
	s.cachedModTime = info.ModTime()
	s.cachedSize = info.Size()
	s.cachedDoc = doc
	s.cachedHasState = hasAny
	return doc, hasAny, nil
}

func (s *Store) PatchState(patch StatePatch) (StateDoc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	current, _, err := s.loadStateLocked()
	if err != nil {
		if !errors.Is(err, ErrCorruptState) {
			return StateDoc{}, err
		}
		current = StateDoc{}
	}

	now := s.now()
	if patch.BaseRevision != nil && *patch.BaseRevision != current.Revision {
		current.LeaderClientID = s.activeLeaderLocked(now)
		return StateDoc{}, &RevisionConflictError{Current: current}
	}

	// Single-writer interactive leader lease: prevent an idle OBS browser source
	// from silently overwriting an actively played browser tab's progress.
	activeLeader := s.activeLeaderLocked(now)
	clientID := strings.TrimSpace(patch.ClientID)
	if patch.Save.Set && !patch.Interactive && activeLeader != "" && activeLeader != clientID {
		current.LeaderClientID = activeLeader
		return StateDoc{}, &RevisionConflictError{Current: current}
	}
	if patch.Interactive && clientID != "" {
		s.leaderClientID = clientID
		s.leaderLeaseUntil = now.Add(LeaderLeaseTTL)
		activeLeader = clientID
	} else if activeLeader == "" && patch.Save.Set && clientID != "" {
		// When no interactive leader exists (e.g., OBS-only session), allow passive saves.
		activeLeader = ""
	}

	if patch.Save.Set {
		if patch.Save.Raw != nil && patch.Save.Raw[0] != '{' {
			return StateDoc{}, fmt.Errorf("%w: save must be an object or null", ErrInvalidJSON)
		}
		current.Save = patch.Save.Raw
	}
	if patch.Settings.Set {
		if patch.Settings.Raw != nil && patch.Settings.Raw[0] != '{' {
			return StateDoc{}, fmt.Errorf("%w: settings must be an object or null", ErrInvalidJSON)
		}
		current.Settings = patch.Settings.Raw
	}
	if patch.CustomDrops.Set {
		if patch.CustomDrops.Raw != nil && patch.CustomDrops.Raw[0] != '[' {
			return StateDoc{}, fmt.Errorf("%w: customDrops must be an array or null", ErrInvalidJSON)
		}
		current.CustomDrops = patch.CustomDrops.Raw
	}
	current.Revision++
	if patch.Save.Set {
		current.SaveRevision = current.Revision
	}
	current.LastClientID = patch.ClientID
	current.LeaderClientID = activeLeader
	current.UpdatedAt = now.UTC().Format(time.RFC3339)

	encoded, err := json.Marshal(current)
	if err != nil {
		return StateDoc{}, fmt.Errorf("storage: encode state: %w", err)
	}
	if len(encoded) > MaxStateBytes {
		return StateDoc{}, ErrStateTooLarge
	}
	statePath := filepath.Join(s.dir, StateFileName)
	if err := writeFileAtomicWithBackup(statePath, encoded, 0o600); err != nil {
		return StateDoc{}, err
	}
	if info, statErr := os.Stat(statePath); statErr == nil {
		s.cachedValid = true
		s.cachedModTime = info.ModTime()
		s.cachedSize = info.Size()
		s.cachedDoc = current
		s.cachedHasState = current.HasAny()
	} else {
		s.cachedValid = false
	}
	return current, nil
}

// ResetAll clears all game save data, settings, custom drop metadata/images,
// pending event files, and backup snapshots while monotonically advancing revision
// and resetRevision so connected and offline clients can never resurrect stale data.
func (s *Store) ResetAll() (StateDoc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	current, _, err := s.loadStateLocked()
	if err != nil && !errors.Is(err, ErrCorruptState) {
		return StateDoc{}, err
	}
	nextRev := current.Revision + 1

	s.leaderClientID = ""
	s.leaderLeaseUntil = time.Time{}

	statePath := filepath.Join(s.dir, StateFileName)
	if err := os.Remove(statePath + ".prev.bak"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return StateDoc{}, fmt.Errorf("storage: remove state backup: %w", err)
	}
	if err := s.clearPendingEventsLocked(); err != nil {
		return StateDoc{}, err
	}

	if entries, rerr := os.ReadDir(s.dropsDir); rerr == nil {
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			name := entry.Name()
			if strings.HasSuffix(name, ".bin") || strings.HasSuffix(name, ".meta.json") {
				if err := os.Remove(filepath.Join(s.dropsDir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
					return StateDoc{}, fmt.Errorf("storage: remove drop file %s: %w", name, err)
				}
			}
		}
	} else if !errors.Is(rerr, os.ErrNotExist) {
		return StateDoc{}, fmt.Errorf("storage: read drops dir for reset: %w", rerr)
	}

	doc := StateDoc{
		Revision:       nextRev,
		SaveRevision:   nextRev,
		ResetRevision:  nextRev,
		LastClientID:   "server-reset",
		LeaderClientID: "",
		Save:           nil,
		Settings:       json.RawMessage("{}"),
		CustomDrops:    json.RawMessage("[]"),
		UpdatedAt:      s.now().UTC().Format(time.RFC3339),
	}

	encoded, err := json.Marshal(doc)
	if err != nil {
		return StateDoc{}, fmt.Errorf("storage: encode reset state: %w", err)
	}
	if err := writeFileAtomic(statePath, encoded, 0o600); err != nil {
		return StateDoc{}, err
	}
	if info, statErr := os.Stat(statePath); statErr == nil {
		s.cachedValid = true
		s.cachedModTime = info.ModTime()
		s.cachedSize = info.Size()
		s.cachedDoc = doc
		s.cachedHasState = doc.HasAny()
	} else {
		s.cachedValid = false
	}
	return doc, nil
}

func ValidateDropID(id string) error {
	if !validDropIDPattern.MatchString(id) {
		return ErrInvalidDropID
	}
	return nil
}

func (s *Store) now() time.Time {
	if s.nowFn != nil {
		return s.nowFn()
	}
	return time.Now()
}

func (s *Store) activeLeaderLocked(now time.Time) string {
	if s.leaderClientID != "" && now.Before(s.leaderLeaseUntil) {
		return s.leaderClientID
	}
	s.leaderClientID = ""
	s.leaderLeaseUntil = time.Time{}
	return ""
}

func (s *Store) ActiveLeader() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.activeLeaderLocked(s.now())
}

func detectImageContentType(declared string, data []byte) (string, bool) {
	if len(data) == 0 {
		return "", false
	}
	_ = declared
	sniffed := strings.ToLower(strings.TrimSpace(strings.Split(http.DetectContentType(data), ";")[0]))
	switch sniffed {
	case "image/png", "image/jpeg", "image/gif", "image/webp", "image/bmp", "image/avif":
		return sniffed, true
	}
	if isWebP(data) {
		return "image/webp", true
	}
	if isAVIF(data) {
		return "image/avif", true
	}
	return "", false
}

func isWebP(data []byte) bool {
	return len(data) >= 12 && bytes.Equal(data[0:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP"))
}

func isAVIF(data []byte) bool {
	return len(data) >= 12 && bytes.Equal(data[4:8], []byte("ftyp")) &&
		(bytes.Equal(data[8:12], []byte("avif")) || bytes.Equal(data[8:12], []byte("avis")))
}

func (s *Store) PutDrop(id, contentType string, data []byte) (DropMeta, error) {
	if err := ValidateDropID(id); err != nil {
		return DropMeta{}, err
	}
	if len(data) == 0 {
		return DropMeta{}, ErrInvalidImage
	}
	if len(data) > MaxDropBytes {
		return DropMeta{}, ErrDropTooLarge
	}
	resolvedCT, ok := detectImageContentType(contentType, data)
	if !ok {
		return DropMeta{}, ErrInvalidImage
	}
	if err := validateImageDimensions(resolvedCT, data); err != nil {
		return DropMeta{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	binPath := filepath.Join(s.dropsDir, id+".bin")
	metaPath := filepath.Join(s.dropsDir, id+".meta.json")
	if _, err := os.Stat(binPath); errors.Is(err, os.ErrNotExist) {
		existing, listErr := s.listDropsLocked()
		if listErr == nil && len(existing) >= MaxDropsCount {
			return DropMeta{}, ErrTooManyDrops
		}
	}

	meta := DropMeta{
		ID:          id,
		ContentType: resolvedCT,
		Size:        int64(len(data)),
		UpdatedAt:   time.Now().UTC().Format(time.RFC3339),
	}
	metaBytes, err := json.Marshal(meta)
	if err != nil {
		return DropMeta{}, fmt.Errorf("storage: encode drop meta: %w", err)
	}
	if err := writeFileAtomic(binPath, data, 0o600); err != nil {
		return DropMeta{}, err
	}
	if err := writeFileAtomic(metaPath, metaBytes, 0o600); err != nil {
		_ = os.Remove(binPath)
		return DropMeta{}, err
	}
	return meta, nil
}

func (s *Store) GetDrop(id string) ([]byte, string, error) {
	if err := ValidateDropID(id); err != nil {
		return nil, "", err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	binPath := filepath.Join(s.dropsDir, id+".bin")
	data, err := os.ReadFile(binPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, "", ErrDropNotFound
		}
		return nil, "", fmt.Errorf("storage: read drop: %w", err)
	}

	contentType := ""
	metaPath := filepath.Join(s.dropsDir, id+".meta.json")
	if metaBytes, merr := os.ReadFile(metaPath); merr == nil {
		var meta DropMeta
		if json.Unmarshal(metaBytes, &meta) == nil {
			contentType = meta.ContentType
		}
	}
	if contentType == "" {
		if ct, ok := detectImageContentType("", data); ok {
			contentType = ct
		} else {
			contentType = "application/octet-stream"
		}
	}
	return data, contentType, nil
}

func (s *Store) ListDrops() ([]DropMeta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.listDropsLocked()
}

func (s *Store) listDropsLocked() ([]DropMeta, error) {
	entries, err := os.ReadDir(s.dropsDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("storage: list drops: %w", err)
	}
	var out []DropMeta
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".bin") {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".bin")
		if ValidateDropID(id) != nil {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		meta := DropMeta{
			ID:   id,
			Size: info.Size(),
		}
		metaPath := filepath.Join(s.dropsDir, id+".meta.json")
		if metaBytes, merr := os.ReadFile(metaPath); merr == nil {
			var parsed DropMeta
			if json.Unmarshal(metaBytes, &parsed) == nil {
				if parsed.ContentType != "" {
					meta.ContentType = parsed.ContentType
				}
				if parsed.UpdatedAt != "" {
					meta.UpdatedAt = parsed.UpdatedAt
				}
			}
		}
		out = append(out, meta)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func (s *Store) DeleteDrop(id string) error {
	if err := ValidateDropID(id); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := os.Remove(filepath.Join(s.dropsDir, id+".bin")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("storage: remove drop bin: %w", err)
	}
	if err := os.Remove(filepath.Join(s.dropsDir, id+".meta.json")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("storage: remove drop meta: %w", err)
	}
	return nil
}

// PruneOrphanDrops removes drop image files in dropsDir that are no longer referenced
// by either game-state.json customDrops or save.board.dropIds and are older than minAge.
func (s *Store) PruneOrphanDrops(minAge time.Duration) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	doc, _, err := s.loadStateLocked()
	if err != nil {
		return 0, err
	}
	keep := make(map[string]struct{})
	if len(doc.CustomDrops) > 0 {
		var list []struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(doc.CustomDrops, &list) == nil {
			for _, item := range list {
				if id := strings.TrimSpace(item.ID); id != "" {
					keep[id] = struct{}{}
				}
			}
		}
	}
	if len(doc.Save) > 0 {
		var sv struct {
			Board struct {
				DropIDs []string `json:"dropIds"`
			} `json:"board"`
		}
		if json.Unmarshal(doc.Save, &sv) == nil {
			for _, id := range sv.Board.DropIDs {
				if trimmed := strings.TrimSpace(id); trimmed != "" {
					keep[trimmed] = struct{}{}
				}
			}
		}
	}

	entries, err := os.ReadDir(s.dropsDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, nil
		}
		return 0, fmt.Errorf("storage: read drops dir for gc: %w", err)
	}
	now := s.now()
	removed := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".bin") {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".bin")
		if ValidateDropID(id) != nil {
			continue
		}
		if _, ok := keep[id]; ok {
			continue
		}
		if minAge > 0 {
			info, ierr := entry.Info()
			if ierr != nil {
				continue
			}
			if now.Sub(info.ModTime()) < minAge {
				continue
			}
		}
		if rerr := os.Remove(filepath.Join(s.dropsDir, id+".bin")); rerr == nil {
			removed++
		}
		_ = os.Remove(filepath.Join(s.dropsDir, id+".meta.json"))
	}
	return removed, nil
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	base := filepath.Base(path)
	tmp, err := os.CreateTemp(dir, base+".tmp-*")
	if err != nil {
		return fmt.Errorf("storage: create temp %s: %w", base, err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("storage: write temp %s: %w", base, err)
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("storage: chmod temp %s: %w", base, err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("storage: sync temp %s: %w", base, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("storage: close temp %s: %w", base, err)
	}
	if err := renameWithRetry(tmpName, path); err != nil {
		return fmt.Errorf("storage: rename %s: %w", base, err)
	}
	cleanup = false
	return nil
}

// writeFileAtomicWithBackup keeps the previous valid file as <path>.prev.bak
// before atomically swapping in the new contents.
func writeFileAtomicWithBackup(path string, data []byte, perm os.FileMode) error {
	if existing, err := os.ReadFile(path); err == nil && len(bytes.TrimSpace(existing)) > 0 {
		trimmed := bytes.TrimPrefix(existing, []byte{0xEF, 0xBB, 0xBF})
		if json.Valid(trimmed) {
			_ = writeFileAtomic(path+".prev.bak", existing, perm)
		}
	}
	return writeFileAtomic(path, data, perm)
}

func tryLoadPrevBackupState(prevPath string) (StateDoc, []byte, bool) {
	raw, err := os.ReadFile(prevPath)
	if err != nil {
		return StateDoc{}, nil, false
	}
	trimmed := bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	if len(bytes.TrimSpace(trimmed)) == 0 {
		return StateDoc{}, nil, false
	}
	var doc StateDoc
	if err := json.Unmarshal(trimmed, &doc); err != nil {
		return StateDoc{}, nil, false
	}
	if bytes.Equal(bytes.TrimSpace(doc.Save), []byte("null")) {
		doc.Save = nil
	}
	if bytes.Equal(bytes.TrimSpace(doc.Settings), []byte("null")) {
		doc.Settings = nil
	}
	if bytes.Equal(bytes.TrimSpace(doc.CustomDrops), []byte("null")) {
		doc.CustomDrops = nil
	}
	return doc, trimmed, true
}

func renameWithRetry(oldPath, newPath string) error {
	const attempts = 5
	var lastErr error
	for i := 0; i < attempts; i++ {
		err := os.Rename(oldPath, newPath)
		if err == nil {
			return nil
		}
		lastErr = err
		if runtime.GOOS != "windows" || i == attempts-1 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	return lastErr
}

func validateImageDimensions(contentType string, data []byte) error {
	var w, h int
	switch contentType {
	case "image/png", "image/jpeg", "image/gif":
		cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return ErrInvalidImage
		}
		w, h = cfg.Width, cfg.Height
	case "image/webp":
		var ok bool
		w, h, ok = decodeWebPBounds(data)
		if !ok {
			return ErrInvalidImage
		}
	case "image/bmp":
		if len(data) < 26 || data[0] != 'B' || data[1] != 'M' {
			return ErrInvalidImage
		}
		w = int(int32(binary.LittleEndian.Uint32(data[18:22])))
		h = int(int32(binary.LittleEndian.Uint32(data[22:26])))
		if h < 0 {
			h = -h
		}
	case "image/avif":
		var ok bool
		w, h, ok = decodeAVIFBounds(data)
		if !ok {
			return ErrInvalidImage
		}
	default:
		return ErrInvalidImage
	}
	if w <= 0 || h <= 0 || w > MaxDropDimension || h > MaxDropDimension || int64(w)*int64(h) > MaxDropPixels {
		return ErrInvalidImage
	}
	return nil
}

func decodeAVIFBounds(data []byte) (int, int, bool) {
	return scanBMFFIspe(data, 0)
}

func scanBMFFIspe(data []byte, depth int) (int, int, bool) {
	if depth > 6 {
		return 0, 0, false
	}
	bestW, bestH := 0, 0
	found := false
	for off := 0; off+8 <= len(data); {
		size32 := binary.BigEndian.Uint32(data[off : off+4])
		boxType := string(data[off+4 : off+8])
		hdrLen := 8
		var boxSize int
		if size32 == 0 {
			boxSize = len(data) - off
		} else if size32 == 1 {
			if off+16 > len(data) {
				break
			}
			hdrLen = 16
			size64 := binary.BigEndian.Uint64(data[off+8 : off+16])
			if size64 < 16 || size64 > uint64(len(data)-off) {
				break
			}
			boxSize = int(size64)
		} else {
			boxSize = int(size32)
		}
		if boxSize < hdrLen || off+boxSize > len(data) {
			break
		}
		payload := data[off+hdrLen : off+boxSize]
		switch boxType {
		case "ispe":
			// FullBox: 4 bytes version/flags + uint32 width + uint32 height
			if len(payload) >= 12 {
				w := int(binary.BigEndian.Uint32(payload[4:8]))
				h := int(binary.BigEndian.Uint32(payload[8:12]))
				if w > bestW {
					bestW = w
				}
				if h > bestH {
					bestH = h
				}
				found = true
			}
		case "meta":
			if len(payload) > 4 {
				if w, h, ok := scanBMFFIspe(payload[4:], depth+1); ok {
					if w > bestW {
						bestW = w
					}
					if h > bestH {
						bestH = h
					}
					found = true
				}
			}
		case "iprp", "ipco":
			if w, h, ok := scanBMFFIspe(payload, depth+1); ok {
				if w > bestW {
					bestW = w
				}
				if h > bestH {
					bestH = h
				}
				found = true
			}
		}
		off += boxSize
	}
	return bestW, bestH, found && bestW > 0 && bestH > 0
}

func decodeWebPBounds(data []byte) (int, int, bool) {
	if !isWebP(data) || len(data) < 30 {
		return 0, 0, false
	}
	chunk := string(data[12:16])
	switch chunk {
	case "VP8X":
		w := 1 + int(data[24]) + (int(data[25]) << 8) + (int(data[26]) << 16)
		h := 1 + int(data[27]) + (int(data[28]) << 8) + (int(data[29]) << 16)
		return w, h, true
	case "VP8L":
		if data[20] != 0x2F || len(data) < 25 {
			return 0, 0, false
		}
		b0, b1, b2, b3 := uint32(data[21]), uint32(data[22]), uint32(data[23]), uint32(data[24])
		bits := b0 | (b1 << 8) | (b2 << 16) | (b3 << 24)
		w := int(bits&0x3FFF) + 1
		h := int((bits>>14)&0x3FFF) + 1
		return w, h, true
	case "VP8 ":
		if len(data) < 30 || data[23] != 0x9D || data[24] != 0x01 || data[25] != 0x2A {
			return 0, 0, false
		}
		w := int(binary.LittleEndian.Uint16(data[26:28]) & 0x3FFF)
		h := int(binary.LittleEndian.Uint16(data[28:30]) & 0x3FFF)
		return w, h, true
	default:
		return 0, 0, false
	}
}
