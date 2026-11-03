package plugin

import (
	"strings"
	"testing"
)

func envSet(env []string) map[string]string {
	out := make(map[string]string, len(env))
	for _, kv := range env {
		parts := strings.SplitN(kv, "=", 2)
		if len(parts) != 2 {
			continue
		}
		out[strings.ToUpper(parts[0])] = parts[1]
	}
	return out
}

func assertEnvHas(t *testing.T, env []string, key, value string) {
	t.Helper()
	set := envSet(env)
	got, ok := set[strings.ToUpper(key)]
	if !ok {
		t.Fatalf("过滤后缺少变量 %s，实际=%q", key, env)
	}
	if got != value {
		t.Fatalf("变量 %s = %q，期望 %q", key, got, value)
	}
}

func assertEnvDropped(t *testing.T, env []string, key string) {
	t.Helper()
	if _, ok := envSet(env)[strings.ToUpper(key)]; ok {
		t.Fatalf("变量 %s 应被过滤，实际=%q", key, env)
	}
}

func TestFilterPluginEnvKeepsAllowlist(t *testing.T) {
	got := FilterPluginEnv([]string{
		`PATH=C:\Windows\System32`,
		`SystemRoot=C:\Windows`,
		`WINDIR=C:\Windows`,
		`TEMP=C:\Temp`,
		`TMP=C:\Temp`,
		`USERPROFILE=C:\Users\Moeka`,
		`LOCALAPPDATA=C:\Users\Moeka\AppData\Local`,
		`APPDATA=C:\Users\Moeka\AppData\Roaming`,
		`HOMEDRIVE=C:`,
		`HOMEPATH=\Users\Moeka`,
		`COMSPEC=C:\Windows\System32\cmd.exe`,
		`PROGRAMDATA=C:\ProgramData`,
		`ProgramFiles=C:\Program Files`,
		`HOME=/root`,
		`TZ=Asia/Shanghai`,
	})
	assertEnvHas(t, got, "PATH", `C:\Windows\System32`)
	assertEnvHas(t, got, "SystemRoot", `C:\Windows`)
	assertEnvHas(t, got, "WINDIR", `C:\Windows`)
	assertEnvHas(t, got, "TEMP", `C:\Temp`)
	assertEnvHas(t, got, "USERPROFILE", `C:\Users\Moeka`)
	assertEnvHas(t, got, "LOCALAPPDATA", `C:\Users\Moeka\AppData\Local`)
	assertEnvHas(t, got, "APPDATA", `C:\Users\Moeka\AppData\Roaming`)
	assertEnvHas(t, got, "COMSPEC", `C:\Windows\System32\cmd.exe`)
	assertEnvHas(t, got, "PROGRAMDATA", `C:\ProgramData`)
	assertEnvHas(t, got, "ProgramFiles", `C:\Program Files`)
	assertEnvHas(t, got, "HOME", "/root")
	assertEnvHas(t, got, "TZ", "Asia/Shanghai")
}

func TestFilterPluginEnvDropsSecrets(t *testing.T) {
	got := FilterPluginEnv([]string{
		"PATH=/usr/bin",
		"BILI_SESSDATA=secret-cookie",
		"BILI_ROOM_ID=123456",
		"bili_csrf=csrf-token",
		"SRELM_API_KEY=key",
		"srelm_endpoint=https://example.invalid",
		"MY_API_TOKEN=token-value",
		"GITHUB_SECRET=shh",
		"DB_PASSWORD=hunter2",
		"SESSION_COOKIE=abc",
		"CookieJar=xyz",
		"UNRELATED_VAR=drop-me",
		"GOPATH=/home/user/go",
		"NOEQUALS",
		"=empty-key",
	})
	assertEnvHas(t, got, "PATH", "/usr/bin")
	assertEnvHas(t, got, "GOPATH", "/home/user/go")
	for _, key := range []string{
		"BILI_SESSDATA", "BILI_ROOM_ID", "bili_csrf",
		"SRELM_API_KEY", "srelm_endpoint",
		"MY_API_TOKEN", "GITHUB_SECRET", "DB_PASSWORD",
		"SESSION_COOKIE", "CookieJar", "UNRELATED_VAR",
	} {
		assertEnvDropped(t, got, key)
	}
}

func TestFilterPluginEnvPreservesEqualsInValue(t *testing.T) {
	got := FilterPluginEnv([]string{`PATH=C:\a=b;C:\c`})
	assertEnvHas(t, got, "PATH", `C:\a=b;C:\c`)
}

func TestBuildPluginEnvExtraRespectsDenyList(t *testing.T) {
	got := buildPluginEnv(
		[]string{
			"PATH=/usr/bin",
			"BILI_SESSDATA=leaked",
			"MY_TOKEN=leaked",
		},
		map[string]string{
			"CUSTOM_FLAG":    "1",
			"BILI_SESSDATA":  "injected",
			"INJECTED_TOKEN": "injected",
			"PATH":           "/override/bin",
		},
	)
	// 显式追加的合法变量生效，同名覆盖以后者为准。
	assertEnvHas(t, got, "CUSTOM_FLAG", "1")
	assertEnvHas(t, got, "PATH", "/override/bin")
	// 秘密类变量无论继承还是显式追加都被排除。
	assertEnvDropped(t, got, "BILI_SESSDATA")
	assertEnvDropped(t, got, "MY_TOKEN")
	assertEnvDropped(t, got, "INJECTED_TOKEN")
}

func TestBuildPluginEnvKeepsDataDirExemption(t *testing.T) {
	got := buildPluginEnv(
		[]string{"PATH=/usr/bin"},
		map[string]string{
			"SRELM_PLUGIN_DATA_DIR": `C:\data\plugin-data\demo`,
			"SRELM_API_KEY":         "must-drop",
			"srelm_endpoint":        "must-drop",
		},
	)
	// 底座显式授予的插件数据目录不是秘密，允许透传。
	assertEnvHas(t, got, "SRELM_PLUGIN_DATA_DIR", `C:\data\plugin-data\demo`)
	assertEnvDropped(t, got, "SRELM_API_KEY")
	assertEnvDropped(t, got, "srelm_endpoint")
}

func TestBuildPluginEnvDeniesSecretsCaseInsensitively(t *testing.T) {
	got := buildPluginEnv(
		[]string{"PATH=/usr/bin"},
		map[string]string{
			"bili_sessdata": "lowercase-leak",
			"My_Token":      "mixed-case-leak",
		},
	)
	assertEnvDropped(t, got, "bili_sessdata")
	assertEnvDropped(t, got, "BILI_SESSDATA")
	assertEnvDropped(t, got, "My_Token")
	assertEnvDropped(t, got, "MY_TOKEN")
}
