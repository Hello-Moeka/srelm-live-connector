package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

var playerAccentPalette = []string{
	"#ff4d8d",
	"#7c5cff",
	"#0ea5e9",
	"#14b8a6",
	"#f59e0b",
	"#ec4899",
	"#6366f1",
	"#10b981",
}

func pickAccentByUID(uid int64) string {
	if uid < 0 {
		uid = -uid
	}
	return playerAccentPalette[int(uid%int64(len(playerAccentPalette)))]
}

type BoardTile struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Subtitle    string `json:"subtitle,omitempty"`
	Badge       string `json:"badge,omitempty"`
	Tint        string `json:"tint,omitempty"`
	ActionType  string `json:"actionType"`
	ActionSteps int    `json:"actionSteps,omitempty"`
	IsStart     bool   `json:"isStart,omitempty"`
	IsFinish    bool   `json:"isFinish,omitempty"`
}

type Player struct {
	ID              string `json:"id"`
	UID             int64  `json:"uid"`
	Name            string `json:"name"`
	AvatarUrl       string `json:"avatarUrl,omitempty"`
	CustomAvatarUrl string `json:"customAvatarUrl,omitempty"`
	AccentColor     string `json:"accentColor"`
	Position        int    `json:"position"`
	Laps            int    `json:"laps"`
	RollsLeft       int    `json:"rollsLeft"`
	TotalRolls      int    `json:"totalRolls"`
	LastGiftText    string `json:"lastGiftText,omitempty"`
	JoinedAt        int64  `json:"joinedAt"`
}

type GiftRule struct {
	ID           string `json:"id"`
	MatchType    string `json:"matchType"`
	GiftName     string `json:"giftName"`
	RollsPerUnit int    `json:"rollsPerUnit"`
	Enabled      bool   `json:"enabled"`
}

type ActivityLogItem struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Message string `json:"message"`
	Detail  string `json:"detail,omitempty"`
	TS      int64  `json:"ts"`
}

type GameState struct {
	Tiles            []BoardTile       `json:"tiles"`
	Players          []Player          `json:"players"`
	SelectedPlayerId *string           `json:"selectedPlayerId"`
	GiftRules        []GiftRule        `json:"giftRules"`
	Appearance       map[string]any    `json:"appearance"`
	Logs             []ActivityLogItem `json:"logs"`
	LastRoll         json.RawMessage   `json:"lastRoll"`
	UpdatedAt        int64             `json:"updatedAt"`
}

func defaultAppearance() map[string]any {
	return map[string]any{
		"overlayOpacity": 86,
		"backdropBlur":   8,
		"uiStyle":        "candy-pop",
		"palettePreset":  "strawberry-milk",
		"palette": map[string]any{
			"accent":          "#ff4d8d",
			"accentSecondary": "#f43f5e",
			"cardBg":          "#fffaff",
			"frameBg":         "#ffebf5",
			"textMain":        "#3b1945",
			"arrowColor":      "#ff4d8d",
		},
		"fontScale":             100,
		"fontPreset":            "yahei",
		"customFontName":        "",
		"uploadedFontUrl":       "",
		"uploadedFontFileName":  "",
		"colorfulTiles":         true,
		"strongTextOutline":     true,
		"showGiftRuleBar":       true,
		"showTileSubtitle":      false,
		"showDirectionArrows":   true,
		"previewBackdrop":       "vtuber",
		"showOverlayPlayerList": true,
		"diceSides":             6,
		"overflowRule":          "wrap_to_start",
		"allowChainEffects":     true,
	}
}

func newEmptyGameState() GameState {
	return GameState{
		Tiles:            []BoardTile{},
		Players:          []Player{},
		SelectedPlayerId: nil,
		GiftRules:        []GiftRule{},
		Appearance:       defaultAppearance(),
		Logs:             []ActivityLogItem{},
		LastRoll:         json.RawMessage("null"),
		UpdatedAt:        time.Now().UnixMilli(),
	}
}

func normalizeGameState(st GameState) GameState {
	if st.Tiles == nil {
		st.Tiles = []BoardTile{}
	}
	if len(st.Tiles) > 60 {
		st.Tiles = st.Tiles[:60]
	}
	if st.Players == nil {
		st.Players = []Player{}
	}
	if st.GiftRules == nil {
		st.GiftRules = []GiftRule{}
	}
	if st.Appearance == nil {
		st.Appearance = defaultAppearance()
	}
	if st.Logs == nil {
		st.Logs = []ActivityLogItem{}
	}
	if len(st.LastRoll) == 0 {
		st.LastRoll = json.RawMessage("null")
	}
	if st.UpdatedAt <= 0 {
		st.UpdatedAt = time.Now().UnixMilli()
	}
	return st
}

