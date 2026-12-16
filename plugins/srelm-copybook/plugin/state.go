package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	stateSchemaVersion    = 1
	maxSeenEvents         = 2048
	maxHistoryWorks       = 50
	maxManualTextRunes    = 2000
	maxCardTargetCount    = 5000
	defaultJudgeMode      = "stroke"
	defaultObsLayout      = "full"
	defaultObsOrientation = "landscape"
	defaultObsTheme       = "transparent"
	defaultInkColor       = "#1b1917"
	defaultFontFamily     = "KaiTi"
	defaultBrushWidth     = 32.0
	defaultCovThreshold   = 0.48
	defaultOutRatioLim    = 0.38
)

type InkPoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
}

type InkStroke struct {
	Points []InkPoint `json:"points"`
	Color  string     `json:"color,omitempty"`
}

type CopybookChar struct {
	ID         string      `json:"id"`
	Char       string      `json:"char"`
	Kind       string      `json:"kind"`     // "hanzi" | "ascii" | "punct"
	Writable   bool        `json:"writable"` // false for punct
	Strokes    int         `json:"strokes,omitempty"`
	Status     string      `json:"status"` // "pending" | "done" | "skipped" | "punct"
	InkStrokes []InkStroke `json:"inkStrokes,omitempty"`
}

type CopybookCard struct {
	ID             string         `json:"id"`
	UID            int64          `json:"uid"`
	UName          string         `json:"uname"`
	Face           string         `json:"face,omitempty"`
	ProxyFace      string         `json:"proxyFace,omitempty"`
	SourceLabel    string         `json:"sourceLabel"`
	TargetCount    int            `json:"targetCount"`
	CollectedCount int            `json:"collectedCount"`
	Collecting     bool           `json:"collecting"`
	CreatedAt      string         `json:"createdAt"`
	UpdatedAt      string         `json:"updatedAt"`
	Chars          []CopybookChar `json:"chars"`
}

type HistoryWork struct {
	ID          string         `json:"id"`
	UID         int64          `json:"uid"`
	UName       string         `json:"uname"`
	Face        string         `json:"face,omitempty"`
	ProxyFace   string         `json:"proxyFace,omitempty"`
	SourceLabel string         `json:"sourceLabel"`
	TargetCount int            `json:"targetCount"`
	DoneCount   int            `json:"doneCount"`
	SkippedCount int           `json:"skippedCount"`
	CreatedAt   string         `json:"createdAt"`
	CompletedAt string         `json:"completedAt"`
	Chars       []CopybookChar `json:"chars"`
}

type CustomFontMeta struct {
	FileName string `json:"fileName"`
	Mime     string `json:"mime"`
	URL      string `json:"url"`
}

type CopybookSettings struct {
	JudgeMode         string  `json:"judgeMode"`         // locked to "stroke" (auto-fallback to coverage for non-Hanzi)
	CoverageThreshold float64 `json:"coverageThreshold"` // 0.25..0.85
	OutRatioLimit     float64 `json:"outRatioLimit"`     // 0.10..0.80
	EnableOutPenalty  bool    `json:"enableOutPenalty"`
	MaxStrokes        int     `json:"maxStrokes"` // 10..30
	BrushWidth        float64 `json:"brushWidth"` // 14..56
	InkColor          string  `json:"inkColor"`
	FontFamily        string  `json:"fontFamily"`
	ShowStrokeGuide   bool    `json:"showStrokeGuide"`
	ObsLayout         string  `json:"obsLayout"`      // "full" | "compact"
	ObsOrientation    string  `json:"obsOrientation"` // "landscape" | "portrait"
	ObsTheme          string  `json:"obsTheme"`       // "transparent" | "paper"
	AlwaysOnTop       bool    `json:"alwaysOnTop"`
}

type PersistedState struct {
	SchemaVersion       int              `json:"schemaVersion"`
	Settings            CopybookSettings `json:"settings"`
	Queue               []CopybookCard   `json:"queue"`
	ActiveCardID        string           `json:"activeCardId"`
	ActiveCharIndex     int              `json:"activeCharIndex"`
	History             []HistoryWork    `json:"history"`
	TotalCompletedChars int64            `json:"totalCompletedChars"`
	SeenEventIDs        []string         `json:"seenEventIds"`
}

type RuntimeSnapshot struct {
	Revision            int64            `json:"revision"`
	Settings            CopybookSettings `json:"settings"`
	Queue               []CopybookCard   `json:"queue"`
	ActiveCardID        string           `json:"activeCardId"`
	ActiveCharIndex     int              `json:"activeCharIndex"`
	History             []HistoryWork    `json:"history"`
	TotalCompletedChars int64            `json:"totalCompletedChars"`
	Rules               []Rule           `json:"rules"`
	CustomFont          *CustomFontMeta  `json:"customFont,omitempty"`
	Clients             int              `json:"clients"`
	EventsReceived      int64            `json:"eventsReceived"`
	WindowVisible       bool             `json:"windowVisible"`
	BrowserSourceURL    string           `json:"browserSourceUrl"`
	IsDesktop           bool             `json:"isDesktop"`
}

type LiveStrokeBroadcast struct {
	Type        string     `json:"type"` // "live_stroke"
	CardID      string     `json:"cardId"`
	CharIndex   int        `json:"charIndex"`
	StrokeIndex int        `json:"strokeIndex"`
	Strokes     []InkStroke `json:"strokes"`
	ActivePoint *InkPoint  `json:"activePoint,omitempty"`
}

