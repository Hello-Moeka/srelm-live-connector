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
