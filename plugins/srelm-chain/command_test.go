package main

import (
	"encoding/json"
	"os"
	"testing"
)

func TestPluginCommandSetCountValue(t *testing.T) {
	var valid pluginCommand
	if err := json.Unmarshal([]byte(`{"cmd":"set-count","value":12}`), &valid); err != nil {
		t.Fatal(err)
	}
	if value, err := setCountValue(valid); err != nil || value != 12 {
		t.Fatalf("set-count value = %d, err = %v", value, err)
	}

	for _, payload := range []string{
		`{"cmd":"set-count"}`,
		`{"cmd":"set-count","value":-1}`,
	} {
		var command pluginCommand
		if err := json.Unmarshal([]byte(payload), &command); err != nil {
			t.Fatal(err)
		}
		if _, err := setCountValue(command); err == nil {
			t.Fatalf("payload %s must be rejected", payload)
		}
	}
}

func TestManifestDeclaresManualSetCountInput(t *testing.T) {
	raw, err := os.ReadFile("plugin.json")
	if err != nil {
		t.Fatalf("read plugin.json: %v", err)
	}
	var manifest struct {
		Actions []struct {
			ID    string `json:"id"`
			Input *struct {
				Type string `json:"type"`
				Min  *int64 `json:"min"`
			} `json:"input"`
		} `json:"actions"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatalf("parse plugin manifest: %v", err)
	}
	for _, action := range manifest.Actions {
		if action.ID != "set-count" {
			continue
		}
		if action.Input == nil || action.Input.Type != "integer" ||
			action.Input.Min == nil || *action.Input.Min != 0 {
			t.Fatalf("set-count input = %+v, want non-negative integer", action.Input)
		}
		return
	}
	t.Fatal("plugin manifest does not declare set-count action")
}
