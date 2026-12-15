package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	StateFileName = "game-state.json"
	DropsDirName  = "drops"
	MaxStateBytes = 2 << 20
	MaxDropBytes  = 5 << 20
	MaxDropsCount = 64
)

var (
	validDropIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	ErrInvalidDropID   = errors.New("storage: invalid drop id")
	ErrDropNotFound    = errors.New("storage: drop not found")
	ErrDropTooLarge    = errors.New("storage: drop image exceeds 5 MiB limit")
	ErrTooManyDrops    = errors.New("storage: drop count exceeds limit")
	ErrInvalidImage    = errors.New("storage: data is not a supported image")
	ErrStateTooLarge   = errors.New("storage: state exceeds 2 MiB limit")
	ErrInvalidJSON     = errors.New("storage: invalid json payload")
)

type StateDoc struct {
	Save        json.RawMessage `json:"save,omitempty"`
	Settings    json.RawMessage `json:"settings,omitempty"`
	CustomDrops json.RawMessage `json:"customDrops,omitempty"`
	UpdatedAt   string          `json:"updatedAt,omitempty"`
}

func (d StateDoc) HasAny() bool {
	return len(d.Save) > 0 || len(d.Settings) > 0 || len(d.CustomDrops) > 0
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
	Save        RawPatchField `json:"save"`
	Settings    RawPatchField `json:"settings"`
	CustomDrops RawPatchField `json:"customDrops"`
}

type DropMeta struct {
	ID          string `json:"id"`
	ContentType string `json:"contentType"`
	Size        int64  `json:"size"`
	UpdatedAt   string `json:"updatedAt"`
}

type Store struct {
	mu       sync.Mutex
	dir      string
	dropsDir string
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
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return StateDoc{}, false, nil
		}
		return StateDoc{}, false, fmt.Errorf("storage: read state: %w", err)
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	if len(bytes.TrimSpace(raw)) == 0 {
		return StateDoc{}, false, nil
	}
	var doc StateDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return StateDoc{}, false, fmt.Errorf("storage: decode state: %w", err)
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
	return doc, doc.HasAny(), nil
}

func (s *Store) PatchState(patch StatePatch) (StateDoc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	current, _, err := s.loadStateLocked()
	if err != nil {
		current = StateDoc{}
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
	current.UpdatedAt = time.Now().UTC().Format(time.RFC3339)

	encoded, err := json.Marshal(current)
	if err != nil {
		return StateDoc{}, fmt.Errorf("storage: encode state: %w", err)
	}
	if len(encoded) > MaxStateBytes {
		return StateDoc{}, ErrStateTooLarge
	}
	if err := writeFileAtomic(filepath.Join(s.dir, StateFileName), encoded, 0o600); err != nil {
		return StateDoc{}, err
	}
	return current, nil
}

func ValidateDropID(id string) error {
	if !validDropIDPattern.MatchString(id) {
		return ErrInvalidDropID
	}
	return nil
}

func detectImageContentType(declared string, data []byte) (string, bool) {
	if len(data) == 0 {
		return "", false
	}
	sniffed := strings.ToLower(strings.TrimSpace(strings.Split(http.DetectContentType(data), ";")[0]))
	if strings.HasPrefix(sniffed, "image/") && sniffed != "image/svg+xml" {
		return sniffed, true
	}
	// http.DetectContentType in some Go builds returns application/octet-stream for AVIF/ICO edge cases,
	// while WebP/PNG/GIF/JPEG/BMP return image/*. Allow explicit image/* only for safe raster formats
	// if magic header is explicitly recognized as WebP/AVIF.
	decl := strings.ToLower(strings.TrimSpace(strings.Split(declared, ";")[0]))
	if isWebP(data) {
		return "image/webp", true
	}
	if decl == "image/avif" && isAVIF(data) {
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
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("storage: close temp %s: %w", base, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("storage: rename %s: %w", base, err)
	}
	cleanup = false
	return nil
}
