package coordinator

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"srelm-bomb/internal/dedup"
	"srelm-bomb/internal/game"
	"srelm-bomb/internal/multiplayer"
	"srelm-bomb/internal/pluginconfig"
)

type Coordinator struct {
	dataDir string
	engine  *game.Engine
	dedup   *dedup.EventWindow
	mp      *multiplayer.Client

	mu        sync.RWMutex
	serverURL string
	events    int64
	listeners []func(game.StateSnapshot)
	onWarn    func(string)
}

func New(dataDir string, cfg pluginconfig.Config, initialSettings game.Settings, onWarn func(string)) *Coordinator {
	// Sync hostName & joinKeywords from config.json when present.
	if strings.TrimSpace(cfg.HostName) != "" {
		initialSettings.HostName = cfg.HostName
	}
	if strings.TrimSpace(cfg.JoinKeywords) != "" {
		initialSettings.JoinKeywords = pluginconfig.ParseKeywords(cfg.JoinKeywords)
	}
	c := &Coordinator{
		dataDir:   dataDir,
		engine:    game.NewEngine(initialSettings),
		dedup:     dedup.NewEventWindow(dedup.DefaultWindowTTL, dedup.DefaultMaxItems),
		serverURL: strings.TrimSpace(cfg.ServerURL),
		onWarn:    onWarn,
	}
	c.mp = multiplayer.NewClient(multiplayer.Callbacks{
		OnState: func(snap game.StateSnapshot) {
			c.notify(snap)
		},
		OnStatus: func(mp game.MultiplayerState) {
			if !mp.Active {
				c.engine.SetMultiplayerState(mp)
			}
			c.notify(c.Snapshot())
		},
		OnError: func(msg string) {
			if c.onWarn != nil && msg != "" {
				c.onWarn("联机提示：" + msg)
			}
		},
	})
	return c
}

func (c *Coordinator) Subscribe(fn func(game.StateSnapshot)) {
	if fn == nil {
		return
	}
	c.mu.Lock()
	c.listeners = append(c.listeners, fn)
	c.mu.Unlock()
}

func (c *Coordinator) notify(snap game.StateSnapshot) {
	c.mu.RLock()
	list := make([]func(game.StateSnapshot), len(c.listeners))
	copy(list, c.listeners)
	c.mu.RUnlock()
	for _, fn := range list {
		fn(snap)
	}
}

func (c *Coordinator) Snapshot() game.StateSnapshot {
	if c.mp.IsActive() {
		if remote := c.mp.LastState(); remote != nil {
			return *remote
		}
		snap := c.engine.Snapshot()
		snap.Multiplayer = c.mp.Status()
		return snap
	}
	snap := c.engine.Snapshot()
	c.mu.RLock()
	if snap.Multiplayer.ServerURL == "" && c.serverURL != "" {
		snap.Multiplayer.ServerURL = c.serverURL
	}
	c.mu.RUnlock()
	return snap
}

func (c *Coordinator) EventCount() int64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.events
}

func (c *Coordinator) DefaultServerURL() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.serverURL
}

func (c *Coordinator) ApplyConfig(cfg pluginconfig.Config) {
	c.mu.Lock()
	c.serverURL = strings.TrimSpace(cfg.ServerURL)
	c.mu.Unlock()

	cur := c.engine.Settings()
	if strings.TrimSpace(cfg.HostName) != "" {
		cur.HostName = cfg.HostName
	}
	if strings.TrimSpace(cfg.JoinKeywords) != "" {
		cur.JoinKeywords = pluginconfig.ParseKeywords(cfg.JoinKeywords)
	}
	snap := c.engine.UpdateSettings(cur)
	c.persistSettings(snap.Settings)
	if !c.mp.IsActive() {
		c.notify(c.Snapshot())
	}
}

func (c *Coordinator) persistSettings(s game.Settings) {
	if err := game.SaveSettings(c.dataDir, s); err != nil && c.onWarn != nil {
		c.onWarn("保存玩法设置失败：" + err.Error())
	}
}

func (c *Coordinator) Flush() {
	c.persistSettings(c.engine.Settings())
}

func (c *Coordinator) Close() {
	c.Flush()
	c.mp.Leave()
}

