package main

import (
	"testing"

	"lockchain-base/internal/plugin"
	"lockchain-base/internal/updater"
)

func TestMergeOnlinePluginMetaPrecedenceAndOfflineFallback(t *testing.T) {
	app := &App{
		manifests: map[string]plugin.Manifest{
			"demo-paid": {
				Name:        "demo-paid",
				DisplayName: "本地旧名",
				Version:     "1.0.0",
				License: &plugin.LicenseConfig{
					Required:    true,
					PurchaseURL: "",
					ConsoleURL:  "https://local.example/console",
				},
			},
		},
		updateMgr: &updateManager{},
	}

	// 离线无在线清单：回退本地 plugin.json 值
	localLic := app.manifests["demo-paid"].License
	nameOffline, licOffline := app.mergeOnlinePluginMeta("demo-paid", "本地旧名", localLic)
	if nameOffline != "本地旧名" || licOffline == nil || licOffline.PurchaseURL != "" || licOffline.ConsoleURL != "https://local.example/console" {
		t.Fatalf("离线回退结果异常: name=%q lic=%+v", nameOffline, licOffline)
	}

	// 注入已验签的在线清单：在线非空字段覆盖本地值，且不原地修改 localLic
	app.updateMgr.manifest = &updater.ManifestPayload{
		Plugins: map[string]updater.PluginRelease{
			"demo-paid": {
				DisplayName:     "线上新名称",
				Version:         "1.0.0",
				LicenseRequired: true,
				PurchaseURL:     "https://shop.example/buy",
				ConsoleURL:      "https://online.example/console",
			},
		},
	}

	nameOnline, licOnline := app.mergeOnlinePluginMeta("demo-paid", "本地旧名", localLic)
	if nameOnline != "线上新名称" {
		t.Fatalf("预期线上展示名覆盖本地，got=%q", nameOnline)
	}
	if licOnline == nil || !licOnline.Required ||
		licOnline.PurchaseURL != "https://shop.example/buy" ||
		licOnline.ConsoleURL != "https://online.example/console" {
		t.Fatalf("预期线上链接覆盖本地，got=%+v", licOnline)
	}
	if localLic.PurchaseURL != "" || localLic.ConsoleURL != "https://local.example/console" {
		t.Fatalf("mergeOnlinePluginMeta 不得原地修改本地 manifest 副本: %+v", localLic)
	}

	// 在线仅补 purchaseUrl、留空 consoleUrl 时，consoleUrl 继续保留本地兜底值
	app.updateMgr.manifest.Plugins["demo-paid"] = updater.PluginRelease{
		DisplayName:     "",
		LicenseRequired: true,
		PurchaseURL:     "https://shop.example/new-buy",
		ConsoleURL:      "",
	}
	namePartial, licPartial := app.mergeOnlinePluginMeta("demo-paid", "本地旧名", localLic)
	if namePartial != "本地旧名" || licPartial.PurchaseURL != "https://shop.example/new-buy" || licPartial.ConsoleURL != "https://local.example/console" {
		t.Fatalf("部分覆盖时兜底异常: name=%q lic=%+v", namePartial, licPartial)
	}

	// snapshot() 也应携带合并后的在线元数据
	snap := app.snapshot()
	var found *PluginView
	for i := range snap.Plugins {
		if snap.Plugins[i].Name == "demo-paid" {
			found = &snap.Plugins[i]
			break
		}
	}
	if found == nil || found.License == nil || found.License.PurchaseURL != "https://shop.example/new-buy" {
		t.Fatalf("snapshot() 未应用在线元数据合并: %+v", found)
	}
}
