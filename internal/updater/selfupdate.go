package updater

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"lockchain-base/internal/fsutil"
)

const (
	maxBaseExtractFiles = 2048
	maxBaseExtractBytes = int64(256 << 20)
	updateCacheTTL      = 24 * time.Hour
)

// StagedBaseUpdate 表示已完成安全解压与校验的待应用底座目录。
type StagedBaseUpdate struct {
	Dir     string `json:"dir"`
	ExePath string `json:"exePath"`
	Version string `json:"version"`
}

// Cleanup 删除暂存目录。
func (s *StagedBaseUpdate) Cleanup() {
	if s != nil && strings.TrimSpace(s.Dir) != "" {
		_ = os.RemoveAll(s.Dir)
	}
}

// CheckDirWritable 探测底座所在目录是否允许当前用户写入（便携版及 lowest 权限安装版均应可写）。
func CheckDirWritable(appDir string) error {
	clean := filepath.Clean(appDir)
	if clean == "" || clean == "." {
		return fmt.Errorf("无效的应用目录")
	}
	probe, err := os.CreateTemp(clean, ".update-write-test-*")
	if err != nil {
		return fmt.Errorf("程序所在目录不可写（%w），请使用新版安装程序覆盖升级", err)
	}
	name := probe.Name()
	_ = probe.Close()
	_ = os.Remove(name)
	return nil
}

// StageBaseZip 将 base.zip 安全解压到 <appDir>/.base-update-staging-*，
// 自动剥离顶层单目录，并严格跳过所有用户配置、会话、插件及数据目录。
func StageBaseZip(zipPath, appDir, exeName, version string) (StagedBaseUpdate, error) {
	var zero StagedBaseUpdate
	if strings.TrimSpace(exeName) == "" {
		return zero, fmt.Errorf("exeName 不能为空")
	}
	cleanAppDir, err := filepath.Abs(filepath.Clean(appDir))
	if err != nil {
		return zero, err
	}

	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return zero, fmt.Errorf("打开底座更新包失败: %w", err)
	}
	defer zr.Close()

	if len(zr.File) > maxBaseExtractFiles {
		return zero, fmt.Errorf("更新包文件数量超过上限 %d", maxBaseExtractFiles)
	}

	topRoot := detectSingleRootPrefix(zr.File, exeName)

	stagedDir, err := os.MkdirTemp(cleanAppDir, ".base-update-staging-")
	if err != nil {
		return zero, fmt.Errorf("创建暂存目录失败: %w", err)
	}
	cleanupOnErr := true
	defer func() {
		if cleanupOnErr {
			_ = os.RemoveAll(stagedDir)
		}
	}()

	remaining := maxBaseExtractBytes
	for _, file := range zr.File {
		cleaned, err := cleanArchivePath(file.Name)
		if err != nil {
			return zero, err
		}
		if cleaned == "" {
			continue
		}
		if file.Mode()&os.ModeSymlink != 0 {
			return zero, fmt.Errorf("更新包不允许符号链接: %s", file.Name)
		}
		if !file.FileInfo().IsDir() && !file.FileInfo().Mode().IsRegular() {
			return zero, fmt.Errorf("更新包含非常规文件: %s", file.Name)
		}

		rel := cleaned
		if topRoot != "" {
			if cleaned == topRoot {
				continue
			}
			prefix := topRoot + "/"
			if !strings.HasPrefix(cleaned, prefix) {
				return zero, fmt.Errorf("更新包包含顶层目录之外的越界条目: %s", file.Name)
			}
			rel = strings.TrimPrefix(cleaned, prefix)
		}
		if rel == "" {
			continue
		}
		if isProtectedUserPath(rel) {
			continue
		}

		target, err := safeJoinDir(stagedDir, filepath.FromSlash(rel))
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
		if err := extractLimited(file, target, &remaining); err != nil {
			return zero, err
		}
	}

	exePath := filepath.Join(stagedDir, exeName)
	info, err := os.Stat(exePath)
	if err != nil || !info.Mode().IsRegular() {
		return zero, fmt.Errorf("更新包缺少主程序可执行文件 %s", exeName)
	}

	cleanupOnErr = false
	return StagedBaseUpdate{
		Dir:     stagedDir,
		ExePath: exePath,
		Version: version,
	}, nil
}

