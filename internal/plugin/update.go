package plugin

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
)

// ReplaceZip 安全更新已安装插件：解压到临时目录，校验清单与大小限制，
// 备份旧目录后原子替换，失败时恢复旧目录。
// zip 仍只能包含单个插件根目录；不得包含路径穿越或符号链接。
// 目标插件必须已存在，否则返回错误（请先用 ImportZip 安装）。
func ReplaceZip(zipPath, pluginsDir string) (Manifest, error) {
	return replaceZip(zipPath, pluginsDir, "")
}

// ReplaceZipFor updates one specific installed plugin and rejects packages
// whose manifest name differs from expectedName.
func ReplaceZipFor(zipPath, pluginsDir, expectedName string) (Manifest, error) {
	return replaceZip(zipPath, pluginsDir, expectedName)
}

func replaceZip(zipPath, pluginsDir, expectedName string) (Manifest, error) {
	var zero Manifest
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return zero, err
	}
	defer zr.Close()

	if err := validateZipImport(zr.File); err != nil {
		return zero, err
	}
	root, err := zipPluginRoot(zr.File)
	if err != nil {
		return zero, err
	}
	cleanPluginsDir, err := validatePluginsDir(pluginsDir)
	if err != nil {
		return zero, err
	}
	if err := os.MkdirAll(cleanPluginsDir, 0755); err != nil {
		return zero, err
	}
	tempDir, err := os.MkdirTemp(cleanPluginsDir, ".plugin-replace-")
	if err != nil {
		return zero, err
	}
	defer os.RemoveAll(tempDir)

	// remaining 是实际解压字节的硬预算（头字段可伪造，以实际字节为准）。
	var remaining = maxPluginImportBytes
	for _, file := range zr.File {
		name, err := cleanZipName(file.Name)
		if err != nil {
			return zero, err
		}
		relative, ok := zipPathWithinRoot(name, root)
		if !ok {
			return zero, fmt.Errorf("zip 含插件根目录之外的文件：%s", file.Name)
		}
		if relative == "" {
			continue
		}
		if file.Mode()&os.ModeSymlink != 0 {
			return zero, fmt.Errorf("zip 不允许符号链接：%s", file.Name)
		}
		if !file.FileInfo().IsDir() && !file.FileInfo().Mode().IsRegular() {
			return zero, fmt.Errorf("zip 含非常规文件：%s", file.Name)
		}
		target, err := safeJoin(tempDir, filepath.FromSlash(relative))
		if err != nil {
			return zero, err
		}
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0755); err != nil {
				return zero, err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return zero, err
		}
		if err := extractZipFileLimited(file, target, &remaining); err != nil {
			return zero, err
		}
	}

	m, err := LoadManifest(filepath.Join(tempDir, "plugin.json"))
	if err != nil {
		return zero, err
	}
	if expectedName != "" && m.Name != expectedName {
		return zero, fmt.Errorf("更新包属于插件 %s，与当前插件 %s 不一致", m.Name, expectedName)
	}
	if err := swapPluginDir(cleanPluginsDir, m.Name, tempDir); err != nil {
		return zero, err
	}
	return LoadManifest(filepath.Join(cleanPluginsDir, m.Name, "plugin.json"))
}

// ReplaceDir 用文件夹内容安全更新已安装插件，流程与 ReplaceZip 一致：
// 先拷到临时目录并校验，再备份旧目录、原子替换，失败恢复。
func ReplaceDir(srcDir, pluginsDir string) (Manifest, error) {
	return replaceDir(srcDir, pluginsDir, "")
}

func ReplaceDirFor(srcDir, pluginsDir, expectedName string) (Manifest, error) {
	return replaceDir(srcDir, pluginsDir, expectedName)
}

func replaceDir(srcDir, pluginsDir, expectedName string) (Manifest, error) {
	var zero Manifest
	m, err := LoadManifest(filepath.Join(srcDir, "plugin.json"))
	if err != nil {
		return zero, err
	}
	if expectedName != "" && m.Name != expectedName {
		return zero, fmt.Errorf("更新目录属于插件 %s，与当前插件 %s 不一致", m.Name, expectedName)
	}
	cleanPluginsDir, err := validatePluginsDir(pluginsDir)
	if err != nil {
		return zero, err
	}
	if err := os.MkdirAll(cleanPluginsDir, 0755); err != nil {
		return zero, err
	}
	tempDir, err := os.MkdirTemp(cleanPluginsDir, ".plugin-replace-")
	if err != nil {
		return zero, err
	}
	defer os.RemoveAll(tempDir)

	// 先删掉 MkdirTemp 建的空目录，再把 src 拷进去，保持 copyDir 语义。
	if err := os.RemoveAll(tempDir); err != nil {
		return zero, err
	}
	if err := copyDir(srcDir, tempDir); err != nil {
		_ = os.RemoveAll(tempDir)
		return zero, err
	}
	staged, err := LoadManifest(filepath.Join(tempDir, "plugin.json"))
	if err != nil {
		_ = os.RemoveAll(tempDir)
		return zero, err
	}
	if staged.Name != m.Name {
		_ = os.RemoveAll(tempDir)
		return zero, fmt.Errorf("更新前后插件名不一致：%s != %s", staged.Name, m.Name)
	}
	if err := swapPluginDir(cleanPluginsDir, m.Name, tempDir); err != nil {
		return zero, err
	}
	return LoadManifest(filepath.Join(cleanPluginsDir, m.Name, "plugin.json"))
}

// swapPluginDir 把已校验的 tempDir 原子替换到 pluginsDir/<name>。
// 要求目标已存在；先把旧目录重命名到备份位置，再把 tempDir 就位，
// 成功后删除备份，失败时尽力恢复旧目录。
func swapPluginDir(pluginsDir, name, tempDir string) error {
	if err := validatePluginName(name); err != nil {
		return err
	}
	dest := filepath.Join(pluginsDir, name)
	st, err := os.Stat(dest)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("插件不存在：%s，请先导入", name)
		}
		return err
	}
	if !st.IsDir() {
		return fmt.Errorf("插件路径不是目录：%s", name)
	}
	backupHolder, err := os.MkdirTemp(pluginsDir, ".plugin-backup-")
	if err != nil {
		return err
	}
	// 复用该唯一路径作为备份目标。
	if err := os.RemoveAll(backupHolder); err != nil {
		return err
	}
	backupDir := backupHolder
	if err := os.Rename(dest, backupDir); err != nil {
		_ = os.RemoveAll(backupHolder)
		return err
	}
	if err := os.Rename(tempDir, dest); err != nil {
		_ = os.RemoveAll(tempDir)
		// 尽力恢复旧目录；恢复失败也返回原始替换错误并提示备份位置。
		if restoreErr := os.Rename(backupDir, dest); restoreErr != nil {
			return fmt.Errorf("替换失败且恢复旧目录失败（备份保留在 %s）：%w", backupDir, err)
		}
		return err
	}
	_ = os.RemoveAll(backupDir)
	return nil
}