// HandleBaseEvent processes a raw normalized event payload from Srelm host.
func (c *Coordinator) HandleBaseEvent(raw json.RawMessage) (handled bool, reason string) {
	ev, isDanmu, err := game.ParseDanmuEvent(raw)
	if err != nil {
		if c.onWarn != nil {
			c.onWarn("解析弹幕事件失败：" + err.Error())
		}
		return false, "invalid"
	}
	if !isDanmu {
		return false, "ignored"
	}
	if ev.ID != "" && !c.dedup.MarkIfNew(ev.ID) {
		return false, "duplicate"
	}
	c.mu.Lock()
	c.events++
	c.mu.Unlock()

	if c.mp.IsActive() {
		c.mp.ForwardDanmu(ev)
		return true, "forwarded"
	}
	res := c.engine.HandleDanmu("local", ev)
	if res.Accepted {
		c.notify(c.Snapshot())
		return true, res.Kind
	}
	return false, res.Reason
}

// HandleDirectDanmu injects a danmu event directly (standalone debug endpoint).
func (c *Coordinator) HandleDirectDanmu(ev game.DanmuEvent) game.StateSnapshot {
	if ev.ID != "" && !c.dedup.MarkIfNew(ev.ID) {
		return c.Snapshot()
	}
	c.mu.Lock()
	c.events++
	c.mu.Unlock()
	if c.mp.IsActive() {
		c.mp.ForwardDanmu(ev)
		return c.Snapshot()
	}
	res := c.engine.HandleDanmu("local", ev)
	if res.Accepted {
		c.notify(c.Snapshot())
	}
	return c.Snapshot()
}