// ApplyStagedBaseAndLaunch 执行底座主程序与配套只读文件的原子替换，并拉起新进程；
// 若替换或启动失败，自动把旧版 .exe 恢复原位。
func ApplyStagedBaseAndLaunch(
	appDir string,
	exeName string,
	staged StagedBaseUpdate,
	currentPID int,
	launchFn func(exePath string, args []string) error,
) error {
	cleanAppDir, err := filepath.Abs(filepath.Clean(appDir))
	if err != nil {
		return err
	}
	liveExe := filepath.Join(cleanAppDir, exeName)
	oldExe := liveExe + ".old"
	stagedExe := staged.ExePath
	if stagedExe == "" {
		stagedExe = filepath.Join(staged.Dir, exeName)
	}

	if _, err := os.Stat(stagedExe); err != nil {
		return fmt.Errorf("暂存新主程序不存在: %w", err)
	}
	if launchFn == nil {
		launchFn = launchDetachedProcess
	}

	_ = removeWithRetry(oldExe, 5, 100*time.Millisecond)
	if _, err := os.Stat(oldExe); err == nil {
		return fmt.Errorf("无法清理残留旧备份 %s，请稍后重试", filepath.Base(oldExe))
	}

	if _, err := os.Stat(liveExe); err == nil {
		if err := renameWithRetry(liveExe, oldExe, 10, 150*time.Millisecond); err != nil {
			return fmt.Errorf("重命名当前主程序失败: %w", err)
		}
	}

	if err := renameWithRetry(stagedExe, liveExe, 10, 150*time.Millisecond); err != nil {
		_ = renameWithRetry(oldExe, liveExe, 5, 100*time.Millisecond)
		return fmt.Errorf("替换新主程序失败（已回滚）: %w", err)
	}

	// 先保存配套文件，并在失败或后续拉起新进程失败时同步回滚配套文件与主程序，
	// 避免出现“旧 .exe + 新配套文件”混合状态。
	backupDir, err := os.MkdirTemp(cleanAppDir, ".base-rollback-")
	if err != nil {
		_ = renameWithRetry(liveExe, stagedExe, 5, 100*time.Millisecond)
		_ = renameWithRetry(oldExe, liveExe, 5, 100*time.Millisecond)
		return fmt.Errorf("创建配套文件回滚目录失败（已回滚主程序）: %w", err)
	}
	rollbackSupport, err := syncStagedSupportFiles(staged.Dir, cleanAppDir, backupDir, exeName)
	if err != nil {
		rollbackSupport()
		_ = os.RemoveAll(backupDir)
		_ = renameWithRetry(liveExe, stagedExe, 5, 100*time.Millisecond)
		_ = renameWithRetry(oldExe, liveExe, 5, 100*time.Millisecond)
		return fmt.Errorf("同步配套文件失败（已回滚）: %w", err)
	}

	args := []string{"--after-update"}
	if currentPID > 0 {
		args = append(args, "--wait-pid", strconv.Itoa(currentPID))
	}
	if err := launchFn(liveExe, args); err != nil {
		rollbackSupport()
		_ = os.RemoveAll(backupDir)
		_ = renameWithRetry(liveExe, stagedExe, 5, 100*time.Millisecond)
		if rbErr := renameWithRetry(oldExe, liveExe, 5, 100*time.Millisecond); rbErr != nil {
			return fmt.Errorf("启动新版主程序失败且回滚原程序失败（旧程序保留在 %s）: %w（回滚错误: %v）", oldExe, err, rbErr)
		}
		return fmt.Errorf("启动新版主程序失败（已自动回滚）: %w", err)
	}

	_ = os.RemoveAll(backupDir)
	_ = os.RemoveAll(staged.Dir)
	return nil
}

