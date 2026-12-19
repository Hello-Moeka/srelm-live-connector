package rules

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"srelm-chain/internal/eventrules"
	"srelm-chain/internal/events"
)

func mustPluginDefaults(t *testing.T) eventrules.Document {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "plugin.json"))
	if err != nil {
		t.Fatalf("read plugin.json: %v", err)
	}
	var manifest struct {
		EventRules struct {
			SchemaVersion int               `json:"schemaVersion"`
			DefaultRules  []eventrules.Rule `json:"defaultRules"`
		} `json:"eventRules"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatalf("parse plugin.json: %v", err)
	}
	return eventrules.Document{
		SchemaVersion: manifest.EventRules.SchemaVersion,
		Rules:         manifest.EventRules.DefaultRules,
	}
}

func giftEvent(name string, quantity int64, uid int64) events.Event {
	e := events.Event{Kind: eventrules.EventGift, Data: map[string]any{
		"giftName": name,
		"quantity": quantity,
	}}
	if uid != 0 {
		e.User = &events.User{UID: uid, Uname: "u"}
	}
	return e
}

func TestDefaultMatchesPluginJSON(t *testing.T) {
	want := mustPluginDefaults(t)
	got := Default()
	if got.SchemaVersion != want.SchemaVersion {
		t.Fatalf("schemaVersion = %d, want %d", got.SchemaVersion, want.SchemaVersion)
	}
	if !reflect.DeepEqual(got.Rules, want.Rules) {
		gotJSON, _ := json.MarshalIndent(got.Rules, "", "  ")
		wantJSON, _ := json.MarshalIndent(want.Rules, "", "  ")
		t.Fatalf("Default() rules differ from plugin.json.\ngot:\n%s\nwant:\n%s", gotJSON, wantJSON)
	}
	if errs := eventrules.ValidateDocument(got); len(errs) > 0 {
		t.Fatalf("Default() invalid: %v", errs[0])
	}
	if len(got.Rules) != 0 {
		t.Fatalf("Default() has %d rules, want 0", len(got.Rules))
	}
}

func TestLoadMissingFileReturnsDefault(t *testing.T) {
	doc, err := Load(filepath.Join(t.TempDir(), "no-such.json"))
	if err != nil {
		t.Fatalf("Load missing: %v", err)
	}
	if !reflect.DeepEqual(doc.Rules, Default().Rules) {
		t.Fatalf("missing file did not return Default()")
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "rules.json")
	want := Default()
	if err := Save(path, want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("round trip mismatch:\ngot %+v\nwant %+v", got, want)
	}
	temps, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".rules.json.tmp-*"))
	if len(temps) != 0 {
		t.Fatalf("atomic Save left temporary files: %v", temps)
	}
}

func TestLoadLegacyArrayFailsAndKeepsFile(t *testing.T) {
	legacy := "[\n  {\"id\": \"gift-1yuan\", \"match\": {\"kind\": \"gift\"}, \"delta\": 10}\n]"
	path := filepath.Join(t.TempDir(), "rules.json")
	if err := os.WriteFile(path, []byte(legacy), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatalf("Load legacy array should fail")
	}
	// Load must be read-only: legacy file stays untouched.
	kept, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(kept) != legacy {
		t.Fatalf("legacy file was modified by Load")
	}
	// Caller fallback is Default(), and must not auto-overwrite the old file.
	fallback := Default()
	if len(fallback.Rules) != 0 {
		t.Fatalf("fallback rules = %d, want 0", len(fallback.Rules))
	}
	kept2, _ := os.ReadFile(path)
	if string(kept2) != legacy {
		t.Fatalf("old file must not be overwritten automatically")
	}
}

func TestLoadIgnoresUnknownFieldsForForwardCompat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rules.json")
	raw := `{
	  "schemaVersion": 1,
	  "futureDocFlag": true,
	  "rules": [{
	    "id": "future-rule",
	    "title": "future",
	    "enabled": true,
	    "event": "superchat",
	    "futureRuleField": "ignored",
	    "userFilter": {"enabled": false, "futureUserFilter": 123},
	    "match": {"minAmount": 10, "futureMatchField": "ok"},
	    "action": {"type": "add", "value": 1, "allowNegative": false, "futureActionField": true}
	  }]
	}`
	if err := os.WriteFile(path, []byte(raw), 0644); err != nil {
		t.Fatal(err)
	}
	doc, err := Load(path)
	if err != nil {
		t.Fatalf("future unknown rule fields must be tolerated, got %v", err)
	}
	if len(doc.Rules) != 1 || doc.Rules[0].ID != "future-rule" {
		t.Fatalf("unexpected loaded rules: %+v", doc.Rules)
	}
}

func TestLoadRejectsTrailingJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rules.json")
	raw := `{"schemaVersion":1,"rules":[]} {"unexpected":true}`
	if err := os.WriteFile(path, []byte(raw), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("trailing JSON value must be rejected")
	}
}

func TestApplyOrderIsSequential(t *testing.T) {
	doc := eventrules.Document{
		SchemaVersion: eventrules.SchemaVersion,
		Rules: []eventrules.Rule{
			{ID: "first", Title: "first", Enabled: true, Event: eventrules.EventInteract,
				Match:  eventrules.Match{InteractType: 2},
				Action: eventrules.Action{Type: eventrules.ActionAdd, Value: 10}},
			{ID: "second", Title: "second", Enabled: true, Event: eventrules.EventInteract,
				Match:  eventrules.Match{InteractType: 2},
				Action: eventrules.Action{Type: eventrules.ActionAdd, Value: 5}},
		},
	}
	event := events.Event{Kind: eventrules.EventInteract, Data: map[string]any{"msgType": int64(2)}}
	if got := eventrules.ApplyRules(doc, event, 0); got != 15 {
		t.Fatalf("ApplyRules = %d, want 15 (order matters)", got)
	}
	// Reverse order with set/add must give a different absolute result,
	// proving evaluation is sequential rather than a summed delta.
	reversed := eventrules.Document{
		SchemaVersion: eventrules.SchemaVersion,
		Rules: []eventrules.Rule{
			{ID: "set", Title: "set", Enabled: true, Event: eventrules.EventInteract,
				Match:  eventrules.Match{InteractType: 2},
				Action: eventrules.Action{Type: eventrules.ActionSet, Value: 100}},
			{ID: "add", Title: "add", Enabled: true, Event: eventrules.EventInteract,
				Match:  eventrules.Match{InteractType: 2},
				Action: eventrules.Action{Type: eventrules.ActionAdd, Value: 1}},
		},
	}
	if got := eventrules.ApplyRules(reversed, event, 0); got != 101 {
		t.Fatalf("set-then-add = %d, want 101", got)
	}
	swapped := eventrules.Document{
		SchemaVersion: eventrules.SchemaVersion,
		Rules:         []eventrules.Rule{reversed.Rules[1], reversed.Rules[0]},
	}
	if got := eventrules.ApplyRules(swapped, event, 0); got != 100 {
		t.Fatalf("add-then-set = %d, want 100", got)
	}
}

func TestUserFilterMultiUIDIsOR(t *testing.T) {
	rule := eventrules.Rule{
		ID: "u", Title: "u", Enabled: true, Event: eventrules.EventInteract,
		UserFilter: eventrules.UserFilter{Enabled: true, UIDs: []int64{1001, 1002}},
		Match:      eventrules.Match{InteractType: 2},
		Action:     eventrules.Action{Type: eventrules.ActionAdd, Value: 10},
	}
	doc := eventrules.Document{SchemaVersion: eventrules.SchemaVersion, Rules: []eventrules.Rule{rule}}
	mk := func(uid int64) events.Event {
		return events.Event{
			Kind: eventrules.EventInteract,
			User: &events.User{UID: uid, Uname: "u"},
			Data: map[string]any{"msgType": int64(2)},
		}
	}
	if got := eventrules.ApplyRules(doc, mk(1001), 0); got != 10 {
		t.Fatalf("uid 1001 = %d, want 10", got)
	}
	if got := eventrules.ApplyRules(doc, mk(1002), 0); got != 10 {
		t.Fatalf("uid 1002 = %d, want 10", got)
	}
	if got := eventrules.ApplyRules(doc, mk(1003), 0); got != 0 {
		t.Fatalf("uid 1003 = %d, want 0", got)
	}
}

func TestGiftQuantityMultiplier(t *testing.T) {
	rule := eventrules.Rule{
		ID: "g", Title: "g", Enabled: true, Event: eventrules.EventGift,
		Match:  eventrules.Match{GiftName: "人气票", MinQuantity: 1},
		Action: eventrules.Action{Type: eventrules.ActionAdd, Value: 10},
	}
	res := eventrules.EvaluateRule(rule, giftEvent("人气票", 3, 0), 0)
	if !res.Matched || res.ValueAfter != 30 || res.Multiplier != 3 {
		t.Fatalf("gift x3 = %+v, want after=30 multiplier=3", res)
	}
	// Blind-box name also matches.
	blind := events.Event{Kind: eventrules.EventGift, Data: map[string]any{
		"giftName": "爱心抱枕", "blindGiftName": "心动盲盒", "quantity": int64(2),
	}}
	blindRule := rule
	blindRule.Match.GiftName = "心动盲盒"
	res = eventrules.EvaluateRule(blindRule, blind, 0)
	if !res.Matched || res.ValueAfter != 20 {
		t.Fatalf("blind box = %+v, want after=20", res)
	}
}

func TestGuardQuantityMultiplier(t *testing.T) {
	rule := eventrules.Rule{
		ID: "guard", Title: "guard", Enabled: true, Event: eventrules.EventGuard,
		Match:  eventrules.Match{GuardLevel: 3, MinQuantity: 1},
		Action: eventrules.Action{Type: eventrules.ActionAdd, Value: 50},
	}
	event := events.Event{Kind: eventrules.EventGuard, Data: map[string]any{
		"guardLevel": int64(3), "quantity": int64(2),
	}}
	if got := eventrules.ApplyRules(
		eventrules.Document{SchemaVersion: eventrules.SchemaVersion, Rules: []eventrules.Rule{rule}},
		event, 0,
	); got != 100 {
		t.Fatalf("guard x2 = %d, want 100", got)
	}
}

func TestSuperChatByAmount(t *testing.T) {
	rule := eventrules.Rule{
		ID: "sc", Title: "sc", Enabled: true, Event: eventrules.EventSuperChat,
		Match:  eventrules.Match{MinAmount: 1},
		Action: eventrules.Action{Type: eventrules.ActionAdd, Value: 100},
	}
	event := events.Event{Kind: eventrules.EventSuperChat, Data: map[string]any{
		"text": "hi", "amount": int64(5),
	}}
	res := eventrules.EvaluateRule(rule, event, 0)
	if !res.Matched || res.ValueAfter != 500 {
		t.Fatalf("sc 5 yuan = %+v, want after=500", res)
	}
}

func TestInteractMatch(t *testing.T) {
	rule := eventrules.Rule{
		ID: "f", Title: "f", Enabled: true, Event: eventrules.EventInteract,
		Match:  eventrules.Match{InteractType: 2},
		Action: eventrules.Action{Type: eventrules.ActionAdd, Value: 10},
	}
	follow := events.Event{Kind: eventrules.EventInteract, Data: map[string]any{"msgType": int64(2)}}
	enter := events.Event{Kind: eventrules.EventInteract, Data: map[string]any{"msgType": int64(1)}}
	doc := eventrules.Document{SchemaVersion: eventrules.SchemaVersion, Rules: []eventrules.Rule{rule}}
	if got := eventrules.ApplyRules(doc, follow, 0); got != 10 {
		t.Fatalf("follow = %d, want 10", got)
	}
	if got := eventrules.ApplyRules(doc, enter, 0); got != 0 {
		t.Fatalf("enter = %d, want 0", got)
	}
}

func TestAddSubtractSetReset(t *testing.T) {
	base := events.Event{Kind: eventrules.EventInteract, Data: map[string]any{"msgType": int64(2)}}
	match := eventrules.Match{InteractType: 2}
	cases := []struct {
		name   string
		action eventrules.Action
		before int64
		want   int64
	}{
		{"add", eventrules.Action{Type: eventrules.ActionAdd, Value: 7}, 10, 17},
		{"subtract", eventrules.Action{Type: eventrules.ActionSubtract, Value: 4}, 10, 6},
		{"set", eventrules.Action{Type: eventrules.ActionSet, Value: 42}, 10, 42},
		{"reset", eventrules.Action{Type: eventrules.ActionReset}, 10, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rule := eventrules.Rule{
				ID: tc.name, Title: tc.name, Enabled: true,
				Event: eventrules.EventInteract, Match: match, Action: tc.action,
			}
			res := eventrules.EvaluateRule(rule, base, tc.before)
			if !res.Matched || res.ValueAfter != tc.want {
				t.Fatalf("%s = %+v, want after=%d", tc.name, res, tc.want)
			}
		})
	}
}

func TestAllowNegativePolicy(t *testing.T) {
	base := events.Event{Kind: eventrules.EventInteract, Data: map[string]any{"msgType": int64(2)}}
	match := eventrules.Match{InteractType: 2}
	clamp := eventrules.Rule{
		ID: "clamp", Title: "clamp", Enabled: true, Event: eventrules.EventInteract,
		Match: match, Action: eventrules.Action{Type: eventrules.ActionSubtract, Value: 30},
	}
	allow := clamp
	allow.ID = "allow"
	allow.Action.AllowNegative = true
	if res := eventrules.EvaluateRule(clamp, base, 5); res.ValueAfter != 0 {
		t.Fatalf("clamped = %d, want 0", res.ValueAfter)
	}
	if res := eventrules.EvaluateRule(allow, base, 5); res.ValueAfter != -25 {
		t.Fatalf("allowNegative = %d, want -25", res.ValueAfter)
	}
}

func TestDefaultRulesDoNotTrigger(t *testing.T) {
	doc := Default()
	gift := giftEvent("人气票", 1, 0)
	if got := eventrules.ApplyRules(doc, gift, 0); got != 0 {
		t.Fatalf("default gift = %d, want 0", got)
	}
	guard := events.Event{Kind: eventrules.EventGuard, Data: map[string]any{
		"guardLevel": int64(3), "quantity": int64(1),
	}}
	if got := eventrules.ApplyRules(doc, guard, 0); got != 0 {
		t.Fatalf("default guard = %d, want 0", got)
	}
	sc := events.Event{Kind: eventrules.EventSuperChat, Data: map[string]any{
		"text": "hi", "amount": int64(2),
	}}
	if got := eventrules.ApplyRules(doc, sc, 0); got != 0 {
		t.Fatalf("default sc x2 = %d, want 0", got)
	}
	follow := events.Event{Kind: eventrules.EventInteract, Data: map[string]any{"msgType": int64(2)}}
	if got := eventrules.ApplyRules(doc, follow, 0); got != 0 {
		t.Fatalf("default follow = %d, want 0", got)
	}
}

func TestMultiplyActionValidationEvaluationAndPersistence(t *testing.T) {
	badRule := eventrules.Rule{
		ID: "bad-mul", Title: "非法倍率", Enabled: true, Event: eventrules.EventGift,
		Match:  eventrules.Match{GiftName: "摩天轮", MinQuantity: 1},
		Action: eventrules.Action{Type: eventrules.ActionMultiply, Value: 1},
	}
	if errs := eventrules.ValidateDocument(eventrules.Document{
		SchemaVersion: eventrules.SchemaVersion,
		Rules:         []eventrules.Rule{badRule},
	}); len(errs) == 0 {
		t.Fatal("expected multiply value=1 validation error")
	}

	giftRule := eventrules.Rule{
		ID: "mul-gift", Title: "摩天轮翻倍", Enabled: true, Event: eventrules.EventGift,
		Match:  eventrules.Match{GiftName: "摩天轮", MinQuantity: 1},
		Action: eventrules.Action{Type: eventrules.ActionMultiply, Value: 2},
	}
	scRule := eventrules.Rule{
		ID: "mul-sc", Title: "SC 翻倍", Enabled: true, Event: eventrules.EventSuperChat,
		Match:  eventrules.Match{MinAmount: 30},
		Action: eventrules.Action{Type: eventrules.ActionMultiply, Value: 2},
	}
	doc := eventrules.Document{
		SchemaVersion: eventrules.SchemaVersion,
		Rules:         []eventrules.Rule{giftRule, scRule},
	}

	path := filepath.Join(t.TempDir(), "rules.json")
	if err := Save(path, doc); err != nil {
		t.Fatalf("Save multiply rules: %v", err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load multiply rules: %v", err)
	}
	if len(loaded.Rules) != 2 || loaded.Rules[0].Action.Type != eventrules.ActionMultiply {
		t.Fatalf("loaded rules = %+v", loaded.Rules)
	}

	one := giftEvent("摩天轮", 1, 0)
	afterFirst := eventrules.ApplyRules(loaded, one, 100)
	if afterFirst != 200 {
		t.Fatalf("100 * 2 = %d, want 200", afterFirst)
	}
	if afterSecond := eventrules.ApplyRules(loaded, one, afterFirst); afterSecond != 400 {
		t.Fatalf("200 * 2 = %d, want 400", afterSecond)
	}
	two := giftEvent("摩天轮", 2, 0)
	if got := eventrules.ApplyRules(loaded, two, 100); got != 400 {
		t.Fatalf("100 * 2 * 2 = %d, want 400", got)
	}

	sc := events.Event{Kind: eventrules.EventSuperChat, Data: map[string]any{
		"text": "翻倍", "amount": int64(50),
	}}
	if got := eventrules.ApplyRules(loaded, sc, 100); got != 200 {
		t.Fatalf("superchat multiply = %d, want 200", got)
	}
}
