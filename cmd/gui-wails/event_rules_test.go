package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"lockchain-base/internal/eventrules"
	"lockchain-base/internal/plugin"
)

func TestEventRuleEditorIgnoresLegacyArray(t *testing.T) {
	dataDir := t.TempDir()
	if err := os.WriteFile(
		filepath.Join(dataDir, "rules.json"),
		[]byte(`[{"id":"legacy"}]`),
		0600,
	); err != nil {
		t.Fatal(err)
	}
	defaults := []eventrules.Rule{{
		ID: "default", Title: "默认", Enabled: true, Event: eventrules.EventGift,
		Match:  eventrules.Match{GiftName: "人气票", MinQuantity: 1},
		Action: eventrules.Action{Type: eventrules.ActionAdd, Value: 10},
	}}
	manifest := plugin.Manifest{EventRules: &plugin.EventRules{
		SchemaVersion: eventrules.SchemaVersion,
		Path:          "rules.json",
		ResultTitle:   "剩余次数",
		ResultUnit:    "次",
		DefaultRules:  defaults,
	}}
	app := &App{}
	view, err := app.eventRuleEditorView(manifest, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Draft.Rules) != 1 || view.Draft.Rules[0].ID != "default" {
		t.Fatalf("draft rules = %+v", view.Draft.Rules)
	}
	if len(view.Warnings) == 0 || !strings.Contains(view.Warnings[0], "rules.json.bak") {
		t.Fatalf("warnings = %v", view.Warnings)
	}
}

func TestSaveEventRuleDraftAllowsIncompleteDraft(t *testing.T) {
	dataDir := t.TempDir()
	doc := eventrules.Document{
		SchemaVersion: eventrules.SchemaVersion,
		Rules: []eventrules.Rule{{
			ID: "draft", Title: "未完成", Enabled: true, Event: eventrules.EventGift,
			Action: eventrules.Action{Type: eventrules.ActionAdd, Value: 0},
		}},
	}
	if err := saveEventRuleDraft(dataDir, doc); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadEventRuleDocument(filepath.Join(dataDir, eventRuleDraftFile))
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Rules) != 1 || loaded.Rules[0].ID != "draft" {
		t.Fatalf("loaded draft = %+v", loaded)
	}
}

func TestNormalizeDocumentDoesNotMutateUIDSlice(t *testing.T) {
	original := eventrules.Document{
		SchemaVersion: eventrules.SchemaVersion,
		Rules: []eventrules.Rule{{
			Event: eventrules.EventGift,
			UserFilter: eventrules.UserFilter{
				Enabled: true,
				UIDs:    []int64{1, 2},
			},
		}},
	}
	normalized := normalizeDocument(original)
	normalized.Rules[0].UserFilter.UIDs[0] = 99
	if original.Rules[0].UserFilter.UIDs[0] != 1 {
		t.Fatal("normalizeDocument mutated original UID slice")
	}
}

func TestNormalizeEventRuleDocumentKeepsZeroMinimumQuantity(t *testing.T) {
	doc := eventrules.Document{
		SchemaVersion: eventrules.SchemaVersion,
		Rules: []eventrules.Rule{
			{
				Event:  eventrules.EventGift,
				Match:  eventrules.Match{GiftName: "小心心", MinQuantity: 0},
				Action: eventrules.Action{Type: eventrules.ActionAdd, Value: 1},
			},
			{
				Event:  eventrules.EventGuard,
				Match:  eventrules.Match{GuardLevel: 3, MinQuantity: 0},
				Action: eventrules.Action{Type: eventrules.ActionAdd, Value: 1},
			},
		},
	}
	normalizeEventRuleDocument(&doc)
	for index, rule := range doc.Rules {
		if rule.Match.MinQuantity != 0 {
			t.Fatalf("rule %d minimum quantity = %d, want 0", index, rule.Match.MinQuantity)
		}
	}
}
