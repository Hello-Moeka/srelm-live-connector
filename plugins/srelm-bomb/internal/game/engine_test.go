package game

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFutureBaseUnknownFieldsTolerantReader(t *testing.T) {
	raw := json.RawMessage(`{
		"schemaVersion": 1,
		"id": "bili-future-1",
		"kind": "danmu",
		"source": "bilibili",
		"ts": "2026-12-20T00:00:00Z",
		"room": "23617630",
		"futureTopLevelField": {"nested": [1, 2, 3]},
		"user": {
			"uid": 888001,
			"uname": "未来观众",
			"face": "https://i0.hdslb.com/bfs/face/demo.jpg",
			"futureUserField": 12345
		},
		"data": {
			"text": "加入",
			"futureDataField": "abc",
			"extraFlag": true
		}
	}`)

	ev, handled, err := ParseDanmuEvent(raw)
	if err != nil {
		t.Fatalf("ParseDanmuEvent failed: %v", err)
	}
	if !handled {
		t.Fatal("expected danmu to be handled despite unknown fields")
	}
	if ev.UID != 888001 || ev.Uname != "未来观众" || ev.Text != "加入" {
		t.Fatalf("unexpected event fields: %+v", ev)
	}

	eng := NewEngine(DefaultSettings())
	eng.StartSignup()
	res := eng.HandleDanmu("local", ev)
	if !res.Accepted {
		t.Fatalf("expected viewer signup accepted, reason=%s", res.Reason)
	}
	if len(res.Snapshot.Players) != 2 {
		t.Fatalf("want 2 players (host + viewer), got %d", len(res.Snapshot.Players))
	}
}

func TestDanmuMissingOptionalFieldsAndNumberExtraction(t *testing.T) {
	raw := json.RawMessage(`{
		"schemaVersion": 1,
		"id": "bili-no-face",
		"kind": "danmu",
		"source": "bilibili",
		"ts": "2026-12-20T00:00:01Z",
		"user": {"uid": 99002, "uname": "无头像观众"},
		"data": {"text": "选 ５０ 号"}
	}`)
	ev, handled, err := ParseDanmuEvent(raw)
	if err != nil || !handled {
		t.Fatalf("ParseDanmuEvent failed: handled=%v err=%v", handled, err)
	}
	if ev.Face != "" || ev.Room != "" {
		t.Fatalf("expected empty optional face/room: %+v", ev)
	}
	n, ok := ExtractGuessNumber(ev.Text)
	if !ok || n != 50 {
		t.Fatalf("ExtractGuessNumber = (%d, %v), want (50, true)", n, ok)
	}
	if _, ok := ExtractGuessNumber("50还是60"); ok {
		t.Fatal("ambiguous multi-number danmu should be rejected")
	}
	if _, ok := ExtractGuessNumber("今天开心"); ok {
		t.Fatal("text without digits should be rejected")
	}
	if n, ok := ExtractGuessNumber("#73"); !ok || n != 73 {
		t.Fatalf("expected #73 -> (73, true), got (%d, %v)", n, ok)
	}
	// Non-danmu events are ignored cleanly.
	_, handled, err = ParseDanmuEvent(json.RawMessage(`{"kind":"gift","data":{"giftName":"辣条"}}`))
	if err != nil || handled {
		t.Fatalf("non-danmu should be ignored: handled=%v err=%v", handled, err)
	}
}

