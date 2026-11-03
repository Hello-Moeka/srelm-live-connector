package appdirs

import (
	"os"
	"path/filepath"
	"strings"
)

// Dirs 表示解析后的便携数据根目录。
type Dirs struct {
	Root string
}

// New 使用显式 root 构造 Dirs，便于测试覆盖。
func New(root string) Dirs {
	return Dirs{Root: filepath.Clean(root)}
}

// Default 解析便携数据目录：程序所在目录。
func Default() Dirs {
	return Dirs{Root: portableRoot()}
}

func portableRoot() string {
	if exe, err := os.Executable(); err == nil && strings.TrimSpace(exe) != "" {
		if dir, err := filepath.Abs(filepath.Dir(exe)); err == nil {
			return filepath.Clean(dir)
		}
	}
	if cwd, err := os.Getwd(); err == nil && strings.TrimSpace(cwd) != "" {
		return filepath.Clean(cwd)
	}
	return "."
}

// DataDir 返回便携数据根目录。
func (d Dirs) DataDir() string {
	return d.Root
}

// ConfigPath 返回 config.json 的完整路径。
func (d Dirs) ConfigPath() string {
	return filepath.Join(d.Root, "config.json")
}

// SessionPath 返回 session.dat 的完整路径，与 Windows DPAPI 会话存储一致。
func (d Dirs) SessionPath() string {
	return filepath.Join(d.Root, "session.dat")
}

// LogsDir 返回日志目录。
func (d Dirs) LogsDir() string {
	return filepath.Join(d.Root, "logs")
}

// PluginDataDir 返回指定插件的数据目录（Root/plugin-data/<name>）。
// name 应为合法插件目录名；本函数只做拼接，越界校验由调用方负责。
func (d Dirs) PluginDataDir(name string) string {
	return filepath.Join(d.Root, "plugin-data", name)
}

// PluginDataBaseDir 返回全部插件数据目录的父目录（Root/plugin-data）。
func (d Dirs) PluginDataBaseDir() string {
	return filepath.Join(d.Root, "plugin-data")
}

// Ensure 创建数据根目录、日志目录与插件数据父目录。
func (d Dirs) Ensure() error {
	for _, dir := range []string{d.Root, d.LogsDir(), d.PluginDataBaseDir()} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
	}
	return nil
}
