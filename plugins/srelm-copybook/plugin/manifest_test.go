package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type strictManifest struct {
	Name               string         `json:"name"`
	DisplayName        string         `json:"displayName"`
	Version            string         `json:"version"`
	PluginAPIVersion   int            `json:"pluginApiVersion"`
	EventSchemaVersion int            `json:"eventSchemaVersion"`
	MinBaseVersion     string         `json:"minBaseVersion"`
	Entry              strictEntry    `json:"entry"`
	Subscribe          []string       `json:"subscribe"`
	Permissions        map[string]bool `json:"permissions"`
	ConfigSchema       map[string]any `json:"configSchema"`
	ConfigReloadCmd    string         `json:"configReloadCommand"`
	Actions            []strictAction `json:"actions"`
	Status             strictStatus   `json:"status"`
	EventRules         strictER       `json:"eventRules"`
	Lifecycle          strictLC       `json:"lifecycle"`
}

type strictEntry struct {
	Command []string `json:"command"`
	Workdir string   `json:"workdir"`
}

type strictAction struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Confirm     bool   `json:"confirm"`
}

type strictStatus struct {
	Fields []strictStatusField `json:"fields"`
}

type strictStatusField struct {
	Key    string            `json:"key"`
	Label  string            `json:"label"`
	Values map[string]string `json:"values"`
}

type strictER struct {
	SchemaVersion int      `json:"schemaVersion"`
	Path          string   `json:"path"`
	ReloadCommand string   `json:"reloadCommand"`
	TestCommand   string   `json:"testCommand"`
	ResultTitle   string   `json:"resultTitle"`
	ResultUnit    string   `json:"resultUnit"`
	DefaultValue  int      `json:"defaultValue"`
	DefaultRules  []any    `json:"defaultRules"`
}

type strictLC struct {
	UninstallCleanup []string `json:"uninstallCleanup"`
}

type strictOnboarding struct {
	Version int                    `json:"version"`
	Badge   string                 `json:"badge"`
	Title   string                 `json:"title"`
	Steps   []strictOnboardingStep `json:"steps"`
}

type strictOnboardingStep struct {
	ID            string `json:"id"`
	TargetID      string `json:"targetId"`
	Tab           string `json:"tab"`
	PreferredSide string `json:"preferredSide"`
	Title         string `json:"title"`
	Content       string `json:"content"`
	Tip           string `json:"tip"`
}

func TestManifestAndOnboardingStrict(t *testing.T) {
	manifestRaw, err := os.ReadFile(filepath.Join("..", "plugin.json"))
	if err != nil {
		t.Fatalf("read plugin.json: %v", err)
	}
	dec := json.NewDecoder(bytes.NewReader(manifestRaw))
	dec.DisallowUnknownFields()
	var m strictManifest
	if err := dec.Decode(&m); err != nil {
		t.Fatalf("strict decode plugin.json failed: %v", err)
	}
	if m.Name != "srelm-copybook" {
		t.Fatalf("unexpected name: %q", m.Name)
	}
	if m.PluginAPIVersion != 1 || m.EventSchemaVersion != 1 {
		t.Fatalf("invalid api/event version: %d/%d", m.PluginAPIVersion, m.EventSchemaVersion)
	}
	if len(m.Entry.Command) == 0 || m.Entry.Command[0] != "srelm-copybook.exe" {
		t.Fatalf("unexpected entry.command: %v", m.Entry.Command)
	}
	if m.EventRules.SchemaVersion != 1 || m.EventRules.Path != "rules.json" {
		t.Fatalf("invalid eventRules: %+v", m.EventRules)
	}
	if len(m.Status.Fields) > 64 || len(m.Status.Fields) == 0 {
		t.Fatalf("unexpected status field count: %d", len(m.Status.Fields))
	}

	onbRaw, err := os.ReadFile(filepath.Join("..", "onboarding.json"))
	if err != nil {
		t.Fatalf("read onboarding.json: %v", err)
	}
	onbDec := json.NewDecoder(bytes.NewReader(onbRaw))
	onbDec.DisallowUnknownFields()
	var ob strictOnboarding
	if err := onbDec.Decode(&ob); err != nil {
		t.Fatalf("strict decode onboarding.json failed: %v", err)
	}
	if ob.Version != 1 || len(ob.Steps) == 0 {
		t.Fatalf("invalid onboarding version/steps")
	}

	validTargets := map[string]bool{
		"plugin-detail-tabs":          true,
		"plugin-status-panel":         true,
		"plugin-stats-panel":          true,
		"plugin-actions-panel":        true,
		"config-save-footer":          true,
		"config-field-browserPort":    true,
		"config-field-autoOpenWindow": true,
		"er-header-panel":             true,
		"er-tabs-bar":                 true,
		"er-rules-list":               true,
	}
	seenIDs := map[string]bool{}
	for _, s := range ob.Steps {
		if s.ID == "" || seenIDs[s.ID] {
			t.Fatalf("duplicate or empty step id: %q", s.ID)
		}
		seenIDs[s.ID] = true
		if !validTargets[s.TargetID] {
			t.Fatalf("invalid onboarding targetId %q", s.TargetID)
		}
	}
}
