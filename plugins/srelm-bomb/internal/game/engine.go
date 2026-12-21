package game

import (
	"fmt"
	mrand "math/rand"
	"sort"
	"strconv"
	"sync"
	"time"
)

const maxHistoryEntries = 30

type GuessResult struct {
	Accepted   bool
	Reason     string
	Kind       string
	Eliminated int
	Snapshot   StateSnapshot
}

type Engine struct {
	mu                 sync.Mutex
	rng                *mrand.Rand
	now                func() time.Time
	phase              string
	round              int
	settings           Settings
	rows               int
	cols               int
	cells              []Cell
	cellByNum          map[int]int
	activeBombs        map[int]bool
	players            []Player
	currentTurnIndex   int
	effectSeq          uint64
	lastEffect         *LastEffect
	history            []HistoryEntry
	lastExplodedPlayer string
	turnStartedAt      time.Time
	diagToggle         int
	multiplayer        MultiplayerState
	updatedAt          time.Time
}

func NewEngine(initial Settings) *Engine {
	clean := SanitizeSettings(initial)
	e := &Engine{
		rng:         newCryptoRand(),
		now:         time.Now,
		phase:       PhaseIdle,
		settings:    clean,
		activeBombs: make(map[int]bool),
		cellByNum:   make(map[int]int),
		updatedAt:   time.Now(),
	}
	e.syncHostPlayerLocked()
	e.rebuildIdleBoardLocked()
	return e
}

// SetRNG allows deterministic seeding in unit tests.
func (e *Engine) SetRNG(seed int64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.rng = mrand.New(mrand.NewSource(seed))
}

func (e *Engine) SetClock(fn func() time.Time) {
	if fn == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.now = fn
}

func (e *Engine) syncHostPlayerLocked() {
	hostIdx := -1
	for i := range e.players {
		if e.players[i].Role == RoleHost {
			hostIdx = i
			break
		}
	}
	if e.settings.HostParticipates {
		if hostIdx >= 0 {
			e.players[hostIdx].Name = e.settings.HostName
		} else {
			host := Player{
				ID:   "host",
				Name: e.settings.HostName,
				Role: RoleHost,
			}
			e.players = append([]Player{host}, e.players...)
		}
	} else if hostIdx >= 0 && !e.multiplayer.Active {
		e.players = append(e.players[:hostIdx], e.players[hostIdx+1:]...)
	}
	if e.currentTurnIndex >= len(e.players) {
		e.currentTurnIndex = 0
	}
}

func (e *Engine) rebuildIdleBoardLocked() {
	rows, cols, cells, _ := buildBoard(e.settings, e.rng)
	e.rows = rows
	e.cols = cols
	e.cells = cells
	e.activeBombs = make(map[int]bool)
	e.indexCellsLocked()
}

func (e *Engine) indexCellsLocked() {
	e.cellByNum = make(map[int]int, len(e.cells))
	for i, c := range e.cells {
		e.cellByNum[c.Number] = i
	}
}

func (e *Engine) touchLocked() {
	e.updatedAt = e.now().UTC()
}

func (e *Engine) nextDiagAxisLocked() string {
	switch e.settings.DiagonalDirection {
	case DiagBackslash:
		return DiagBackslash
	case DiagAlternate:
		if e.diagToggle%2 == 0 {
			return DiagSlash
		}
		return DiagBackslash
	default:
		return DiagSlash
	}
}

func (e *Engine) recordEffectLocked(eff LastEffect, addHistory bool) {
	e.effectSeq++
	eff.Seq = e.effectSeq
	eff.Timestamp = e.now().UTC().Format(time.RFC3339)
	copyEff := eff
	e.lastEffect = &copyEff
	if addHistory {
		entry := HistoryEntry{
			Seq:        eff.Seq,
			ActorName:  eff.ActorName,
			ActorRole:  eff.ActorRole,
			Number:     eff.PickedNumber,
			Kind:       eff.Kind,
			Eliminated: len(eff.EliminatedNumbers),
			Message:    eff.Message,
			Timestamp:  eff.Timestamp,
		}
		e.history = append(e.history, entry)
		if len(e.history) > maxHistoryEntries {
			e.history = append([]HistoryEntry(nil), e.history[len(e.history)-maxHistoryEntries:]...)
		}
	}
}

func (e *Engine) Settings() Settings {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.settings
}

func (e *Engine) UpdateSettings(next Settings) StateSnapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	clean := SanitizeSettings(next)
	boardChanged := clean.MinNumber != e.settings.MinNumber ||
		clean.MaxNumber != e.settings.MaxNumber ||
		clean.Mode != e.settings.Mode ||
		clean.ShuffleNumbers != e.settings.ShuffleNumbers ||
		clean.BombCount != e.settings.BombCount
	e.settings = clean
	if !e.multiplayer.Active {
		e.syncHostPlayerLocked()
	}
	if boardChanged && e.phase != PhasePlaying {
		e.rebuildIdleBoardLocked()
	}
	e.touchLocked()
	return e.snapshotLocked()
}

