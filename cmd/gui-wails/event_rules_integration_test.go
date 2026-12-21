package main

import (
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"lockchain-base/internal/eventrules"
	"lockchain-base/internal/plugin"
)

func TestEventRulesRoundTripThroughChainPlugin(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	installDir := t.TempDir()
	binaryName := "Srelm锁链整蛊-test.exe"
	binary := filepath.Join(installDir, binaryName)
	build := exec.Command("go", "build", "-trimpath", "-o", binary, ".")
	build.Dir = filepath.Join(root, "plugins", "srelm-chain")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build chain plugin: %v\n%s", err, output)
	}

	port := freeTCPPort(t)
	dataRoot := t.TempDir()
	pluginData := filepath.Join(dataRoot, "plugin-data", "Srelm锁链整蛊")
	if err := os.MkdirAll(pluginData, 0700); err != nil {
		t.Fatal(err)
	}
	configBody, _ := json.Marshal(map[string]any{
		"mode":         "browser",
		"unlockKey":    "Space",
		"emergencyKey": "F12",
		"overlayPort":  strconv.Itoa(port),
		"overlayToken": "test-token",
	})
	if err := os.WriteFile(filepath.Join(pluginData, "config.json"), configBody, 0600); err != nil {
		t.Fatal(err)
	}

	manifest, err := plugin.LoadManifest(filepath.Join(root, "plugins", "srelm-chain", "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	manifest.Dir = installDir
	manifest.Entry = plugin.Entry{Command: []string{binaryName}}
	app := &App{
		dataDir:   dataRoot,
		manifests: map[string]plugin.Manifest{manifest.Name: manifest},
		runnings:  map[string]*plugin.Running{},
		lastError: map[string]string{},
		states:    map[string]map[string]any{},
		pending:   map[string]pendingRequest{},
	}
	running, err := plugin.StartWithOptions(
		manifest,
		plugin.Options{
			HeartbeatInterval: time.Second,
			HeartbeatTimeout:  5 * time.Second,
			ExtraEnv: map[string]string{
				"SRELM_PLUGIN_DATA_DIR": pluginData,
				"CHAIN_NATIVE":          "0",
			},
		},
		app.onPluginAction,
		app.onPluginLog,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer running.Stop()
	app.mu.Lock()
	app.runnings[manifest.Name] = running
	app.mu.Unlock()
	view, err := app.GetEventRuleEditor(manifest.Name)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Draft.Rules) != 0 {
		t.Fatalf("release default rules must be empty, got %+v", view.Draft.Rules)
	}

	doc := eventrules.Document{
		SchemaVersion: eventrules.SchemaVersion,
		Rules: []eventrules.Rule{{
			ID:      "gift-popularity-ticket",
			Title:   "人气票",
			Enabled: true,
			Event:   eventrules.EventGift,
			Match: eventrules.Match{
				GiftName:    "人气票",
				MinQuantity: 1,
			},
			Action: eventrules.Action{
				Type:  eventrules.ActionAdd,
				Value: 25,
			},
		}},
	}
	// 预置旧版遗留草稿，验证 ApplyEventRules 成功后会自动清理
	legacyDraftPath := filepath.Join(pluginData, eventRuleDraftFile)
	if err := os.WriteFile(legacyDraftPath, []byte(`{"schemaVersion":1,"rules":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := app.SaveEventRuleDraft(manifest.Name, doc); err == nil {
		t.Fatal("SaveEventRuleDraft should reject after draft mode removal")
	}

	rule := doc.Rules[0]
	result, err := app.TestEventRule(manifest.Name, rule, eventrules.TestInput{
		GiftName: "人气票",
		Quantity: 10,
		Current:  0,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Matched || result.ValueAfter != 250 {
		t.Fatalf("test result = %+v, want matched after=250", result)
	}

	applied, err := app.ApplyEventRules(manifest.Name, doc)
	if err != nil {
		t.Fatal(err)
	}
	if applied.Dirty {
		t.Fatal("applied rules should no longer be dirty")
	}
	raw, err := os.ReadFile(filepath.Join(pluginData, "rules.json"))
	if err != nil {
		t.Fatal(err)
	}
	var persisted eventrules.Document
	if err := json.Unmarshal(raw, &persisted); err != nil {
		t.Fatal(err)
	}
	if errs := eventrules.ValidateDocument(persisted); len(errs) > 0 {
		t.Fatalf("persisted rules invalid: %v", errs)
	}
	if _, err := os.Stat(filepath.Join(pluginData, "rules.json.bak")); err != nil {
		t.Fatalf("rules backup missing: %v", err)
	}
	if _, err := os.Stat(legacyDraftPath); !os.IsNotExist(err) {
		t.Fatalf("legacy draft file should be cleaned up on apply, stat err=%v", err)
	}

	mulDoc := eventrules.Document{
		SchemaVersion: eventrules.SchemaVersion,
		Rules: []eventrules.Rule{{
			ID:      "gift-mul-double",
			Title:   "摩天轮翻倍",
			Enabled: true,
			Event:   eventrules.EventGift,
			Match: eventrules.Match{
				GiftName:    "摩天轮",
				MinQuantity: 1,
			},
			Action: eventrules.Action{
				Type:  eventrules.ActionMultiply,
				Value: 2,
			},
		}},
	}
	mulResult, err := app.TestEventRule(manifest.Name, mulDoc.Rules[0], eventrules.TestInput{
		GiftName: "摩天轮",
		Quantity: 2,
		Current:  100,
	})
	if err != nil {
		t.Fatalf("test multiply rule: %v", err)
	}
	if !mulResult.Matched || mulResult.ValueAfter != 400 || mulResult.Multiplier != 2 {
		t.Fatalf("multiply test result = %+v, want matched after=400 multiplier=2", mulResult)
	}
	mulApplied, err := app.ApplyEventRules(manifest.Name, mulDoc)
	if err != nil {
		t.Fatalf("apply multiply rule: %v", err)
	}
	if mulApplied.Dirty {
		t.Fatal("applied multiply rules should not be dirty")
	}
}

func freeTCPPort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port
}
