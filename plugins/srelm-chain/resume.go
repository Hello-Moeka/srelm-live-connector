package main

import (
	"math"
	"sync"
	"time"
)

const resumeCountdownDuration = 10 * time.Second

type resumeCountdownController struct {
	mu         sync.Mutex
	timer      *time.Timer
	generation uint64
	duration   time.Duration
	endsAt     time.Time
}

var resumeCountdown = &resumeCountdownController{duration: resumeCountdownDuration}

func (r *resumeCountdownController) start(onDone func()) {
	r.startWithCallbacks(nil, onDone, nil)
}

// startWithHooks is retained for callers that only need one completion
// callback. The callback is treated as the commit step.
func (r *resumeCountdownController) startWithHooks(onStart, onDone func()) {
	r.startWithCallbacks(onStart, onDone, nil)
}

// startWithCallbacks runs state changes that must be part of the countdown
// generation (onStart/onCommit) while holding the controller lock. Side
// effects that may read countdown status (onAfter) run after unlocking, which
// avoids a re-entrant status query deadlock.
func (r *resumeCountdownController) startWithCallbacks(onStart, onCommit, onAfter func()) {
	r.mu.Lock()
	if r.timer != nil {
		r.timer.Stop()
	}
	r.generation++
	generation := r.generation
	if onStart != nil {
		onStart()
	}
	duration := r.duration
	if duration <= 0 {
		duration = resumeCountdownDuration
	}
	r.endsAt = time.Now().Add(duration)
	r.timer = time.AfterFunc(duration, func() {
		r.mu.Lock()
		if r.generation != generation || r.timer == nil {
			r.mu.Unlock()
			return
		}
		r.timer = nil
		r.endsAt = time.Time{}
		r.generation++
		if onCommit != nil {
			onCommit()
		}
		r.mu.Unlock()
		if onAfter != nil {
			onAfter()
		}
	})
	r.mu.Unlock()
}

func (r *resumeCountdownController) cancel() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.generation++
	if r.timer != nil {
		r.timer.Stop()
		r.timer = nil
	}
	r.endsAt = time.Time{}
}

func (r *resumeCountdownController) status() (active bool, seconds int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.timer == nil {
		return false, 0
	}
	left := time.Until(r.endsAt)
	if left <= 0 {
		return true, 0
	}
	return true, int(math.Ceil(left.Seconds()))
}

func startResumeCountdown() {
	count, _, _ := st.Snapshot()
	if count <= 0 {
		resumeCountdown.cancel()
		st.Resume()
		scheduleRuntimeStateSave()
		syncHooks()
		wakeOverlay()
		protocolLog("info", "没有剩余次数，继续本轮无需倒计时")
		return
	}

	resumeCountdown.startWithCallbacks(
		func() {
			st.HoldForResumeCountdown()
			scheduleRuntimeStateSave()
		},
		func() {
			st.Resume()
			scheduleRuntimeStateSave()
		},
		func() {
			syncHooks()
			wakeOverlay()
			protocolLog("info", "继续本轮倒计时结束，已恢复剩余次数和输入接管")
		},
	)
	syncHooks()
	wakeOverlay()
	protocolLog("info", "继续本轮已启动，10 秒倒计时期间不接管键鼠")
}

func cancelResumeCountdown() {
	resumeCountdown.cancel()
}

func resumeCountdownStatus() (active bool, seconds int) {
	return resumeCountdown.status()
}
