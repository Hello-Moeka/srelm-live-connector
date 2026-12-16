package main

import (
	"os"
	"reflect"
	"testing"

	"srelm-chain/rules"
)

// The release build must not ship a runtime rules.json, and when rules.json
// does exist locally it must remain a valid current Document.
func TestShippedRulesFileIsCurrentDocument(t *testing.T) {
	if _, err := os.Stat("rules.json"); os.IsNotExist(err) {
		doc := rules.Default()
		if len(doc.Rules) != 0 {
			t.Fatalf("default rules must be empty, got %d", len(doc.Rules))
		}
		return
	}
	doc, err := rules.Load("rules.json")
	if err != nil {
		t.Fatalf("load existing rules.json: %v", err)
	}
	if !reflect.DeepEqual(doc, rules.Default()) {
		t.Fatal("existing rules.json differs from built-in defaults")
	}
}