func TestAllSevenModesNeverEliminateUnexplodedBombs(t *testing.T) {
	modes := []string{
		ModeStandard,
		ModeDiagonal,
		ModeCross,
		ModeLine,
		ModeSpiral,
		ModeSnake,
		ModeRadar,
	}
	for _, mode := range modes {
		for _, shuffle := range []bool{false, true} {
			for _, bombCount := range []int{1, 2, 3} {
				for _, diag := range []string{DiagSlash, DiagBackslash, DiagAlternate} {
					if mode != ModeDiagonal && diag != DiagSlash {
						continue
					}
					s := DefaultSettings()
					s.Mode = mode
					s.DiagonalDirection = diag
					s.MinNumber = 1
					s.MaxNumber = 36
					s.BombCount = bombCount
					s.ShuffleNumbers = shuffle
					s.ContinueAfterBoom = true

					eng := NewEngine(s)
					eng.SetRNG(42)
					snap, err := eng.StartGame()
					if err != nil {
						t.Fatalf("mode=%s start error: %v", mode, err)
					}
					// Public snapshot must NEVER leak unexploded bomb positions!
					for _, cell := range snap.Cells {
						if cell.RevealedBomb {
							t.Fatalf("mode=%s leaked bomb before explosion", mode)
						}
					}

					bombs := map[int]bool{}
					for _, b := range eng.SecretBombs() {
						bombs[b] = true
					}
					if len(bombs) != bombCount {
						t.Fatalf("want %d bombs, got %d", bombCount, len(bombs))
					}

					// Guess every safe cell and verify no unexploded bomb is eliminated.
					for _, cell := range snap.Cells {
						if bombs[cell.Number] {
							continue
						}
						curSnap := eng.Snapshot()
						if curSnap.Phase != PhasePlaying {
							break
						}
						var isElim bool
						for _, cc := range curSnap.Cells {
							if cc.Number == cell.Number {
								isElim = cc.Eliminated
								break
							}
						}
						if isElim {
							continue
						}
						res := eng.SubmitGuess("host", cell.Number, true)
						if !res.Accepted || res.Kind != "safe" {
							t.Fatalf("mode=%s shuffle=%v bombs=%d diag=%s num=%d unexpected res=%+v",
								mode, shuffle, bombCount, diag, cell.Number, res)
						}
						for _, cc := range res.Snapshot.Cells {
							if bombs[cc.Number] && cc.Eliminated {
								t.Fatalf("mode=%s shuffle=%v bombs=%d diag=%s falsely eliminated bomb %d!",
									mode, shuffle, bombCount, diag, cc.Number)
							}
						}
					}

					finalSnap := eng.Snapshot()
					if finalSnap.RemainingCells != bombCount || !finalSnap.OnlyBombsLeft {
						t.Fatalf("mode=%s shuffle=%v bombs=%d diag=%s expected only bombs left (%d), got remaining=%d onlyBombs=%v",
							mode, shuffle, bombCount, diag, bombCount, finalSnap.RemainingCells, finalSnap.OnlyBombsLeft)
					}

					// Now click the bombs to verify explosion finishes cleanly.
					for b := range bombs {
						res := eng.SubmitGuess("host", b, true)
						if !res.Accepted || res.Kind != "boom" {
							t.Fatalf("expected boom on bomb %d, got %+v", b, res)
						}
					}
					if eng.Snapshot().Phase != PhaseExploded {
						t.Fatalf("mode=%s expected exploded after hitting all bombs", mode)
					}
				}
			}
		}
	}
}

