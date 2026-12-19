package updater

import (
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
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

// ResolveBaseURL 返回更新服务根地址；生产构建仅信任内置 https:// 地址，
// 环境变量覆盖仅在 -tags dev 调试构建下生效。
func ResolveBaseURL() string {
	if v := resolveEnvBaseURL(); v != "" {
		return v
	}
	base := strings.TrimRight(strings.TrimSpace(DefaultBaseURL), "/")
	if !strings.HasPrefix(strings.ToLower(base), "https://") {
		return "https://update.srelm.cn"
	}
	return base
}

// ResolveChannel 返回更新频道；生产构建忽略环境变量覆盖（仅 -tags dev 允许覆盖），并强制校验白名单。
func ResolveChannel() string {
	if v := resolveEnvChannel(); v != "" {
		if ch, err := NormalizeChannel(v); err == nil {
			return ch
		}
	}
	if ch, err := NormalizeChannel(DefaultChannel); err == nil {
		return ch
	}
	return ChannelStable
}

// LoadTrustedPublicKeys 汇总内置公钥（及 dev 构建下的调试公钥）；Fail-Closed，无有效公钥时报错。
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
	appendEnvPublicKeys(rawKeys)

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