func (e *Engine) SetMultiplayerState(mp MultiplayerState) StateSnapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.multiplayer = mp
	e.touchLocked()
	return e.snapshotLocked()
}

func (e *Engine) StartSignup() StateSnapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.multiplayer.Active {
		e.syncHostPlayerLocked()
	}
	e.phase = PhaseSignup
	e.lastExplodedPlayer = ""
	e.activeBombs = make(map[int]bool)
	e.rebuildIdleBoardLocked()
	e.recordEffectLocked(LastEffect{
		Kind:    "signup",
		Mode:    e.settings.Mode,
		Message: "已开启观众报名，发送口令即可加入！",
	}, false)
	e.touchLocked()
	return e.snapshotLocked()
}

func (e *Engine) StopSignup() StateSnapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.phase == PhaseSignup {
		e.phase = PhaseIdle
		e.recordEffectLocked(LastEffect{
			Kind:    "signup",
			Mode:    e.settings.Mode,
			Message: fmt.Sprintf("已停止报名，当前共 %d 位参与者", len(e.players)),
		}, false)
		e.touchLocked()
	}
	return e.snapshotLocked()
}

// AddStreamer registers a streamer participant (used by multiplayer room server).
func (e *Engine) AddStreamer(id, name string, isHost bool) StateSnapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	role := RoleStreamer
	if isHost {
		role = RoleHost
	}
	for i := range e.players {
		if e.players[i].ID == id {
			e.players[i].Name = truncateRunes(name, 24)
			e.players[i].Role = role
			e.touchLocked()
			return e.snapshotLocked()
		}
	}
	e.players = append(e.players, Player{
		ID:         id,
		Name:       truncateRunes(name, 24),
		Role:       role,
		StreamerID: id,
	})
	e.touchLocked()
	return e.snapshotLocked()
}

func (e *Engine) SetStreamerHost(id string) StateSnapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	for i := range e.players {
		if e.players[i].Role == RoleHost && e.players[i].ID != id {
			e.players[i].Role = RoleStreamer
		}
		if e.players[i].ID == id {
			e.players[i].Role = RoleHost
		}
	}
	e.touchLocked()
	return e.snapshotLocked()
}

// RemoveStreamer removes a streamer and optionally all viewers attributed to their stream.
func (e *Engine) RemoveStreamer(id string, removeViewers bool) StateSnapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	kept := make([]Player, 0, len(e.players))
	for _, p := range e.players {
		if p.ID == id {
			continue
		}
		if removeViewers && p.Role == RoleViewer && p.StreamerID == id {
			continue
		}
		kept = append(kept, p)
	}
	e.players = kept
	e.fixTurnIndexLocked()
	e.touchLocked()
	return e.snapshotLocked()
}

func (e *Engine) AddManualPlayer(name string) (StateSnapshot, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	cleanName := truncateRunes(name, 24)
	if cleanName == "" || len(e.players) >= e.settings.MaxPlayers {
		return e.snapshotLocked(), false
	}
	id := fmt.Sprintf("manual-%d", e.now().UnixNano())
	e.players = append(e.players, Player{
		ID:   id,
		Name: cleanName,
		Role: RoleViewer,
	})
	e.recordEffectLocked(LastEffect{
		Kind:      "signup",
		Mode:      e.settings.Mode,
		ActorName: cleanName,
		ActorRole: RoleViewer,
		Message:   fmt.Sprintf("%s 加入了游戏", cleanName),
	}, false)
	e.touchLocked()
	return e.snapshotLocked(), true
}

func (e *Engine) RemovePlayer(id string) StateSnapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	kept := make([]Player, 0, len(e.players))
	for _, p := range e.players {
		if p.ID == id {
			continue
		}
		kept = append(kept, p)
	}
	e.players = kept
	e.fixTurnIndexLocked()
	e.touchLocked()
	return e.snapshotLocked()
}

func (e *Engine) ClearViewers() StateSnapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	kept := make([]Player, 0, len(e.players))
	for _, p := range e.players {
		if p.Role != RoleViewer {
			kept = append(kept, p)
		}
	}
	e.players = kept
	e.fixTurnIndexLocked()
	e.touchLocked()
	return e.snapshotLocked()
}

func (e *Engine) ShufflePlayers() StateSnapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.players) > 1 {
		e.rng.Shuffle(len(e.players), func(i, j int) {
			e.players[i], e.players[j] = e.players[j], e.players[i]
		})
		e.currentTurnIndex = 0
		e.touchLocked()
	}
	return e.snapshotLocked()
}

func (e *Engine) SkipTurn() StateSnapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.phase != PhasePlaying || len(e.players) == 0 {
		return e.snapshotLocked()
	}
	cur := e.players[e.currentTurnIndex]
	e.advanceTurnLocked()
	e.recordEffectLocked(LastEffect{
		Kind:      "skip",
		Mode:      e.settings.Mode,
		ActorName: cur.Name,
		ActorFace: cur.Face,
		ActorRole: cur.Role,
		Message:   fmt.Sprintf("已跳过 %s 的回合", cur.Name),
	}, true)
	e.touchLocked()
	return e.snapshotLocked()
}

