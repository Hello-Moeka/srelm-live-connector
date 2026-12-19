package plugin

import (
	"net/url"
	"os"
	"sort"
	"strings"
)

// allowedPluginEnv 是插件进程可继承的环境变量 allowlist（大小写不敏感）。
// 只保留定位系统目录、解析可执行文件与读写临时文件所需的变量，
// 不再把底座的完整环境（含 Cookie、token 等秘密）传给插件。
var allowedPluginEnv = map[string]bool{
	// 可执行文件解析。
	"PATH": true, "PATHEXT": true,
	// Windows 系统目录与解释器定位。
	"SYSTEMROOT": true, "WINDIR": true, "SYSTEMDRIVE": true,
	"OS": true, "COMSPEC": true,
	// 用户与临时目录。
	"TEMP": true, "TMP": true, "TMPDIR": true,
	"USERPROFILE": true, "HOMEDRIVE": true, "HOMEPATH": true, "HOME": true,
	"LOCALAPPDATA": true, "APPDATA": true, "PROGRAMDATA": true,
	// 程序安装目录（插件运行时定位解释器与依赖）。
	"PROGRAMFILES": true, "PROGRAMFILES(X86)": true, "PROGRAMW6432": true,
	"COMMONPROGRAMFILES": true, "COMMONPROGRAMFILES(X86)": true,
	// 非秘密的主机标识（无凭据）。
	"USERNAME": true, "COMPUTERNAME": true,
	"NUMBER_OF_PROCESSORS": true, "PROCESSOR_ARCHITECTURE": true,
	// 区域与时区（无秘密）。
	"LANG": true, "LC_ALL": true, "LC_CTYPE": true, "TZ": true,
	// Go 工具链路径类变量（无秘密；缺失会导致 go run 类插件回退默认缓存目录）。
	"GOCACHE": true, "GOMODCACHE": true, "GOPATH": true, "GOROOT": true,
	"GOENV": true, "GOPROXY": true, "GOSUMDB": true, "GOFLAGS": true,
	"GOTOOLCHAIN": true,
}

// deniedPluginEnvPrefixes 是显式排除的变量名前缀（大小写不敏感），
// 即使命中 allowlist 也会被剔除。
var deniedPluginEnvPrefixes = []string{"BILI_", "SRELM_"}

// deniedPluginEnvSubstrings 是变量名中一旦出现即排除的子串（大小写不敏感）。
var deniedPluginEnvSubstrings = []string{"TOKEN", "SECRET", "PASSWORD", "COOKIE"}

// isDeniedEnvKey 判断变量名是否属于必须排除的秘密类变量。
func isDeniedEnvKey(key string) bool {
	upper := strings.ToUpper(key)
	if upper == "BILI_SESSDATA" {
		return true
	}
	// 插件数据目录是底座显式授予的非秘密运行时路径。
	if upper == "SRELM_PLUGIN_DATA_DIR" {
		return false
	}
	for _, prefix := range deniedPluginEnvPrefixes {
		if strings.HasPrefix(upper, prefix) {
			return true
		}
	}
	for _, sub := range deniedPluginEnvSubstrings {
		if strings.Contains(upper, sub) {
			return true
		}
	}
	return false
}

// sanitizeGoProxy 剥离 GOPROXY URL 中可能内嵌的 Basic Auth 凭据，防止私有代理密码泄露给子进程。
func sanitizeGoProxy(raw string) string {
	var out strings.Builder
	start := 0
	for i := 0; i <= len(raw); i++ {
		if i == len(raw) || raw[i] == ',' || raw[i] == '|' {
			token := strings.TrimSpace(raw[start:i])
			if u, err := url.Parse(token); err != nil {
				// Fail closed if URL contains unparseable characters (e.g. raw credentials).
				if strings.Contains(token, "@") {
					token = ""
				}
			} else if u.User != nil {
				u.User = nil
				token = u.String()
			}
			out.WriteString(token)
			if i < len(raw) {
				out.WriteByte(raw[i])
			}
			start = i + 1
		}
	}
	return out.String()
}

// FilterPluginEnv 按 allowlist 过滤 "KEY=value" 形式的环境变量，
// 并显式剔除 BILI_*、SRELM_* 与 token/secret/password/cookie 类变量。
// 同名变量（大小写不敏感）以后出现的为准；返回值按变量名排序，保证稳定可测。
func FilterPluginEnv(env []string) []string {
	merged := make(map[string]string)
	for _, kv := range env {
		idx := strings.Index(kv, "=")
		if idx <= 0 {
			continue
		}
		key := kv[:idx]
		upper := strings.ToUpper(key)
		if !allowedPluginEnv[upper] {
			continue
		}
		if isDeniedEnvKey(key) {
			continue
		}
		if upper == "GOPROXY" {
			kv = key + "=" + sanitizeGoProxy(kv[idx+1:])
		}
		merged[upper] = kv
	}
	out := make([]string, 0, len(merged))
	for _, kv := range merged {
		out = append(out, kv)
	}
	sort.Strings(out)
	return out
}

// buildPluginEnv 构造插件子进程的环境变量：先按 allowlist 过滤继承环境，
// 再叠加调用方显式指定的 ExtraEnv。ExtraEnv 不受 allowlist 限制
// （视为有意的最小授权），但仍受秘密类 deny 规则约束。
// base 为 nil 时取 os.Environ。
func buildPluginEnv(base []string, extra map[string]string) []string {
	if base == nil {
		base = os.Environ()
	}
	merged := make(map[string]string)
	for _, kv := range base {
		idx := strings.Index(kv, "=")
		if idx <= 0 {
			continue
		}
		key := kv[:idx]
		upper := strings.ToUpper(key)
		if !allowedPluginEnv[upper] {
			continue
		}
		if isDeniedEnvKey(key) {
			continue
		}
		if upper == "GOPROXY" {
			kv = key + "=" + sanitizeGoProxy(kv[idx+1:])
		}
		merged[upper] = kv
	}
	for key, value := range extra {
		if key == "" || strings.Contains(key, "=") || strings.Contains(key, "\x00") {
			continue
		}
		if isDeniedEnvKey(key) {
			continue
		}
		upper := strings.ToUpper(key)
		if upper == "GOPROXY" {
			value = sanitizeGoProxy(value)
		}
		merged[upper] = key + "=" + value
	}
	out := make([]string, 0, len(merged))
	for _, kv := range merged {
		out = append(out, kv)
	}
	sort.Strings(out)
	return out
}
