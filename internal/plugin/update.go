package plugin

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"lockchain-base/internal/fsutil"
)

var activeStagedDirs sync.Map

func registerActiveStagedDir(dir string) {
	if clean := filepath.Clean(strings.TrimSpace(dir)); clean != "" && clean != "." {
		activeStagedDirs.Store(strings.ToLower(clean), struct{}{})
	}
}

func unregisterActiveStagedDir(dir string) {
	if clean := filepath.Clean(strings.TrimSpace(dir)); clean != "" && clean != "." {
		activeStagedDirs.Delete(strings.ToLower(clean))
	}
}

func isActiveStagedDir(dir string) bool {
	clean := filepath.Clean(strings.TrimSpace(dir))
	_, ok := activeStagedDirs.Load(strings.ToLower(clean))
	return ok
}

// StagedPlugin 表示已完成解压、路径安全校验与清单校验的待热替换插件目录。
type StagedPlugin struct {
	Dir        string
	PluginsDir string
	Manifest   Manifest
}

// Cleanup 删除未提交的暂存插件目录。
func (s *StagedPlugin) Cleanup() {
	if s != nil && strings.TrimSpace(s.Dir) != "" {
		unregisterActiveStagedDir(s.Dir)
		_ = os.RemoveAll(s.Dir)
	}
}

// StageZipFor 在不中断旧插件运行的前提下，把更新 ZIP 预解压并校验到 pluginsDir/.plugin-replace-*。
func StageZipFor(zipPath, pluginsDir, expectedName string) (StagedPlugin, error) {
	var zero StagedPlugin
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
	registerActiveStagedDir(tempDir)
	cleanupOnErr := true
	defer func() {
		if cleanupOnErr {
			unregisterActiveStagedDir(tempDir)
			_ = os.RemoveAll(tempDir)
		}
	}()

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
		if isForbiddenPluginPackagePath(relative) {
			return zero, fmt.Errorf("更新包严禁夹带运行时或敏感文件：%s", file.Name)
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
	if _, _, err := validateEntryPaths(m); err != nil {
		return zero, err
	}
	if err := ValidateMinBaseVersion(m, BaseVersion); err != nil {
		return zero, err
	}
	if _, err := LoadOnboarding(tempDir); err != nil {
		return zero, err
	}
	cleanupOnErr = false
	return StagedPlugin{
		Dir:        tempDir,
		PluginsDir: cleanPluginsDir,
		Manifest:   m,
	}, nil
}

// CommitStagedPlugin 把预暂存插件目录原子交换到目标安装位置。
func CommitStagedPlugin(pluginsDir string, staged StagedPlugin) (Manifest, error) {
	if strings.TrimSpace(staged.Dir) == "" {
		return Manifest{}, fmt.Errorf("预暂存插件目录为空")
	}
	defer unregisterActiveStagedDir(staged.Dir)
	cleanPluginsDir, err := validatePluginsDir(pluginsDir)
	if err != nil {
		staged.Cleanup()
		return Manifest{}, err
	}
	installed, err := swapPluginDir(cleanPluginsDir, staged.Manifest.Name, staged.Dir)
	if err != nil {
		staged.Cleanup()
		return Manifest{}, err
	}
	return installed, nil
}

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
	staged, err := StageZipFor(zipPath, pluginsDir, expectedName)
	if err != nil {
		return Manifest{}, err
	}
	return CommitStagedPlugin(pluginsDir, staged)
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
	if isReparse, err := fsutil.IsReparseOrSymlink(srcDir); err != nil {
		return zero, err
	} else if isReparse {
		return zero, fmt.Errorf("更新源目录不允许符号链接或目录联接点：%s", srcDir)
	}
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
	registerActiveStagedDir(tempDir)
	defer func() {
		unregisterActiveStagedDir(tempDir)
		_ = os.RemoveAll(tempDir)
	}()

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
	if _, _, err := validateEntryPaths(staged); err != nil {
		_ = os.RemoveAll(tempDir)
		return zero, err
	}
	if err := ValidateMinBaseVersion(staged, BaseVersion); err != nil {
		_ = os.RemoveAll(tempDir)
		return zero, err
	}
	if _, err := LoadOnboarding(tempDir); err != nil {
		_ = os.RemoveAll(tempDir)
		return zero, err
	}
	installed, err := swapPluginDir(cleanPluginsDir, m.Name, tempDir)
	if err != nil {
		return zero, err
	}
	return installed, nil
}