func (e *Engine) StartGame() (StateSnapshot, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.multiplayer.Active {
		e.syncHostPlayerLocked()
	}
	if len(e.players) == 0 {
		return e.snapshotLocked(), fmt.Errorf("至少需要 1 名参与者才能开始")
	}
	for i := range e.players {
		e.players[i].Eliminated = false
	}
	e.rows, e.cols, e.cells, e.activeBombs = buildBoard(e.settings, e.rng)
	e.indexCellsLocked()
	e.phase = PhasePlaying
	e.round++
	e.currentTurnIndex = 0
	e.diagToggle = 0
	e.lastExplodedPlayer = ""
	e.history = nil
	e.turnStartedAt = e.now().UTC()
	e.recordEffectLocked(LastEffect{
		Kind:    "start",
		Mode:    e.settings.Mode,
		Message: fmt.Sprintf("第 %d 局开始！已秘密埋入 %d 颗炸弹", e.round, len(e.activeBombs)),
	}, false)
	e.touchLocked()
	return e.snapshotLocked(), nil
}

func (e *Engine) ResetGame(clearViewers bool) StateSnapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	if clearViewers {
		kept := make([]Player, 0, len(e.players))
		for _, p := range e.players {
			if p.Role != RoleViewer {
				p.Eliminated = false
				kept = append(kept, p)
			}
		}
		e.players = kept
	} else {
		for i := range e.players {
			e.players[i].Eliminated = false
		}
	}
	if !e.multiplayer.Active {
		e.syncHostPlayerLocked()
	}
	e.phase = PhaseIdle
	e.currentTurnIndex = 0
	e.diagToggle = 0
	e.lastExplodedPlayer = ""
	e.history = nil
	e.rebuildIdleBoardLocked()
	e.recordEffectLocked(LastEffect{
		Kind:    "reset",
		Mode:    e.settings.Mode,
		Message: "棋盘已重置",
	}, false)
	e.touchLocked()
	return e.snapshotLocked()
}

// HandleDanmu processes a normalized viewer danmu event during signup or playing phases.
func (e *Engine) HandleDanmu(streamerID string, ev DanmuEvent) GuessResult {
	e.mu.Lock()
	defer e.mu.Unlock()

	if ev.UID <= 0 || ev.Text == "" {
		return GuessResult{Accepted: false, Reason: "ignored", Snapshot: e.snapshotLocked()}
	}
	viewerID := fmt.Sprintf("v:%s:%d", streamerID, ev.UID)

	switch e.phase {
	case PhaseSignup:
		if !MatchJoinKeyword(ev.Text, e.settings.JoinKeywords) {
			return GuessResult{Accepted: false, Reason: "not-keyword", Snapshot: e.snapshotLocked()}
		}
		for i := range e.players {
			if e.players[i].ID == viewerID {
				// Update latest avatar/name if available.
				if ev.Uname != "" {
					e.players[i].Name = truncateRunes(ev.Uname, 24)
				}
				if ev.Face != "" {
					e.players[i].Face = ev.Face
				}
				return GuessResult{Accepted: false, Reason: "already-joined", Snapshot: e.snapshotLocked()}
			}
		}
		if len(e.players) >= e.settings.MaxPlayers {
			return GuessResult{Accepted: false, Reason: "room-full", Snapshot: e.snapshotLocked()}
		}
		p := Player{
			ID:         viewerID,
			Name:       truncateRunes(ev.Uname, 24),
			Face:       ev.Face,
			Role:       RoleViewer,
			UID:        ev.UID,
			StreamerID: streamerID,
		}
		e.players = append(e.players, p)
		e.recordEffectLocked(LastEffect{
			Kind:      "signup",
			Mode:      e.settings.Mode,
			ActorName: p.Name,
			ActorFace: p.Face,
			ActorRole: p.Role,
			Message:   fmt.Sprintf("观众 %s 发送弹幕加入！", p.Name),
		}, false)
		e.touchLocked()
		return GuessResult{Accepted: true, Kind: "signup", Snapshot: e.snapshotLocked()}

	case PhasePlaying:
		if len(e.players) == 0 {
			return GuessResult{Accepted: false, Reason: "no-players", Snapshot: e.snapshotLocked()}
		}
		cur := e.players[e.currentTurnIndex]
		if cur.ID != viewerID {
			return GuessResult{Accepted: false, Reason: "not-your-turn", Snapshot: e.snapshotLocked()}
		}
		num, ok := ExtractGuessNumber(ev.Text)
		if !ok {
			return GuessResult{Accepted: false, Reason: "not-number", Snapshot: e.snapshotLocked()}
		}
		if ev.Face != "" && cur.Face != ev.Face {
			e.players[e.currentTurnIndex].Face = ev.Face
		}
		if ev.Uname != "" && cur.Name != ev.Uname {
			e.players[e.currentTurnIndex].Name = truncateRunes(ev.Uname, 24)
		}
		return e.applyGuessLocked(viewerID, num, false)

	default:
		return GuessResult{Accepted: false, Reason: "inactive-phase", Snapshot: e.snapshotLocked()}
	}
}

