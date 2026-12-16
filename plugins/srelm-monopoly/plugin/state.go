package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	monopolySchemaVersion = 1
	maxSeenEventIDs       = 1024
	configFileName        = "monopoly-config.json"
	sessionFileName       = "monopoly-session.json"
	legacyStateFileName   = "monopoly-state.json"
)

var ErrRevisionConflict = errors.New("state revision conflict")

var uploadedFontURLPattern = regexp.MustCompile(`^/api/font(?:\?v=\d+)?$`)

func sanitizeUploadedFontURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if uploadedFontURLPattern.MatchString(trimmed) {
		return trimmed
	}
	return ""
}

func sanitizeAppearance(app map[string]any) map[string]any {
	if app == nil {
		return defaultAppearance()
	}
	if rawURL, exists := app["uploadedFontUrl"]; exists {
		if str, ok := rawURL.(string); ok {
			app["uploadedFontUrl"] = sanitizeUploadedFontURL(str)
		} else {
			app["uploadedFontUrl"] = ""
		}
	}
	return app
}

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

type MonopolyConfig struct {
	SchemaVersion int            `json:"schemaVersion"`
	Revision      uint64         `json:"revision"`
	Tiles         []BoardTile    `json:"tiles"`
	GiftRules     []GiftRule     `json:"giftRules"`
	Appearance    map[string]any `json:"appearance"`
	UpdatedAt     int64          `json:"updatedAt"`
}

type MonopolySession struct {
	SchemaVersion    int               `json:"schemaVersion"`
	Revision         uint64            `json:"revision"`
	Players          []Player          `json:"players"`
	SelectedPlayerId *string           `json:"selectedPlayerId"`
	Logs             []ActivityLogItem `json:"logs"`
	LastRoll         json.RawMessage   `json:"lastRoll"`
	SeenEventIDs     []string          `json:"seenEventIDs,omitempty"`
	UpdatedAt        int64             `json:"updatedAt"`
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
	ConfigRevision   uint64            `json:"configRevision,omitempty"`
	SessionRevision  uint64            `json:"sessionRevision,omitempty"`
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

func newEmptyConfig() MonopolyConfig {
	return MonopolyConfig{
		SchemaVersion: monopolySchemaVersion,
		Revision:      1,
		Tiles:         []BoardTile{},
		GiftRules:     []GiftRule{},
		Appearance:    defaultAppearance(),
		UpdatedAt:     time.Now().UnixMilli(),
	}
}

func newEmptySession() MonopolySession {
	return MonopolySession{
		SchemaVersion:    monopolySchemaVersion,
		Revision:         1,
		Players:          []Player{},
		SelectedPlayerId: nil,
		Logs:             []ActivityLogItem{},
		LastRoll:         json.RawMessage("null"),
		SeenEventIDs:     nil,
		UpdatedAt:        time.Now().UnixMilli(),
	}
}

func normalizeConfig(cfg MonopolyConfig) MonopolyConfig {
	cfg.SchemaVersion = monopolySchemaVersion
	if cfg.Revision == 0 {
		cfg.Revision = 1
	}
	if cfg.Tiles == nil {
		cfg.Tiles = []BoardTile{}
	}
	if len(cfg.Tiles) > 60 {
		cfg.Tiles = cfg.Tiles[:60]
	}
	if cfg.GiftRules == nil {
		cfg.GiftRules = []GiftRule{}
	}
	cfg.Appearance = sanitizeAppearance(cfg.Appearance)
	if cfg.UpdatedAt <= 0 {
		cfg.UpdatedAt = time.Now().UnixMilli()
	}
	return cfg
}

func normalizeSession(sess MonopolySession) MonopolySession {
	sess.SchemaVersion = monopolySchemaVersion
	if sess.Revision == 0 {
		sess.Revision = 1
	}
	if sess.Players == nil {
		sess.Players = []Player{}
	}
	if sess.Logs == nil {
		sess.Logs = []ActivityLogItem{}
	}
	if len(sess.Logs) > 40 {
		sess.Logs = sess.Logs[:40]
	}
	if len(sess.LastRoll) == 0 {
		sess.LastRoll = json.RawMessage("null")
	}
	if sess.UpdatedAt <= 0 {
		sess.UpdatedAt = time.Now().UnixMilli()
	}
	return sess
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
	st.Appearance = sanitizeAppearance(st.Appearance)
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
	mu          sync.RWMutex
	configPath  string
	sessionPath string
	legacyPath  string
	hasSaved    bool
	config      MonopolyConfig
	session     MonopolySession
	deduper     *eventDeduper
	seenDirty   bool
	logFn       func(level, msg string)
}

func newStateStore(dataDir string) *stateStore {
	return newStateStoreWithLogger(dataDir, nil)
}

func newStateStoreWithLogger(dataDir string, logFn func(level, msg string)) *stateStore {
	if logFn == nil {
		logFn = func(string, string) {}
	}
	store := &stateStore{
		configPath:  filepath.Join(dataDir, configFileName),
		sessionPath: filepath.Join(dataDir, sessionFileName),
		legacyPath:  filepath.Join(dataDir, legacyStateFileName),
		config:      newEmptyConfig(),
		session:     newEmptySession(),
		deduper:     newEventDeduper(),
		logFn:       logFn,
	}
	store.loadOrInit()
	return store
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func readMonopolyConfigFile(path string) (MonopolyConfig, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return MonopolyConfig{}, err
	}
	var cfg MonopolyConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return MonopolyConfig{}, err
	}
	if cfg.SchemaVersion != monopolySchemaVersion {
		return MonopolyConfig{}, fmt.Errorf("unsupported config schemaVersion %d", cfg.SchemaVersion)
	}
	return normalizeConfig(cfg), nil
}