type CopybookManager struct {
	mu               sync.Mutex
	dataDir          string
	catalog          *StrokeCatalog
	state            PersistedState
	rulesDoc         EventRulesDocument
	customFont       *CustomFontMeta
	seenSet          map[string]struct{}
	revision         int64
	clients          int
	eventsReceived   int64
	windowVisible    bool
	browserURL       string
	isDesktop        bool
	onBroadcast      func(msgType string, payload any)
	onStatusChanged  func()
	onTopmostChanged func(bool)
	onLog            func(level, msg string)
}

func defaultCopybookSettings() CopybookSettings {
	return CopybookSettings{
		JudgeMode:         defaultJudgeMode,
		CoverageThreshold: defaultCovThreshold,
		OutRatioLimit:     defaultOutRatioLim,
		EnableOutPenalty:  true,
		MaxStrokes:        DefaultStrokeLimit,
		BrushWidth:        defaultBrushWidth,
		InkColor:          defaultInkColor,
		FontFamily:        defaultFontFamily,
		ShowStrokeGuide:   true,
		ObsLayout:         defaultObsLayout,
		ObsOrientation:    defaultObsOrientation,
		ObsTheme:          defaultObsTheme,
		AlwaysOnTop:       false,
	}
}

func normalizeSettings(s CopybookSettings) CopybookSettings {
	// Lock primary mode to stroke-order (mode 2)
	s.JudgeMode = defaultJudgeMode
	if s.CoverageThreshold < 0.25 || s.CoverageThreshold > 0.85 {
		s.CoverageThreshold = defaultCovThreshold
	}
	if s.OutRatioLimit < 0.10 || s.OutRatioLimit > 0.80 {
		s.OutRatioLimit = defaultOutRatioLim
	}
	s.MaxStrokes = clampStrokeLimit(s.MaxStrokes)
	if s.BrushWidth < 14 || s.BrushWidth > 56 {
		s.BrushWidth = defaultBrushWidth
	}
	if strings.TrimSpace(s.InkColor) == "" {
		s.InkColor = defaultInkColor
	}
	if strings.TrimSpace(s.FontFamily) == "" {
		s.FontFamily = defaultFontFamily
	}
	if s.ObsLayout != "full" && s.ObsLayout != "compact" {
		s.ObsLayout = defaultObsLayout
	}
	if s.ObsOrientation != "landscape" && s.ObsOrientation != "portrait" {
		s.ObsOrientation = defaultObsOrientation
	}
	if s.ObsTheme != "transparent" && s.ObsTheme != "paper" {
		s.ObsTheme = defaultObsTheme
	}
	return s
}

func NewCopybookManager(dataDir string, catalog *StrokeCatalog, isDesktop bool) (*CopybookManager, []string) {
	if catalog == nil {
		catalog = DefaultStrokeCatalog()
	}
	m := &CopybookManager{
		dataDir: dataDir,
		catalog: catalog,
		state: PersistedState{
			SchemaVersion:   stateSchemaVersion,
			Settings:        defaultCopybookSettings(),
			Queue:           []CopybookCard{},
			ActiveCharIndex: -1,
			History:         []HistoryWork{},
			SeenEventIDs:    []string{},
		},
		rulesDoc:  defaultEventRulesDocument(),
		seenSet:   make(map[string]struct{}),
		revision:  1,
		isDesktop: isDesktop,
	}
	var warnings []string

	if rulesDoc, err := loadRulesDocument(dataDir); err != nil {
		warnings = append(warnings, fmt.Sprintf("加载 rules.json 失败，回退空规则: %v", err))
		m.rulesDoc = defaultEventRulesDocument()
	} else {
		m.rulesDoc = rulesDoc
	}

	if w := m.loadPersistedState(); len(w) > 0 {
		warnings = append(warnings, w...)
	}
	m.loadCustomFontMeta()
	m.reconcileActiveCardLocked()
	return m, warnings
}

func (m *CopybookManager) loadPersistedState() []string {
	if strings.TrimSpace(m.dataDir) == "" {
		return nil
	}
	path := filepath.Join(m.dataDir, "copybook-state.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return []string{fmt.Sprintf("读取 copybook-state.json 失败: %v", err)}
	}
	raw = trimUTF8BOM(raw)
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil
	}
	var loaded PersistedState
	if err := json.Unmarshal(raw, &loaded); err != nil || loaded.SchemaVersion != stateSchemaVersion {
		var warnings []string
		if bak, berr := backupCorruptFile(path); berr == nil && bak != "" {
			warnings = append(warnings, fmt.Sprintf("copybook-state.json 已损坏或版本不匹配，已备份至 %s 并回退默认状态", filepath.Base(bak)))
		} else {
			warnings = append(warnings, fmt.Sprintf("copybook-state.json 解析失败，回退默认状态: %v", err))
		}
		return warnings
	}
	loaded.Settings = normalizeSettings(loaded.Settings)
	if loaded.Queue == nil {
		loaded.Queue = []CopybookCard{}
	}
	if loaded.History == nil {
		loaded.History = []HistoryWork{}
	}
	if len(loaded.History) > maxHistoryWorks {
		loaded.History = loaded.History[:maxHistoryWorks]
	}
	if len(loaded.SeenEventIDs) > maxSeenEvents {
		loaded.SeenEventIDs = loaded.SeenEventIDs[len(loaded.SeenEventIDs)-maxSeenEvents:]
	}
	for i := range loaded.Queue {
		if loaded.Queue[i].Chars == nil {
			loaded.Queue[i].Chars = []CopybookChar{}
		}
		if loaded.Queue[i].Face != "" && loaded.Queue[i].ProxyFace == "" {
			loaded.Queue[i].ProxyFace = BuildProxyAvatarURL(loaded.Queue[i].Face)
		}
	}
	for i := range loaded.History {
		if loaded.History[i].Chars == nil {
			loaded.History[i].Chars = []CopybookChar{}
		}
		if loaded.History[i].Face != "" && loaded.History[i].ProxyFace == "" {
			loaded.History[i].ProxyFace = BuildProxyAvatarURL(loaded.History[i].Face)
		}
	}
	m.state = loaded
	m.seenSet = make(map[string]struct{}, len(loaded.SeenEventIDs))
	for _, id := range loaded.SeenEventIDs {
		if id != "" {
			m.seenSet[id] = struct{}{}
		}
	}
	return nil
}