// SubmitGuess processes a click/guess by the active actor (or host override).
func (e *Engine) SubmitGuess(actorID string, number int, hostOverride bool) GuessResult {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.applyGuessLocked(actorID, number, hostOverride)
}

func (e *Engine) applyGuessLocked(actorID string, number int, hostOverride bool) GuessResult {
	if e.phase != PhasePlaying || len(e.players) == 0 {
		return GuessResult{Accepted: false, Reason: "not-playing", Snapshot: e.snapshotLocked()}
	}
	idx, ok := e.cellByNum[number]
	if !ok {
		return GuessResult{Accepted: false, Reason: "out-of-range", Snapshot: e.snapshotLocked()}
	}
	cell := &e.cells[idx]
	if cell.Eliminated {
		return GuessResult{Accepted: false, Reason: "already-eliminated", Snapshot: e.snapshotLocked()}
	}
	cur := &e.players[e.currentTurnIndex]
	if !hostOverride && actorID != cur.ID {
		return GuessResult{Accepted: false, Reason: "not-your-turn", Snapshot: e.snapshotLocked()}
	}

	cur.GuessCount++
	actorName := cur.Name
	actorFace := cur.Face
	actorRole := cur.Role
	r0, c0 := cell.Row, cell.Col

	if e.activeBombs[number] {
		delete(e.activeBombs, number)
		cell.Eliminated = true
		cell.RevealedBomb = true
		cell.PickedBy = actorName
		cur.BoomCount++
		cur.Eliminated = true
		e.lastExplodedPlayer = actorName

		msg := fmt.Sprintf("💥 轰！%s 踩中了炸弹数字 %d！", actorName, number)
		if !e.settings.ContinueAfterBoom || len(e.activeBombs) == 0 {
			e.phase = PhaseExploded
			for i := range e.cells {
				if e.activeBombs[e.cells[i].Number] {
					e.cells[i].RevealedBomb = true
				}
			}
			e.recordEffectLocked(LastEffect{
				Kind:              "boom",
				Mode:              e.settings.Mode,
				PickedNumber:      number,
				PickedRow:         r0,
				PickedCol:         c0,
				EliminatedNumbers: []int{number},
				ActorName:         actorName,
				ActorFace:         actorFace,
				ActorRole:         actorRole,
				Message:           msg,
			}, true)
			e.touchLocked()
			return GuessResult{Accepted: true, Kind: "boom", Eliminated: 1, Snapshot: e.snapshotLocked()}
		}

		// Continue playing with remaining bombs and players.
		if e.alivePlayersCountLocked() == 0 {
			for i := range e.players {
				e.players[i].Eliminated = false
			}
		}
		e.advanceTurnLocked()
		e.recordEffectLocked(LastEffect{
			Kind:              "boom",
			Mode:              e.settings.Mode,
			PickedNumber:      number,
			PickedRow:         r0,
			PickedCol:         c0,
			EliminatedNumbers: []int{number},
			ActorName:         actorName,
			ActorFace:         actorFace,
			ActorRole:         actorRole,
			Message:           fmt.Sprintf("%s 剩余 %d 颗炸弹，对局继续！", msg, len(e.activeBombs)),
		}, true)
		e.touchLocked()
		return GuessResult{Accepted: true, Kind: "boom", Eliminated: 1, Snapshot: e.snapshotLocked()}
	}

	// Safe guess: compute elimination according to active mode.
	eliminated, cutAxis, radarDist, radarHeat, msg := e.eliminateSafeLocked(idx, actorName)
	e.advanceTurnLocked()
	e.recordEffectLocked(LastEffect{
		Kind:              "safe",
		Mode:              e.settings.Mode,
		PickedNumber:      number,
		PickedRow:         r0,
		PickedCol:         c0,
		EliminatedNumbers: eliminated,
		CutAxis:           cutAxis,
		RadarDist:         radarDist,
		RadarHeat:         radarHeat,
		ActorName:         actorName,
		ActorFace:         actorFace,
		ActorRole:         actorRole,
		Message:           msg,
	}, true)
	e.touchLocked()
	return GuessResult{Accepted: true, Kind: "safe", Eliminated: len(eliminated), Snapshot: e.snapshotLocked()}
}