// CleanupAfterUpdate 在新进程启动后清理 .exe.old、残留暂存目录以及过期下载缓存。
func CleanupAfterUpdate(appDir, exeName string) {
	cleanAppDir, err := filepath.Abs(filepath.Clean(appDir))
	if err != nil {
		return
	}
	if strings.TrimSpace(exeName) != "" {
		oldExe := filepath.Join(cleanAppDir, exeName+".old")
		_ = removeWithRetry(oldExe, 8, 250*time.Millisecond)
	}
	entries, err := os.ReadDir(cleanAppDir)
	if err == nil {
		for _, entry := range entries {
			if entry.IsDir() && (strings.HasPrefix(entry.Name(), ".base-update-staging-") || strings.HasPrefix(entry.Name(), ".base-rollback-")) {
				target := filepath.Join(cleanAppDir, entry.Name())
				if isReparse, rerr := fsutil.IsReparseOrSymlink(target); rerr != nil || isReparse {
					continue
				}
				_ = os.RemoveAll(target)
			}
			if !entry.IsDir() && strings.HasPrefix(entry.Name(), ".update-write-test-") {
				_ = os.Remove(filepath.Join(cleanAppDir, entry.Name()))
			}
		}
	}
	cacheDir := filepath.Join(cleanAppDir, ".update-cache")
	cacheEntries, err := os.ReadDir(cacheDir)
	if err == nil {
		cutoff := time.Now().Add(-updateCacheTTL)
		for _, entry := range cacheEntries {
			if entry.IsDir() {
				continue
			}
			info, statErr := entry.Info()
			if statErr != nil {
				continue
			}
			if strings.HasSuffix(entry.Name(), ".part") || info.ModTime().Before(cutoff) {
				_ = os.Remove(filepath.Join(cacheDir, entry.Name()))
			}
		}
	}
}

func syncStagedSupportFiles(stagedDir, appDir, backupDir, exeName string) (func(), error) {
	type backedUpFile struct {
		backupPath string
		destPath   string
	}
	var backedUp []backedUpFile
	var createdFiles []string

	rollback := func() {
		for i := len(createdFiles) - 1; i >= 0; i-- {
			_ = os.Remove(createdFiles[i])
		}
		for i := len(backedUp) - 1; i >= 0; i-- {
			b := backedUp[i]
			if raw, rerr := os.ReadFile(b.backupPath); rerr == nil {
				_ = fsutil.WriteFileAtomic(b.destPath, raw, 0644)
			}
		}
	}

	err := filepath.WalkDir(stagedDir, func(srcPath string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(stagedDir, srcPath)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		slashRel := filepath.ToSlash(rel)
		if strings.EqualFold(slashRel, exeName) || isProtectedUserPath(slashRel) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		destPath, err := safeJoinDir(appDir, rel)
		if err != nil {
			return err
		}
		if err := fsutil.EnsureNoReparseInChain(appDir, destPath); err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(destPath, 0755)
		}
		data, err := fsutil.ReadFileLimited(srcPath, maxBaseExtractBytes)
		if err != nil {
			return err
		}
		if prevRaw, rerr := fsutil.ReadFileLimited(destPath, maxBaseExtractBytes); rerr == nil {
			bakPath, jerr := safeJoinDir(backupDir, rel)
			if jerr != nil {
				return jerr
			}
			if merr := os.MkdirAll(filepath.Dir(bakPath), 0755); merr != nil {
				return merr
			}
			if werr := os.WriteFile(bakPath, prevRaw, 0600); werr != nil {
				return werr
			}
			backedUp = append(backedUp, backedUpFile{backupPath: bakPath, destPath: destPath})
		} else if os.IsNotExist(rerr) {
			createdFiles = append(createdFiles, destPath)
		} else {
			return rerr
		}
		return fsutil.WriteFileAtomic(destPath, data, 0644)
	})
	return rollback, err
}

