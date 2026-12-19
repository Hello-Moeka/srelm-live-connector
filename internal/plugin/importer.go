package plugin

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"lockchain-base/internal/fsutil"
)

const (
	maxPluginImportFiles = 2048
	maxPluginImportBytes = int64(256 << 20)
	maxManifestBytes     = int64(4 << 20)
)

// isForbiddenPluginPackagePath 检查插件包相对路径是否夹带运行期数据或敏感凭据文件。
func isForbiddenPluginPackagePath(relSlash string) bool {
	lower := strings.ToLower(strings.TrimPrefix(path.Clean(strings.ReplaceAll(relSlash, `\`, "/")), "/"))
	switch lower {
	case "config.json", "config.json.bak", "session.dat", "state.json", "runtime-state.json", "event-rules.draft.json", "rules.json", "rules.json.bak":
		return true
	}
	if strings.Contains(lower, ".corrupt-") {
		return true
	}
	for _, dirPrefix := range []string{"plugin-data", "logs"} {
		if lower == dirPrefix || strings.HasPrefix(lower, dirPrefix+"/") {
			return true
		}
	}
	return false
}

// ImportZip 把插件 zip 装进 pluginsDir。压缩包只能含一个插件根目录，
// 解包先写到同级临时目录，校验成功后再重命名，避免失败时留下半个插件。
func ImportZip(zipPath, pluginsDir string) (Manifest, error) {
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
	tempDir, err := os.MkdirTemp(cleanPluginsDir, ".plugin-import-")
	if err != nil {
		return zero, err
	}
	registerActiveStagedDir(tempDir)
	defer unregisterActiveStagedDir(tempDir)
	defer os.RemoveAll(tempDir)

	// remaining 是实际解压字节的硬预算：头字段可伪造，
	// 因此每次拷贝都用 LimitReader 按实际字节扣减。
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
			return zero, fmt.Errorf("插件包严禁夹带运行时或敏感文件：%s", file.Name)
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
	if _, _, err := validateEntryPaths(m); err != nil {
		return zero, err
	}
	if err := ValidateMinBaseVersion(m, BaseVersion); err != nil {
		return zero, err
	}
	if _, err := LoadOnboarding(tempDir); err != nil {
		return zero, err
	}
	dest := filepath.Join(cleanPluginsDir, m.Name)
	if _, err := os.Stat(dest); err == nil {
		return zero, fmt.Errorf("插件已存在：%s，先卸载再装", m.Name)
	} else if !os.IsNotExist(err) {
		return zero, err
	}
	if err := os.Rename(tempDir, dest); err != nil {
		return zero, err
	}
	return LoadManifest(filepath.Join(dest, "plugin.json"))
}

// InspectZipManifest reads only plugin.json so the UI can validate the source
// version and plugin identity before stopping or replacing an installed plugin.
func InspectZipManifest(zipPath string) (Manifest, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return Manifest{}, err
	}
	defer zr.Close()
	if err := validateZipImport(zr.File); err != nil {
		return Manifest{}, err
	}
	root, err := zipPluginRoot(zr.File)
	if err != nil {
		return Manifest{}, err
	}
	manifestName := "plugin.json"
	if root != "" {
		manifestName = path.Join(root, "plugin.json")
	}
	for _, file := range zr.File {
		name, err := cleanZipName(file.Name)
		if err != nil {
			return Manifest{}, err
		}
		if name != manifestName {
			continue
		}
		if !file.Mode().IsRegular() {
			return Manifest{}, fmt.Errorf("plugin.json 不是常规文件")
		}
		if file.UncompressedSize64 > uint64(maxManifestBytes) {
			return Manifest{}, fmt.Errorf("plugin.json 超过大小上限")
		}
		reader, err := file.Open()
		if err != nil {
			return Manifest{}, err
		}
		data, readErr := io.ReadAll(io.LimitReader(reader, maxManifestBytes+1))
		closeErr := reader.Close()
		if readErr != nil {
			return Manifest{}, readErr
		}
		if closeErr != nil {
			return Manifest{}, closeErr
		}
		if int64(len(data)) > maxManifestBytes {
			return Manifest{}, fmt.Errorf("plugin.json 超过大小上限")
		}
		return parseManifest(data, ".")
	}
	return Manifest{}, fmt.Errorf("zip 缺少 plugin.json")
}

func zipPluginRoot(files []*zip.File) (string, error) {
	root := ""
	found := false
	for _, file := range files {
		name, err := cleanZipName(file.Name)
		if err != nil {
			return "", err
		}
		if path.Base(name) != "plugin.json" {
			continue
		}
		if found {
			return "", fmt.Errorf("zip 必须只包含一个 plugin.json")
		}
		root = path.Dir(name)
		if root == "." {
			root = ""
		}
		found = true
	}
	if !found {
		return "", fmt.Errorf("zip 缺少 plugin.json")
	}
	return root, nil
}

func cleanZipName(name string) (string, error) {
	name = strings.ReplaceAll(name, `\`, "/")
	clean := path.Clean(name)
	if clean == "." ||
		clean == ".." ||
		path.IsAbs(clean) ||
		strings.HasPrefix(clean, "../") ||
		strings.Contains(clean, ":") {
		return "", fmt.Errorf("非法路径：%s", name)
	}
	return clean, nil
}

func zipPathWithinRoot(name, root string) (string, bool) {
	if root == "" {
		return name, true
	}
	if name == root {
		return "", true
	}
	prefix := root + "/"
	if !strings.HasPrefix(name, prefix) {
		return "", false
	}
	return strings.TrimPrefix(name, prefix), true
}

// extractZipFileLimited 解压单个文件并按实际字节扣减 remaining 预算。
// ZIP 头字段可伪造，因此以实际读取字节为准；超出预算时删除半成品并报错。
func extractZipFileLimited(file *zip.File, target string, remaining *int64) error {
	source, err := file.Open()
	if err != nil {
		return err
	}
	defer source.Close()

	output, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(output, io.LimitReader(source, *remaining+1))
	closeErr := output.Close()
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
		return fmt.Errorf("插件解压后大小超过上限 %d MB", maxPluginImportBytes>>20)
	}
	*remaining -= n
	return nil
}

// validatePluginsDir 清洗并约束插件根目录：不能为空，不能是文件系统根目录。
// 返回绝对路径；调用方一律使用返回值拼接插件子目录。
func validatePluginsDir(dir string) (string, error) {
	if dir == "" {
		return "", fmt.Errorf("插件目录不能为空")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	clean := filepath.Clean(abs)
	vol := filepath.VolumeName(clean)
	rest := clean[len(vol):]
	if rest == "" || rest == string(os.PathSeparator) {
		return "", fmt.Errorf("插件目录不能是文件系统根目录")
	}
	return clean, nil
}

func validateZipImport(files []*zip.File) error {
	if len(files) > maxPluginImportFiles {
		return fmt.Errorf("插件条目数量超过上限 %d", maxPluginImportFiles)
	}
	var fileCount int
	var totalBytes uint64
	for _, file := range files {
		if file.FileInfo().IsDir() {
			continue
		}
		fileCount++
		if fileCount > maxPluginImportFiles {
			return fmt.Errorf("插件文件数量超过上限 %d", maxPluginImportFiles)
		}
		if file.UncompressedSize64 > uint64(maxPluginImportBytes) ||
			totalBytes > uint64(maxPluginImportBytes)-file.UncompressedSize64 {
			return fmt.Errorf("插件解压后大小超过上限 %d MB", maxPluginImportBytes>>20)
		}
		totalBytes += file.UncompressedSize64
	}
	return nil
}

// ImportDir 把文件夹插件先拷贝到同级临时目录校验，再原子重命名进 pluginsDir。
func ImportDir(srcDir, pluginsDir string) (Manifest, error) {
	var zero Manifest
	if isReparse, err := fsutil.IsReparseOrSymlink(srcDir); err != nil {
		return zero, err
	} else if isReparse {
		return zero, fmt.Errorf("插件源目录不允许符号链接或目录联接点：%s", srcDir)
	}
	m, err := LoadManifest(filepath.Join(srcDir, "plugin.json"))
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
	dest := filepath.Join(cleanPluginsDir, m.Name)
	if _, err := os.Stat(dest); err == nil {
		return zero, fmt.Errorf("插件已存在：%s", m.Name)
	} else if !os.IsNotExist(err) {
		return zero, err
	}
	tempDir, err := os.MkdirTemp(cleanPluginsDir, ".plugin-import-")
	if err != nil {
		return zero, err
	}
	registerActiveStagedDir(tempDir)
	defer unregisterActiveStagedDir(tempDir)
	defer os.RemoveAll(tempDir)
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
	if err := os.Rename(tempDir, dest); err != nil {
		return zero, err
	}
	return LoadManifest(filepath.Join(dest, "plugin.json"))
}

func copyDir(src, dst string) error {
	var fileCount int
	// remaining 是实际拷贝字节的硬预算：文件大小在 Walk 与拷贝之间可能变化，
	// 因此头大小只做快速失败，实际字节以拷贝时 LimitReader 为准。
	var remaining = maxPluginImportBytes
	return filepath.Walk(src, func(current string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if fsutil.IsFileInfoReparseOrSymlink(info) {
			return fmt.Errorf("插件目录不允许符号链接或目录联接点：%s", current)
		}
		relative, err := filepath.Rel(src, current)
		if err != nil {
			return err
		}
		if relative != "." && isForbiddenPluginPackagePath(filepath.ToSlash(relative)) {
			return fmt.Errorf("插件目录严禁夹带运行时或敏感文件：%s", filepath.ToSlash(relative))
		}
		target, err := safeJoin(dst, relative)
		if err != nil {
			return err
		}
		if info.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("插件目录含非常规文件：%s", current)
		}
		fileCount++
		if fileCount > maxPluginImportFiles {
			return fmt.Errorf("插件文件数量超过上限 %d", maxPluginImportFiles)
		}
		if info.Size() < 0 || info.Size() > maxPluginImportBytes {
			return fmt.Errorf("插件总大小超过上限 %d MB", maxPluginImportBytes>>20)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		return copyFileBounded(current, target, &remaining)
	})
}

// copyFileBounded 按实际字节拷贝并扣减 remaining 预算。
// 打开后再次确认是常规文件，缩小检查与使用之间的竞态窗口；
// 同用户场景下 TOCTOU 无法用纯用户态手段完全消除，
// 预算硬限制保证了最坏情况下的写入上界。
func copyFileBounded(src, dst string, remaining *int64) error {
	input, err := os.Open(src)
	if err != nil {
		return err
	}
	defer input.Close()
	if fi, err := input.Stat(); err != nil {
		return err
	} else if !fi.Mode().IsRegular() {
		return fmt.Errorf("插件文件类型异常：%s", src)
	}
	output, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(output, io.LimitReader(input, *remaining+1))
	closeErr := output.Close()
	if copyErr != nil {
		_ = os.Remove(dst)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(dst)
		return closeErr
	}
	if n > *remaining {
		_ = os.Remove(dst)
		return fmt.Errorf("插件总大小超过上限 %d MB", maxPluginImportBytes>>20)
	}
	*remaining -= n
	return nil
}

func safeJoin(root, relative string) (string, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	target, err := filepath.Abs(filepath.Join(root, filepath.Clean(relative)))
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return "", err
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("目标路径越界：%s", relative)
	}
	return target, nil
}