func (e *Engine) eliminateSafeLocked(idx int, actorName string) (eliminated []int, cutAxis string, radarDist int, radarHeat string, msg string) {
	target := e.cells[idx]
	r0, c0 := target.Row, target.Col
	num0 := target.Number
	radarDist = -1

	markElim := func(i int, picked bool) {
		if e.cells[i].Eliminated || e.activeBombs[e.cells[i].Number] {
			return
		}
		e.cells[i].Eliminated = true
		if picked {
			e.cells[i].PickedBy = actorName
		}
		eliminated = append(eliminated, e.cells[i].Number)
	}

	// Always eliminate the chosen safe cell itself first.
	markElim(idx, true)

	bombCells := make([]Cell, 0, len(e.activeBombs))
	for i := range e.cells {
		if e.activeBombs[e.cells[i].Number] && !e.cells[i].Eliminated {
			bombCells = append(bombCells, e.cells[i])
		}
	}

	switch e.settings.Mode {
	case ModeDiagonal:
		axis := e.nextDiagAxisLocked()
		cutAxis = axis
		if e.settings.DiagonalDirection == DiagAlternate {
			e.diagToggle++
		}
		diagKey := func(r, c int) int {
			if axis == DiagBackslash {
				return r - c
			}
			return r + c
		}
		k0 := diagKey(r0, c0)
		hasBelow, hasAbove, hasEqual := false, false, false
		for _, bc := range bombCells {
			kb := diagKey(bc.Row, bc.Col)
			switch {
			case kb < k0:
				hasBelow = true
			case kb > k0:
				hasAbove = true
			default:
				hasEqual = true
			}
		}
		hasAliveInSide := func(side int) bool {
			for _, c := range e.cells {
				if c.Eliminated || e.activeBombs[c.Number] {
					continue
				}
				kb := diagKey(c.Row, c.Col)
				if (side < 0 && kb < k0) || (side > 0 && kb > k0) {
					return true
				}
			}
			return false
		}
		elimDiagBand := func(side int, includeEqual bool) {
			if includeEqual {
				for i := range e.cells {
					if diagKey(e.cells[i].Row, e.cells[i].Col) == k0 {
						markElim(i, false)
					}
				}
			}
			if side == 0 {
				return
			}
			const bandWidth = 2
			clearedInBand := 0
			for i := range e.cells {
				kb := diagKey(e.cells[i].Row, e.cells[i].Col)
				if (side < 0 && kb >= k0-bandWidth && kb < k0) || (side > 0 && kb > k0 && kb <= k0+bandWidth) {
					before := len(eliminated)
					markElim(i, false)
					clearedInBand += len(eliminated) - before
				}
			}
			// If the adjacent 2 diagonals were already cleared, chip away the nearest active diagonal on the safe side.
			if clearedInBand == 0 {
				found := false
				nearestK := 0
				for _, c := range e.cells {
					if c.Eliminated || e.activeBombs[c.Number] {
						continue
					}
					kb := diagKey(c.Row, c.Col)
					if side < 0 && kb < k0 {
						if !found || kb > nearestK {
							nearestK = kb
							found = true
						}
					} else if side > 0 && kb > k0 {
						if !found || kb < nearestK {
							nearestK = kb
							found = true
						}
					}
				}
				if found {
					for i := range e.cells {
						if diagKey(e.cells[i].Row, e.cells[i].Col) == nearestK {
							markElim(i, false)
						}
					}
				}
			}
		}

		chosenSide := 0
		includeEqual := !hasEqual
		if !hasBelow && !hasAbove && hasEqual {
			includeEqual = false
			var sides []int
			if hasAliveInSide(-1) {
				sides = append(sides, -1)
			}
			if hasAliveInSide(1) {
				sides = append(sides, 1)
			}
			if len(sides) > 0 {
				chosenSide = sides[e.rng.Intn(len(sides))]
			}
		} else if !hasBelow && hasAbove {
			chosenSide = -1
		} else if hasBelow && !hasAbove {
			chosenSide = 1
		} else if !hasBelow && !hasAbove {
			chosenSide = -1
		}
		elimDiagBand(chosenSide, includeEqual)

		axisLabel := "正斜线 /"
		if axis == DiagBackslash {
			axisLabel = "反斜线 \\"
		}
		msg = fmt.Sprintf("%s 选了 %d（安全），沿%s削去安全斜带共 %d 格", actorName, num0, axisLabel, len(eliminated))

	case ModeCross:
		cutAxis = "cross"
		type region struct {
			label string
			match func(c Cell) bool
		}
		quads := []region{
			{label: "左上", match: func(c Cell) bool { return c.Row < r0 && c.Col < c0 }},
			{label: "右上", match: func(c Cell) bool { return c.Row < r0 && c.Col > c0 }},
			{label: "左下", match: func(c Cell) bool { return c.Row > r0 && c.Col < c0 }},
			{label: "右下", match: func(c Cell) bool { return c.Row > r0 && c.Col > c0 }},
		}
		filterSafe := func(regions []region) []region {
			var out []region
			for _, rg := range regions {
				hasBomb := false
				for _, bc := range bombCells {
					if rg.match(bc) {
						hasBomb = true
						break
					}
				}
				if hasBomb {
					continue
				}
				hasAlive := false
				for _, c := range e.cells {
					if !c.Eliminated && !e.activeBombs[c.Number] && rg.match(c) {
						hasAlive = true
						break
					}
				}
				if hasAlive {
					out = append(out, rg)
				}
			}
			return out
		}

		safeQuads := filterSafe(quads)
		if len(safeQuads) > 0 {
			picked := safeQuads[e.rng.Intn(len(safeQuads))]
			for i := range e.cells {
				if picked.match(e.cells[i]) {
					markElim(i, false)
				}
			}
			msg = fmt.Sprintf("%s 选了 %d（安全），清空%s象限共 %d 格", actorName, num0, picked.label, len(eliminated))
		} else {
			rays := []region{
				{label: "上方", match: func(c Cell) bool { return c.Row < r0 && c.Col == c0 }},
				{label: "下方", match: func(c Cell) bool { return c.Row > r0 && c.Col == c0 }},
				{label: "左侧", match: func(c Cell) bool { return c.Row == r0 && c.Col < c0 }},
				{label: "右侧", match: func(c Cell) bool { return c.Row == r0 && c.Col > c0 }},
			}
			safeRays := filterSafe(rays)
			if len(safeRays) > 0 {
				picked := safeRays[e.rng.Intn(len(safeRays))]
				for i := range e.cells {
					if picked.match(e.cells[i]) {
						markElim(i, false)
					}
				}
				msg = fmt.Sprintf("%s 选了 %d（安全），清空十字方向安全格共 %d 格", actorName, num0, len(eliminated))
			} else {
				msg = fmt.Sprintf("%s 选了 %d（安全），仅消除当前格", actorName, num0)
			}
		}

	case ModeLine:
		hasRowBomb, hasColBomb := false, false
		for _, bc := range bombCells {
			if bc.Row == r0 {
				hasRowBomb = true
			}
			if bc.Col == c0 {
				hasColBomb = true
			}
		}
		rowHasAlive, colHasAlive := false, false
		for _, c := range e.cells {
			if c.Eliminated || e.activeBombs[c.Number] {
				continue
			}
			if c.Row == r0 {
				rowHasAlive = true
			}
			if c.Col == c0 {
				colHasAlive = true
			}
		}
		canClearRow := !hasRowBomb && rowHasAlive
		canClearCol := !hasColBomb && colHasAlive
		switch {
		case canClearRow && canClearCol:
			if e.rng.Intn(2) == 0 {
				canClearCol = false
			} else {
				canClearRow = false
			}
		}
		if canClearRow {
			for i := range e.cells {
				if e.cells[i].Row == r0 {
					markElim(i, false)
				}
			}
			cutAxis = "row"
			msg = fmt.Sprintf("%s 选了 %d（安全），清空第 %d 行共 %d 格", actorName, num0, r0+1, len(eliminated))
		} else if canClearCol {
			for i := range e.cells {
				if e.cells[i].Col == c0 {
					markElim(i, false)
				}
			}
			cutAxis = "col"
			msg = fmt.Sprintf("%s 选了 %d（安全），清空第 %d 列共 %d 格", actorName, num0, c0+1, len(eliminated))
		} else {
			cutAxis = "cross"
			msg = fmt.Sprintf("%s 选了 %d（安全），本行本列均有危险气息，仅消除当前格", actorName, num0)
		}

	case ModeRadar:
		cutAxis = "radar"
		minDist := 1 << 30
		for _, bc := range bombCells {
			d := chebyshevDist(r0, c0, bc.Row, bc.Col)
			if d < minDist {
				minDist = d
			}
		}
		if minDist == 1<<30 {
			minDist = 0
		}
		radarHeat = radarHeatLevel(minDist)
		// Never expose exact numeric distance and only eliminate the clicked cell itself.
		radarDist = 0
		e.cells[idx].RadarDist = 0
		e.cells[idx].RadarHeat = radarHeat
		switch radarHeat {
		case "hot":
			msg = fmt.Sprintf("%s 选了 %d（极烫 · 炸弹就在附近！）", actorName, num0)
		case "warm":
			msg = fmt.Sprintf("%s 选了 %d（烫手 · 离炸弹很近了）", actorName, num0)
		case "cool":
			msg = fmt.Sprintf("%s 选了 %d（温热 · 不远不近）", actorName, num0)
		default:
			msg = fmt.Sprintf("%s 选了 %d（冰冷 · 离炸弹挺远的）", actorName, num0)
		}

	default:
		// standard, spiral, snake
		cutAxis = "linear"
		useOrderIndex := e.settings.Mode == ModeSpiral || e.settings.Mode == ModeSnake || !e.settings.ShuffleNumbers
		keyOf := func(c Cell) int {
			if useOrderIndex {
				return c.OrderIndex
			}
			return c.Number
		}
		k0 := keyOf(target)
		hasLower, hasHigher := false, false
		for _, bc := range bombCells {
			kb := keyOf(bc)
			if kb < k0 {
				hasLower = true
			} else if kb > k0 {
				hasHigher = true
			}
		}
		if !hasLower {
			for i := range e.cells {
				if keyOf(e.cells[i]) < k0 {
					markElim(i, false)
				}
			}
		}
		if !hasHigher {
			for i := range e.cells {
				if keyOf(e.cells[i]) > k0 {
					markElim(i, false)
				}
			}
		}
		if hasLower && hasHigher {
			msg = fmt.Sprintf("%s 选了 %d（安全），两侧均有炸弹，仅消除当前格", actorName, num0)
		} else {
			msg = fmt.Sprintf("%s 选了 %d（安全），消除了 %d 格", actorName, num0, len(eliminated))
		}
	}
	return eliminated, cutAxis, radarDist, radarHeat, msg
}

