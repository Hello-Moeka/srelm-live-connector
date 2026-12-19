package roomserver

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io/fs"
	"math/big"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"srelm-bomb/internal/game"
)

const (
	Version          = "1.0.3"
	maxMessageBytes  = 64 * 1024
	pingInterval     = 25 * time.Second
	pongWait         = 60 * time.Second
	writeWait        = 8 * time.Second
	defaultMaxRooms  = 200
	defaultIdleTTL   = 30 * time.Minute
	maxMembersPerRoom = 12
	roomCodeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
)

// Envelope is the JSON protocol frame shared between room server and plugin clients.
type Envelope struct {
	Type    string          `json:"type"`
	ReqID   string          `json:"reqId,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
	Error   string          `json:"error,omitempty"`
}

type Options struct {
	MaxRooms   int
	IdleTTL    time.Duration
	RoomSecret string
	StaticFS   fs.FS
}

type memberConn struct {
	id        string
	name      string
	conn      *websocket.Conn
	writeMu   sync.Mutex
	roomCode  string
	watching  string
	connected bool
	lastMsgAt time.Time
	msgTokens float64
}

func (m *memberConn) sendJSON(v any) error {
	m.writeMu.Lock()
	defer m.writeMu.Unlock()
	_ = m.conn.SetWriteDeadline(time.Now().Add(writeWait))
	return m.conn.WriteJSON(v)
}

func (m *memberConn) allowMessage(now time.Time) bool {
	if m.lastMsgAt.IsZero() {
		m.lastMsgAt = now
		m.msgTokens = 20
	}
	elapsed := now.Sub(m.lastMsgAt).Seconds()
	m.lastMsgAt = now
	m.msgTokens += elapsed * 15
	if m.msgTokens > 30 {
		m.msgTokens = 30
	}
	if m.msgTokens < 1 {
		return false
	}
	m.msgTokens -= 1
	return true
}

type room struct {
	code               string
	engine             *game.Engine
	hostMemberID       string
	allowAudienceDanmu bool
	sharedControl      bool
	members            map[string]*memberConn
	memberOrder        []string
	watchers           map[*memberConn]struct{}
	lastActive         time.Time
	broadcastMu        sync.Mutex
}

func (r *room) snapshotFor(selfID, selfName string) game.StateSnapshot {
	members := make([]game.RoomMember, 0, len(r.memberOrder))
	for _, id := range r.memberOrder {
		mc, ok := r.members[id]
		if !ok {
			continue
		}
		members = append(members, game.RoomMember{
			ID:        mc.id,
			Name:      mc.name,
			IsHost:    mc.id == r.hostMemberID,
			Connected: mc.connected,
		})
	}
	snap := r.engine.Snapshot()
	snap.Multiplayer = game.MultiplayerState{
		Active:             true,
		Connected:          true,
		RoomCode:           r.code,
		SelfID:             selfID,
		SelfName:           selfName,
		IsRoomHost:         selfID == r.hostMemberID,
		AllowAudienceDanmu: r.allowAudienceDanmu,
		SharedControl:      r.sharedControl,
		Members:            members,
	}
	return snap
}

type Server struct {
	opts     Options
	upgrader websocket.Upgrader

	mu         sync.Mutex
	rooms      map[string]*room
	conns      int
	stopCh     chan struct{}
	closeOnce  sync.Once
}

func New(opts Options) *Server {
	if opts.MaxRooms <= 0 {
		opts.MaxRooms = defaultMaxRooms
	}
	if opts.IdleTTL <= 0 {
		opts.IdleTTL = defaultIdleTTL
	}
	s := &Server{
		opts: opts,
		upgrader: websocket.Upgrader{
			ReadBufferSize:  8192,
			WriteBufferSize: 8192,
			CheckOrigin: func(_ *http.Request) bool {
				return true
			},
		},
		rooms:  make(map[string]*room),
		stopCh: make(chan struct{}),
	}
	go s.reapLoop()
	return s
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /ws", s.handleWS)
	if s.opts.StaticFS != nil {
		mux.Handle("/", s.staticHandler(s.opts.StaticFS))
	}
	return mux
}

func (s *Server) staticHandler(staticFS fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(staticFS))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		clean := path.Clean("/" + r.URL.Path)
		if clean == "/overlay" || clean == "/control" || clean == "/" {
			s.serveIndex(w, staticFS)
			return
		}
		trimmed := strings.TrimPrefix(clean, "/")
		if f, err := staticFS.Open(trimmed); err == nil {
			_ = f.Close()
			if strings.HasPrefix(clean, "/assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				w.Header().Set("Cache-Control", "no-store")
			}
			fileServer.ServeHTTP(w, r)
			return
		}
		s.serveIndex(w, staticFS)
	})
}

func (s *Server) serveIndex(w http.ResponseWriter, staticFS fs.FS) {
	data, err := fs.ReadFile(staticFS, "index.html")
	if err != nil {
		http.Error(w, "index.html not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

func (s *Server) Close() {
	s.closeOnce.Do(func() {
		close(s.stopCh)
		s.mu.Lock()
		var conns []*memberConn
		for _, r := range s.rooms {
			for _, m := range r.members {
				conns = append(conns, m)
			}
		}
		s.rooms = make(map[string]*room)
		s.mu.Unlock()
		for _, m := range conns {
			_ = m.conn.Close()
		}
	})
}

func (s *Server) RoomCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.rooms)
}

func (s *Server) reapLoop() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case now := <-ticker.C:
			s.mu.Lock()
			for code, r := range s.rooms {
				if len(r.members) == 0 && now.Sub(r.lastActive) >= s.opts.IdleTTL {
					delete(s.rooms, code)
				}
			}
			s.mu.Unlock()
		}
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	rooms := len(s.rooms)
	conns := s.conns
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":             true,
		"service":        "srelm-bomb-server",
		"version":        Version,
		"rooms":          rooms,
		"connections":    conns,
		"secretRequired": strings.TrimSpace(s.opts.RoomSecret) != "",
	})
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	conn.SetReadLimit(maxMessageBytes)
	_ = conn.SetReadDeadline(time.Now().Add(pongWait))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(pongWait))
	})

	mc := &memberConn{
		id:        newMemberID(),
		name:      "主播",
		conn:      conn,
		connected: true,
	}
	s.mu.Lock()
	s.conns++
	s.mu.Unlock()

	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(pingInterval)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-s.stopCh:
				return
			case <-ticker.C:
				mc.writeMu.Lock()
				_ = mc.conn.SetWriteDeadline(time.Now().Add(writeWait))
				perr := mc.conn.WriteMessage(websocket.PingMessage, nil)
				mc.writeMu.Unlock()
				if perr != nil {
					_ = mc.conn.Close()
					return
				}
			}
		}
	}()

	defer func() {
		close(done)
		s.leaveCurrentRoom(mc)
		s.stopWatching(mc)
		_ = conn.Close()
		s.mu.Lock()
		s.conns--
		s.mu.Unlock()
	}()

	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		if !mc.allowMessage(time.Now()) {
			_ = mc.sendJSON(Envelope{Type: "error", Error: "操作过于频繁，请稍后再试"})
			continue
		}
		var env Envelope
		if err := json.Unmarshal(data, &env); err != nil {
			_ = mc.sendJSON(Envelope{Type: "error", Error: "消息格式无效"})
			continue
		}
		s.handleEnvelope(mc, env)
	}
}

func (s *Server) checkSecret(provided string) bool {
	want := strings.TrimSpace(s.opts.RoomSecret)
	if want == "" {
		return true
	}
	got := strings.TrimSpace(provided)
	return len(got) == len(want) && subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

type createRoomPayload struct {
	StreamerName       string         `json:"streamerName"`
	Settings           *game.Settings `json:"settings"`
	AllowAudienceDanmu *bool          `json:"allowAudienceDanmu"`
	SharedControl      *bool          `json:"sharedControl"`
	Secret             string         `json:"secret"`
}

type joinRoomPayload struct {
	RoomCode     string `json:"roomCode"`
	StreamerName string `json:"streamerName"`
	Secret       string `json:"secret"`
}

type actionPayload struct {
	ActionType string          `json:"actionType"`
	Payload    json.RawMessage `json:"payload"`
}

type danmuPayload struct {
	UID     int64  `json:"uid"`
	Uname   string `json:"uname"`
	Face    string `json:"face"`
	Text    string `json:"text"`
	EventID string `json:"eventId"`
}

func sendReplyError(mc *memberConn, reqID, msg string) {
	_ = mc.sendJSON(Envelope{Type: "error", ReqID: reqID, Error: msg})
}

func (s *Server) handleEnvelope(mc *memberConn, env Envelope) {
	switch env.Type {
	case "ping":
		_ = mc.sendJSON(Envelope{Type: "pong", ReqID: env.ReqID})
	case "create_room":
		s.handleCreateRoom(mc, env)
	case "join_room":
		s.handleJoinRoom(mc, env)
	case "watch_room":
		s.handleWatchRoom(mc, env)
	case "leave_room":
		s.leaveCurrentRoom(mc)
		s.stopWatching(mc)
		_ = mc.sendJSON(Envelope{Type: "room_left", ReqID: env.ReqID})
	case "action":
		s.handleAction(mc, env)
	case "danmu":
		s.handleDanmu(mc, env)
	default:
		sendReplyError(mc, env.ReqID, "未知消息类型")
	}
}

func (s *Server) handleCreateRoom(mc *memberConn, env Envelope) {
	var p createRoomPayload
	if len(env.Payload) > 0 {
		if err := json.Unmarshal(env.Payload, &p); err != nil {
			sendReplyError(mc, env.ReqID, "建房参数无效")
			return
		}
	}
	if !s.checkSecret(p.Secret) {
		sendReplyError(mc, env.ReqID, "联机密钥不正确")
		return
	}
	s.leaveCurrentRoom(mc)

	name := cleanName(p.StreamerName, "房主")
	mc.name = name

	settings := game.DefaultSettings()
	if p.Settings != nil {
		settings = game.SanitizeSettings(*p.Settings)
	}
	settings.HostName = name
	settings.HostParticipates = true

	allowDanmu := true
	if p.AllowAudienceDanmu != nil {
		allowDanmu = *p.AllowAudienceDanmu
	}
	sharedControl := false
	if p.SharedControl != nil {
		sharedControl = *p.SharedControl
	}

	s.mu.Lock()
	if len(s.rooms) >= s.opts.MaxRooms {
		s.mu.Unlock()
		sendReplyError(mc, env.ReqID, "服务器房间数已达上限")
		return
	}
	code := s.genRoomCodeLocked()
	eng := game.NewEngine(settings)
	eng.SetMultiplayerState(game.MultiplayerState{Active: true, Connected: true, RoomCode: code})
	// Replace default single-player "host" entry with this member's ID so turn ownership matches.
	eng.RemovePlayer("host")
	eng.AddStreamer(mc.id, name, true)

	rm := &room{
		code:               code,
		engine:             eng,
		hostMemberID:       mc.id,
		allowAudienceDanmu: allowDanmu,
		sharedControl:      sharedControl,
		members:            map[string]*memberConn{mc.id: mc},
		memberOrder:        []string{mc.id},
		watchers:           make(map[*memberConn]struct{}),
		lastActive:         time.Now(),
	}
	s.rooms[code] = rm
	mc.roomCode = code
	snap := rm.snapshotFor(mc.id, mc.name)
	s.mu.Unlock()

	raw, _ := json.Marshal(snap)
	_ = mc.sendJSON(Envelope{Type: "room_joined", ReqID: env.ReqID, Payload: raw})
}

func (s *Server) handleJoinRoom(mc *memberConn, env Envelope) {
	var p joinRoomPayload
	if err := json.Unmarshal(env.Payload, &p); err != nil {
		sendReplyError(mc, env.ReqID, "加入参数无效")
		return
	}
	if !s.checkSecret(p.Secret) {
		sendReplyError(mc, env.ReqID, "联机密钥不正确")
		return
	}
	code := strings.ToUpper(strings.TrimSpace(p.RoomCode))
	if code == "" {
		sendReplyError(mc, env.ReqID, "请输入 6 位房间码")
		return
	}
	s.leaveCurrentRoom(mc)

	name := cleanName(p.StreamerName, "联机主播")
	mc.name = name

	s.mu.Lock()
	rm, ok := s.rooms[code]
	if !ok {
		s.mu.Unlock()
		sendReplyError(mc, env.ReqID, "房间不存在或已过期")
		return
	}
	if len(rm.members) >= maxMembersPerRoom {
		s.mu.Unlock()
		sendReplyError(mc, env.ReqID, "房间主播人数已满")
		return
	}
	rm.members[mc.id] = mc
	rm.memberOrder = append(rm.memberOrder, mc.id)
	rm.lastActive = time.Now()
	mc.roomCode = code
	rm.engine.AddStreamer(mc.id, name, false)
	selfSnap := rm.snapshotFor(mc.id, mc.name)
	s.mu.Unlock()

	rawSelf, _ := json.Marshal(selfSnap)
	_ = mc.sendJSON(Envelope{Type: "room_joined", ReqID: env.ReqID, Payload: rawSelf})
	s.broadcastRoom(rm, mc.id)
}

func (s *Server) handleWatchRoom(mc *memberConn, env Envelope) {
	var p joinRoomPayload
	if err := json.Unmarshal(env.Payload, &p); err != nil {
		sendReplyError(mc, env.ReqID, "旁观参数无效")
		return
	}
	if !s.checkSecret(p.Secret) {
		sendReplyError(mc, env.ReqID, "联机密钥不正确")
		return
	}
	code := strings.ToUpper(strings.TrimSpace(p.RoomCode))
	if code == "" {
		sendReplyError(mc, env.ReqID, "请输入 6 位房间码")
		return
	}
	s.leaveCurrentRoom(mc)
	s.stopWatching(mc)

	s.mu.Lock()
	rm, ok := s.rooms[code]
	if !ok {
		s.mu.Unlock()
		sendReplyError(mc, env.ReqID, "房间不存在或已过期")
		return
	}
	if rm.watchers == nil {
		rm.watchers = make(map[*memberConn]struct{})
	}
	rm.watchers[mc] = struct{}{}
	mc.watching = code
	snap := rm.snapshotFor("", "OBS 旁观")
	s.mu.Unlock()

	rawSnap, _ := json.Marshal(snap)
	_ = mc.sendJSON(Envelope{Type: "room_state", ReqID: env.ReqID, Payload: rawSnap})
}

func (s *Server) stopWatching(mc *memberConn) {
	s.mu.Lock()
	code := mc.watching
	if code == "" {
		s.mu.Unlock()
		return
	}
	mc.watching = ""
	if rm, ok := s.rooms[code]; ok && rm.watchers != nil {
		delete(rm.watchers, mc)
	}
	s.mu.Unlock()
}

func (s *Server) leaveCurrentRoom(mc *memberConn) {
	s.mu.Lock()
	code := mc.roomCode
	if code == "" {
		s.mu.Unlock()
		return
	}
	mc.roomCode = ""
	rm, ok := s.rooms[code]
	if !ok {
		s.mu.Unlock()
		return
	}
	delete(rm.members, mc.id)
	nextOrder := make([]string, 0, len(rm.memberOrder))
	for _, id := range rm.memberOrder {
		if id != mc.id {
			nextOrder = append(nextOrder, id)
		}
	}
	rm.memberOrder = nextOrder
	rm.engine.RemoveStreamer(mc.id, true)
	rm.lastActive = time.Now()

	if len(rm.members) == 0 {
		delete(s.rooms, code)
		s.mu.Unlock()
		return
	}
	if rm.hostMemberID == mc.id {
		newHostID := rm.memberOrder[0]
		rm.hostMemberID = newHostID
		rm.engine.SetStreamerHost(newHostID)
	}
	s.mu.Unlock()
	s.broadcastRoom(rm, "")
}

type broadcastTarget struct {
	mc   *memberConn
	snap game.StateSnapshot
}

func (s *Server) roomBroadcastTargetsLocked(rm *room) []broadcastTarget {
	targets := make([]broadcastTarget, 0, len(rm.members)+len(rm.watchers))
	for _, id := range rm.memberOrder {
		m, ok := rm.members[id]
		if !ok {
			continue
		}
		targets = append(targets, broadcastTarget{
			mc:   m,
			snap: rm.snapshotFor(m.id, m.name),
		})
	}
	if len(rm.watchers) > 0 {
		wSnap := rm.snapshotFor("", "OBS 旁观")
		for w := range rm.watchers {
			targets = append(targets, broadcastTarget{
				mc:   w,
				snap: wSnap,
			})
		}
	}
	return targets
}

func (s *Server) broadcastRoom(rm *room, skipID string) {
	rm.broadcastMu.Lock()
	defer rm.broadcastMu.Unlock()

	s.mu.Lock()
	if current, ok := s.rooms[rm.code]; !ok || current != rm {
		s.mu.Unlock()
		return
	}
	targets := s.roomBroadcastTargetsLocked(rm)
	s.mu.Unlock()
	s.sendStateToTargets(targets, skipID)
}

func (s *Server) sendStateToTargets(targets []broadcastTarget, skipID string) {
	for _, t := range targets {
		if skipID != "" && t.mc.id == skipID {
			continue
		}
		raw, _ := json.Marshal(t.snap)
		_ = t.mc.sendJSON(Envelope{Type: "room_state", Payload: raw})
	}
}

func (s *Server) handleAction(mc *memberConn, env Envelope) {
	var ap actionPayload
	if err := json.Unmarshal(env.Payload, &ap); err != nil {
		sendReplyError(mc, env.ReqID, "操作参数无效")
		return
	}

	s.mu.Lock()
	rm, ok := s.rooms[mc.roomCode]
	if !ok {
		s.mu.Unlock()
		sendReplyError(mc, env.ReqID, "尚未加入任何联机房间")
		return
	}
	isHost := mc.id == rm.hostMemberID
	canManage := isHost || rm.sharedControl
	rm.lastActive = time.Now()

	switch ap.ActionType {
	case "guess":
		var gp struct {
			Number int `json:"number"`
		}
		if err := json.Unmarshal(ap.Payload, &gp); err != nil {
			s.mu.Unlock()
			sendReplyError(mc, env.ReqID, "数字参数无效")
			return
		}
		// Any streamer can click on their own turn; room host can click on behalf of viewers or override.
		allowOverride := isHost
		res := rm.engine.SubmitGuess(mc.id, gp.Number, allowOverride)
		if !res.Accepted {
			s.mu.Unlock()
			sendReplyError(mc, env.ReqID, guessReasonLabel(res.Reason))
			return
		}
	case "update_room_options":
		if !isHost {
			s.mu.Unlock()
			sendReplyError(mc, env.ReqID, "仅房主可修改房间权限设置")
			return
		}
		var ro struct {
			AllowAudienceDanmu *bool `json:"allowAudienceDanmu"`
			SharedControl      *bool `json:"sharedControl"`
		}
		if err := json.Unmarshal(ap.Payload, &ro); err == nil {
			if ro.AllowAudienceDanmu != nil {
				rm.allowAudienceDanmu = *ro.AllowAudienceDanmu
			}
			if ro.SharedControl != nil {
				rm.sharedControl = *ro.SharedControl
			}
		}
	case "start_signup":
		if !canManage {
			s.mu.Unlock()
			sendReplyError(mc, env.ReqID, "仅房主或开启共享控场时可操作")
			return
		}
		rm.engine.StartSignup()
	case "stop_signup":
		if !canManage {
			s.mu.Unlock()
			sendReplyError(mc, env.ReqID, "仅房主或开启共享控场时可操作")
			return
		}
		rm.engine.StopSignup()
	case "start_game":
		if !canManage {
			s.mu.Unlock()
			sendReplyError(mc, env.ReqID, "仅房主或开启共享控场时可操作")
			return
		}
		if _, err := rm.engine.StartGame(); err != nil {
			s.mu.Unlock()
			sendReplyError(mc, env.ReqID, err.Error())
			return
		}
	case "reset_game":
		if !canManage {
			s.mu.Unlock()
			sendReplyError(mc, env.ReqID, "仅房主或开启共享控场时可操作")
			return
		}
		var rp struct {
			ClearViewers bool `json:"clearViewers"`
		}
		_ = json.Unmarshal(ap.Payload, &rp)
		rm.engine.ResetGame(rp.ClearViewers)
	case "skip_turn":
		if !canManage {
			s.mu.Unlock()
			sendReplyError(mc, env.ReqID, "仅房主或开启共享控场时可操作")
			return
		}
		rm.engine.SkipTurn()
	case "shuffle_players":
		if !canManage {
			s.mu.Unlock()
			sendReplyError(mc, env.ReqID, "仅房主或开启共享控场时可操作")
			return
		}
		rm.engine.ShufflePlayers()
	case "remove_player":
		if !canManage {
			s.mu.Unlock()
			sendReplyError(mc, env.ReqID, "仅房主或开启共享控场时可操作")
			return
		}
		var rp struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(ap.Payload, &rp)
		if _, isMember := rm.members[rp.ID]; isMember {
			s.mu.Unlock()
			sendReplyError(mc, env.ReqID, "不能在玩家名单中直接踢出在线联机主播")
			return
		}
		rm.engine.RemovePlayer(rp.ID)
	case "add_player":
		if !canManage {
			s.mu.Unlock()
			sendReplyError(mc, env.ReqID, "仅房主或开启共享控场时可操作")
			return
		}
		var ap2 struct {
			Name string `json:"name"`
		}
		_ = json.Unmarshal(ap.Payload, &ap2)
		rm.engine.AddManualPlayer(ap2.Name)
	case "clear_viewers":
		if !canManage {
			s.mu.Unlock()
			sendReplyError(mc, env.ReqID, "仅房主或开启共享控场时可操作")
			return
		}
		rm.engine.ClearViewers()
	case "update_settings":
		if !canManage {
			s.mu.Unlock()
			sendReplyError(mc, env.ReqID, "仅房主或开启共享控场时可操作")
			return
		}
		var next game.Settings
		if err := json.Unmarshal(ap.Payload, &next); err != nil {
			s.mu.Unlock()
			sendReplyError(mc, env.ReqID, "设置参数无效")
			return
		}
		rm.engine.UpdateSettings(next)
	default:
		s.mu.Unlock()
		sendReplyError(mc, env.ReqID, "不支持的联机操作："+ap.ActionType)
		return
	}

	s.mu.Unlock()
	s.broadcastRoom(rm, "")
}

func (s *Server) handleDanmu(mc *memberConn, env Envelope) {
	var dp danmuPayload
	if err := json.Unmarshal(env.Payload, &dp); err != nil {
		return
	}
	s.mu.Lock()
	rm, ok := s.rooms[mc.roomCode]
	if !ok {
		s.mu.Unlock()
		return
	}
	if !rm.allowAudienceDanmu && mc.id != rm.hostMemberID {
		s.mu.Unlock()
		return
	}
	res := rm.engine.HandleDanmu(mc.id, game.DanmuEvent{
		ID:    dp.EventID,
		Kind:  "danmu",
		UID:   dp.UID,
		Uname: cleanName(dp.Uname, fmt.Sprintf("观众%d", dp.UID)),
		Face:  dp.Face,
		Text:  dp.Text,
	})
	if !res.Accepted {
		s.mu.Unlock()
		return
	}
	rm.lastActive = time.Now()
	s.mu.Unlock()
	s.broadcastRoom(rm, "")
}

func guessReasonLabel(reason string) string {
	switch reason {
	case "not-your-turn":
		return "还没轮到你哦"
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

func (s *Server) genRoomCodeLocked() string {
	for attempt := 0; attempt < 100; attempt++ {
		var b strings.Builder
		for i := 0; i < 6; i++ {
			n, err := rand.Int(rand.Reader, big.NewInt(int64(len(roomCodeAlphabet))))
			if err != nil {
				b.WriteByte(roomCodeAlphabet[(attempt+i)%len(roomCodeAlphabet)])
			} else {
				b.WriteByte(roomCodeAlphabet[n.Int64()])
			}
		}
		code := b.String()
		if _, exists := s.rooms[code]; !exists {
			return code
		}
	}
	return fmt.Sprintf("RM%04d", len(s.rooms)+1)
}

func newMemberID() string {
	var buf [6]byte
	_, _ = rand.Read(buf[:])
	return fmt.Sprintf("s-%x", buf)
}

func cleanName(raw, fallback string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return fallback
	}
	r := []rune(s)
	if len(r) > 24 {
		return string(r[:24])
	}
	return s
}