func readMonopolySessionFile(path string) (MonopolySession, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return MonopolySession{}, err
	}
	var sess MonopolySession
	if err := json.Unmarshal(raw, &sess); err != nil {
		return MonopolySession{}, err
	}
	if sess.SchemaVersion != monopolySchemaVersion {
		return MonopolySession{}, fmt.Errorf("unsupported session schemaVersion %d", sess.SchemaVersion)
	}
	return normalizeSession(sess), nil
}

func (s *stateStore) loadOrInit() {
	s.mu.Lock()
	defer s.mu.Unlock()

	hasConfig := fileExists(s.configPath)
	hasSession := fileExists(s.sessionPath)
	hasLegacy := fileExists(s.legacyPath)

	var legacyNorm *GameState
	if hasLegacy && (!hasConfig || !hasSession) {
		raw, err := os.ReadFile(s.legacyPath)
		if err == nil && len(raw) > 0 {
			var legacy GameState
			if uerr := json.Unmarshal(raw, &legacy); uerr == nil {
				norm := normalizeGameState(legacy)
				legacyNorm = &norm
			} else if bak, berr := backupCorruptFile(s.legacyPath); berr != nil {
				s.logFn("error", fmt.Sprintf("旧版状态文件 %s 已损坏且备份失败：%v", legacyStateFileName, berr))
			} else {
				s.logFn("error", fmt.Sprintf("旧版状态文件 %s 已损坏，已备份至 %s，将使用默认配置启动", legacyStateFileName, filepath.Base(bak)))
			}
		} else if err != nil {
			s.logFn("error", fmt.Sprintf("读取旧版状态文件 %s 失败：%v", legacyStateFileName, err))
		} else if bak, berr := backupCorruptFile(s.legacyPath); berr == nil {
			s.logFn("error", fmt.Sprintf("旧版状态文件 %s 为空，已备份至 %s，将使用默认配置启动", legacyStateFileName, filepath.Base(bak)))
		}
	}

	configReady := false
	sessionReady := false

	// 加载配置文件（缺失时若有合法旧版文件则迁入配置，否则初始化默认；损坏备份后仅重置配置部分）
	if hasConfig {
		cfg, err := readMonopolyConfigFile(s.configPath)
		if err != nil {
			if bak, berr := backupCorruptFile(s.configPath); berr != nil {
				s.logFn("error", fmt.Sprintf("配置文件 %s 已损坏且备份失败：%v，已恢复默认配置", configFileName, berr))
			} else {
				s.logFn("error", fmt.Sprintf("配置文件 %s 已损坏（%v），原文件已备份为 %s，已恢复默认配置", configFileName, err, filepath.Base(bak)))
			}
			if savedCfg, werr := s.persistConfigCandidateLocked(newEmptyConfig()); werr != nil {
				s.logFn("error", "写入默认配置文件失败："+werr.Error())
				s.config = newEmptyConfig()
			} else {
				s.config = savedCfg
			}
		} else {
			s.config = cfg
			configReady = true
		}
	} else {
		initCfg := newEmptyConfig()
		if legacyNorm != nil {
			initCfg = normalizeConfig(MonopolyConfig{
				SchemaVersion: monopolySchemaVersion,
				Revision:      1,
				Tiles:         legacyNorm.Tiles,
				GiftRules:     legacyNorm.GiftRules,
				Appearance:    legacyNorm.Appearance,
				UpdatedAt:     legacyNorm.UpdatedAt,
			})
		}
		if savedCfg, werr := s.persistConfigCandidateLocked(initCfg); werr != nil {
			s.logFn("error", "初始化配置文件失败："+werr.Error())
			s.config = initCfg
		} else {
			s.config = savedCfg
			configReady = true
		}
	}

	// 加载对局状态文件（缺失时若有合法旧版文件则迁入对局进度，否则初始化默认；损坏备份后仅重置对局状态）
	if hasSession {
		sess, err := readMonopolySessionFile(s.sessionPath)
		if err != nil {
			if bak, berr := backupCorruptFile(s.sessionPath); berr != nil {
				s.logFn("error", fmt.Sprintf("对局状态文件 %s 已损坏且备份失败：%v，已重置对局进度", sessionFileName, berr))
			} else {
				s.logFn("error", fmt.Sprintf("对局状态文件 %s 已损坏（%v），原文件已备份为 %s，已重置对局进度（棋盘与礼物规则已保留）", sessionFileName, err, filepath.Base(bak)))
			}
			s.deduper.Restore(nil)
			if savedSess, werr := s.persistSessionCandidateLocked(newEmptySession()); werr != nil {
				s.logFn("error", "写入默认对局状态文件失败："+werr.Error())
				s.session = newEmptySession()
			} else {
				s.session = savedSess
				s.seenDirty = false
			}
		} else {
			s.session = sess
			s.deduper.Restore(sess.SeenEventIDs)
			sessionReady = true
		}
	} else {
		initSess := newEmptySession()
		if legacyNorm != nil {
			initSess = normalizeSession(MonopolySession{
				SchemaVersion:    monopolySchemaVersion,
				Revision:         1,
				Players:          legacyNorm.Players,
				SelectedPlayerId: legacyNorm.SelectedPlayerId,
				Logs:             legacyNorm.Logs,
				LastRoll:         legacyNorm.LastRoll,
				UpdatedAt:        legacyNorm.UpdatedAt,
			})
		}
		s.deduper.Restore(nil)
		if savedSess, werr := s.persistSessionCandidateLocked(initSess); werr != nil {
			s.logFn("error", "初始化对局状态文件失败："+werr.Error())
			s.session = initSess
		} else {
			s.session = savedSess
			s.seenDirty = false
			sessionReady = true
		}
	}

	if legacyNorm != nil && configReady && sessionReady {
		migratedPath := s.legacyPath + ".migrated.bak"
		if rerr := os.Rename(s.legacyPath, migratedPath); rerr != nil {
			s.logFn("warn", "重命名旧版状态文件失败："+rerr.Error())
		} else {
			s.logFn("info", "已自动将旧版 monopoly-state.json 拆分为配置与对局文件")
		}
	}

	s.hasSaved = true
}

