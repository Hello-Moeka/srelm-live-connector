//go:build !dev

package updater

import "testing"

func TestProdBuildIgnoresEnvOverrides(t *testing.T) {
	t.Setenv("SRELM_UPDATE_BASE_URL", "https://evil.example")
	t.Setenv("SRELM_UPDATE_CHANNEL", "beta")
	t.Setenv("SRELM_UPDATE_KEY_ID", "evil-key")
	t.Setenv("SRELM_UPDATE_PUBKEY_B64", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")

	if got := ResolveBaseURL(); got != DefaultBaseURL {
		t.Fatalf("ResolveBaseURL() = %q, want %q", got, DefaultBaseURL)
	}
	if got := ResolveChannel(); got != DefaultChannel {
		t.Fatalf("ResolveChannel() = %q, want %q", got, DefaultChannel)
	}
	keys, err := LoadTrustedPublicKeys()
	if err != nil {
		t.Fatalf("LoadTrustedPublicKeys() failed: %v", err)
	}
	if _, poisoned := keys["evil-key"]; poisoned {
		t.Fatal("production build accepted SRELM_UPDATE_KEY_ID env override")
	}
}
