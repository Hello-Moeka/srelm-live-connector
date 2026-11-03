package main

import (
	"reflect"
	"testing"

	"lockchain-base/plugins/srelm-chain/rules"
)

// The shipped rules.json must always be a current Document so a fresh
// install never falls back on first load.
func TestShippedRulesFileIsCurrentDocument(t *testing.T) {
	doc, err := rules.Load("rules.json")
	if err != nil {
		t.Fatalf("load shipped rules.json: %v", err)
	}
	if !reflect.DeepEqual(doc, rules.Default()) {
		t.Fatal("shipped rules.json differs from the built-in defaults")
	}
}