// swapPluginDir 把已校验的 tempDir 原子替换到 pluginsDir/<name>。
// 要求目标已存在；先把旧目录重命名到备份位置，再把 tempDir 就位，
// 最终清单回读成功后才删除备份，失败时恢复旧目录。
func swapPluginDir(pluginsDir, name, tempDir string) (Manifest, error) {
	return swapPluginDirWithLoader(pluginsDir, name, tempDir, LoadManifest)
}

func swapPluginDirWithLoader(
	pluginsDir, name, tempDir string,
	loadManifest func(string) (Manifest, error),
) (Manifest, error) {
	var zero Manifest
	if err := validatePluginName(name); err != nil {
		return zero, err
	}
	dest := filepath.Join(pluginsDir, name)
	if isReparse, rerr := fsutil.IsReparseOrSymlink(dest); rerr != nil && !os.IsNotExist(rerr) {
		return zero, fmt.Errorf("检查插件目录属性失败 %s：%w", name, rerr)
	} else if rerr == nil && isReparse {
		return zero, fmt.Errorf("插件目录不允许符号链接或目录联接点：%s", name)
	}
	st, err := os.Stat(dest)
	if err != nil {
		if os.IsNotExist(err) {
			return zero, fmt.Errorf("插件不存在：%s，请先导入", name)
		}
		return zero, err
	}
	if !st.IsDir() {
		return zero, fmt.Errorf("插件路径不是目录：%s", name)
	}
	backupHolder, err := os.MkdirTemp(pluginsDir, ".plugin-backup-")
	if err != nil {
		return zero, err
	}
	// 复用该唯一路径作为备份目标。
	if err := os.RemoveAll(backupHolder); err != nil {
		return zero, err
	}
	backupDir := backupHolder
	registerActiveStagedDir(backupDir)
	defer unregisterActiveStagedDir(backupDir)
	if err := renamePluginDirWithRetry(dest, backupDir); err != nil {
		_ = os.RemoveAll(backupHolder)
		return zero, err
	}
	if err := renamePluginDirWithRetry(tempDir, dest); err != nil {
		return zero, rollbackPluginSwap(dest, tempDir, backupDir, err)
	}
	installed, err := loadManifest(filepath.Join(dest, "plugin.json"))
	if err != nil {
		return zero, rollbackPluginSwap(dest, tempDir, backupDir, fmt.Errorf("新插件目录回读失败：%w", err))
	}
	if installed.Name != name {
		return zero, rollbackPluginSwap(
			dest,
			tempDir,
			backupDir,
			fmt.Errorf("新插件目录清单名称为 %s，预期为 %s", installed.Name, name),
		)
	}
	_ = os.RemoveAll(backupDir)
	return installed, nil
}

func renamePluginDirWithRetry(src, dst string) error {
	var err error
	for i := 0; i < 10; i++ {
		err = os.Rename(src, dst)
		if err == nil {
			return nil
		}
		if os.IsNotExist(err) {
			return err
		}
		time.Sleep(150 * time.Millisecond)
	}
	return err
}

func rollbackPluginSwap(dest, tempDir, backupDir string, primaryErr error) error {
	_ = os.RemoveAll(dest)
	_ = os.RemoveAll(tempDir)
	if restoreErr := os.Rename(backupDir, dest); restoreErr != nil {
		return fmt.Errorf("替换失败且恢复旧目录失败（备份保留在 %s）：%w", backupDir, primaryErr)
	}
	return primaryErr
}

