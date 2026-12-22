package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"srelm-chain/internal/fsutil"
)

const (
	runtimeStateSchemaVersion = 1
	runtimeStateDebounce      = 1500 * time.Millisecond
)

type persistedRuntimeState struct {
	SchemaVersion int                  `json:"schemaVersion"`
	Count         int                  `json:"count"`
	Hidden        bool                 `json:"hidden"`
	SeenEventIDs  []string             `json:"seenEventIDs,omitempty"`
	PaceWindow    *persistedPaceWindow `json:"paceWindow,omitempty"`
	UpdatedAt     int64                `json:"updatedAt"`
}

type runtimeStateStore struct {
	mu       sync.Mutex
	writeMu  sync.Mutex
	path     string
	debounce time.Duration
	timer    *time.Timer
	dirty    bool
	closed   bool
}

var runtimeStore = &runtimeStateStore{debounce: runtimeStateDebounce}

func runtimeStateSnapshot() persistedRuntimeState {
	count, _, hidden := st.Snapshot()
	now := time.Now()
	return persistedRuntimeState{
		SchemaVersion: runtimeStateSchemaVersion,
		Count:         count,
		Hidden:        hidden,
		SeenEventIDs:  seenEventSnapshot(),
		PaceWindow:    st.ExportPace(now),
		UpdatedAt:     now.Unix(),
	}
}

func readRuntimeState(path string) (persistedRuntimeState, error) {
	var state persistedRuntimeState
	data, err := os.ReadFile(path)
	if err != nil {
		return state, err
	}
	if err := json.Unmarshal(data, &state); err != nil {
		return state, err
	}
	if state.SchemaVersion != runtimeStateSchemaVersion {
		return state, fmt.Errorf("unsupported runtime state schema %d", state.SchemaVersion)
	}
	return state, nil
}

func configureRuntimeState(path string) (int, error) {
	runtimeStore.configure(path)
	now := time.Now()
	state, err := readRuntimeState(path)
	if errors.Is(err, os.ErrNotExist) {
		restoreSeenEventIDs(nil)
		st.RestorePace(nil, now)
		st.RestorePersisted(0)
		return 0, nil
	}
	if err != nil {
		backup := fmt.Sprintf("%s.corrupt-%d.bak", path, now.UnixNano())
		if rerr := os.Rename(path, backup); rerr != nil {
			if raw, readErr := os.ReadFile(path); readErr == nil && len(raw) > 0 {
				_ = os.WriteFile(backup, raw, 0600)
			}
		}
		if prevState, prevErr := readRuntimeState(path + ".prev.bak"); prevErr == nil {
			if prevRaw, rerr := os.ReadFile(path + ".prev.bak"); rerr == nil {
				_ = fsutil.WriteFileAtomic(path, prevRaw, 0600)
			}
			restoreSeenEventIDs(prevState.SeenEventIDs)
			st.RestorePace(prevState.PaceWindow, now)
			st.RestorePersisted(prevState.Count)
			protocolLog("warn", fmt.Sprintf("运行状态文件已损坏（已隔离至 %s），已从上一代备份 .prev.bak 自动恢复", backup))
			return prevState.Count, nil
		}
		restoreSeenEventIDs(nil)
		st.RestorePace(nil, now)
		st.RestorePersisted(0)
		return 0, err
	}
	restoreSeenEventIDs(state.SeenEventIDs)
	st.RestorePace(state.PaceWindow, now)
	if state.Count != 0 {
		st.RestorePersisted(state.Count)
		return state.Count, nil
	}
	st.RestorePersisted(0)
	return 0, nil
}

func scheduleRuntimeStateSave() {
	runtimeStore.schedule()
}

func flushRuntimeState() {
	if err := runtimeStore.flushAndClose(); err != nil {
		protocolLog("error", "保存运行状态失败："+err.Error())
	}
}

func (s *runtimeStateStore) configure(path string) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.timer != nil {
		s.timer.Stop()
	}
	s.path = path
	s.timer = nil
	s.dirty = false
	s.closed = false
}

func (s *runtimeStateStore) schedule() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.path == "" || s.closed {
		return
	}
	s.dirty = true
	if s.timer != nil {
		// Keep the first deadline: frequent changes are coalesced without
		// delaying persistence indefinitely during a busy round.
		return
	}
	delay := s.debounce
	if delay <= 0 {
		delay = runtimeStateDebounce
	}
	s.timer = time.AfterFunc(delay, func() {
		if err := s.flush(false); err != nil {
			protocolLog("error", "保存运行状态失败："+err.Error())
		}
	})
}

func (s *runtimeStateStore) flushAndClose() error {
	return s.flush(true)
}

func (s *runtimeStateStore) flush(closeAfter bool) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	s.mu.Lock()
	if closeAfter {
		s.closed = true
	}
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	if s.path == "" || !s.dirty {
		s.mu.Unlock()
		return nil
	}
	path := s.path
	state := runtimeStateSnapshot()
	s.dirty = false
	s.mu.Unlock()

	data, err := json.MarshalIndent(state, "", "  ")
	if err == nil {
		data = append(data, '\n')
		err = fsutil.WriteFileAtomicWithBackup(path, data, 0600)
	}
	if err == nil {
		return nil
	}

	s.mu.Lock()
	s.dirty = true
	if !closeAfter && !s.closed && s.timer == nil && s.path != "" {
		s.timer = time.AfterFunc(15*time.Second, func() {
			if retryErr := s.flush(false); retryErr != nil {
				protocolLog("error", "保存运行状态失败："+retryErr.Error())
			}
		})
	}
	s.mu.Unlock()
	return fmt.Errorf("写入 %s：%w", path, err)
}
