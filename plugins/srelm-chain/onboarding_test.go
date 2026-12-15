package main

import (
	"encoding/json"
	"os"
	"testing"
)

func TestChainOnboardingFileIsValid(t *testing.T) {
	raw, err := os.ReadFile("onboarding.json")
	if err != nil {
		t.Fatalf("read onboarding.json failed: %v", err)
	}
	var guide struct {
		Version int `json:"version"`
		Steps   []struct {
			ID       string `json:"id"`
			TargetID string `json:"targetId"`
			Tab      string `json:"tab"`
			Title    string `json:"title"`
			Content  string `json:"content"`
		} `json:"steps"`
	}
	if err := json.Unmarshal(raw, &guide); err != nil {
		t.Fatalf("parse onboarding.json failed: %v", err)
	}
	if guide.Version != 1 {
		t.Fatalf("onboarding version = %d, want 1", guide.Version)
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
		step := guide.Steps[index]
		if step.ID != wantID {
			t.Fatalf("step %d ID = %q, want %q", index, step.ID, wantID)
		}
		if step.TargetID == "" || step.Tab == "" || step.Title == "" || step.Content == "" {
			t.Fatalf("step %q missing required fields", wantID)
		}
	}
}