// recoverPluginTransactions repairs interrupted updates before discovery.
// A valid destination wins; otherwise the retained backup is restored.
func recoverPluginTransactions(pluginsDir string) []error {
	cleanPluginsDir, err := validatePluginsDir(pluginsDir)
	if err != nil {
		return []error{fmt.Errorf("检查插件更新事务失败：%w", err)}
	}
	pluginsDir = cleanPluginsDir
	entries, err := os.ReadDir(pluginsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return []error{fmt.Errorf("检查插件更新事务失败：%w", err)}
	}

	var errs []error
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if !strings.HasPrefix(entry.Name(), ".plugin-replace-") && !strings.HasPrefix(entry.Name(), ".plugin-import-") {
			continue
		}
		tmpPath := filepath.Join(pluginsDir, entry.Name())
		if isActiveStagedDir(tmpPath) {
			continue
		}
		if isReparse, rerr := fsutil.IsReparseOrSymlink(tmpPath); rerr != nil && !os.IsNotExist(rerr) {
			errs = append(errs, fmt.Errorf("检查临时目录属性失败 %s：%w", entry.Name(), rerr))
			continue
		} else if rerr == nil && isReparse {
			errs = append(errs, fmt.Errorf("拒绝清理符号链接或目录联接点临时目录 %s", entry.Name()))
			continue
		}
		if err := os.RemoveAll(tmpPath); err != nil {
			errs = append(errs, fmt.Errorf("清理中断的插件临时目录 %s：%w", entry.Name(), err))
		}
	}

	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), ".plugin-backup-") {
			continue
		}
		backupDir := filepath.Join(pluginsDir, entry.Name())
		if isActiveStagedDir(backupDir) {
			continue
		}
		if isReparse, rerr := fsutil.IsReparseOrSymlink(backupDir); rerr != nil && !os.IsNotExist(rerr) {
			errs = append(errs, fmt.Errorf("检查备份目录属性失败 %s：%w", entry.Name(), rerr))
			continue
		} else if rerr == nil && isReparse {
			errs = append(errs, fmt.Errorf("备份目录为符号链接或目录联接点，已跳过：%s", entry.Name()))
			continue
		}
		backupManifest, err := LoadManifest(filepath.Join(backupDir, "plugin.json"))
		if err != nil {
			entries, readErr := os.ReadDir(backupDir)
			if readErr == nil && len(entries) == 0 {
				if removeErr := os.RemoveAll(backupDir); removeErr != nil {
					errs = append(errs, fmt.Errorf("清理空插件备份目录 %s：%w", entry.Name(), removeErr))
				}
				continue
			}
			errs = append(errs, fmt.Errorf("备份目录 %s 无法读取清单，已保留：%w", entry.Name(), err))
			continue
		}
		dest := filepath.Join(pluginsDir, backupManifest.Name)
		if isReparse, rerr := fsutil.IsReparseOrSymlink(dest); rerr != nil && !os.IsNotExist(rerr) {
			errs = append(errs, fmt.Errorf("检查目标插件目录属性失败 %s：%w", backupManifest.Name, rerr))
			continue
		} else if rerr == nil && isReparse {
			errs = append(errs, fmt.Errorf("恢复插件 %s 时检测到符号链接或目录联接点，已拒绝覆盖：%s", backupManifest.Name, dest))
			continue
		}
		if _, statErr := os.Stat(dest); statErr == nil {
			current, loadErr := LoadManifest(filepath.Join(dest, "plugin.json"))
			if loadErr == nil && current.Name == backupManifest.Name {
				if removeErr := os.RemoveAll(backupDir); removeErr != nil {
					errs = append(errs, fmt.Errorf("清理已完成的插件更新备份 %s：%w", entry.Name(), removeErr))
				}
				continue
			}
			if removeErr := os.RemoveAll(dest); removeErr != nil {
				errs = append(errs, fmt.Errorf("恢复插件 %s 前清理无效目录失败：%w", backupManifest.Name, removeErr))
				continue
			}
		} else if !os.IsNotExist(statErr) {
			errs = append(errs, fmt.Errorf("检查插件 %s 目标目录失败：%w", backupManifest.Name, statErr))
			continue
		}
		if err := os.Rename(backupDir, dest); err != nil {
			errs = append(errs, fmt.Errorf("恢复插件 %s 的旧目录失败（备份保留在 %s）：%w", backupManifest.Name, backupDir, err))
		}
	}
	return errs
}
