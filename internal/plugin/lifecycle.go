package plugin

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// UninstallCleanupPaths 读取清单 lifecycle.uninstallCleanup 中声明的相对路径。
// 字段缺失或为空时返回空切片；类型非法时返回错误。
func UninstallCleanupPaths(m Manifest) ([]string, error) {
	if m.Lifecycle == nil {
		return nil, nil
	}
	raw, ok := m.Lifecycle["uninstallCleanup"]
	if !ok || raw == nil {
		return nil, nil
	}
	switch v := raw.(type) {
	case []string:
		return append([]string(nil), v...), nil
	case []any:
		out := make([]string, 0, len(v))
		for i, item := range v {
			s, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("lifecycle.uninstallCleanup[%d] 必须是字符串", i)
			}
			out = append(out, s)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("lifecycle.uninstallCleanup 必须是字符串数组")
	}
}

// Uninstall 安全卸载插件：
// 1. 校验插件名合法；
// 2. 先校验 uninstallCleanup 中每条相对路径在插件目录与插件数据目录内都不越界；
// 3. 删除这些声明路径在两个目录内的对应内容；
// 4. 删除插件目录与对应数据目录。
//
// pluginsDir 是插件根目录（如 <data>/plugins 或仓库 plugins）；
// pluginDataBaseOrDir 既可传插件数据父目录（<data>/plugin-data），也可直接传
// 该插件的数据目录（<data>/plugin-data/<name>），函数会自动识别。
// 路径越界一律拒绝，且在拒绝时不删除任何内容。
func Uninstall(pluginsDir, pluginDataBaseOrDir string, m Manifest) error {
	if err := validatePluginName(m.Name); err != nil {
		return err
	}
	cleanPluginsDir, err := validatePluginsDir(pluginsDir)
	if err != nil {
		return err
	}
	if pluginDataBaseOrDir == "" {
		return fmt.Errorf("pluginDataDir 不能为空")
	}
	pluginsDir = cleanPluginsDir
	pluginDir := filepath.Join(pluginsDir, m.Name)
	dataDir := resolvePluginDataDir(pluginDataBaseOrDir, m.Name)

	cleanups, err := UninstallCleanupPaths(m)
	if err != nil {
		return err
	}
	// 先全部校验，任何越界直接拒绝且不删除。
	pluginTargets := make([]string, 0, len(cleanups))
	dataTargets := make([]string, 0, len(cleanups))
	for _, p := range cleanups {
		if p == "" {
			return fmt.Errorf("uninstallCleanup 含空路径")
		}
		if isAbsoluteLike(p) {
			return fmt.Errorf("uninstallCleanup 路径越界：%s", p)
		}
		pt, err := safeJoin(pluginDir, p)
		if err != nil {
			return fmt.Errorf("uninstallCleanup 路径越界：%s", p)
		}
		dt, err := safeJoin(dataDir, p)
		if err != nil {
			return fmt.Errorf("uninstallCleanup 路径越界：%s", p)
		}
		pluginTargets = append(pluginTargets, pt)
		dataTargets = append(dataTargets, dt)
	}

	pluginExists := dirExists(pluginDir)
	dataExists := dirExists(dataDir)
	if !pluginExists && !dataExists {
		// 两个目录都不存在时仍需保证声明路径合法（已在上一步完成），再报错。
		return fmt.Errorf("插件不存在：%s", m.Name)
	}

	// 删除声明的清理路径（仅限两目录内部）。
	for _, target := range pluginTargets {
		if err := removeIfExists(target); err != nil {
			return err
		}
	}
	for _, target := range dataTargets {
		if err := removeIfExists(target); err != nil {
			return err
		}
	}
	// 最后删除插件目录与数据目录本身。
	if pluginExists {
		if err := os.RemoveAll(pluginDir); err != nil {
			return fmt.Errorf("删除插件目录失败：%w", err)
		}
	}
	if dataExists {
		if err := os.RemoveAll(dataDir); err != nil {
			return fmt.Errorf("删除插件数据目录失败：%w", err)
		}
	}
	return nil
}

// isAbsoluteLike 跨平台拒绝绝对路径写法：filepath 与 slash 两种语义，
// 加上前导 / \ 与盘符冒号，避免 Windows 下 "/abs" 被当作相对路径。
func isAbsoluteLike(p string) bool {
	if filepath.IsAbs(p) || path.IsAbs(p) {
		return true
	}
	if strings.HasPrefix(p, "/") || strings.HasPrefix(p, `\`) {
		return true
	}
	if strings.Contains(p, ":") {
		return true
	}
	return false
}

func resolvePluginDataDir(baseOrDir, name string) string {
	clean := filepath.Clean(baseOrDir)
	if filepath.Base(clean) == name {
		return clean
	}
	return filepath.Join(clean, name)
}

func dirExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

func removeIfExists(path string) error {
	err := os.RemoveAll(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