func (s *stateStore) snapshotLocked() GameState {
	updatedAt := s.config.UpdatedAt
	if s.session.UpdatedAt > updatedAt {
		updatedAt = s.session.UpdatedAt
	}
	merged := GameState{
		Tiles:            s.config.Tiles,
		Players:          s.session.Players,
		SelectedPlayerId: s.session.SelectedPlayerId,
		GiftRules:        s.config.GiftRules,
		Appearance:       s.config.Appearance,
		Logs:             s.session.Logs,
		LastRoll:         s.session.LastRoll,
		UpdatedAt:        updatedAt,
		ConfigRevision:   s.config.Revision,
		SessionRevision:  s.session.Revision,
	}
	return cloneGameState(merged)
}

func (s *stateStore) Snapshot() (GameState, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.snapshotLocked(), s.hasSaved
}

// AcceptEvent checks whether an incoming event ID is fresh and records it in
// the bounded deduplication window. Seen IDs are persisted with the session
// state and flushed cleanly on shutdown.
func (s *stateStore) AcceptEvent(id string) bool {
	if !s.deduper.Accept(id) {
		return false
	}
	if strings.TrimSpace(id) != "" {
		s.mu.Lock()
		s.seenDirty = true
		s.mu.Unlock()
	}
	return true
}

