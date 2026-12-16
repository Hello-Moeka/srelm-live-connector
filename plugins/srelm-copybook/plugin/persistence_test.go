package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCorruptBackupAndRecovery(t *testing.T) {
	tmp := t.TempDir()
	statePath := filepath.Join(tmp, "copybook-state.json")
	cfgPath := filepath.Join(tmp, "config.json")

	if err := os.WriteFile(statePath, []byte("{corrupt-json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, []byte("not-json"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, cfgWarns := loadPluginConfig(tmp)
	if cfg.BrowserPort != defaultBrowserPort || len(cfgWarns) == 0 {
		t.Fatalf("expected config fallback + warning, got port=%d warns=%v", cfg.BrowserPort, cfgWarns)
	}
	_, stateWarns := NewCopybookManager(tmp, DefaultStrokeCatalog(), false)
	if len(stateWarns) == 0 {
		t.Fatal("expected state corrupt warning")
	}

	entries, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatal(err)
	}
	var bakCfg, bakState bool
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "config.json.corrupt-") && strings.HasSuffix(e.Name(), ".bak") {
			bakCfg = true
		}
		if strings.HasPrefix(e.Name(), "copybook-state.json.corrupt-") && strings.HasSuffix(e.Name(), ".bak") {
			bakState = true
		}
	}
	if !bakCfg || !bakState {
		t.Fatalf("expected corrupt backups created, bakCfg=%v bakState=%v", bakCfg, bakState)
	}
}

func TestPortFallbackPersistsConfigPreservingOtherFields(t *testing.T) {
	tmp := t.TempDir()
	// Occupy a localhost port first
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	occupiedPort := occupied.Addr().(*net.TCPAddr).Port

	// Write existing config.json with an extra field to ensure preservation
	initCfg := fmt.Sprintf(`{"browserPort":"%d","autoOpenWindow":false,"extraField":"keep-me"}`, occupiedPort)
	if err := os.WriteFile(filepath.Join(tmp, "config.json"), []byte(initCfg), 0o644); err != nil {
		t.Fatal(err)
	}

	mgr, _ := NewCopybookManager(tmp, DefaultStrokeCatalog(), false)
	srv, err := startCopybookServer(occupiedPort, tmp, mgr, DefaultStrokeCatalog(), nil)
	if err != nil {
		t.Fatalf("startCopybookServer: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		_ = srv.Shutdown(ctx)
		cancel()
	}()

	if srv.port == occupiedPort {
		t.Fatalf("expected server to advance away from occupied port %d", occupiedPort)
	}

	rawAfter, err := os.ReadFile(filepath.Join(tmp, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(rawAfter, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed["extraField"] != "keep-me" {
		t.Fatalf("expected extraField preserved, got %v", parsed)
	}
	if parsed["autoOpenWindow"] != false {
		t.Fatalf("expected autoOpenWindow=false preserved, got %v", parsed["autoOpenWindow"])
	}
	if parsed["browserPort"] != fmt.Sprintf("%d", srv.port) {
		t.Fatalf("expected browserPort updated to %d, got %v", srv.port, parsed["browserPort"])
	}
}

func TestStatusPayloadSizeAndKeyCount(t *testing.T) {
	tmp := t.TempDir()
	mgr, _ := NewCopybookManager(tmp, DefaultStrokeCatalog(), false)
	mgr.SetRuntimeMeta("http://127.0.0.1:17892/?mode=overlay", true)

	payload := mgr.StatusPayload()
	if len(payload) > 64 {
		t.Fatalf("status payload keys exceed 64: %d", len(payload))
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	if len(encoded) >= 64*1024 {
		t.Fatalf("status payload size >= 64 KiB: %d", len(encoded))
	}
}