func (m *CopybookManager) loadCustomFontMeta() {
	if strings.TrimSpace(m.dataDir) == "" {
		return
	}
	metaPath := filepath.Join(m.dataDir, "custom-font.json")
	binPath := filepath.Join(m.dataDir, "custom-font.bin")
	raw, err := os.ReadFile(metaPath)
	if err != nil {
		return
	}
	if _, err := os.Stat(binPath); err != nil {
		return
	}
	var meta CustomFontMeta
	if err := json.Unmarshal(raw, &meta); err != nil || meta.FileName == "" {
		return
	}
	if meta.URL == "" {
		meta.URL = "/api/custom-font"
	}
	m.customFont = &meta
}

func (m *CopybookManager) SaveNow() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.saveLocked()
}

func (m *CopybookManager) saveLocked() error {
	if strings.TrimSpace(m.dataDir) == "" {
		return nil
	}
	path := filepath.Join(m.dataDir, "copybook-state.json")
	encoded, err := json.Marshal(m.state)
	if err != nil {
		if m.onLog != nil {
			m.onLog("warn", fmt.Sprintf("序列化状态失败: %v", err))
		}
		return err
	}
	if err := writeFileAtomic(path, encoded, 0o644); err != nil {
		if m.onLog != nil {
			m.onLog("warn", fmt.Sprintf("保存状态文件失败: %v", err))
		}
		return err
	}
	return nil
}

func (m *CopybookManager) SetCallbacks(
	onBroadcast func(msgType string, payload any),
	onStatusChanged func(),
	onTopmostChanged func(bool),
	onLog func(level, msg string),
) {
	m.mu.Lock()
	m.onBroadcast = onBroadcast
	m.onStatusChanged = onStatusChanged
	m.onTopmostChanged = onTopmostChanged
	m.onLog = onLog
	m.mu.Unlock()
}

func (m *CopybookManager) SetRuntimeMeta(browserURL string, windowVisible bool) {
	m.mu.Lock()
	changed := false
	if browserURL != "" && m.browserURL != browserURL {
		m.browserURL = browserURL
		changed = true
	}
	if m.windowVisible != windowVisible {
		m.windowVisible = windowVisible
		changed = true
	}
	onStatus := m.onStatusChanged
	m.mu.Unlock()
	if changed && onStatus != nil {
		onStatus()
	}
}

func (m *CopybookManager) SetWindowVisible(visible bool) {
	m.mu.Lock()
	if m.windowVisible == visible {
		m.mu.Unlock()
		return
	}
	m.windowVisible = visible
	m.revision++
	snap := m.snapshotLocked()
	onBroadcast := m.onBroadcast
	onStatus := m.onStatusChanged
	m.mu.Unlock()

	if onBroadcast != nil {
		onBroadcast("state_sync", snap)
	}
	if onStatus != nil {
		onStatus()
	}
}

func (m *CopybookManager) SetClientsCount(n int) {
	m.mu.Lock()
	if m.clients == n {
		m.mu.Unlock()
		return
	}
	m.clients = n
	onStatus := m.onStatusChanged
	m.mu.Unlock()
	if onStatus != nil {
		onStatus()
	}
}

func (m *CopybookManager) Snapshot() RuntimeSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.snapshotLocked()
}

func cloneCopybookChars(src []CopybookChar) []CopybookChar {
	dst := make([]CopybookChar, len(src))
	for i, ch := range src {
		if len(ch.InkStrokes) > 0 {
			strokesCopy := make([]InkStroke, len(ch.InkStrokes))
			for j, st := range ch.InkStrokes {
				if len(st.Points) > 0 {
					pts := make([]InkPoint, len(st.Points))
					copy(pts, st.Points)
					st.Points = pts
				}
				strokesCopy[j] = st
			}
			ch.InkStrokes = strokesCopy
		}
		dst[i] = ch
	}
	return dst
}

func (m *CopybookManager) snapshotLocked() RuntimeSnapshot {
	queueCopy := make([]CopybookCard, len(m.state.Queue))
	for i, c := range m.state.Queue {
		c.Chars = cloneCopybookChars(c.Chars)
		queueCopy[i] = c
	}
	histCopy := make([]HistoryWork, len(m.state.History))
	for i, h := range m.state.History {
		h.Chars = cloneCopybookChars(h.Chars)
		histCopy[i] = h
	}
	rulesCopy := make([]Rule, len(m.rulesDoc.Rules))
	for i, r := range m.rulesDoc.Rules {
		if len(r.UserFilter.UIDs) > 0 {
			uids := make([]int64, len(r.UserFilter.UIDs))
			copy(uids, r.UserFilter.UIDs)
			r.UserFilter.UIDs = uids
		}
		rulesCopy[i] = r
	}

	var fontCopy *CustomFontMeta
	if m.customFont != nil {
		fc := *m.customFont
		fontCopy = &fc
	}

	return RuntimeSnapshot{
		Revision:            m.revision,
		Settings:            m.state.Settings,
		Queue:               queueCopy,
		ActiveCardID:        m.state.ActiveCardID,
		ActiveCharIndex:     m.state.ActiveCharIndex,
		History:             histCopy,
		TotalCompletedChars: m.state.TotalCompletedChars,
		Rules:               rulesCopy,
		CustomFont:          fontCopy,
		Clients:             m.clients,
		EventsReceived:      m.eventsReceived,
		WindowVisible:       m.windowVisible,
		BrowserSourceURL:    m.browserURL,
		IsDesktop:           m.isDesktop,
	}
}