// Flush persists dirty seen-event IDs without bumping session revision.
func (s *stateStore) Flush() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.seenDirty {
		return nil
	}
	return s.persistSessionLocked()
}

func (s *stateStore) UpdateConfig(nextCfg MonopolyConfig, baseRevision uint64) (GameState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.hasSaved && (baseRevision == 0 || baseRevision != s.config.Revision) {
		return s.snapshotLocked(), ErrRevisionConflict
	}

	nowMs := time.Now().UnixMilli()
	nextCfg.Revision = s.config.Revision + 1
	nextCfg.UpdatedAt = nowMs
	savedCfg, err := s.persistConfigCandidateLocked(nextCfg)
	if err != nil {
		return s.snapshotLocked(), err
	}
	s.config = savedCfg
	s.hasSaved = true

	// 若新棋盘非空且格数缩小导致现有玩家位置越界，仅钳制玩家坐标并更新 session；空棋盘（如配置清空/损坏重置）时保留原坐标
	if len(s.config.Tiles) > 0 && len(s.session.Players) > 0 {
		maxPos := len(s.config.Tiles) - 1
		nextSess := s.session
		nextSess.Players = append([]Player(nil), s.session.Players...)
		clamped := false
		for i := range nextSess.Players {
			if nextSess.Players[i].Position < 0 {
				nextSess.Players[i].Position = 0
				clamped = true
			} else if nextSess.Players[i].Position > maxPos {
				nextSess.Players[i].Position = maxPos
				clamped = true
			}
		}
		if clamped {
			nextSess.Revision++
			nextSess.UpdatedAt = nowMs
			savedSess, serr := s.persistSessionCandidateLocked(nextSess)
			if serr != nil {
				return s.snapshotLocked(), serr
			}
			s.session = savedSess
			s.seenDirty = false
		}
	}

	return s.snapshotLocked(), nil
}

func (s *stateStore) UpdateSession(nextSess MonopolySession, baseRevision uint64) (GameState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.hasSaved && (baseRevision == 0 || baseRevision != s.session.Revision) {
		return s.snapshotLocked(), ErrRevisionConflict
	}

	nowMs := time.Now().UnixMilli()
	nextSess.Revision = s.session.Revision + 1
	nextSess.UpdatedAt = nowMs
	savedSess, err := s.persistSessionCandidateLocked(nextSess)
	if err != nil {
		return s.snapshotLocked(), err
	}
	s.session = savedSess
	s.seenDirty = false
	s.hasSaved = true
	return s.snapshotLocked(), nil
}

