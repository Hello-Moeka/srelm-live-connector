package updater

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func signTestManifest(t *testing.T, keyID string, priv ed25519.PrivateKey, payload ManifestPayload) []byte {
	t.Helper()
	rawPayload, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	sig := ed25519.Sign(priv, rawPayload)
	env := Envelope{
		KeyID:           keyID,
		PayloadBase64:   base64.StdEncoding.EncodeToString(rawPayload),
		SignatureBase64: base64.StdEncoding.EncodeToString(sig),
	}
	out, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func validTestPayload() ManifestPayload {
	return ManifestPayload{
		SchemaVersion: CurrentSchemaVersion,
		AppID:         DefaultAppID,
		DisplayName:   "Srelm B站玩法连接器",
		AppType:       AppTypeDesktopModular,
		Channel:       "stable",
		GeneratedAt:   "2026-12-15T09:00:00Z",
		Base: &BaseRelease{
			Version:            "1.2.11",
			PluginAPIVersion:   1,
			EventSchemaVersion: 1,
			AssetID:            "base:1.2.11",
			Filename:           "srelm-live-connector-v1.2.11-base.zip",
			Size:               1024,
			SHA256:             strings.Repeat("a", 64),
			FallbackURLs:       []string{"https://github.com/Hello-Moeka/srelm-live-connector/releases/download/v1.2.11/srelm-live-connector-v1.2.11-base.zip"},
		},
		Plugins: map[string]PluginRelease{
			"Srelm锁链整蛊": {
				DisplayName:        "Srelm锁链整蛊",
				Version:            "1.1.8",
				PluginAPIVersion:   1,
				EventSchemaVersion: 1,
				MinBaseVersion:     "1.2.10",
				AssetID:            "plugin:srelm-chain-prank:1.1.8",
				Filename:           "srelm-chain-prank-v1.1.8-plugin.zip",
				Size:               512,
				SHA256:             strings.Repeat("b", 64),
			},
		},
	}
}

func TestDecodeAndVerifyEnvelope(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string]ed25519.PublicKey{"k1": pub}
	raw := signTestManifest(t, "k1", priv, validTestPayload())

	// 带 UTF-8 BOM 也应正常验证通过
	withBOM := append([]byte{0xEF, 0xBB, 0xBF}, raw...)
	env, payload, err := DecodeAndVerifyEnvelope(withBOM, keys)
	if err != nil {
		t.Fatalf("DecodeAndVerifyEnvelope failed: %v", err)
	}
	if env.KeyID != "k1" || payload.Base == nil || payload.Base.Version != "1.2.11" {
		t.Fatalf("unexpected decoded payload: %+v", payload)
	}

	// 空公钥表必须 fail-closed
	if _, _, err := DecodeAndVerifyEnvelope(raw, nil); err == nil {
		t.Fatal("empty key map must fail closed")
	}

	// 未知 keyId 必须拒绝
	if _, _, err := DecodeAndVerifyEnvelope(raw, map[string]ed25519.PublicKey{"other": pub}); err == nil {
		t.Fatal("unknown keyId must fail")
	}

	// 篡改签名必须拒绝
	var tampered Envelope
	_ = json.Unmarshal(raw, &tampered)
	sigBytes, _ := base64.StdEncoding.DecodeString(tampered.SignatureBase64)
	sigBytes[0] ^= 0xff
	tampered.SignatureBase64 = base64.StdEncoding.EncodeToString(sigBytes)
	tamperedRaw, _ := json.Marshal(tampered)
	if _, _, err := DecodeAndVerifyEnvelope(tamperedRaw, keys); err == nil {
		t.Fatal("tampered signature must fail")
	}
}

func TestManifestValidationAndAntiRollback(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	keys := map[string]ed25519.PublicKey{"k1": pub}

	badName := validTestPayload()
	badName.Base.Filename = "中文文件名.zip"
	if _, _, err := DecodeAndVerifyEnvelope(signTestManifest(t, "k1", priv, badName), keys); err == nil {
		t.Fatal("non-ASCII filename must be rejected")
	}

	badFallback := validTestPayload()
	badFallback.Base.FallbackURLs = []string{"http://insecure.example.com/a.zip"}
	if _, _, err := DecodeAndVerifyEnvelope(signTestManifest(t, "k1", priv, badFallback), keys); err == nil {
		t.Fatal("non-https fallbackUrl must be rejected")
	}

	if err := CheckAntiRollback("2026-12-15T08:00:00Z", "2026-12-15T09:00:00Z"); err == nil {
		t.Fatal("older generatedAt must fail anti-rollback")
	}
	if err := CheckAntiRollback("2026-12-15T09:00:00Z", "2026-12-15T09:00:00Z"); err != nil {
		t.Fatalf("equal timestamp should pass: %v", err)
	}
	if err := CheckAntiRollback("2025-12-31T23:59:59Z", ""); err == nil {
		t.Fatal("manifest older than baseline must fail")
	}
	if err := CheckAntiRollback("2026-12-15T09:00:00Z", "corrupt-ts"); err == nil {
		t.Fatal("corrupt lastGeneratedAt must fail closed")
	}
}