type stateStore struct {
	mu       sync.RWMutex
	filePath string
	hasSaved bool
	state    GameState
}

func newStateStore(dataDir string) *stateStore {
	filePath := filepath.Join(dataDir, "monopoly-state.json")
	store := &stateStore{
		filePath: filePath,
		state:    newEmptyGameState(),
	}
	if raw, err := os.ReadFile(filePath); err == nil && len(raw) > 0 {
		var loaded GameState
		if json.Unmarshal(raw, &loaded) == nil {
			store.state = normalizeGameState(loaded)
			store.hasSaved = true
		}
	}
	return store
}

func (s *stateStore) Snapshot() (GameState, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneGameState(s.state), s.hasSaved
}

func (s *stateStore) SetStateRaw(raw json.RawMessage) (GameState, error) {
	var parsed GameState
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return GameState{}, err
	}
	normalized := normalizeGameState(parsed)
	normalized.UpdatedAt = time.Now().UnixMilli()

	s.mu.Lock()
	s.state = normalized
	s.hasSaved = true
	snapshot := cloneGameState(s.state)
	err := s.persistLocked()
	s.mu.Unlock()
	return snapshot, err
}

func (s *stateStore) ResetProgress() (GameState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := cloneGameState(s.state)
	next.Players = []Player{}
	next.SelectedPlayerId = nil
	next.LastRoll = json.RawMessage("null")
	next.Logs = []ActivityLogItem{
		{
			ID:      fmt.Sprintf("log-reset-%d", time.Now().UnixNano()),
			Type:    "system",
			Message: "已在底座重置本局玩家位置与剩余次数",
			TS:      time.Now().UnixMilli(),
		},
	}
	next.UpdatedAt = time.Now().UnixMilli()
	s.state = next
	s.hasSaved = true
	err := s.persistLocked()
	return cloneGameState(s.state), err
}

// ApplyGiftEvent 将来自 Srelm 底座的礼物事件匹配玩家与规则并更新头像和次数。
func (s *stateStore) ApplyGiftEvent(uid int64, uname, face, giftName, blindGiftName string, quantity int64) (GameState, bool, int, error) {
	if uid <= 0 {
		return GameState{}, false, 0, nil
	}
	uname = strings.TrimSpace(uname)
	if uname == "" {
		uname = fmt.Sprintf("观众%d", uid)
	}
	if quantity <= 0 {
		quantity = 1
	}

	proxyFace := BuildProxyAvatarURL(face)
	giftNorm := strings.ToLower(strings.TrimSpace(giftName))
	blindNorm := strings.ToLower(strings.TrimSpace(blindGiftName))

	s.mu.Lock()
	defer s.mu.Unlock()

	addedPerUnit := 0
	for _, rule := range s.state.GiftRules {
		if !rule.Enabled || rule.RollsPerUnit <= 0 {
			continue
		}
		target := strings.ToLower(strings.TrimSpace(rule.GiftName))
		if target == "" {
			continue
		}
		matched := false
		switch rule.MatchType {
		case "blindGiftName":
			matched = blindNorm != "" && blindNorm == target
		case "giftName":
			matched = giftNorm == target
		default:
			matched = (blindNorm != "" && blindNorm == target) || giftNorm == target
		}
		if matched && rule.RollsPerUnit > addedPerUnit {
			addedPerUnit = rule.RollsPerUnit
		}
	}

	addedRolls := addedPerUnit * int(quantity)
	playerIdx := -1
	for i := range s.state.Players {
		if s.state.Players[i].UID == uid {
			playerIdx = i
			break
		}
	}

	giftDisplay := strings.TrimSpace(giftName)
	if blind := strings.TrimSpace(blindGiftName); blind != "" {
		giftDisplay = blind + "·" + giftDisplay
	}
	if quantity > 1 {
		giftDisplay = fmt.Sprintf("%s ×%d", giftDisplay, quantity)
	}

	changed := false
	nowMs := time.Now().UnixMilli()

	if addedRolls > 0 {
		changed = true
		if playerIdx >= 0 {
			p := &s.state.Players[playerIdx]
			p.Name = uname
			if proxyFace != "" {
				p.AvatarUrl = proxyFace
			}
			p.RollsLeft += addedRolls
			p.LastGiftText = giftDisplay
		} else {
			pid := "p-" + strconv.FormatInt(uid, 10)
			newPlayer := Player{
				ID:           pid,
				UID:          uid,
				Name:         uname,
				AvatarUrl:    proxyFace,
				AccentColor:  pickAccentByUID(uid),
				Position:     0,
				Laps:         0,
				RollsLeft:    addedRolls,
				TotalRolls:   0,
				LastGiftText: giftDisplay,
				JoinedAt:     nowMs,
			}
			s.state.Players = append(s.state.Players, newPlayer)
			if s.state.SelectedPlayerId == nil || *s.state.SelectedPlayerId == "" {
				selected := pid
				s.state.SelectedPlayerId = &selected
			}
		}

		logEntry := ActivityLogItem{
			ID:      fmt.Sprintf("log-gift-%d", time.Now().UnixNano()),
			Type:    "gift",
			Message: fmt.Sprintf("%s 投喂「%s」，获得 +%d 次摇骰机会", uname, giftDisplay, addedRolls),
			TS:      nowMs,
		}
		s.prependLogLocked(logEntry)
	} else if playerIdx >= 0 {
		// 即使未命中加次规则，若已有玩家更换了头像或昵称也顺便更新
		p := &s.state.Players[playerIdx]
		if p.Name != uname {
			p.Name = uname
			changed = true
		}
		if proxyFace != "" && p.AvatarUrl != proxyFace {
			p.AvatarUrl = proxyFace
			changed = true
		}
	}

	if !changed {
		return cloneGameState(s.state), false, 0, nil
	}

	s.state.UpdatedAt = nowMs
	s.hasSaved = true
	err := s.persistLocked()
	return cloneGameState(s.state), true, addedRolls, err
}

