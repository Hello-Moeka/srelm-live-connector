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
