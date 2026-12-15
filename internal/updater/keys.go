package updater

import (
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
	"os"
	"strings"
)

// 以下配置项支持在构建时通过 -ldflags "-X lockchain-base/internal/updater.Default..." 注入，
// 默认对齐上海阿里云统一在线更新服务 (/v1/*)。
var (
	DefaultBaseURL         = "https://update.srelm.cn"
	DefaultAppID           = "srelm"
	DefaultChannel         = "stable"
	DefaultKeyID           = ""
	DefaultPublicKeyBase64 = ""
)

// DefaultTrustedPublicKeys 预留 srelm-release keygen 输出的 Ed25519 公钥映射。
// key 为 keyId（例如 "srelm-ed25519-2026-01"），value 为标准 Base64 公钥。
var DefaultTrustedPublicKeys = map[string]string{
	"srelm-ed25519-2026-01": "aNpZCM64sSk0vnXNBby9Z7O3qb2XTP5BCByBx4FtSIE=",
}

// ResolveBaseURL 返回更新服务根地址，优先读取环境变量 SRELM_UPDATE_BASE_URL。
func ResolveBaseURL() string {
	if v := strings.TrimSpace(os.Getenv("SRELM_UPDATE_BASE_URL")); v != "" {
		return strings.TrimRight(v, "/")
	}
	return strings.TrimRight(strings.TrimSpace(DefaultBaseURL), "/")
}

// ResolveChannel 返回更新频道，优先读取环境变量 SRELM_UPDATE_CHANNEL。
func ResolveChannel() string {
	if v := strings.TrimSpace(os.Getenv("SRELM_UPDATE_CHANNEL")); v != "" {
		return v
	}
	if v := strings.TrimSpace(DefaultChannel); v != "" {
		return v
	}
	return "stable"
}

// LoadTrustedPublicKeys 汇总内置公钥与环境变量调试公钥；Fail-Closed，无有效公钥时报错。
func LoadTrustedPublicKeys() (map[string]ed25519.PublicKey, error) {
	rawKeys := make(map[string]string, len(DefaultTrustedPublicKeys)+2)
	for k, v := range DefaultTrustedPublicKeys {
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if k != "" && v != "" {
			rawKeys[k] = v
		}
	}
	if k, v := strings.TrimSpace(DefaultKeyID), strings.TrimSpace(DefaultPublicKeyBase64); k != "" && v != "" {
		rawKeys[k] = v
	}
	if k, v := strings.TrimSpace(os.Getenv("SRELM_UPDATE_KEY_ID")), strings.TrimSpace(os.Getenv("SRELM_UPDATE_PUBKEY_B64")); k != "" && v != "" {
		rawKeys[k] = v
	}

	if len(rawKeys) == 0 {
		return nil, fmt.Errorf("未配置内置 Ed25519 更新验签公钥，请在 internal/updater/keys.go 或构建参数中填入 srelm-release keygen 生成的公钥")
	}

	out := make(map[string]ed25519.PublicKey, len(rawKeys))
	for keyID, b64 := range rawKeys {
		pubBytes, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			return nil, fmt.Errorf("公钥 %q Base64 解码失败: %w", keyID, err)
		}
		if len(pubBytes) != ed25519.PublicKeySize {
			return nil, fmt.Errorf("公钥 %q 长度无效 (%d 字节)", keyID, len(pubBytes))
		}
		out[keyID] = ed25519.PublicKey(pubBytes)
	}
	return out, nil
}
