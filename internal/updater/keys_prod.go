//go:build !dev

package updater

// 生产构建忽略环境变量注入的更新源地址和验签公钥，防止同用户低权限进程
// 通过用户级环境变量劫持更新渠道或注入伪造 Ed25519 根公钥。
func resolveEnvBaseURL() string {
	return ""
}

func resolveEnvChannel() string {
	return ""
}

func appendEnvPublicKeys(_ map[string]string) {}