func (m *CopybookManager) StatusPayload() map[string]any {
	m.mu.Lock()
	defer m.mu.Unlock()

	collectingCount := 0
	pendingChars := 0
	for _, card := range m.state.Queue {
		if card.Collecting {
			collectingCount++
		}
		for _, ch := range card.Chars {
			if ch.Writable && ch.Status == "pending" {
				pendingChars++
			}
		}
	}
	windowVal := "false"
	if m.windowVisible {
		windowVal = "true"
	}
	return map[string]any{
		"browserSourceUrl": m.browserURL,
		"windowVisible":    windowVal,
		"judgeMode":        m.state.Settings.JudgeMode,
		"queueCount":       len(m.state.Queue),
		"collectingCount":  collectingCount,
		"pendingChars":     pendingChars,
		"completedChars":   m.state.TotalCompletedChars,
		"clients":          m.clients,
		"events":           m.eventsReceived,
	}
}

func (m *CopybookManager) ReloadRulesFromDisk() error {
	m.mu.Lock()
	doc, err := loadRulesDocument(m.dataDir)
	if err != nil {
		m.mu.Unlock()
		return err
	}
	m.rulesDoc = doc
	m.revision++
	snap := m.snapshotLocked()
	onBroadcast := m.onBroadcast
	m.mu.Unlock()
	if onBroadcast != nil {
		onBroadcast("state_sync", snap)
	}
	return nil
}

func (m *CopybookManager) SaveRules(rules []Rule) (RuntimeSnapshot, error) {
	doc := EventRulesDocument{
		SchemaVersion: EventRulesSchemaVersion,
		Rules:         rules,
	}
	m.mu.Lock()
	if err := saveRulesDocument(m.dataDir, doc); err != nil {
		m.mu.Unlock()
		return RuntimeSnapshot{}, err
	}
	m.rulesDoc = doc
	m.revision++
	snap := m.snapshotLocked()
	onBroadcast := m.onBroadcast
	m.mu.Unlock()
	if onBroadcast != nil {
		onBroadcast("state_sync", snap)
	}
	return snap, nil
}

func (m *CopybookManager) TestRule(rule Rule, input RuleTestInput) RuleTestResult {
	ev := testInputToEvent(input, rule.Event)
	return EvaluateRule(rule, ev, input.Current)
}

func (m *CopybookManager) ProcessInboundEvent(ev InboundEvent) (changed bool) {
	m.mu.Lock()
	if ev.ID != "" {
		if _, exists := m.seenSet[ev.ID]; exists {
			m.mu.Unlock()
			return false
		}
		m.seenSet[ev.ID] = struct{}{}
		m.state.SeenEventIDs = append(m.state.SeenEventIDs, ev.ID)
		if len(m.state.SeenEventIDs) > maxSeenEvents {
			evictCount := len(m.state.SeenEventIDs) - maxSeenEvents
			for i := 0; i < evictCount; i++ {
				delete(m.seenSet, m.state.SeenEventIDs[i])
			}
			m.state.SeenEventIDs = append([]string(nil), m.state.SeenEventIDs[evictCount:]...)
		}
	}
	m.eventsReceived++

	var uid int64
	var uname, face string
	if ev.User != nil {
		uid = ev.User.UID
		uname = strings.TrimSpace(ev.User.UName)
		face = strings.TrimSpace(ev.User.Face)
	}
	if uname == "" && uid > 0 {
		uname = fmt.Sprintf("用户%d", uid)
	}

	nowStr := time.Now().Format(time.RFC3339)
	mutated := false

	// 1. If danmu from a user who already has collecting card(s), append characters BEFORE/INDEPENDENT of rule eval
	if ev.Kind == RuleEventDanmu && uid > 0 {
		text := stringFromMap(ev.Data, "text")
		if m.appendDanmuToUserLocked(uid, uname, face, text, nowStr) {
			mutated = true
		}
	}

	// 2. Evaluate eventRules for gift/guard/superchat/interact/danmu
	if uid > 0 && (ev.Kind == RuleEventGift || ev.Kind == RuleEventGuard || ev.Kind == RuleEventSuperChat || ev.Kind == RuleEventInteract || ev.Kind == RuleEventDanmu) {
		currentRemaining := m.userRemainingQuotaLocked(uid)
		afterVal, matchedRules := ApplyRules(m.rulesDoc, ev, currentRemaining)
		if len(matchedRules) > 0 {
			delta := afterVal - currentRemaining
			if delta > 0 {
				srcLabel := describeEventSource(ev, matchedRules[0])
				m.addOrExtendUserCardLocked(uid, uname, face, srcLabel, int(delta), nowStr)
				mutated = true
			} else if delta < 0 {
				if m.shrinkUserQuotaLocked(uid, int(-delta), nowStr) {
					mutated = true
				}
			}
		}
	}

	if mutated {
		m.reconcileActiveCardLocked()
		m.revision++
		_ = m.saveLocked()
	}

	snap := m.snapshotLocked()
	onBroadcast := m.onBroadcast
	onStatus := m.onStatusChanged
	m.mu.Unlock()

	if mutated && onBroadcast != nil {
		onBroadcast("state_sync", snap)
	}
	if onStatus != nil {
		onStatus()
	}
	return mutated
}

