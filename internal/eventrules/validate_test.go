package eventrules

import (
	"strings"
	"testing"
)

func TestValidateDocumentRejectsIncompleteRules(t *testing.T) {
	doc := Document{
		SchemaVersion: SchemaVersion,
		Rules: []Rule{{
			ID: "bad", Title: "空礼物", Enabled: true, Event: EventGift,
			Action: Action{Type: ActionAdd, Value: 0},
		}},
	}
	errs := ValidateDocument(doc)
	if len(errs) < 2 {
		t.Fatalf("errors = %v, want gift name and value errors", errs)
	}
}

func TestValidateDocumentSetActionRequiresNonZeroValue(t *testing.T) {
	base := Rule{
		ID:      "set-count",
		Title:   "设置固定次数",
		Enabled: true,
		Event:   EventGift,
		Match:   Match{GiftName: "人气票", MinQuantity: 1},
		Action:  Action{Type: ActionSet},
	}

	tests := []struct {
		name      string
		value     int64
		wantError bool
	}{
		{name: "zero is rejected", value: 0, wantError: true},
		{name: "positive value is accepted", value: 42},
		{name: "negative value remains allowed", value: -7},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rule := base
			rule.Action.Value = tc.value
			errs := ValidateDocument(Document{
				SchemaVersion: SchemaVersion,
				Rules:         []Rule{rule},
			})
			if tc.wantError {
				if len(errs) != 1 ||
					!strings.Contains(errs[0].Error(), "非零整数") ||
					!strings.Contains(errs[0].Error(), "清零") {
					t.Fatalf("errors = %v, want one actionable non-zero integer error", errs)
				}
				return
			}
			if len(errs) != 0 {
				t.Fatalf("errors = %v, want no validation errors", errs)
			}
		})
	}
}

func TestWarningsDetectOverlappingRules(t *testing.T) {
	doc := Document{
		SchemaVersion: SchemaVersion,
		Rules: []Rule{
			{
				ID: "a", Title: "礼物 A", Enabled: true, Event: EventGift,
				Match:  Match{GiftName: "人气票", MinQuantity: 1},
				Action: Action{Type: ActionAdd, Value: 10},
			},
			{
				ID: "b", Title: "礼物 B", Enabled: true, Event: EventGift,
				Match:  Match{GiftName: "人气票", MinQuantity: 2},
				Action: Action{Type: ActionAdd, Value: 20},
			},
		},
	}
	warnings := Warnings(doc)
	if len(warnings) != 1 || !strings.Contains(warnings[0], "可能重叠") {
		t.Fatalf("warnings = %v", warnings)
	}
}

func TestValidateDocumentMultiplyActionRequiresAtLeastTwo(t *testing.T) {
	base := Rule{
		ID:      "mul-count",
		Title:   "翻倍",
		Enabled: true,
		Event:   EventGift,
		Match:   Match{GiftName: "摩天轮", MinQuantity: 1},
		Action:  Action{Type: ActionMultiply},
	}
	for _, tc := range []struct {
		name      string
		value     int64
		wantError bool
	}{
		{name: "zero is rejected", value: 0, wantError: true},
		{name: "one is rejected", value: 1, wantError: true},
		{name: "negative is rejected", value: -2, wantError: true},
		{name: "two is accepted", value: 2},
		{name: "three is accepted", value: 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rule := base
			rule.Action.Value = tc.value
			errs := ValidateDocument(Document{
				SchemaVersion: SchemaVersion,
				Rules:         []Rule{rule},
			})
			if tc.wantError {
				if len(errs) != 1 || !strings.Contains(errs[0].Error(), "大于等于 2") {
					t.Fatalf("errors = %v, want multiply factor >= 2 error", errs)
				}
				return
			}
			if len(errs) != 0 {
				t.Fatalf("errors = %v, want no validation errors", errs)
			}
		})
	}
}
