//go:build dev

package updater

import (
	"os"
	"strings"
)

func resolveEnvBaseURL() string {
	return strings.TrimRight(strings.TrimSpace(os.Getenv("SRELM_UPDATE_BASE_URL")), "/")
}

func resolveEnvChannel() string {
	return strings.TrimSpace(os.Getenv("SRELM_UPDATE_CHANNEL"))
}

func appendEnvPublicKeys(rawKeys map[string]string) {
	if k, v := strings.TrimSpace(os.Getenv("SRELM_UPDATE_KEY_ID")), strings.TrimSpace(os.Getenv("SRELM_UPDATE_PUBKEY_B64")); k != "" && v != "" {
		rawKeys[k] = v
	}
}