func (m *CopybookManager) userRemainingQuotaLocked(uid int64) int64 {
	var rem int64
	for _, card := range m.state.Queue {
		if card.UID == uid && card.Collecting {
			diff := card.TargetCount - card.CollectedCount
			if diff > 0 {
				rem += int64(diff)
			}
		}
	}
	return rem
}

func (m *CopybookManager) addOrExtendUserCardLocked(uid int64, uname, face, sourceLabel string, addCount int, nowStr string) {
	if addCount <= 0 {
		return
	}
	if addCount > maxCardTargetCount {
		addCount = maxCardTargetCount
	}
	proxyFace := BuildProxyAvatarURL(face)
	// Look for existing collecting card for this user from the tail
	for i := len(m.state.Queue) - 1; i >= 0; i-- {
		card := &m.state.Queue[i]
		if card.UID == uid && card.Collecting {
			card.TargetCount += addCount
			if card.TargetCount > maxCardTargetCount {
				card.TargetCount = maxCardTargetCount
			}
			if uname != "" {
				card.UName = uname
			}
			if face != "" {
				card.Face = face
				card.ProxyFace = proxyFace
			}
			if sourceLabel != "" && !strings.Contains(card.SourceLabel, sourceLabel) {
				if card.SourceLabel == "" {
					card.SourceLabel = sourceLabel
				} else if len([]rune(card.SourceLabel)) < 48 {
					card.SourceLabel = card.SourceLabel + " + " + sourceLabel
				} else if !strings.HasSuffix(card.SourceLabel, "等多项") {
					card.SourceLabel = card.SourceLabel + " 等多项"
				}
			}
			card.UpdatedAt = nowStr
			return
		}
	}

	m.state.Queue = append(m.state.Queue, CopybookCard{
		ID:             newShortID("card"),
		UID:            uid,
		UName:          uname,
		Face:           face,
		ProxyFace:      proxyFace,
		SourceLabel:    sourceLabel,
		TargetCount:    addCount,
		CollectedCount: 0,
		Collecting:     true,
		CreatedAt:      nowStr,
		UpdatedAt:      nowStr,
		Chars:          []CopybookChar{},
	})
}

func (m *CopybookManager) shrinkUserQuotaLocked(uid int64, subCount int, nowStr string) bool {
	if subCount <= 0 {
		return false
	}
	changed := false
	rem := subCount
	for i := len(m.state.Queue) - 1; i >= 0 && rem > 0; i-- {
		card := &m.state.Queue[i]
		if card.UID != uid || !card.Collecting {
			continue
		}
		avail := card.TargetCount - card.CollectedCount
		if avail <= 0 {
			card.Collecting = false
			continue
		}
		cut := rem
		if cut > avail {
			cut = avail
		}
		card.TargetCount -= cut
		rem -= cut
		if card.CollectedCount >= card.TargetCount {
			card.Collecting = false
		}
		card.UpdatedAt = nowStr
		changed = true
	}
	return changed
}

func (m *CopybookManager) appendDanmuToUserLocked(uid int64, uname, face, rawText, nowStr string) bool {
	filtered := FilterDanmakuText(rawText, m.state.Settings.MaxStrokes, m.catalog)
	if len(filtered) == 0 {
		return false
	}
	proxyFace := BuildProxyAvatarURL(face)
	pos := 0
	changed := false
	for i := 0; i < len(m.state.Queue) && pos < len(filtered); i++ {
		card := &m.state.Queue[i]
		if card.UID != uid || !card.Collecting {
			continue
		}
		if uname != "" {
			card.UName = uname
		}
		if face != "" {
			card.Face = face
			card.ProxyFace = proxyFace
		}
		maxCharsPerCard := card.TargetCount*2 + 200
		for pos < len(filtered) && card.CollectedCount < card.TargetCount && len(card.Chars) < maxCharsPerCard {
			fc := filtered[pos]
			pos++
			status := "pending"
			if !fc.Writable {
				status = "punct"
			}
			card.Chars = append(card.Chars, CopybookChar{
				ID:       newShortID("ch"),
				Char:     fc.Char,
				Kind:     fc.Kind,
				Writable: fc.Writable,
				Strokes:  fc.Strokes,
				Status:   status,
			})
			if fc.Writable {
				card.CollectedCount++
			}
			changed = true
		}
		if card.CollectedCount >= card.TargetCount {
			card.Collecting = false
		}
		card.UpdatedAt = nowStr
	}
	return changed
}

func cardHasPendingWritable(card CopybookCard) bool {
	for _, ch := range card.Chars {
		if ch.Writable && ch.Status == "pending" {
			return true
		}
	}
	return false
}

func firstPendingWritableIndex(card CopybookCard) int {
	for i, ch := range card.Chars {
		if ch.Writable && ch.Status == "pending" {
			return i
		}
	}
	return -1
}