func detectSingleRootPrefix(files []*zip.File, exeName string) string {
	var top string
	for _, f := range files {
		cleaned, err := cleanArchivePath(f.Name)
		if err != nil || cleaned == "" {
			continue
		}
		isDirEntry := f.FileInfo().IsDir() || strings.HasSuffix(f.Name, "/") || strings.HasSuffix(f.Name, `\`)
		parts := strings.Split(cleaned, "/")
		if len(parts) == 1 {
			if isDirEntry {
				if top == "" {
					top = parts[0]
				} else if top != parts[0] {
					return ""
				}
				continue
			}
			// 根目录直接存在文件（例如 exeName 就在顶层）
			return ""
		}
		if top == "" {
			top = parts[0]
		} else if top != parts[0] {
			return ""
		}
	}
	return top
}

func isProtectedUserPath(slashRel string) bool {
	lower := strings.ToLower(strings.TrimPrefix(path.Clean(slashRel), "/"))
	switch lower {
	case "", ".", "config.json", "config.json.bak", "session.dat", "updater.json", ".update-resume.json", "rules.json", "rules.json.bak":
		return true
	}
	if strings.Contains(lower, ".corrupt-") {
		return true
	}
	for _, dirPrefix := range []string{"plugins", "plugin-data", "logs", ".update-cache"} {
		if lower == dirPrefix || strings.HasPrefix(lower, dirPrefix+"/") {
			return true
		}
	}
	return false
}

func cleanArchivePath(raw string) (string, error) {
	if strings.Contains(raw, "\x00") {
		return "", fmt.Errorf("归档条目含空字符")
	}
	if strings.Contains(raw, ":") {
		return "", fmt.Errorf("归档条目不允许盘符或 NTFS 数据流路径: %s", raw)
	}
	slash := strings.ReplaceAll(raw, "\\", "/")
	if strings.HasPrefix(slash, "/") {
		return "", fmt.Errorf("归档条目不允许绝对路径: %s", raw)
	}
	if len(slash) >= 2 && ((slash[0] >= 'A' && slash[0] <= 'Z') || (slash[0] >= 'a' && slash[0] <= 'z')) && slash[1] == ':' {
		return "", fmt.Errorf("归档条目不允许盘符路径: %s", raw)
	}
	slash = strings.TrimSuffix(slash, "/")
	if slash == "" || slash == "." {
		return "", nil
	}
	for _, seg := range strings.Split(slash, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", fmt.Errorf("归档条目含非法路径片段: %s", raw)
		}
	}
	cleaned := path.Clean(slash)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", fmt.Errorf("归档条目路径越界: %s", raw)
	}
	return cleaned, nil
}

func safeJoinDir(baseDir, rel string) (string, error) {
	cleanBase := filepath.Clean(baseDir)
	joined := filepath.Join(cleanBase, rel)
	relCheck, err := filepath.Rel(cleanBase, joined)
	if err != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) || filepath.IsAbs(relCheck) {
		return "", fmt.Errorf("目标路径越出目录: %s", rel)
	}
	return joined, nil
}

func extractLimited(file *zip.File, target string, remaining *int64) error {
	if file.UncompressedSize64 > uint64(*remaining) {
		return fmt.Errorf("更新包解压大小超过上限 (%d MiB)", maxBaseExtractBytes>>20)
	}
	rc, err := file.Open()
	if err != nil {
		return err
	}
	defer rc.Close()

	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(out, io.LimitReader(rc, *remaining+1))
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(target)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(target)
		return closeErr
	}
	if n > *remaining {
		_ = os.Remove(target)
		return fmt.Errorf("更新包实际解压字节超过上限 (%d MiB)", maxBaseExtractBytes>>20)
	}
	*remaining -= n
	return nil
}

func renameWithRetry(src, dst string, attempts int, delay time.Duration) error {
	var err error
	for i := 0; i < attempts; i++ {
		err = os.Rename(src, dst)
		if err == nil {
			return nil
		}
		if os.IsNotExist(err) {
			return err
		}
		time.Sleep(delay)
	}
	return err
}

func removeWithRetry(path string, attempts int, delay time.Duration) error {
	var err error
	for i := 0; i < attempts; i++ {
		err = os.Remove(path)
		if err == nil || os.IsNotExist(err) {
			return nil
		}
		time.Sleep(delay)
	}
	return err
}
