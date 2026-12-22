package main

import (
	"fmt"
	"math"
	"time"
)

const (
	paceWindowSec     = 600
	paceMinElapsedSec = 1
)

// persistedPaceWindow stores non-empty second buckets for the rolling 10-minute
// unlock rate so restarts preserve recent speed and ETA estimates.
type persistedPaceWindow struct {
	ActiveSinceMs int64    `json:"activeSinceMs"`
	LastSec       int64    `json:"lastSec"`
	Entries       [][2]int `json:"entries,omitempty"`
}

type paceSnapshot struct {
	AvgPerSec    float64
	AvgPerMin    float64
	ETASeconds   int64
	AvgSpeedText string
	ETAText      string
	WindowCount  int64
}

type paceTracker struct {
	buckets       [paceWindowSec]int64
	windowSum     int64
	lastSec       int64
	activeSinceMs int64
	initialized   bool
}

func (p *paceTracker) reset() {
	p.buckets = [paceWindowSec]int64{}
	p.windowSum = 0
	p.lastSec = 0
	p.activeSinceMs = 0
	p.initialized = false
}

func (p *paceTracker) advanceTo(now time.Time) (int64, bool) {
	sec := now.Unix()
	if !p.initialized {
		p.lastSec = sec
		p.initialized = true
		return sec, true
	}
	if sec < p.lastSec {
		// System clock jumped backwards: keep the current window intact without
		// dropping buckets or retreating lastSec.
		return p.lastSec, false
	}
	delta := sec - p.lastSec
	if delta == 0 {
		return sec, true
	}
	if delta >= paceWindowSec {
		p.buckets = [paceWindowSec]int64{}
		p.windowSum = 0
		p.activeSinceMs = 0
	} else {
		for step := int64(1); step <= delta; step++ {
			slot := int(((p.lastSec + step) % paceWindowSec + paceWindowSec) % paceWindowSec)
			p.windowSum -= p.buckets[slot]
			p.buckets[slot] = 0
		}
		if p.windowSum <= 0 {
			p.windowSum = 0
			p.activeSinceMs = 0
		}
	}
	p.lastSec = sec
	return sec, true
}

func (p *paceTracker) recordAt(delta int, now time.Time) {
	if delta <= 0 {
		return
	}
	nowMs := now.UnixMilli()
	sec, advanced := p.advanceTo(now)
	if p.windowSum == 0 || p.activeSinceMs <= 0 {
		p.activeSinceMs = nowMs
	} else if advanced && nowMs < p.activeSinceMs {
		p.activeSinceMs = nowMs
	}
	slot := int((sec%paceWindowSec + paceWindowSec) % paceWindowSec)
	p.buckets[slot] += int64(delta)
	p.windowSum += int64(delta)
}

func (p *paceTracker) snapshotAt(remaining int, now time.Time) paceSnapshot {
	p.advanceTo(now)
	if p.windowSum <= 0 {
		p.windowSum = 0
		p.activeSinceMs = 0
		return paceSnapshot{
			ETASeconds:   -1,
			AvgSpeedText: formatChainAvgSpeed(0),
			ETAText:      formatETADuration(remaining, -1, false),
		}
	}

	nowMs := now.UnixMilli()
	if p.activeSinceMs <= 0 {
		p.activeSinceMs = nowMs
	}
	elapsedSec := float64(nowMs-p.activeSinceMs) / 1000.0
	if elapsedSec < paceMinElapsedSec {
		elapsedSec = paceMinElapsedSec
	} else if elapsedSec > paceWindowSec {
		elapsedSec = paceWindowSec
	}
	avgPerSec := float64(p.windowSum) / elapsedSec
	avgPerMin := avgPerSec * 60.0

	var etaSeconds int64 = -1
	if remaining <= 0 {
		etaSeconds = 0
	} else if avgPerSec > 0 {
		etaFloat := math.Ceil(float64(remaining) / avgPerSec)
		if math.IsInf(etaFloat, 0) || math.IsNaN(etaFloat) || etaFloat > float64(math.MaxInt64/2) {
			etaSeconds = math.MaxInt64 / 2
		} else if etaFloat < 1 {
			etaSeconds = 1
		} else {
			etaSeconds = int64(etaFloat)
		}
	}

	return paceSnapshot{
		AvgPerSec:    avgPerSec,
		AvgPerMin:    avgPerMin,
		ETASeconds:   etaSeconds,
		AvgSpeedText: formatChainAvgSpeed(avgPerMin),
		ETAText:      formatETADuration(remaining, etaSeconds, true),
		WindowCount:  p.windowSum,
	}
}

func (p *paceTracker) exportAt(now time.Time) *persistedPaceWindow {
	p.advanceTo(now)
	if p.windowSum <= 0 {
		return nil
	}
	entries := make([][2]int, 0, 16)
	for offset := 0; offset < paceWindowSec; offset++ {
		sec := p.lastSec - int64(offset)
		slot := int((sec%paceWindowSec + paceWindowSec) % paceWindowSec)
		count := p.buckets[slot]
		if count > 0 {
			entries = append(entries, [2]int{offset, int(count)})
		}
	}
	if len(entries) == 0 {
		return nil
	}
	return &persistedPaceWindow{
		ActiveSinceMs: p.activeSinceMs,
		LastSec:       p.lastSec,
		Entries:       entries,
	}
}

func (p *paceTracker) importAt(raw *persistedPaceWindow, now time.Time) {
	p.reset()
	if raw == nil || raw.LastSec <= 0 || len(raw.Entries) == 0 {
		return
	}
	nowSec := now.Unix()
	nowMs := now.UnixMilli()
	ageSec := nowSec - raw.LastSec
	if ageSec >= paceWindowSec {
		return
	}
	if ageSec < 0 {
		// Tolerate minor backward clock shifts by anchoring imported buckets at nowSec.
		ageSec = 0
	}
	p.initialized = true
	p.lastSec = nowSec
	var sum int64
	var oldestSec int64 = nowSec
	for _, entry := range raw.Entries {
		offset := int64(entry[0])
		count := int64(entry[1])
		if offset < 0 || offset >= paceWindowSec || count <= 0 {
			continue
		}
		targetAge := offset + ageSec
		if targetAge < 0 || targetAge >= paceWindowSec {
			continue
		}
		targetSec := nowSec - targetAge
		slot := int((targetSec%paceWindowSec + paceWindowSec) % paceWindowSec)
		p.buckets[slot] += count
		sum += count
		if targetSec < oldestSec {
			oldestSec = targetSec
		}
	}
	if sum <= 0 {
		p.reset()
		return
	}
	p.windowSum = sum
	activeSince := raw.ActiveSinceMs
	minValidMs := nowMs - paceWindowSec*1000
	if activeSince <= 0 || activeSince > nowMs {
		activeSince = oldestSec * 1000
	}
	if activeSince < minValidMs {
		activeSince = minValidMs
	}
	p.activeSinceMs = activeSince
}

func formatChainAvgSpeed(avgPerMin float64) string {
	if math.IsNaN(avgPerMin) || math.IsInf(avgPerMin, 0) || avgPerMin <= 0 {
		return "--"
	}
	if avgPerMin < 0.1 {
		return "<0.1次/分"
	}
	if avgPerMin < 100 {
		return fmt.Sprintf("%.1f次/分", math.Round(avgPerMin*10)/10)
	}
	return fmt.Sprintf("%.0f次/分", math.Round(avgPerMin))
}

func formatETADuration(remaining int, etaSeconds int64, hasActivity bool) string {
	if remaining <= 0 {
		if hasActivity {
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