// reconcileActiveCardLocked archives finished non-collecting cards and guarantees
// ActiveCardID points to a card with writable pending chars whenever possible (anti-head-of-line blocking).
func (m *CopybookManager) reconcileActiveCardLocked() {
	nowStr := time.Now().Format(time.RFC3339)
	kept := make([]CopybookCard, 0, len(m.state.Queue))
	for _, card := range m.state.Queue {
		if !card.Collecting && !cardHasPendingWritable(card) {
			// If it actually had at least one char (or target > 0 and done), archive to history
			if len(card.Chars) > 0 {
				doneCnt := 0
				skipCnt := 0
				for _, ch := range card.Chars {
					if !ch.Writable {
						continue
					}
					if ch.Status == "done" {
						doneCnt++
					} else if ch.Status == "skipped" {
						skipCnt++
					}
				}
				work := HistoryWork{
					ID:           card.ID,
					UID:          card.UID,
					UName:        card.UName,
					Face:         card.Face,
					ProxyFace:    card.ProxyFace,
					SourceLabel:  card.SourceLabel,
					TargetCount:  card.TargetCount,
					DoneCount:    doneCnt,
					SkippedCount: skipCnt,
					CreatedAt:    card.CreatedAt,
					CompletedAt:  nowStr,
					Chars:        card.Chars,
				}
				m.state.History = append([]HistoryWork{work}, m.state.History...)
				if len(m.state.History) > maxHistoryWorks {
					m.state.History = m.state.History[:maxHistoryWorks]
				}
			}
			continue
		}
		kept = append(kept, card)
	}
	m.state.Queue = kept

	// Validate current active card
	activeIdx := -1
	for i, card := range m.state.Queue {
		if card.ID == m.state.ActiveCardID && cardHasPendingWritable(card) {
			activeIdx = i
			break
		}
	}

	if activeIdx < 0 {
		// Priority fill: find first card in queue that has pending writable chars
		for i, card := range m.state.Queue {
			if cardHasPendingWritable(card) {
				activeIdx = i
				break
			}
		}
	}

	if activeIdx < 0 {
		m.state.ActiveCardID = ""
		m.state.ActiveCharIndex = -1
		return
	}

	card := m.state.Queue[activeIdx]
	m.state.ActiveCardID = card.ID
	if m.state.ActiveCharIndex >= 0 && m.state.ActiveCharIndex < len(card.Chars) {
		ch := card.Chars[m.state.ActiveCharIndex]
		if ch.Writable && ch.Status == "pending" {
			return
		}
	}
	m.state.ActiveCharIndex = firstPendingWritableIndex(card)
}

func (m *CopybookManager) CompleteChar(cardID string, charIndex int, strokes []InkStroke) (RuntimeSnapshot, error) {
	m.mu.Lock()
	idx := m.findCardIndexLocked(cardID)
	if idx < 0 {
		m.mu.Unlock()
		return RuntimeSnapshot{}, fmt.Errorf("card not found")
	}
	card := &m.state.Queue[idx]
	if charIndex < 0 || charIndex >= len(card.Chars) {
		m.mu.Unlock()
		return RuntimeSnapshot{}, fmt.Errorf("char index out of range")
	}
	ch := &card.Chars[charIndex]
	if !ch.Writable {
		m.mu.Unlock()
		return RuntimeSnapshot{}, fmt.Errorf("character is not writable")
	}
	if ch.Status != "pending" {
		snap := m.snapshotLocked()
		m.mu.Unlock()
		return snap, nil
	}
	m.state.TotalCompletedChars++
	ch.Status = "done"
	ch.InkStrokes = cloneStrokes(strokes)
	card.UpdatedAt = time.Now().Format(time.RFC3339)

	// Advance char index to next pending writable char on same card if any
	m.state.ActiveCardID = card.ID
	m.state.ActiveCharIndex = -1
	for i := charIndex + 1; i < len(card.Chars); i++ {
		if card.Chars[i].Writable && card.Chars[i].Status == "pending" {
			m.state.ActiveCharIndex = i
			break
		}
	}
	if m.state.ActiveCharIndex < 0 {
		m.state.ActiveCharIndex = firstPendingWritableIndex(*card)
	}

	m.reconcileActiveCardLocked()
	m.revision++
	_ = m.saveLocked()
	snap := m.snapshotLocked()
	onBroadcast := m.onBroadcast
	onStatus := m.onStatusChanged
	m.mu.Unlock()

	if onBroadcast != nil {
		onBroadcast("state_sync", snap)
	}
	if onStatus != nil {
		onStatus()
	}
	return snap, nil
}

func (m *CopybookManager) SkipChar(cardID string, charIndex int) (RuntimeSnapshot, error) {
	m.mu.Lock()
	idx := m.findCardIndexLocked(cardID)
	if idx < 0 {
		m.mu.Unlock()
		return RuntimeSnapshot{}, fmt.Errorf("card not found")
	}
	card := &m.state.Queue[idx]
	if charIndex < 0 || charIndex >= len(card.Chars) {
		m.mu.Unlock()
		return RuntimeSnapshot{}, fmt.Errorf("char index out of range")
	}
	ch := &card.Chars[charIndex]
	if !ch.Writable {
		m.mu.Unlock()
		return RuntimeSnapshot{}, fmt.Errorf("character is not writable")
	}
	if ch.Status != "pending" {
		snap := m.snapshotLocked()
		m.mu.Unlock()
		return snap, nil
	}
	ch.Status = "skipped"
	ch.InkStrokes = nil
	card.UpdatedAt = time.Now().Format(time.RFC3339)

	m.state.ActiveCardID = card.ID
	m.state.ActiveCharIndex = -1
	for i := charIndex + 1; i < len(card.Chars); i++ {
		if card.Chars[i].Writable && card.Chars[i].Status == "pending" {
			m.state.ActiveCharIndex = i
			break
		}
	}
	if m.state.ActiveCharIndex < 0 {
		m.state.ActiveCharIndex = firstPendingWritableIndex(*card)
	}

	m.reconcileActiveCardLocked()
	m.revision++
	_ = m.saveLocked()
	snap := m.snapshotLocked()
	onBroadcast := m.onBroadcast
	onStatus := m.onStatusChanged
	m.mu.Unlock()

	if onBroadcast != nil {
		onBroadcast("state_sync", snap)
	}
	if onStatus != nil {
		onStatus()
	}
	return snap, nil
}