func (s *stateStore) SetStateRawChecked(raw json.RawMessage, baseConfigRev, baseSessionRev uint64, force bool) (GameState, error) {
	var parsed GameState
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return GameState{}, err
	}
	normalized := normalizeGameState(parsed)
	nowMs := time.Now().UnixMilli()

	s.mu.Lock()
	defer s.mu.Unlock()

	if !force && s.hasSaved {
		if baseConfigRev == 0 || baseConfigRev != s.config.Revision ||
			baseSessionRev == 0 || baseSessionRev != s.session.Revision {
			return s.snapshotLocked(), ErrRevisionConflict
		}
	}

	nextCfg := normalizeConfig(MonopolyConfig{
		SchemaVersion: monopolySchemaVersion,
		Revision:      s.config.Revision + 1,
		Tiles:         normalized.Tiles,
		GiftRules:     normalized.GiftRules,
		Appearance:    normalized.Appearance,
		UpdatedAt:     nowMs,
	})
	nextSess := normalizeSession(MonopolySession{
		SchemaVersion:    monopolySchemaVersion,
		Revision:         s.session.Revision + 1,
		Players:          normalized.Players,
		SelectedPlayerId: normalized.SelectedPlayerId,
		Logs:             normalized.Logs,
		LastRoll:         normalized.LastRoll,
		UpdatedAt:        nowMs,
	})

	savedCfg, err := s.persistConfigCandidateLocked(nextCfg)
	if err != nil {
		return s.snapshotLocked(), err
	}
	s.config = savedCfg
	s.hasSaved = true

	savedSess, err := s.persistSessionCandidateLocked(nextSess)
	if err != nil {
		return s.snapshotLocked(), err
	}
	s.session = savedSess
	s.seenDirty = false
	return s.snapshotLocked(), nil
}

func (s *stateStore) SetStateRaw(raw json.RawMessage) (GameState, error) {
	return s.SetStateRawChecked(raw, 0, 0, true)
}

