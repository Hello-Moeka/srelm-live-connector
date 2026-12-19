package game

import (
	"regexp"
	"strings"
)

const (
	PhaseIdle     = "idle"
	PhaseSignup   = "signup"
	PhasePlaying  = "playing"
	PhaseExploded = "exploded"

	ModeStandard = "standard"
	ModeDiagonal = "diagonal"
	ModeCross    = "cross"
	ModeLine     = "line"
	ModeSpiral   = "spiral"
	ModeSnake    = "snake"
	ModeRadar    = "radar"

	DiagSlash     = "slash"
	DiagBackslash = "backslash"
	DiagAlternate = "alternate"

	RoleHost     = "host"
	RoleStreamer = "streamer"
	RoleViewer   = "viewer"

	LayoutLandscape = "landscape"
	LayoutPortrait  = "portrait"
	LayoutCompact   = "compact"

	UIStyleGlass   = "glass"
	UIStyleMinimal = "minimal"

	MinAllowedNumber = 1
	MaxAllowedNumber = 999
	MinBoardSize     = 9
	MaxBoardSize     = 200
	MinBombs         = 1
	MaxBombs         = 5
	MinPlayers       = 2
	MaxPlayersCap    = 30
)

var (
	ValidModes = []string{
		ModeStandard,
		ModeDiagonal,
		ModeCross,
		ModeLine,
		ModeSpiral,
		ModeSnake,
		ModeRadar,
	}

	ValidThemes = []string{
		"neon-cyber",
		"arcade-gold",
		"sakura-pop",
		"mint-breeze",
		"midnight-ocean",
		"minimal-ink",
	}

	hexColorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

type CustomColors struct {
	Accent         string `json:"accent"`
	Danger         string `json:"danger"`
	BoardBg        string `json:"boardBg"`
	BoardBgOpacity int    `json:"boardBgOpacity"`
	CellBg         string `json:"cellBg"`
	CellText       string `json:"cellText"`
	EliminatedBg   string `json:"eliminatedBg"`
	Border         string `json:"border"`
	TextPrimary    string `json:"textPrimary"`
	TextSecondary  string `json:"textSecondary"`
}

func DefaultCustomColors() CustomColors {
	return CustomColors{
		Accent:         "#0d9488",
		Danger:         "#e11d48",
		BoardBg:        "#ffffff",
		BoardBgOpacity: 96,
		CellBg:         "#f8fbfa",
		CellText:       "#134e4a",
		EliminatedBg:   "#e6eeec",
		Border:         "#cfe0db",
		TextPrimary:    "#102a27",
		TextSecondary:  "#58736e",
	}
}

type Settings struct {
	Mode               string       `json:"mode"`
	DiagonalDirection  string       `json:"diagonalDirection"`
	MinNumber          int          `json:"minNumber"`
	MaxNumber          int          `json:"maxNumber"`
	BombCount          int          `json:"bombCount"`
	ShuffleNumbers     bool         `json:"shuffleNumbers"`
	ContinueAfterBoom  bool         `json:"continueAfterBoom"`
	HostParticipates   bool         `json:"hostParticipates"`
	HostName           string       `json:"hostName"`
	JoinKeywords       []string     `json:"joinKeywords"`
	MaxPlayers         int          `json:"maxPlayers"`
	TurnTimeoutSec     int          `json:"turnTimeoutSec"`
	SoundEnabled       bool         `json:"soundEnabled"`
	SoundVolume        float64      `json:"soundVolume"`
	OverlayLayout      string       `json:"overlayLayout"`
	UIStyle            string       `json:"uiStyle"`
	ThemeID            string       `json:"themeId"`
	CustomThemeEnabled bool         `json:"customThemeEnabled"`
	CustomColors       CustomColors `json:"customColors"`
}

func DefaultSettings() Settings {
	return Settings{
		Mode:               ModeStandard,
		DiagonalDirection:  DiagSlash,
		MinNumber:          1,
		MaxNumber:          100,
		BombCount:          1,
		ShuffleNumbers:     false,
		ContinueAfterBoom:  false,
		HostParticipates:   true,
		HostName:           "主播",
		JoinKeywords:       []string{"加入", "参加", "1"},
		MaxPlayers:         12,
		TurnTimeoutSec:     0,
		SoundEnabled:       true,
		SoundVolume:        0.7,
		OverlayLayout:      LayoutPortrait,
		UIStyle:            UIStyleGlass,
		ThemeID:            "mint-breeze",
		CustomThemeEnabled: false,
		CustomColors:       DefaultCustomColors(),
	}
}

func IsValidMode(m string) bool {
	for _, v := range ValidModes {
		if v == m {
			return true
		}
	}
	return false
}

func IsValidTheme(t string) bool {
	for _, v := range ValidThemes {
		if v == t {
			return true
		}
	}
	return false
}

func sanitizeHex(raw, fallback string) string {
	s := strings.TrimSpace(raw)
	if hexColorRe.MatchString(s) {
		return strings.ToLower(s)
	}
	return fallback
}

func SanitizeCustomColors(in CustomColors) CustomColors {
	def := DefaultCustomColors()
	in.Accent = sanitizeHex(in.Accent, def.Accent)
	in.Danger = sanitizeHex(in.Danger, def.Danger)
	in.BoardBg = sanitizeHex(in.BoardBg, def.BoardBg)
	if in.BoardBgOpacity < 0 {
		in.BoardBgOpacity = 0
	} else if in.BoardBgOpacity > 100 {
		in.BoardBgOpacity = 100
	}
	in.CellBg = sanitizeHex(in.CellBg, def.CellBg)
	in.CellText = sanitizeHex(in.CellText, def.CellText)
	in.EliminatedBg = sanitizeHex(in.EliminatedBg, def.EliminatedBg)
	in.Border = sanitizeHex(in.Border, def.Border)
	in.TextPrimary = sanitizeHex(in.TextPrimary, def.TextPrimary)
	in.TextSecondary = sanitizeHex(in.TextSecondary, def.TextSecondary)
	return in
}

func SanitizeSettings(in Settings) Settings {
	def := DefaultSettings()
	if !IsValidMode(in.Mode) {
		in.Mode = def.Mode
	}
	switch in.DiagonalDirection {
	case DiagSlash, DiagBackslash, DiagAlternate:
	default:
		in.DiagonalDirection = def.DiagonalDirection
	}
	if in.MinNumber < MinAllowedNumber || in.MinNumber > MaxAllowedNumber {
		in.MinNumber = def.MinNumber
	}
	if in.MaxNumber < in.MinNumber+MinBoardSize-1 {
		in.MaxNumber = in.MinNumber + 99
	}
	if in.MaxNumber-in.MinNumber+1 > MaxBoardSize {
		in.MaxNumber = in.MinNumber + MaxBoardSize - 1
	}
	if in.MaxNumber > MaxAllowedNumber {
		in.MaxNumber = MaxAllowedNumber
		if in.MaxNumber-in.MinNumber+1 < MinBoardSize {
			in.MinNumber = in.MaxNumber - MinBoardSize + 1
		}
	}
	if in.BombCount < MinBombs {
		in.BombCount = MinBombs
	}
	if in.BombCount > MaxBombs {
		in.BombCount = MaxBombs
	}
	boardLen := in.MaxNumber - in.MinNumber + 1
	if in.BombCount >= boardLen {
		in.BombCount = 1
	}
	in.HostName = truncateRunes(strings.TrimSpace(in.HostName), 24)
	if in.HostName == "" {
		in.HostName = def.HostName
	}
	in.JoinKeywords = sanitizeKeywords(in.JoinKeywords)
	if in.MaxPlayers < MinPlayers {
		in.MaxPlayers = def.MaxPlayers
	} else if in.MaxPlayers > MaxPlayersCap {
		in.MaxPlayers = MaxPlayersCap
	}
	switch in.TurnTimeoutSec {
	case 0, 10, 15, 20, 30, 45, 60, 90, 120:
	default:
		if in.TurnTimeoutSec < 0 {
			in.TurnTimeoutSec = 0
		} else if in.TurnTimeoutSec > 120 {
			in.TurnTimeoutSec = 120
		}
	}
	if in.SoundVolume < 0 {
		in.SoundVolume = 0
	} else if in.SoundVolume > 1 {
		in.SoundVolume = 1
	}
	switch in.OverlayLayout {
	case LayoutLandscape, LayoutPortrait, LayoutCompact:
	default:
		in.OverlayLayout = LayoutPortrait
	}
	switch in.UIStyle {
	case UIStyleGlass, UIStyleMinimal:
	default:
		in.UIStyle = UIStyleGlass
	}
	if !IsValidTheme(in.ThemeID) {
		in.ThemeID = def.ThemeID
	}
	in.CustomColors = SanitizeCustomColors(in.CustomColors)
	return in
}

func sanitizeKeywords(kws []string) []string {
	seen := make(map[string]struct{}, len(kws))
	out := make([]string, 0, len(kws))
	for _, raw := range kws {
		k := truncateRunes(strings.TrimSpace(raw), 16)
		if k == "" {
			continue
		}
		lower := strings.ToLower(k)
		if _, dup := seen[lower]; dup {
			continue
		}
		seen[lower] = struct{}{}
		out = append(out, k)
		if len(out) >= 12 {
			break
		}
	}
	if len(out) == 0 {
		return []string{"加入", "参加", "1"}
	}
	return out
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

type Player struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Face       string `json:"face,omitempty"`
	Role       string `json:"role"`
	UID        int64  `json:"uid,omitempty"`
	StreamerID string `json:"streamerId,omitempty"`
	Eliminated bool   `json:"eliminated"`
	BoomCount  int    `json:"boomCount"`
	GuessCount int    `json:"guessCount"`
}

type Cell struct {
	Number       int    `json:"number"`
	Row          int    `json:"row"`
	Col          int    `json:"col"`
	OrderIndex   int    `json:"orderIndex"`
	Eliminated   bool   `json:"eliminated"`
	RevealedBomb bool   `json:"revealedBomb"`
	PickedBy     string `json:"pickedBy,omitempty"`
	RadarHeat    string `json:"radarHeat,omitempty"`
	RadarDist    int    `json:"radarDist"`
}

type LastEffect struct {
	Seq               uint64 `json:"seq"`
	Kind              string `json:"kind"`
	Mode              string `json:"mode"`
	PickedNumber      int    `json:"pickedNumber,omitempty"`
	PickedRow         int    `json:"pickedRow"`
	PickedCol         int    `json:"pickedCol"`
	EliminatedNumbers []int  `json:"eliminatedNumbers,omitempty"`
	CutAxis           string `json:"cutAxis,omitempty"`
	RadarDist         int    `json:"radarDist"`
	RadarHeat         string `json:"radarHeat,omitempty"`
	ActorName         string `json:"actorName,omitempty"`
	ActorFace         string `json:"actorFace,omitempty"`
	ActorRole         string `json:"actorRole,omitempty"`
	Message           string `json:"message"`
	Timestamp         string `json:"timestamp"`
}

type HistoryEntry struct {
	Seq        uint64 `json:"seq"`
	ActorName  string `json:"actorName"`
	ActorRole  string `json:"actorRole"`
	Number     int    `json:"number"`
	Kind       string `json:"kind"`
	Eliminated int    `json:"eliminated"`
	Message    string `json:"message"`
	Timestamp  string `json:"timestamp"`
}

type RoomMember struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	IsHost   bool   `json:"isHost"`
	Connected bool  `json:"connected"`
}