func (m *CopybookManager) SelectActive(cardID string, charIndex int) (RuntimeSnapshot, error) {
	m.mu.Lock()
	idx := m.findCardIndexLocked(cardID)
	if idx < 0 {
		m.mu.Unlock()
		return RuntimeSnapshot{}, fmt.Errorf("card not found")
	}
	card := m.state.Queue[idx]
	if !cardHasPendingWritable(card) {
		m.mu.Unlock()
		return RuntimeSnapshot{}, fmt.Errorf("该卡片暂无待写字（等待粉丝发弹幕中）")
	}
	if charIndex < 0 || charIndex >= len(card.Chars) || !card.Chars[charIndex].Writable || card.Chars[charIndex].Status != "pending" {
		charIndex = firstPendingWritableIndex(card)
	}
	m.state.ActiveCardID = card.ID
	m.state.ActiveCharIndex = charIndex
	m.revision++
	_ = m.saveLocked()
	snap := m.snapshotLocked()
	onBroadcast := m.onBroadcast
	m.mu.Unlock()

	if onBroadcast != nil {
		onBroadcast("state_sync", snap)
	}
	return snap, nil
}

func (m *CopybookManager) SealCard(cardID string) (RuntimeSnapshot, error) {
	m.mu.Lock()
	idx := m.findCardIndexLocked(cardID)
	if idx < 0 {
		m.mu.Unlock()
		return RuntimeSnapshot{}, fmt.Errorf("card not found")
	}
	m.state.Queue[idx].Collecting = false
	m.state.Queue[idx].UpdatedAt = time.Now().Format(time.RFC3339)
	m.reconcileActiveCardLocked()
	m.revision++
	_ = m.saveLocked()
	snap := m.snapshotLocked()
	onBroadcast := m.onBroadcast
	onStatus := m.onStatusChanged
	m.mu.Unlock()

	if onBroadcast != nil {
		onBroadcast("state_sync", snap)
	}
	if onStatus != nil {
		onStatus()
	}
	return snap, nil
}

func (m *CopybookManager) DeleteCard(cardID string) (RuntimeSnapshot, error) {
	m.mu.Lock()
	idx := m.findCardIndexLocked(cardID)
	if idx < 0 {
		m.mu.Unlock()
		return RuntimeSnapshot{}, fmt.Errorf("card not found")
	}
	m.state.Queue = append(m.state.Queue[:idx], m.state.Queue[idx+1:]...)
	m.reconcileActiveCardLocked()
	m.revision++
	_ = m.saveLocked()
	snap := m.snapshotLocked()
	onBroadcast := m.onBroadcast
	onStatus := m.onStatusChanged
	m.mu.Unlock()

	if onBroadcast != nil {
		onBroadcast("state_sync", snap)
	}
	if onStatus != nil {
		onStatus()
	}
	return snap, nil
}

func (m *CopybookManager) ClearQueue() RuntimeSnapshot {
	m.mu.Lock()
	m.state.Queue = []CopybookCard{}
	m.state.ActiveCardID = ""
	m.state.ActiveCharIndex = -1
	m.revision++
	_ = m.saveLocked()
	snap := m.snapshotLocked()
	onBroadcast := m.onBroadcast
	onStatus := m.onStatusChanged
	m.mu.Unlock()

	if onBroadcast != nil {
		onBroadcast("state_sync", snap)
	}
	if onStatus != nil {
		onStatus()
	}
	return snap
}

func (m *CopybookManager) AddManualCard(uname, text string) (RuntimeSnapshot, error) {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) > maxManualTextRunes {
		text = string(runes[:maxManualTextRunes])
	}
	m.mu.Lock()
	filtered := FilterDanmakuText(text, m.state.Settings.MaxStrokes, m.catalog)
	writableCount := 0
	chars := make([]CopybookChar, 0, len(filtered))
	for _, fc := range filtered {
		status := "pending"
		if !fc.Writable {
			status = "punct"
		} else {
			writableCount++
		}
		chars = append(chars, CopybookChar{
			ID:       newShortID("ch"),
			Char:     fc.Char,
			Kind:     fc.Kind,
			Writable: fc.Writable,
			Strokes:  fc.Strokes,
			Status:   status,
		})
	}
	if writableCount == 0 {
		m.mu.Unlock()
		return RuntimeSnapshot{}, fmt.Errorf("输入内容过滤后没有可书写字符（请检查是否全为表情、空白或超过笔画上限）")
	}

	author := strings.TrimSpace(uname)
	if author == "" {
		author = "主播手动录入"
	}
	nowStr := time.Now().Format(time.RFC3339)
	card := CopybookCard{
		ID:             newShortID("card"),
		UID:            0,
		UName:          author,
		SourceLabel:    "手动字帖",
		TargetCount:    writableCount,
		CollectedCount: writableCount,
		Collecting:     false,
		CreatedAt:      nowStr,
		UpdatedAt:      nowStr,
		Chars:          chars,
	}
	m.state.Queue = append(m.state.Queue, card)
	m.reconcileActiveCardLocked()
	m.revision++
	_ = m.saveLocked()
	snap := m.snapshotLocked()
	onBroadcast := m.onBroadcast
	onStatus := m.onStatusChanged
	m.mu.Unlock()

	if onBroadcast != nil {
		onBroadcast("state_sync", snap)
	}
	if onStatus != nil {
		onStatus()
	}
	return snap, nil
}