func (s *stateStore) ResetProgress() (GameState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	nowMs := time.Now().UnixMilli()
	nextSess := s.session
	nextSess.Players = []Player{}
	nextSess.SelectedPlayerId = nil
	nextSess.LastRoll = json.RawMessage("null")
	nextSess.Logs = []ActivityLogItem{
		{
			ID:      fmt.Sprintf("log-reset-%d", time.Now().UnixNano()),
			Type:    "system",
			Message: "已在底座重置本局玩家位置与剩余次数",
			TS:      nowMs,
		},
	}
	nextSess.Revision++
	nextSess.UpdatedAt = nowMs

	savedSess, err := s.persistSessionCandidateLocked(nextSess)
	if err != nil {
		return s.snapshotLocked(), err
	}
	s.session = savedSess
	s.seenDirty = false
	s.hasSaved = true
	return s.snapshotLocked(), nil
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
	for _, rule := range s.config.GiftRules {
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
	for i := range s.session.Players {
		if s.session.Players[i].UID == uid {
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
	nextSess := s.session
	nextSess.Players = append([]Player(nil), s.session.Players...)
	nextSess.Logs = append([]ActivityLogItem(nil), s.session.Logs...)

	if addedRolls > 0 {
		changed = true
		if playerIdx >= 0 {
			p := &nextSess.Players[playerIdx]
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
			nextSess.Players = append(nextSess.Players, newPlayer)
			if nextSess.SelectedPlayerId == nil || *nextSess.SelectedPlayerId == "" {
				selected := pid
				nextSess.SelectedPlayerId = &selected
			}
		}

		logEntry := ActivityLogItem{
			ID:      fmt.Sprintf("log-gift-%d", time.Now().UnixNano()),
			Type:    "gift",
			Message: fmt.Sprintf("%s 投喂「%s」，获得 +%d 次摇骰机会", uname, giftDisplay, addedRolls),
			TS:      nowMs,
		}
		nextSess.Logs = append([]ActivityLogItem{logEntry}, nextSess.Logs...)
		if len(nextSess.Logs) > 40 {
			nextSess.Logs = nextSess.Logs[:40]
		}
	} else if playerIdx >= 0 {
		// 即使未命中加次规则，若已有玩家更换了头像或昵称也顺便更新
		p := &nextSess.Players[playerIdx]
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
		return s.snapshotLocked(), false, 0, nil
	}

	nextSess.Revision++
	nextSess.UpdatedAt = nowMs
	savedSess, err := s.persistSessionCandidateLocked(nextSess)
	if err != nil {
		return s.snapshotLocked(), false, 0, err
	}
	s.session = savedSess
	s.seenDirty = false
	s.hasSaved = true
	return s.snapshotLocked(), true, addedRolls, nil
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

	nextSess := s.session
	nextSess.Players = append([]Player(nil), s.session.Players...)
	changed := false
	for i := range nextSess.Players {
		if nextSess.Players[i].UID != uid {
			continue
		}
		if uname != "" && nextSess.Players[i].Name != uname {
			nextSess.Players[i].Name = uname
			changed = true
		}
		if proxyFace != "" && nextSess.Players[i].AvatarUrl != proxyFace {
			nextSess.Players[i].AvatarUrl = proxyFace
			changed = true
		}
	}
	if !changed {
		return GameState{}, false, nil
	}
	nextSess.Revision++
	nextSess.UpdatedAt = time.Now().UnixMilli()
	savedSess, err := s.persistSessionCandidateLocked(nextSess)
	if err != nil {
		return GameState{}, false, err
	}
	s.session = savedSess
	s.seenDirty = false
	s.hasSaved = true
	return s.snapshotLocked(), true, nil
}

func (s *stateStore) StatsSnapshot() (tiles, players, totalRollsLeft int) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	tiles = len(s.config.Tiles)
	players = len(s.session.Players)
	for _, p := range s.session.Players {
		totalRollsLeft += p.RollsLeft
	}
	return tiles, players, totalRollsLeft
}

func (s *stateStore) persistConfigCandidateLocked(cfg MonopolyConfig) (MonopolyConfig, error) {
	normalized := normalizeConfig(cfg)
	data, err := json.MarshalIndent(normalized, "", "  ")
	if err != nil {
		return MonopolyConfig{}, err
	}
	if err := writeFileAtomic(s.configPath, append(data, '\n'), 0600); err != nil {
		return MonopolyConfig{}, err
	}
	return normalized, nil
}

func (s *stateStore) persistSessionCandidateLocked(sess MonopolySession) (MonopolySession, error) {
	normalized := normalizeSession(sess)
	normalized.SeenEventIDs = s.deduper.Snapshot()
	data, err := json.MarshalIndent(normalized, "", "  ")
	if err != nil {
		return MonopolySession{}, err
	}
	if err := writeFileAtomic(s.sessionPath, append(data, '\n'), 0600); err != nil {
		return MonopolySession{}, err
	}
	return normalized, nil
}

func (s *stateStore) persistSessionLocked() error {
	savedSess, err := s.persistSessionCandidateLocked(s.session)
	if err != nil {
		return err
	}
	s.session = savedSess
	s.seenDirty = false
	return nil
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
	cutoff := now.Add(-24 * time.Hour)
	for len(d.order) > 0 && d.order[0].at.Before(cutoff) {
		delete(d.seen, d.order[0].id)
		d.order = d.order[1:]
	}
	if _, exists := d.seen[id]; exists {
		return false
	}
	d.seen[id] = now
	d.order = append(d.order, seenEventRecord{id: id, at: now})
	for len(d.order) > maxSeenEventIDs {
		delete(d.seen, d.order[0].id)
		d.order = d.order[1:]
	}
	return true
}

func (d *eventDeduper) Snapshot() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.order) == 0 {
		return nil
	}
	out := make([]string, len(d.order))
	for i, rec := range d.order {
		out[i] = rec.id
	}
	return out
}

func (d *eventDeduper) Restore(ids []string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.seen = make(map[string]time.Time, maxSeenEventIDs)
	d.order = d.order[:0]
	now := time.Now()
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, exists := d.seen[id]; exists {
			continue
		}
		d.seen[id] = now
		d.order = append(d.order, seenEventRecord{id: id, at: now})
		for len(d.order) > maxSeenEventIDs {
			delete(d.seen, d.order[0].id)
			d.order = d.order[1:]
		}
	}
}