func TestLoadTrustedPublicKeysFailClosed(t *testing.T) {
	t.Setenv("SRELM_UPDATE_KEY_ID", "")
	t.Setenv("SRELM_UPDATE_PUBKEY_B64", "")
	if len(DefaultTrustedPublicKeys) == 0 && DefaultPublicKeyBase64 == "" {
		if _, err := LoadTrustedPublicKeys(); err == nil {
			t.Fatal("LoadTrustedPublicKeys must fail closed when no keys are configured")
		}
	}
}

func TestPluginReleaseLicenseFieldsAndTolerantReader(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string]ed25519.PublicKey{"k1": pub}

	// Build JSON with optional licenseRequired/purchaseUrl plus unknown future fields (Tolerant Reader).
	rawPayload := []byte(`{
		"schemaVersion": 1,
		"appId": "srelm",
		"displayName": "Srelm B站玩法连接器",
		"appType": "desktop-modular",
		"channel": "stable",
		"generatedAt": "2026-12-17T05:00:00Z",
		"futureTopField": "ignored",
		"plugins": {
			"licensed-demo": {
				"displayName": "授权示例插件",
				"version": "1.0.0",
				"pluginApiVersion": 1,
				"eventSchemaVersion": 1,
				"minBaseVersion": "1.3.0",
				"assetId": "plugin:licensed-demo:1.0.0",
				"filename": "licensed-demo-v1.0.0.zip",
				"size": 512,
				"sha256": "` + strings.Repeat("d", 64) + `",
				"licenseRequired": true,
				"purchaseUrl": "https://example.com/buy",
				"futurePluginField": 123
			},
			"free-demo": {
				"displayName": "免费插件",
				"version": "1.0.0",
				"pluginApiVersion": 1,
				"eventSchemaVersion": 1,
				"assetId": "plugin:free-demo:1.0.0",
				"filename": "free-demo-v1.0.0.zip",
				"size": 256,
				"sha256": "` + strings.Repeat("e", 64) + `"
			}
		}
	}`)
	sig := ed25519.Sign(priv, rawPayload)
	envBytes, _ := json.Marshal(Envelope{
		KeyID:           "k1",
		PayloadBase64:   base64.StdEncoding.EncodeToString(rawPayload),
		SignatureBase64: base64.StdEncoding.EncodeToString(sig),
	})

	_, decoded, err := DecodeAndVerifyEnvelope(envBytes, keys)
	if err != nil {
		t.Fatalf("DecodeAndVerifyEnvelope with license fields & future fields failed: %v", err)
	}
	lic := decoded.Plugins["licensed-demo"]
	if !lic.LicenseRequired || lic.PurchaseURL != "https://example.com/buy" {
		t.Fatalf("unexpected licensed plugin release: %+v", lic)
	}
	free := decoded.Plugins["free-demo"]
	if free.LicenseRequired || free.PurchaseURL != "" {
		t.Fatalf("unexpected free plugin license fields: %+v", free)
	}

	// Invalid purchaseUrl must be rejected.
	for _, badURL := range []string{"javascript:alert(1)", "ftp://example.com/buy", "https://bad host/a"} {
		bad := validTestPayload()
		pl := bad.Plugins["Srelm锁链整蛊"]
		pl.LicenseRequired = true
		pl.PurchaseURL = badURL
		bad.Plugins["Srelm锁链整蛊"] = pl
		if _, _, err := DecodeAndVerifyEnvelope(signTestManifest(t, "k1", priv, bad), keys); err == nil {
			t.Fatalf("invalid purchaseUrl %q must be rejected", badURL)
		}
	}

	// Valid consoleUrl passes; invalid consoleUrl must be rejected.
	good := validTestPayload()
	gpl := good.Plugins["Srelm锁链整蛊"]
	gpl.LicenseRequired = true
	gpl.ConsoleURL = "https://example.com/console"
	good.Plugins["Srelm锁链整蛊"] = gpl
	_, gDecoded, err := DecodeAndVerifyEnvelope(signTestManifest(t, "k1", priv, good), keys)
	if err != nil || gDecoded.Plugins["Srelm锁链整蛊"].ConsoleURL != "https://example.com/console" {
		t.Fatalf("valid consoleUrl should pass: err=%v decoded=%+v", err, gDecoded.Plugins["Srelm锁链整蛊"])
	}
	badCon := validTestPayload()
	bpl := badCon.Plugins["Srelm锁链整蛊"]
	bpl.ConsoleURL = "javascript:alert(1)"
	badCon.Plugins["Srelm锁链整蛊"] = bpl
	if _, _, err := DecodeAndVerifyEnvelope(signTestManifest(t, "k1", priv, badCon), keys); err == nil {
		t.Fatal("invalid consoleUrl must be rejected")
	}
}