func (e *Engine) alivePlayersCountLocked() int {
	n := 0
	for _, p := range e.players {
		if !p.Eliminated {
			n++
		}
	}
	return n
}

func (e *Engine) fixTurnIndexLocked() {
	if len(e.players) == 0 {
		e.currentTurnIndex = 0
		return
	}
	if e.currentTurnIndex >= len(e.players) {
		e.currentTurnIndex = 0
	}
	if e.players[e.currentTurnIndex].Eliminated {
		e.advanceTurnLocked()
	}
}

func (e *Engine) advanceTurnLocked() {
	if len(e.players) == 0 {
		e.currentTurnIndex = 0
		return
	}
	for i := 1; i <= len(e.players); i++ {
		next := (e.currentTurnIndex + i) % len(e.players)
		if !e.players[next].Eliminated {
			e.currentTurnIndex = next
			e.turnStartedAt = e.now().UTC()
			return
		}
	}
	e.currentTurnIndex = 0
	e.turnStartedAt = e.now().UTC()
}

func (e *Engine) Snapshot() StateSnapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.snapshotLocked()
}

func (e *Engine) snapshotLocked() StateSnapshot {
	cells := make([]Cell, len(e.cells))
	copy(cells, e.cells)

	players := make([]Player, len(e.players))
	copy(players, e.players)

	remaining := 0
	minRange := 0
	maxRange := 0
	for _, c := range cells {
		if !c.Eliminated {
			remaining++
			if minRange == 0 || c.Number < minRange {
				minRange = c.Number
			}
			if c.Number > maxRange {
				maxRange = c.Number
			}
		}
	}
	if remaining == 0 {
		minRange = e.settings.MinNumber
		maxRange = e.settings.MaxNumber
	}

	var curPlayerID string
	if len(players) > 0 && e.currentTurnIndex >= 0 && e.currentTurnIndex < len(players) {
		curPlayerID = players[e.currentTurnIndex].ID
	}

	var explodedNums []int
	if e.phase == PhaseExploded {
		for _, c := range cells {
			if c.RevealedBomb {
				explodedNums = append(explodedNums, c.Number)
			}
		}
		sort.Ints(explodedNums)
	}

	var effCopy *LastEffect
	if e.lastEffect != nil {
		cp := *e.lastEffect
		if len(cp.EliminatedNumbers) > 0 {
			cp.EliminatedNumbers = append([]int(nil), cp.EliminatedNumbers...)
		}
		effCopy = &cp
	}

	var histCopy []HistoryEntry
	if len(e.history) > 0 {
		histCopy = make([]HistoryEntry, len(e.history))
		copy(histCopy, e.history)
	}

	mpCopy := e.multiplayer
	if len(mpCopy.Members) > 0 {
		mpCopy.Members = append([]RoomMember(nil), mpCopy.Members...)
	}

	var nextDiag string
	if e.settings.Mode == ModeDiagonal {
		nextDiag = e.nextDiagAxisLocked()
	}

	var turnStart string
	if !e.turnStartedAt.IsZero() && e.phase == PhasePlaying {
		turnStart = e.turnStartedAt.Format(time.RFC3339)
	}

	return StateSnapshot{
		Phase:              e.phase,
		Round:              e.round,
		Settings:           e.settings,
		Rows:               e.rows,
		Cols:               e.cols,
		Cells:              cells,
		Players:            players,
		CurrentTurnIndex:   e.currentTurnIndex,
		CurrentPlayerID:    curPlayerID,
		CurrentRangeMin:    minRange,
		CurrentRangeMax:    maxRange,
		RemainingCells:     remaining,
		BombCount:          e.settings.BombCount,
		RemainingBombs:     len(e.activeBombs),
		OnlyBombsLeft:      e.phase == PhasePlaying && len(e.activeBombs) > 0 && remaining == len(e.activeBombs),
		NextDiagonalAxis:   nextDiag,
		TurnStartedAt:      turnStart,
		LastEffect:         effCopy,
		History:            histCopy,
		LastExplodedPlayer: e.lastExplodedPlayer,
		ExplodedNumbers:    explodedNums,
		Multiplayer:        mpCopy,
		UpdatedAt:          e.updatedAt.Format(time.RFC3339),
	}
}