type MultiplayerState struct {
	Active             bool         `json:"active"`
	Connected          bool         `json:"connected"`
	Connecting         bool         `json:"connecting"`
	ServerURL          string       `json:"serverUrl,omitempty"`
	RoomCode           string       `json:"roomCode,omitempty"`
	SelfID             string       `json:"selfId,omitempty"`
	SelfName           string       `json:"selfName,omitempty"`
	IsRoomHost         bool         `json:"isRoomHost"`
	AllowAudienceDanmu bool         `json:"allowAudienceDanmu"`
	SharedControl      bool         `json:"sharedControl"`
	Members            []RoomMember `json:"members,omitempty"`
	Error              string       `json:"error,omitempty"`
}

// StateSnapshot is safe to broadcast to viewers and OBS: unexploded bomb positions
// are never included unless phase == "exploded".
type StateSnapshot struct {
	Phase              string           `json:"phase"`
	Round              int              `json:"round"`
	Settings           Settings         `json:"settings"`
	Rows               int              `json:"rows"`
	Cols               int              `json:"cols"`
	Cells              []Cell           `json:"cells"`
	Players            []Player         `json:"players"`
	CurrentTurnIndex   int              `json:"currentTurnIndex"`
	CurrentPlayerID    string           `json:"currentPlayerId,omitempty"`
	CurrentRangeMin    int              `json:"currentRangeMin"`
	CurrentRangeMax    int              `json:"currentRangeMax"`
	RemainingCells     int              `json:"remainingCells"`
	BombCount          int              `json:"bombCount"`
	RemainingBombs     int              `json:"remainingBombs"`
	OnlyBombsLeft      bool             `json:"onlyBombsLeft"`
	NextDiagonalAxis   string           `json:"nextDiagonalAxis,omitempty"`
	TurnStartedAt      string           `json:"turnStartedAt,omitempty"`
	LastEffect         *LastEffect      `json:"lastEffect,omitempty"`
	History            []HistoryEntry   `json:"history,omitempty"`
	LastExplodedPlayer string           `json:"lastExplodedPlayer,omitempty"`
	ExplodedNumbers    []int            `json:"explodedNumbers,omitempty"`
	Multiplayer        MultiplayerState `json:"multiplayer"`
	UpdatedAt          string           `json:"updatedAt"`
}
