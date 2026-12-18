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

func TestSanitizeEventRuleExportFilename(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"把你电脑锁起来", "把你电脑锁起来-event-rules.json"},
		{`bad<>:"/\|?*name.`, "bad---------name-event-rules.json"},
		{"   ...   ", "event-rules.json"},
		{"", "event-rules.json"},
	}
	for _, tc := range cases {
		if got := sanitizeEventRuleExportFilename(tc.in); got != tc.want {
			t.Fatalf("sanitizeEventRuleExportFilename(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestWriteAndReadEventRulesExportImportFile(t *testing.T) {
	dir := t.TempDir()
	emptyPath := filepath.Join(dir, "empty.json")
	if err := writeEventRulesExportFile(emptyPath, eventrules.Document{
		SchemaVersion: eventrules.SchemaVersion,
		Rules:         []eventrules.Rule{},
	}); err == nil {
		t.Fatal("expected empty rules export to fail")
	}

	invalidPath := filepath.Join(dir, "invalid.json")
	if err := writeEventRulesExportFile(invalidPath, eventrules.Document{
		SchemaVersion: eventrules.SchemaVersion,
		Rules: []eventrules.Rule{{
			ID:     "bad",
			Event:  eventrules.EventGift,
			Match:  eventrules.Match{GiftName: "小心心"},
			Action: eventrules.Action{Type: eventrules.ActionMultiply, Value: 1},
		}},
	}); err == nil {
		t.Fatal("expected invalid multiply rule export to fail")
	}

	validPath := filepath.Join(dir, "export.json")
	doc := eventrules.Document{
		SchemaVersion: eventrules.SchemaVersion,
		Rules: []eventrules.Rule{{
			ID:      "gift-mul-2",
			Title:   "摩天轮翻倍",
			Enabled: true,
			Event:   eventrules.EventGift,
			Match:   eventrules.Match{GiftName: "摩天轮", MinQuantity: 1},
			Action:  eventrules.Action{Type: eventrules.ActionMultiply, Value: 2},
		}},
	}
	if err := writeEventRulesExportFile(validPath, doc); err != nil {
		t.Fatalf("writeEventRulesExportFile: %v", err)
	}
	content, err := readEventRulesImportFile(validPath)
	if err != nil {
		t.Fatalf("readEventRulesImportFile: %v", err)
	}
	if !strings.Contains(content, `"multiply"`) || !strings.Contains(content, "摩天轮翻倍") {
		t.Fatalf("unexpected exported content: %s", content)
	}

	bomPath := filepath.Join(dir, "bom.json")
	if err := os.WriteFile(bomPath, append([]byte{0xEF, 0xBB, 0xBF}, []byte(content)...), 0600); err != nil {
		t.Fatal(err)
	}
	bomContent, err := readEventRulesImportFile(bomPath)
	if err != nil {
		t.Fatalf("readEventRulesImportFile with BOM: %v", err)
	}
	if strings.HasPrefix(bomContent, "\uFEFF") {
		t.Fatal("UTF-8 BOM should be stripped")
	}

	badUTF8Path := filepath.Join(dir, "bad-utf8.json")
	if err := os.WriteFile(badUTF8Path, []byte{0xff, 0xfe, 0x00}, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readEventRulesImportFile(badUTF8Path); err == nil {
		t.Fatal("expected invalid UTF-8 import file to fail")
	}

	oversizePath := filepath.Join(dir, "oversize.json")
	if err := os.WriteFile(oversizePath, make([]byte, maxEditableFileBytes+1), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readEventRulesImportFile(oversizePath); err == nil {
		t.Fatal("expected oversized import file to fail")
	}
}
