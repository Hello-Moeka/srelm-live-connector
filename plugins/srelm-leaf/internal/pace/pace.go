package pace

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"
)

const (
	WindowSec     = 600
	MinElapsedSec = 1
	boardStride   = 7
)

var suffixes = []string{"", "K", "M", "B", "T", "Qa", "Qi", "Sx", "Sp", "Oc", "No", "Dc"}

type PersistedWindow struct {
	ActiveSinceMs int64    `json:"activeSinceMs"`
	LastSec       int64    `json:"lastSec"`
	Entries       [][2]int `json:"entries,omitempty"`
}

type State struct {
	Window          *PersistedWindow
	RemainingLeaves int64
	HasCollected    bool
}

type Snapshot struct {
	AvgPerSec    float64
	AvgPerMin    float64
	ETASeconds   int64
	AvgSpeedText string
	ETAText      string
}

type savePaceEnvelope struct {
	ShiftCollected  int64            `json:"shiftCollected"`
	RemainingLeaves *int64           `json:"remainingLeaves"`
	PaceWindow      *PersistedWindow `json:"paceWindow"`
	PendingSegs     []struct {
		Count int64 `json:"count"`
	} `json:"pendingSegs"`
	Board *struct {
		Leaves []json.RawMessage `json:"leaves"`
	} `json:"board"`
}

// ParseSaveState extracts pace window and remaining/collected counters from a
// game-state Save JSON payload using Tolerant Reader semantics.
func ParseSaveState(raw json.RawMessage) State {
	if len(raw) == 0 {
		return State{}
	}
	var env savePaceEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return State{}
	}
	var remaining int64
	if env.RemainingLeaves != nil {
		if *env.RemainingLeaves > 0 {
			remaining = *env.RemainingLeaves
		}
	} else {
		for _, seg := range env.PendingSegs {
			if seg.Count > 0 {
				remaining += seg.Count
			}
		}
		if env.Board != nil && len(env.Board.Leaves) >= boardStride {
			remaining += int64(len(env.Board.Leaves) / boardStride)
		}
	}
	return State{
		Window:          cloneWindow(env.PaceWindow),
		RemainingLeaves: remaining,
		HasCollected:    env.ShiftCollected > 0,
	}
}

func cloneWindow(w *PersistedWindow) *PersistedWindow {
	if w == nil || len(w.Entries) == 0 || w.LastSec <= 0 {
		return nil
	}
	entries := make([][2]int, len(w.Entries))
	copy(entries, w.Entries)
	return &PersistedWindow{
		ActiveSinceMs: w.ActiveSinceMs,
		LastSec:       w.LastSec,
		Entries:       entries,
	}
}

func (s State) Snapshot(now time.Time) Snapshot {
	if s.Window == nil || s.Window.LastSec <= 0 || len(s.Window.Entries) == 0 {
		return Snapshot{
			ETASeconds:   -1,
			AvgSpeedText: FormatAvgSpeed(0),
			ETAText:      FormatETADuration(s.RemainingLeaves, -1, s.HasCollected),
		}
	}

	nowSec := now.Unix()
	nowMs := now.UnixMilli()
	ageSec := nowSec - s.Window.LastSec
	if ageSec >= WindowSec {
		return Snapshot{
			ETASeconds:   -1,
			AvgSpeedText: FormatAvgSpeed(0),
			ETAText:      FormatETADuration(s.RemainingLeaves, -1, s.HasCollected),
		}
	}
	if ageSec < 0 {
		ageSec = 0
	}

	var sum int64
	var oldestSec int64 = nowSec
	for _, entry := range s.Window.Entries {
		offset := int64(entry[0])
		count := int64(entry[1])
		if offset < 0 || offset >= WindowSec || count <= 0 {
			continue
		}
		targetAge := offset + ageSec
		if targetAge < 0 || targetAge >= WindowSec {
			continue
		}
		targetSec := nowSec - targetAge
		sum += count
		if targetSec < oldestSec {
			oldestSec = targetSec
		}
	}
	if sum <= 0 {
		return Snapshot{
			ETASeconds:   -1,
			AvgSpeedText: FormatAvgSpeed(0),
			ETAText:      FormatETADuration(s.RemainingLeaves, -1, s.HasCollected),
		}
	}

	activeSince := s.Window.ActiveSinceMs
	minValidMs := nowMs - WindowSec*1000
	if activeSince <= 0 || activeSince > nowMs {
		activeSince = oldestSec * 1000
	}
	if activeSince < minValidMs {
		activeSince = minValidMs
	}

	elapsedSec := float64(nowMs-activeSince) / 1000.0
	if elapsedSec < MinElapsedSec {
		elapsedSec = MinElapsedSec
	} else if elapsedSec > WindowSec {
		elapsedSec = WindowSec
	}
	avgPerSec := float64(sum) / elapsedSec
	avgPerMin := avgPerSec * 60.0

	var etaSeconds int64 = -1
	if s.RemainingLeaves <= 0 {
		etaSeconds = 0
	} else if avgPerSec > 0 {
		etaFloat := math.Ceil(float64(s.RemainingLeaves) / avgPerSec)
		if math.IsInf(etaFloat, 0) || math.IsNaN(etaFloat) || etaFloat > float64(math.MaxInt64/2) {
			etaSeconds = math.MaxInt64 / 2
		} else if etaFloat < 1 {
			etaSeconds = 1
		} else {
			etaSeconds = int64(etaFloat)
		}
	}

	return Snapshot{
		AvgPerSec:    avgPerSec,
		AvgPerMin:    avgPerMin,
		ETASeconds:   etaSeconds,
		AvgSpeedText: FormatAvgSpeed(avgPerMin),
		ETAText:      FormatETADuration(s.RemainingLeaves, etaSeconds, s.HasCollected),
	}
}

