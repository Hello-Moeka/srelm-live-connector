package main

import (
	"testing"

	"lockchain-base/internal/plugin"
)

func TestChainOnboardingFileIsValid(t *testing.T) {
	guide, err := plugin.LoadOnboarding(".")
	if err != nil {
		t.Fatalf("LoadOnboarding failed: %v", err)
	}
	if guide == nil {
		t.Fatal("expected plugins/srelm-chain/onboarding.json to exist")
	}
	wantIDs := []string{
		"chain-welcome",
		"chain-status",
		"chain-actions",
		"chain-mode",
		"chain-unlock-key",
		"chain-emergency-key",
		"chain-obs-overlay",
		"chain-rules-apply",
		"chain-rules-builder",
	}
	if len(guide.Steps) != len(wantIDs) {
		t.Fatalf("expected %d steps, got %d", len(wantIDs), len(guide.Steps))
	}
	for index, wantID := range wantIDs {
		if guide.Steps[index].ID != wantID {
			t.Fatalf("step %d ID = %q, want %q", index, guide.Steps[index].ID, wantID)
		}
		if guide.Steps[index].TargetID == "" || guide.Steps[index].Tab == "" {
			t.Fatalf("step %q missing targetId or tab", wantID)
		}
	}
}
