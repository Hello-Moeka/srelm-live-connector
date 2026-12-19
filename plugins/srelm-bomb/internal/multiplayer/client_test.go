package multiplayer

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/gorilla/websocket"

	"srelm-bomb/internal/game"
	"srelm-bomb/internal/roomserver"
)

func waitCond(t *testing.T, timeout time.Duration, fn func() bool, msg string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("timeout waiting for: " + msg)
}

func TestMultiStreamerRoomEndToEnd(t *testing.T) {
	srv := roomserver.New(roomserver.Options{RoomSecret: "secret-123"})
	defer srv.Close()
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws"

	var mu sync.Mutex
	var snapA, snapB game.StateSnapshot

	clientA := NewClient(Callbacks{
		OnState: func(s game.StateSnapshot) {
			mu.Lock()
			snapA = s
			mu.Unlock()
		},
	})
	defer clientA.Leave()

	clientB := NewClient(Callbacks{
		OnState: func(s game.StateSnapshot) {
			mu.Lock()
			snapB = s
			mu.Unlock()
		},
	})
	defer clientB.Leave()

	// Wrong secret rejected.
	if _, err := clientA.CreateRoom(wsURL, "主播甲", "wrong", game.DefaultSettings(), true, false); err == nil {
		t.Fatal("expected wrong secret rejected")
	}

	settings := game.DefaultSettings()
	settings.Mode = game.ModeCross
	settings.MinNumber = 1
	settings.MaxNumber = 25
	settings.BombCount = 1
	settings.JoinKeywords = []string{"加入"}

	created, err := clientA.CreateRoom(wsURL, "主播甲", "secret-123", settings, true, false)
	if err != nil {
		t.Fatalf("CreateRoom failed: %v", err)
	}
	code := created.Multiplayer.RoomCode
	if len(code) != 6 || !created.Multiplayer.IsRoomHost {
		t.Fatalf("unexpected room info: %+v", created.Multiplayer)
	}

	joined, err := clientB.JoinRoom(wsURL, code, "主播乙", "secret-123")
	if err != nil {
		t.Fatalf("JoinRoom failed: %v", err)
	}
	if joined.Multiplayer.IsRoomHost || len(joined.Multiplayer.Members) != 2 {
		t.Fatalf("unexpected join snapshot: %+v", joined.Multiplayer)
	}

	// Start signup & both streamers forward their own viewers' danmu.
	if err := clientA.SendAction("start_signup", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	waitCond(t, 2*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return snapB.Phase == game.PhaseSignup
	}, "clientB sees signup phase")

	// Same UID on two different streams must NOT collide!
	clientA.ForwardDanmu(game.DanmuEvent{ID: "a1", UID: 100, Uname: "甲家观众", Text: "加入"})
	clientB.ForwardDanmu(game.DanmuEvent{ID: "b1", UID: 100, Uname: "乙家观众", Text: "加入"})
	waitCond(t, 2*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(snapA.Players) == 4 && len(snapB.Players) == 4
	}, "both viewers joined without UID collision")

	// Theme & custom colors sync across both streamers.
	settings.ThemeID = "sakura-pop"
	settings.CustomThemeEnabled = true
	settings.CustomColors.Accent = "#ff5599"
	if err := clientA.SendAction("update_settings", settings); err != nil {
		t.Fatal(err)
	}
	waitCond(t, 2*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return snapB.Settings.ThemeID == "sakura-pop" && snapB.Settings.CustomColors.Accent == "#ff5599"
	}, "theme and custom color synced to clientB")

	// Host leaves -> clientB automatically promoted to room host!
	clientA.Leave()
	waitCond(t, 2*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return snapB.Multiplayer.IsRoomHost && len(snapB.Multiplayer.Members) == 1
	}, "clientB promoted to host after clientA leaves")
}

func TestRoomServerWatchModeAndStaticHosting(t *testing.T) {
	static := fstest.MapFS{
		"index.html": {Data: []byte("<html><body>bomb-web</body></html>")},
	}
	srv := roomserver.New(roomserver.Options{StaticFS: static})
	defer srv.Close()
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// Static SPA served cleanly.
	resp, err := ts.Client().Get(ts.URL + "/overlay?room=ABCDEF")
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("static SPA failed: %v %+v", err, resp)
	}
	_ = resp.Body.Close()

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws"
	client := NewClient(Callbacks{})
	defer client.Leave()
	created, err := client.CreateRoom(wsURL, "房主", "", game.DefaultSettings(), true, false)
	if err != nil {
		t.Fatal(err)
	}
	code := created.Multiplayer.RoomCode

	// Connect read-only OBS watcher; must NOT join player list.
	wConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer wConn.Close()

	payload, _ := json.Marshal(map[string]string{"roomCode": code})
	if err := wConn.WriteJSON(roomserver.Envelope{Type: "watch_room", ReqID: "w1", Payload: payload}); err != nil {
		t.Fatal(err)
	}
	var env roomserver.Envelope
	if err := wConn.ReadJSON(&env); err != nil {
		t.Fatal(err)
	}
	if env.Type != "room_state" {
		t.Fatalf("expected room_state for watcher, got %+v", env)
	}
	var wSnap game.StateSnapshot
	if err := json.Unmarshal(env.Payload, &wSnap); err != nil {
		t.Fatal(err)
	}
	if len(wSnap.Players) != 1 || wSnap.Multiplayer.RoomCode != code {
		t.Fatalf("watcher should not occupy player slot: players=%d code=%s", len(wSnap.Players), wSnap.Multiplayer.RoomCode)
	}
	// Watcher receives live broadcasts when room starts signup.
	if err := client.SendAction("start_signup", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	_ = wConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if err := wConn.ReadJSON(&env); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(env.Payload, &wSnap); err != nil || wSnap.Phase != game.PhaseSignup {
		t.Fatalf("watcher did not receive signup phase: err=%v phase=%s", err, wSnap.Phase)
	}
}
