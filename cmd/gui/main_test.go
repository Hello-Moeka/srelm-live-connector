package main

import (
	"testing"

	"lockchain-base/internal/config"
	"lockchain-base/internal/plugin"
)

func TestPluginModelSetItemsUpdatesExistingRowsWithoutReset(t *testing.T) {
	model := &pluginModel{items: []pluginRow{
		{Name: "Srelm锁链整蛊", Version: "0.1.0", Status: "已启用"},
		{Name: "echo", Version: "0.1.0", Status: "已停用"},
	}}
	resets := 0
	changedFrom, changedTo := -1, -1
	model.RowsReset().Attach(func() { resets++ })
	model.RowsChanged().Attach(func(from, to int) {
		changedFrom, changedTo = from, to
	})

	model.setItems([]pluginRow{
		{Name: "Srelm锁链整蛊", Version: "0.1.0", Status: "运行中"},
		{Name: "echo", Version: "0.1.0", Status: "已停用"},
	})

	if resets != 0 {
		t.Fatalf("setItems reset rows %d times, want 0", resets)
	}
	if changedFrom != 0 || changedTo != 0 {
		t.Fatalf("changed range = %d..%d, want 0..0", changedFrom, changedTo)
	}
	if model.items[0].Status != "运行中" {
		t.Fatalf("status = %q, want 运行中", model.items[0].Status)
	}
}

func TestPluginModelSetItemsResetsWhenPluginIdentityChanges(t *testing.T) {
	model := &pluginModel{items: []pluginRow{{Name: "Srelm锁链整蛊"}}}
	resets := 0
	model.RowsReset().Attach(func() { resets++ })

	model.setItems([]pluginRow{{Name: "replacement"}})

	if resets != 1 {
		t.Fatalf("setItems reset rows %d times, want 1", resets)
	}
	if model.items[0].Name != "replacement" {
		t.Fatalf("name = %q, want replacement", model.items[0].Name)
	}
}

func TestUpdatePluginRowsOnlyPublishesChangedRange(t *testing.T) {
	m := plugin.Manifest{Name: "Srelm锁链整蛊", Version: "0.1.0", Subscribe: []string{"gift"}}
	model := &pluginModel{items: []pluginRow{
		{Name: "Srelm锁链整蛊", Version: "0.1.0", Enabled: false, Status: "已停用", Subscribe: "礼物"},
		{Name: "echo", Version: "0.1.0", Enabled: false, Status: "已停用", Subscribe: "弹幕"},
	}}
	a := &app{
		mans:   map[string]plugin.Manifest{"Srelm锁链整蛊": m},
		cfg:    config.Config{Enabled: map[string]bool{"Srelm锁链整蛊": true}},
		pModel: model,
	}
	resets := 0
	changedFrom, changedTo := -1, -1
	model.RowsReset().Attach(func() { resets++ })
	model.RowsChanged().Attach(func(from, to int) {
		changedFrom, changedTo = from, to
	})

	a.updatePluginRows()

	if resets != 0 {
		t.Fatalf("updatePluginRows reset rows %d times, want 0", resets)
	}
	if changedFrom != 0 || changedTo != 0 {
		t.Fatalf("changed range = %d..%d, want 0..0", changedFrom, changedTo)
	}
	if !model.items[0].Enabled || model.items[0].Status != "已启用" {
		t.Fatalf("updated row = %#v, want enabled status", model.items[0])
	}
	if model.items[1].Status != "已停用" {
		t.Fatalf("unrelated row changed to %q", model.items[1].Status)
	}
}