// Dispatch executes a GUI/Web/IPC action against either the local engine or the active multiplayer room.
func (c *Coordinator) Dispatch(actionType string, payload json.RawMessage) (game.StateSnapshot, error) {
	switch actionType {
	case "mp_create":
		var req struct {
			ServerURL          string `json:"serverUrl"`
			StreamerName       string `json:"streamerName"`
			Secret             string `json:"secret"`
			AllowAudienceDanmu bool   `json:"allowAudienceDanmu"`
			SharedControl      bool   `json:"sharedControl"`
		}
		if err := json.Unmarshal(payload, &req); err != nil {
			return c.Snapshot(), fmt.Errorf("建房参数无效")
		}
		srvURL := strings.TrimSpace(req.ServerURL)
		if srvURL == "" {
			srvURL = c.DefaultServerURL()
		}
		name := strings.TrimSpace(req.StreamerName)
		if name == "" {
			name = c.engine.Settings().HostName
		}
		snap, err := c.mp.CreateRoom(srvURL, name, req.Secret, c.engine.Settings(), req.AllowAudienceDanmu, req.SharedControl)
		if err != nil {
			return c.Snapshot(), err
		}
		if c.dataDir != "" && srvURL != "" {
			_ = pluginconfig.SaveFields(c.dataDir, map[string]any{"serverUrl": srvURL})
			c.mu.Lock()
			c.serverURL = srvURL
			c.mu.Unlock()
		}
		return snap, nil

	case "mp_join":
		var req struct {
			ServerURL    string `json:"serverUrl"`
			RoomCode     string `json:"roomCode"`
			StreamerName string `json:"streamerName"`
			Secret       string `json:"secret"`
		}
		if err := json.Unmarshal(payload, &req); err != nil {
			return c.Snapshot(), fmt.Errorf("加入参数无效")
		}
		srvURL := strings.TrimSpace(req.ServerURL)
		if srvURL == "" {
			srvURL = c.DefaultServerURL()
		}
		name := strings.TrimSpace(req.StreamerName)
		if name == "" {
			name = c.engine.Settings().HostName
		}
		snap, err := c.mp.JoinRoom(srvURL, req.RoomCode, name, req.Secret)
		if err != nil {
			return c.Snapshot(), err
		}
		if c.dataDir != "" && srvURL != "" {
			_ = pluginconfig.SaveFields(c.dataDir, map[string]any{"serverUrl": srvURL})
			c.mu.Lock()
			c.serverURL = srvURL
			c.mu.Unlock()
		}
		return snap, nil

	case "mp_leave":
		c.mp.Leave()
		snap := c.Snapshot()
		c.notify(snap)
		return snap, nil

	case "mp_update_options":
		if !c.mp.IsActive() {
			return c.Snapshot(), fmt.Errorf("当前未处于联机房间")
		}
		var ro map[string]any
		if err := json.Unmarshal(payload, &ro); err != nil {
			return c.Snapshot(), fmt.Errorf("参数无效")
		}
		if err := c.mp.SendAction("update_room_options", ro); err != nil {
			return c.Snapshot(), err
		}
		return c.Snapshot(), nil
	}

	if c.mp.IsActive() {
		var anyPayload any
		if len(payload) > 0 {
			if err := json.Unmarshal(payload, &anyPayload); err != nil {
				return c.Snapshot(), fmt.Errorf("参数无效")
			}
		} else {
			anyPayload = map[string]any{}
		}
		// Persist visual theme/layout preferences locally too so OBS & next session keep them.
		if actionType == "update_settings" {
			var next game.Settings
			if json.Unmarshal(payload, &next) == nil {
				c.persistSettings(next)
			}
		}
		if err := c.mp.SendAction(actionType, anyPayload); err != nil {
			return c.Snapshot(), err
		}
		return c.Snapshot(), nil
	}

	switch actionType {
	case "start_signup":
		snap := c.engine.StartSignup()
		c.notify(c.Snapshot())
		return snap, nil
	case "stop_signup":
		snap := c.engine.StopSignup()
		c.notify(c.Snapshot())
		return snap, nil
	case "start_game":
		snap, err := c.engine.StartGame()
		if err != nil {
			return snap, err
		}
		c.notify(c.Snapshot())
		return snap, nil
	case "reset_game":
		var rp struct {
			ClearViewers bool `json:"clearViewers"`
		}
		if len(payload) > 0 {
			_ = json.Unmarshal(payload, &rp)
		}
		snap := c.engine.ResetGame(rp.ClearViewers)
		c.notify(c.Snapshot())
		return snap, nil
	case "guess":
		var gp struct {
			Number int `json:"number"`
		}
		if err := json.Unmarshal(payload, &gp); err != nil {
			return c.Snapshot(), fmt.Errorf("数字参数无效")
		}
		// In single-player mode, the host clicks directly with mouse (including on behalf of viewer turns if desired).
		res := c.engine.SubmitGuess("host", gp.Number, true)
		if !res.Accepted {
			return res.Snapshot, fmt.Errorf("%s", guessReason(res.Reason))
		}
		c.notify(c.Snapshot())
		return res.Snapshot, nil
	case "skip_turn":
		snap := c.engine.SkipTurn()
		c.notify(c.Snapshot())
		return snap, nil
	case "shuffle_players":
		snap := c.engine.ShufflePlayers()
		c.notify(c.Snapshot())
		return snap, nil
	case "add_player":
		var ap struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(payload, &ap); err != nil {
			return c.Snapshot(), fmt.Errorf("玩家名称无效")
		}
		snap, ok := c.engine.AddManualPlayer(ap.Name)
		if !ok {
			return snap, fmt.Errorf("无法添加（名称为空或人数已满）")
		}
		c.notify(c.Snapshot())
		return snap, nil
	case "remove_player":
		var rp struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(payload, &rp); err != nil {
			return c.Snapshot(), fmt.Errorf("参数无效")
		}
		snap := c.engine.RemovePlayer(rp.ID)
		c.notify(c.Snapshot())
		return snap, nil
	case "clear_viewers":
		snap := c.engine.ClearViewers()
		c.notify(c.Snapshot())
		return snap, nil
	case "update_settings":
		var next game.Settings
		if err := json.Unmarshal(payload, &next); err != nil {
			return c.Snapshot(), fmt.Errorf("设置参数无效")
		}
		snap := c.engine.UpdateSettings(next)
		c.persistSettings(snap.Settings)
		c.notify(c.Snapshot())
		return snap, nil
	default:
		return c.Snapshot(), fmt.Errorf("不支持的操作：%s", actionType)
	}
}

func (c *Coordinator) StatusFields() map[string]any {
	snap := c.Snapshot()
	curName := "—"
	if len(snap.Players) > 0 && snap.CurrentTurnIndex >= 0 && snap.CurrentTurnIndex < len(snap.Players) {
		curName = snap.Players[snap.CurrentTurnIndex].Name
	}
	mpText := "单机模式"
	if snap.Multiplayer.Active {
		if snap.Multiplayer.Connected {
			mpText = "房间 " + snap.Multiplayer.RoomCode
		} else {
			mpText = "联机重连中"
		}
	}
	return map[string]any{
		"phase":             snap.Phase,
		"mode":              snap.Settings.Mode,
		"currentPlayer":     curName,
		"remainingCells":    fmt.Sprintf("%d", snap.RemainingCells),
		"playerCount":       fmt.Sprintf("%d", len(snap.Players)),
		"multiplayerStatus": mpText,
		"events":            c.EventCount(),
	}
}

func guessReason(reason string) string {
	switch reason {
	case "already-eliminated":
		return "该数字已被消除"
	case "out-of-range":
		return "数字超出当前棋盘范围"
	case "not-playing":
		return "当前未在对局中"
	default:
		return "操作未生效"
	}
}
