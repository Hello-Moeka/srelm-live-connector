package main

import (
	"testing"
	"time"
)

func TestResumeCountdownKeepsStateHiddenUntilFinished(t *testing.T) {
	saved := resumeCountdown
	resumeCountdown = &resumeCountdownController{duration: 30 * time.Millisecond}
	t.Cleanup(func() {
		resumeCountdown.cancel()
		resumeCountdown = saved
		st.EndRound()
	})

	st.EndRound()
	st.SetCount(6)
	startResumeCountdown()
	if c, l, h := st.Snapshot(); c != 6 || l || !h {
		t.Fatalf("during countdown = %d/%v/%v, want 6/false/true", c, l, h)
	}
	if active, _ := resumeCountdownStatus(); !active {
		t.Fatal("countdown should be active immediately after resume")
	}

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if active, _ := resumeCountdownStatus(); !active {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if c, l, h := st.Snapshot(); c != 6 || !l || h {
		t.Fatalf("after countdown = %d/%v/%v, want 6/true/false", c, l, h)
	}
}

func TestResumeCountdownOldCallbackCannotCommitNewSession(t *testing.T) {
	controller := &resumeCountdownController{duration: 5 * time.Millisecond}
	firstDone := make(chan struct{})
	releaseFirst := make(chan struct{})
	secondStarted := make(chan struct{})

	controller.startWithCallbacks(nil, func() {
		close(firstDone)
		<-releaseFirst
	}, nil)
	select {
	case <-firstDone:
	case <-time.After(time.Second):
		t.Fatal("first countdown callback did not run")
	}

	go func() {
		controller.startWithCallbacks(nil, nil, nil)
		close(secondStarted)
	}()

	// The callback holds the controller lock while committing. A new session
	// must therefore wait instead of allowing the old callback to run after the
	// new generation has been installed.
	select {
	case <-secondStarted:
		t.Fatal("new countdown started while the old callback was still committing")
	case <-time.After(20 * time.Millisecond):
	}
	close(releaseFirst)
	select {
	case <-secondStarted:
	case <-time.After(time.Second):
		t.Fatal("new countdown did not start after the old callback released")
	}
	controller.cancel()
}