func (m *CopybookManager) UpdateSettings(next CopybookSettings) RuntimeSnapshot {
	m.mu.Lock()
	prevTopmost := m.state.Settings.AlwaysOnTop
	normalized := normalizeSettings(next)
	m.state.Settings = normalized
	m.revision++
	_ = m.saveLocked()
	snap := m.snapshotLocked()
	onBroadcast := m.onBroadcast
	onStatus := m.onStatusChanged
	onTopmost := m.onTopmostChanged
	m.mu.Unlock()

	if prevTopmost != normalized.AlwaysOnTop && onTopmost != nil {
		onTopmost(normalized.AlwaysOnTop)
	}
	if onBroadcast != nil {
		onBroadcast("state_sync", snap)
	}
	if onStatus != nil {
		onStatus()
	}
	return snap
}

func (m *CopybookManager) ToggleAlwaysOnTop() bool {
	m.mu.Lock()
	next := !m.state.Settings.AlwaysOnTop
	m.state.Settings.AlwaysOnTop = next
	m.revision++
	_ = m.saveLocked()
	snap := m.snapshotLocked()
	onBroadcast := m.onBroadcast
	onTopmost := m.onTopmostChanged
	m.mu.Unlock()

	if onTopmost != nil {
		onTopmost(next)
	}
	if onBroadcast != nil {
		onBroadcast("state_sync", snap)
	}
	return next
}

func (m *CopybookManager) SaveCustomFont(fileName, mime string, bin []byte) (CustomFontMeta, error) {
	if strings.TrimSpace(m.dataDir) == "" {
		return CustomFontMeta{}, fmt.Errorf("missing dataDir")
	}
	binPath := filepath.Join(m.dataDir, "custom-font.bin")
	metaPath := filepath.Join(m.dataDir, "custom-font.json")
	if err := writeFileAtomic(binPath, bin, 0o644); err != nil {
		return CustomFontMeta{}, err
	}
	meta := CustomFontMeta{
		FileName: fileName,
		Mime:     mime,
		URL:      fmt.Sprintf("/api/custom-font?v=%d", time.Now().UnixMilli()),
	}
	metaBytes, _ := json.MarshalIndent(meta, "", "  ")
	if err := writeFileAtomic(metaPath, append(metaBytes, '\n'), 0o644); err != nil {
		return CustomFontMeta{}, err
	}
	m.mu.Lock()
	m.customFont = &meta
	m.revision++
	snap := m.snapshotLocked()
	onBroadcast := m.onBroadcast
	m.mu.Unlock()

	if onBroadcast != nil {
		onBroadcast("state_sync", snap)
	}
	return meta, nil
}

func (m *CopybookManager) ClearCustomFont() {
	if strings.TrimSpace(m.dataDir) != "" {
		_ = os.Remove(filepath.Join(m.dataDir, "custom-font.bin"))
		_ = os.Remove(filepath.Join(m.dataDir, "custom-font.json"))
	}
	m.mu.Lock()
	m.customFont = nil
	if m.state.Settings.FontFamily == "__custom__" {
		m.state.Settings.FontFamily = defaultFontFamily
	}
	m.revision++
	_ = m.saveLocked()
	snap := m.snapshotLocked()
	onBroadcast := m.onBroadcast
	m.mu.Unlock()

	if onBroadcast != nil {
		onBroadcast("state_sync", snap)
	}
}

func (m *CopybookManager) findCardIndexLocked(cardID string) int {
	for i, c := range m.state.Queue {
		if c.ID == cardID {
			return i
		}
	}
	return -1
}

func describeEventSource(ev InboundEvent, matched Rule) string {
	switch ev.Kind {
	case RuleEventGift:
		giftName := stringFromMap(ev.Data, "giftName")
		blindName := stringFromMap(ev.Data, "blindGiftName")
		qty := int64FromMap(ev.Data, "quantity")
		if qty <= 0 {
			qty = 1
		}
		if blindName != "" {
			return fmt.Sprintf("%s(%s)×%d", blindName, giftName, qty)
		}
		if giftName != "" {
			return fmt.Sprintf("%s×%d", giftName, qty)
		}
	case RuleEventGuard:
		lvl := int(int64FromMap(ev.Data, "guardLevel"))
		qty := int64FromMap(ev.Data, "quantity")
		if qty <= 0 {
			qty = 1
		}
		return fmt.Sprintf("%s×%d", ruleGuardName(lvl), qty)
	case RuleEventSuperChat:
		amt := int64FromMap(ev.Data, "amount")
		return fmt.Sprintf("醒目留言¥%d", amt)
	case RuleEventInteract:
		t := int(int64FromMap(ev.Data, "msgType"))
		return ruleInteractName(t)
	case RuleEventDanmu:
		if strings.TrimSpace(matched.Title) != "" {
			return matched.Title
		}
		return "弹幕触发"
	}
	if strings.TrimSpace(matched.Title) != "" {
		return matched.Title
	}
	return ev.Kind
}

func cloneStrokes(strokes []InkStroke) []InkStroke {
	if len(strokes) == 0 {
		return nil
	}
	out := make([]InkStroke, len(strokes))
	for i, st := range strokes {
		if len(st.Points) > 0 {
			pts := make([]InkPoint, len(st.Points))
			copy(pts, st.Points)
			st.Points = pts
		}
		out[i] = st
	}
	return out
}

func newShortID(prefix string) string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("%s-%d-%s", prefix, time.Now().UnixNano(), hex.EncodeToString(b[:]))
}