func (e *Engine) SecretBombCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.activeBombs)
}

// SecretBombs is intended solely for internal unit tests verifying zero false-elimination.
func (e *Engine) SecretBombs() []int {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]int, 0, len(e.activeBombs))
	for k := range e.activeBombs {
		out = append(out, k)
	}
	sort.Ints(out)
	return out
}

func ModeDisplayName(mode string) string {
	switch mode {
	case ModeStandard:
		return "标准正序"
	case ModeDiagonal:
		return "斜向消除"
	case ModeCross:
		return "十字象限"
	case ModeLine:
		return "整行整列"
	case ModeSpiral:
		return "螺旋路径"
	case ModeSnake:
		return "蛇形路径"
	case ModeRadar:
		return "冷热雷达"
	default:
		return mode
	}
}

func PhaseDisplayName(phase string) string {
	switch phase {
	case PhaseIdle:
		return "待机中"
	case PhaseSignup:
		return "报名中"
	case PhasePlaying:
		return "对局中"
	case PhaseExploded:
		return "已引爆"
	default:
		return phase
	}
}

func (e *Engine) StatusSummary() map[string]any {
	snap := e.Snapshot()
	curName := "—"
	if len(snap.Players) > 0 && snap.CurrentTurnIndex >= 0 && snap.CurrentTurnIndex < len(snap.Players) {
		curName = snap.Players[snap.CurrentTurnIndex].Name
	}
	mpText := "单机模式"
	if snap.Multiplayer.Active {
		if snap.Multiplayer.Connected {
			mpText = "联机房间 " + snap.Multiplayer.RoomCode
		} else {
			mpText = "联机重连中"
		}
	}
	return map[string]any{
		"phase":             snap.Phase,
		"mode":              snap.Settings.Mode,
		"currentPlayer":     curName,
		"remainingCells":    strconv.Itoa(snap.RemainingCells),
		"playerCount":       strconv.Itoa(len(snap.Players)),
		"multiplayerStatus": mpText,
	}
}