func formatCompactNumber(v float64) string {
	if v < 1e3 {
		rounded := math.Round(v*100) / 100
		return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", rounded), "0"), ".")
	}
	if v >= 1e36 {
		exp := int(math.Floor(math.Log10(v)))
		mant := math.Round((v/math.Pow10(exp))*10) / 10
		numStr := strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.1f", mant), "0"), ".")
		return fmt.Sprintf("%se%d", numStr, exp)
	}
	tier := int(math.Floor(math.Log10(v) / 3))
	if tier < 0 {
		tier = 0
	}
	if tier >= len(suffixes) {
		tier = len(suffixes) - 1
	}
	scaled := math.Round((v/math.Pow10(tier*3))*10) / 10
	numStr := strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.1f", scaled), "0"), ".")
	if strings.HasPrefix(numStr, "1000") && tier < len(suffixes)-1 {
		tier++
		scaled = math.Round((v/math.Pow10(tier*3))*10) / 10
		numStr = strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.1f", scaled), "0"), ".")
	}
	return numStr + suffixes[tier]
}

func FormatAvgSpeed(avgPerMin float64) string {
	if math.IsNaN(avgPerMin) || math.IsInf(avgPerMin, 0) || avgPerMin <= 0 {
		return "--"
	}
	if avgPerMin < 0.1 {
		return "<0.1叶/分"
	}
	if avgPerMin < 100 {
		return fmt.Sprintf("%.1f叶/分", math.Round(avgPerMin*10)/10)
	}
	if avgPerMin < 1000 {
		return fmt.Sprintf("%.0f叶/分", math.Round(avgPerMin))
	}
	return formatCompactNumber(avgPerMin) + "叶/分"
}

func FormatETADuration(remaining int64, etaSeconds int64, hasCollected bool) string {
	if remaining <= 0 {
		if hasCollected {
			return "已完成"
		}
		return "--"
	}
	if etaSeconds < 0 {
		return "--"
	}
	if etaSeconds == 0 {
		return "1秒"
	}
	if etaSeconds < 60 {
		return fmt.Sprintf("%d秒", etaSeconds)
	}
	if etaSeconds < 3600 {
		m := etaSeconds / 60
		s := etaSeconds % 60
		if s == 0 {
			return fmt.Sprintf("%d分", m)
		}
		return fmt.Sprintf("%d分%d秒", m, s)
	}
	if etaSeconds < 86400 {
		h := etaSeconds / 3600
		m := (etaSeconds % 3600) / 60
		if m == 0 {
			return fmt.Sprintf("%d小时", h)
		}
		return fmt.Sprintf("%d小时%d分", h, m)
	}
	if etaSeconds < 86400*100 {
		d := etaSeconds / 86400
		h := (etaSeconds % 86400) / 3600
		if h == 0 {
			return fmt.Sprintf("%d天", d)
		}
		return fmt.Sprintf("%d天%d小时", d, h)
	}
	return ">99天"
}
