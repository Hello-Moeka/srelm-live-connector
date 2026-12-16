//go:build windows

package clipboard

import (
	"errors"
	"testing"
	"time"
)

func TestOpenClipboardWithRetrySucceedsAfterTransientFailures(t *testing.T) {
	calls := 0
	err := openClipboardWithRetry(5, time.Millisecond, func() (bool, error) {
		calls++
		if calls < 3 {
			return false, errors.New("access denied")
		}
		return true, nil
	})
	if err != nil {
		t.Fatalf("expected retry to succeed, got %v", err)
	}
	if calls != 3 {
		t.Fatalf("expected 3 attempts, got %d", calls)
	}
}

func TestOpenClipboardWithRetryFailsAfterExhaustion(t *testing.T) {
	calls := 0
	err := openClipboardWithRetry(5, time.Millisecond, func() (bool, error) {
		calls++
		return false, errors.New("busy")
	})
	if err == nil {
		t.Fatal("expected error after exhausting retries")
	}
	if calls != 5 {
		t.Fatalf("expected 5 attempts, got %d", calls)
	}
}