// RefreshPlayerIdentity 从弹幕/其他互动事件中为已在棋盘内的玩家刷新昵称与透传头像。
func (s *stateStore) RefreshPlayerIdentity(uid int64, uname, face string) (GameState, bool, error) {
	if uid <= 0 {
		return GameState{}, false, nil
	}
	proxyFace := BuildProxyAvatarURL(face)
	uname = strings.TrimSpace(uname)
	if proxyFace == "" && uname == "" {
		return GameState{}, false, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	changed := false
	for i := range s.state.Players {
		if s.state.Players[i].UID != uid {
			continue
		}
		if uname != "" && s.state.Players[i].Name != uname {
			s.state.Players[i].Name = uname
			changed = true
		}
		if proxyFace != "" && s.state.Players[i].AvatarUrl != proxyFace {
			s.state.Players[i].AvatarUrl = proxyFace
			changed = true
		}
	}
	if !changed {
		return GameState{}, false, nil
	}
	s.state.UpdatedAt = time.Now().UnixMilli()
	s.hasSaved = true
	err := s.persistLocked()
	return cloneGameState(s.state), true, err
}

func (s *stateStore) StatsSnapshot() (tiles, players, totalRollsLeft int) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	tiles = len(s.state.Tiles)
	players = len(s.state.Players)
	for _, p := range s.state.Players {
		totalRollsLeft += p.RollsLeft
	}
	return tiles, players, totalRollsLeft
}

func (s *stateStore) prependLogLocked(entry ActivityLogItem) {
	s.state.Logs = append([]ActivityLogItem{entry}, s.state.Logs...)
	if len(s.state.Logs) > 40 {
		s.state.Logs = s.state.Logs[:40]
	}
}

func (s *stateStore) persistLocked() error {
	data, err := json.Marshal(s.state)
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.filePath)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp := s.filePath + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, s.filePath)
}

func cloneGameState(src GameState) GameState {
	raw, err := json.Marshal(src)
	if err != nil {
		return src
	}
	var dst GameState
	if err := json.Unmarshal(raw, &dst); err != nil {
		return src
	}
	return normalizeGameState(dst)
}

type seenEventRecord struct {
	id string
	at time.Time
}

type eventDeduper struct {
	mu    sync.Mutex
	seen  map[string]time.Time
	order []seenEventRecord
}

func newEventDeduper() *eventDeduper {
	return &eventDeduper{seen: make(map[string]time.Time)}
}

func (d *eventDeduper) Accept(id string) bool {
	if id == "" {
		return true
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	now := time.Now()
	cutoff := now.Add(-2 * time.Minute)
	for len(d.order) > 0 && d.order[0].at.Before(cutoff) {
		delete(d.seen, d.order[0].id)
		d.order = d.order[1:]
	}
	if _, exists := d.seen[id]; exists {
		return false
	}
	d.seen[id] = now
	d.order = append(d.order, seenEventRecord{id: id, at: now})
	for len(d.order) > 1024 {
		delete(d.seen, d.order[0].id)
		d.order = d.order[1:]
	}
	return true
}