func TestChannelNormalizationStabilityAndPrefsMigration(t *testing.T) {
	ch, err := NormalizeChannel("")
	if err != nil || ch != ChannelStable {
		t.Fatalf("empty channel should normalize to stable, got=%q err=%v", ch, err)
	}
	if ch, err = NormalizeChannel(" BETA "); err != nil || ch != ChannelBeta {
		t.Fatalf("BETA should normalize to beta, got=%q err=%v", ch, err)
	}
	if _, err := NormalizeChannel("canary"); err == nil {
		t.Fatal("unknown channel must be rejected")
	}

	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	keys := map[string]ed25519.PublicKey{"k1": pub}

	// stable 清单禁止包含 beta 底座或插件
	badStableBase := validTestPayload()
	badStableBase.Channel = ChannelStable
	badStableBase.Base.Stability = StabilityBeta
	if _, _, err := DecodeAndVerifyEnvelope(signTestManifest(t, "k1", priv, badStableBase), keys); err == nil {
		t.Fatal("stable manifest with beta base must be rejected")
	}

	betaPayload := validTestPayload()
	betaPayload.Channel = ChannelBeta
	betaPayload.Base.Stability = StabilityBeta
	betaPayload.Base.YankedVersions = []string{"1.2.10"}
	_, decoded, err := DecodeAndVerifyEnvelope(signTestManifest(t, "k1", priv, betaPayload), keys)
	if err != nil {
		t.Fatalf("valid beta manifest should verify: %v", err)
	}
	if !decoded.Base.IsBeta() || !decoded.Base.IsVersionYanked("1.2.10") || !decoded.Base.IsVersionYanked("1.2.10") {
		t.Fatalf("unexpected base stability/yanked state: %+v", decoded.Base)
	}

	// 测试旧版 updater.json 自动迁移至 ChannelStates["stable"] 并支持按通道隔离
	prefsFile := t.TempDir() + "/updater.json"
	legacy := Prefs{
		SchemaVersion:       PrefsSchemaVersion,
		AutoCheckOnStartup:  true,
		AllowFallbackMirror: true,
		LastManifestETag:    `"legacy-etag"`,
		LastGeneratedAt:     "2026-12-18T12:00:00Z",
	}
	if err := SavePrefs(prefsFile, legacy); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadPrefs(prefsFile)
	if err != nil {
		t.Fatalf("LoadPrefs legacy failed: %v", err)
	}
	if loaded.EffectiveChannel() != ChannelStable {
		t.Fatalf("expected default channel stable, got %q", loaded.EffectiveChannel())
	}
	stStable := loaded.GetChannelState(ChannelStable)
	if stStable.ETag != `"legacy-etag"` || stStable.LastGeneratedAt != "2026-12-18T12:00:00Z" {
		t.Fatalf("legacy stable state not migrated: %+v", stStable)
	}
	stBeta := loaded.GetChannelState(ChannelBeta)
	if stBeta.ETag != "" || stBeta.LastGeneratedAt != "" {
		t.Fatalf("beta state should be isolated and empty initially: %+v", stBeta)
	}
	loaded.SetChannelState(ChannelBeta, `"beta-etag"`, "2026-12-17T00:00:00Z")
	if loaded.GetChannelState(ChannelStable).LastGeneratedAt != "2026-12-18T12:00:00Z" {
		t.Fatal("updating beta state must not overwrite stable anti-rollback timestamp")
	}
}