func TestSettingsCorruptionBackup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, SettingsFileName)
	if err := os.WriteFile(path, []byte("{broken json"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := LoadSettings(dir)
	if err == nil {
		t.Fatal("expected error for corrupt settings.json")
	}
	if s.Mode != ModeStandard {
		t.Fatalf("expected fallback default mode, got %s", s.Mode)
	}
	entries, _ := os.ReadDir(dir)
	foundBak := false
	for _, e := range entries {
		if strings.Contains(e.Name(), ".corrupt-") && strings.HasSuffix(e.Name(), ".bak") {
			foundBak = true
		}
	}
	if !foundBak {
		t.Fatalf("expected .corrupt-*.bak backup file in %s", dir)
	}
}

func TestSignupAndTurnRotation(t *testing.T) {
	s := DefaultSettings()
	s.JoinKeywords = []string{"加入"}
	s.MinNumber = 1
	s.MaxNumber = 25
	s.BombCount = 1
	eng := NewEngine(s)
	eng.SetRNG(7)
	eng.StartSignup()

	// Duplicate viewer join ignored.
	r1 := eng.HandleDanmu("local", DanmuEvent{ID: "1", UID: 10, Uname: "小明", Text: "加入"})
	r2 := eng.HandleDanmu("local", DanmuEvent{ID: "2", UID: 10, Uname: "小明", Text: "加入"})
	if !r1.Accepted || r2.Accepted {
		t.Fatalf("expected first join accepted and duplicate rejected: r1=%v r2=%v", r1.Accepted, r2.Accepted)
	}
	eng.StopSignup()
	if eng.Snapshot().Phase != PhaseIdle {
		t.Fatal("expected idle phase after StopSignup")
	}

	snap, err := eng.StartGame()
	if err != nil {
		t.Fatal(err)
	}
	if snap.CurrentPlayerID != "host" {
		t.Fatalf("expected host first turn, got %s", snap.CurrentPlayerID)
	}
	bombs := eng.SecretBombs()
	// Viewer cannot act out of turn.
	outOfTurn := eng.HandleDanmu("local", DanmuEvent{ID: "3", UID: 10, Uname: "小明", Text: "1"})
	if outOfTurn.Accepted || outOfTurn.Reason != "not-your-turn" {
		t.Fatalf("expected not-your-turn, got %+v", outOfTurn)
	}
	// Pick a safe cell as host.
	safe := 1
	if bombs[0] == 1 {
		safe = 2
	}
	hostRes := eng.SubmitGuess("host", safe, false)
	if !hostRes.Accepted || hostRes.Snapshot.CurrentPlayerID != "v:local:10" {
		t.Fatalf("expected turn to move to viewer, got %+v", hostRes.Snapshot.CurrentPlayerID)
	}
	// Pick a surviving safe cell as viewer via danmu.
	vSafe := 0
	for _, c := range hostRes.Snapshot.Cells {
		if !c.Eliminated && c.Number != bombs[0] {
			vSafe = c.Number
			break
		}
	}
	if vSafe > 0 {
		vRes := eng.HandleDanmu("local", DanmuEvent{ID: "4", UID: 10, Uname: "小明", Text: string(rune('0'))})
		_ = vRes
		// Use decimal string properly
		vRes2 := eng.HandleDanmu("local", DanmuEvent{ID: "5", UID: 10, Uname: "小明", Text: itoaTest(vSafe)})
		if !vRes2.Accepted {
			t.Fatalf("expected viewer safe guess accepted for %d, got %+v", vSafe, vRes2)
		}
	}
}

func itoaTest(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestSanitizeSettingsUIStyleAndDefaults(t *testing.T) {
	def := DefaultSettings()
	if def.UIStyle != UIStyleGlass {
		t.Fatalf("expected default uiStyle=%q, got %q", UIStyleGlass, def.UIStyle)
	}
	if def.ThemeID != "mint-breeze" {
		t.Fatalf("expected default themeId=mint-breeze, got %q", def.ThemeID)
	}
	if def.OverlayLayout != LayoutPortrait {
		t.Fatalf("expected default overlayLayout=portrait, got %q", def.OverlayLayout)
	}

	s := SanitizeSettings(Settings{UIStyle: ""})
	if s.UIStyle != UIStyleGlass {
		t.Fatalf("empty uiStyle should fallback to glass, got %q", s.UIStyle)
	}
	s = SanitizeSettings(Settings{UIStyle: "invalid-style"})
	if s.UIStyle != UIStyleGlass {
		t.Fatalf("invalid uiStyle should fallback to glass, got %q", s.UIStyle)
	}
	s = SanitizeSettings(Settings{UIStyle: UIStyleMinimal})
	if s.UIStyle != UIStyleMinimal {
		t.Fatalf("valid minimal uiStyle should be preserved, got %q", s.UIStyle)
	}
}

func TestRadarFuzzyNoDistanceLeakAndConvergedClear(t *testing.T) {
	s := DefaultSettings()
	s.Mode = ModeRadar
	s.MinNumber = 1
	s.MaxNumber = 100
	s.BombCount = 1

	eng := NewEngine(s)
	eng.SetRNG(99)
	snap, err := eng.StartGame()
	if err != nil {
		t.Fatal(err)
	}
	bombNum := eng.SecretBombs()[0]
	var bombCell Cell
	for _, c := range snap.Cells {
		if c.Number == bombNum {
			bombCell = c
			break
		}
	}

	// Pick one safe cell from each distance bucket if available.
	pickedByHeat := map[string]bool{}
	for _, c := range snap.Cells {
		if c.Number == bombNum {
			continue
		}
		d := chebyshevDist(c.Row, c.Col, bombCell.Row, bombCell.Col)
		heat := radarHeatLevel(d)
		if pickedByHeat[heat] {
			continue
		}
		pickedByHeat[heat] = true

		fresh := NewEngine(s)
		fresh.SetRNG(99)
		if _, err := fresh.StartGame(); err != nil {
			t.Fatal(err)
		}
		res := fresh.SubmitGuess("host", c.Number, true)
		if !res.Accepted || res.Kind != "safe" {
			t.Fatalf("expected safe pick %d, got %+v", c.Number, res)
		}
		if res.Snapshot.LastEffect == nil {
			t.Fatal("missing lastEffect")
		}
		if res.Snapshot.LastEffect.RadarDist != 0 {
			t.Fatalf("heat=%s leaked exact radarDist=%d", heat, res.Snapshot.LastEffect.RadarDist)
		}
		if strings.Contains(res.Snapshot.LastEffect.Message, "距离") {
			t.Fatalf("heat=%s message leaked distance wording: %s", heat, res.Snapshot.LastEffect.Message)
		}
		for _, cell := range res.Snapshot.Cells {
			if cell.RadarDist != 0 && cell.Number == c.Number {
				t.Fatalf("cell %d leaked radarDist=%d", cell.Number, cell.RadarDist)
			}
		}
		if res.Eliminated != 1 {
			t.Fatalf("heat=%s should only clear the clicked cell (1), got %d", heat, res.Eliminated)
		}
	}
	if len(pickedByHeat) < 3 {
		t.Fatalf("expected to test at least 3 heat buckets, got %+v", pickedByHeat)
	}
}

func TestConvergedClearForCrossLineDiagonal(t *testing.T) {
	// 1. Cross: single pick near center clears at most 1 quadrant + current cell (<= 26 cells on 10x10).
	{
		s := DefaultSettings()
		s.Mode = ModeCross
		s.MinNumber = 1
		s.MaxNumber = 100
		s.BombCount = 1
		eng := NewEngine(s)
		eng.SetRNG(123)
		snap, err := eng.StartGame()
		if err != nil {
			t.Fatal(err)
		}
		bombNum := eng.SecretBombs()[0]
		var target Cell
		for _, c := range snap.Cells {
			if c.Row == 4 && c.Col == 4 && c.Number != bombNum {
				target = c
				break
			}
		}
		if target.Number == 0 {
			for _, c := range snap.Cells {
				if c.Row == 5 && c.Col == 5 && c.Number != bombNum {
					target = c
					break
				}
			}
		}
		res := eng.SubmitGuess("host", target.Number, true)
		if !res.Accepted || res.Eliminated > 26 {
			t.Fatalf("cross should clear at most 1 quadrant + self (<=26), got accepted=%v eliminated=%d msg=%s",
				res.Accepted, res.Eliminated, res.Snapshot.LastEffect.Message)
		}
	}

	// 2. Line: picking in same row as bomb must NOT reverse-clear the other 90 cells.
	{
		s := DefaultSettings()
		s.Mode = ModeLine
		s.MinNumber = 1
		s.MaxNumber = 100
		s.BombCount = 1
		eng := NewEngine(s)
		eng.SetRNG(77)
		snap, err := eng.StartGame()
		if err != nil {
			t.Fatal(err)
		}
		bombNum := eng.SecretBombs()[0]
		var bombCell, sameRowCell Cell
		for _, c := range snap.Cells {
			if c.Number == bombNum {
				bombCell = c
				break
			}
		}
		for _, c := range snap.Cells {
			if c.Row == bombCell.Row && c.Col != bombCell.Col {
				sameRowCell = c
				break
			}
		}
		res := eng.SubmitGuess("host", sameRowCell.Number, true)
		if !res.Accepted || res.Eliminated > 10 {
			t.Fatalf("line should only clear at most 1 safe col (<=10), got accepted=%v eliminated=%d msg=%s",
				res.Accepted, res.Eliminated, res.Snapshot.LastEffect.Message)
		}
	}

	// 3. Diagonal: single pick on 10x10 clears converged band (<= 30 cells, not half/full board).
	{
		s := DefaultSettings()
		s.Mode = ModeDiagonal
		s.DiagonalDirection = DiagSlash
		s.MinNumber = 1
		s.MaxNumber = 100
		s.BombCount = 1
		eng := NewEngine(s)
		eng.SetRNG(55)
		snap, err := eng.StartGame()
		if err != nil {
			t.Fatal(err)
		}
		bombNum := eng.SecretBombs()[0]
		var target Cell
		for _, c := range snap.Cells {
			if c.Row == 4 && c.Col == 4 && c.Number != bombNum {
				target = c
				break
			}
		}
		if target.Number == 0 {
			for _, c := range snap.Cells {
				if c.Row == 5 && c.Col == 4 && c.Number != bombNum {
					target = c
					break
				}
			}
		}
		res := eng.SubmitGuess("host", target.Number, true)
		if !res.Accepted || res.Eliminated > 30 {
			t.Fatalf("diagonal should clear converged safe band (<=30), got accepted=%v eliminated=%d msg=%s",
				res.Accepted, res.Eliminated, res.Snapshot.LastEffect.Message)
		}
	}
}