// ExportSession returns a deep-copied snapshot of the single-player game state for persistence.
func (e *Engine) ExportSession() SessionSnapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	cells := make([]Cell, len(e.cells))
	copy(cells, e.cells)
	players := make([]Player, len(e.players))
	copy(players, e.players)
	history := make([]HistoryEntry, len(e.history))
	copy(history, e.history)
	bombs := make([]int, 0, len(e.activeBombs))
	for num, active := range e.activeBombs {
		if active {
			bombs = append(bombs, num)
		}
	}
	sort.Ints(bombs)
	return SessionSnapshot{
		SchemaVersion:      SessionSchemaVersion,
		Phase:              e.phase,
		Round:              e.round,
		Rows:               e.rows,
		Cols:               e.cols,
		Cells:              cells,
		ActiveBombs:        bombs,
		Players:            players,
		CurrentTurnIndex:   e.currentTurnIndex,
		History:            history,
		LastExplodedPlayer: e.lastExplodedPlayer,
		DiagToggle:         e.diagToggle,
		UpdatedAt:          e.updatedAt.UnixMilli(),
	}
}

// RestoreSession restores a previously persisted single-player session snapshot with validation.
func (e *Engine) RestoreSession(s SessionSnapshot) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if len(s.Cells) == 0 || s.Rows <= 0 || s.Cols <= 0 || s.Rows*s.Cols < len(s.Cells) {
		return fmt.Errorf("session board dimensions invalid")
	}
	switch s.Phase {
	case PhaseIdle, PhaseSignup, PhasePlaying, PhaseExploded:
	default:
		return fmt.Errorf("session phase invalid: %s", s.Phase)
	}

	cells := make([]Cell, len(s.Cells))
	copy(cells, s.Cells)
	idxMap := make(map[int]int, len(cells))
	for i, c := range cells {
		if _, dup := idxMap[c.Number]; dup {
			return fmt.Errorf("session contains duplicate cell number %d", c.Number)
		}
		idxMap[c.Number] = i
	}
	bombs := make(map[int]bool, len(s.ActiveBombs))
	for _, b := range s.ActiveBombs {
		if _, ok := idxMap[b]; ok {
			bombs[b] = true
		}
	}
	players := make([]Player, len(s.Players))
	copy(players, s.Players)
	turnIdx := s.CurrentTurnIndex
	if len(players) == 0 {
		turnIdx = 0
	} else if turnIdx < 0 || turnIdx >= len(players) {
		turnIdx = 0
	}
	history := make([]HistoryEntry, len(s.History))
	copy(history, s.History)
	if len(history) > maxHistoryEntries {
		history = history[len(history)-maxHistoryEntries:]
	}

	e.phase = s.Phase
	e.round = s.Round
	e.rows = s.Rows
	e.cols = s.Cols
	e.cells = cells
	e.cellByNum = idxMap
	e.activeBombs = bombs
	e.players = players
	e.currentTurnIndex = turnIdx
	e.history = history
	e.lastExplodedPlayer = s.LastExplodedPlayer
	e.diagToggle = s.DiagToggle
	if s.UpdatedAt > 0 {
		e.updatedAt = time.UnixMilli(s.UpdatedAt).UTC()
	} else {
		e.updatedAt = e.now().UTC()
	}
	e.syncHostPlayerLocked()
	return nil
}
