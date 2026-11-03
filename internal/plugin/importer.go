package plugin

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// ImportZip 把插件 zip 装进 pluginsDir。压缩包只能含一个插件根目录，
// 解包先写到同级临时目录，校验成功后再重命名，避免失败时留下半个插件。
func ImportZip(zipPath, pluginsDir string) (Manifest, error) {
	var zero Manifest
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return zero, err
	}
	defer zr.Close()

	root, err := zipPluginRoot(zr.File)
	if err != nil {
		return zero, err
	}
	if err := os.MkdirAll(pluginsDir, 0755); err != nil {
		return zero, err
	}
	tempDir, err := os.MkdirTemp(pluginsDir, ".plugin-import-")
	if err != nil {
		return zero, err
	}
	defer os.RemoveAll(tempDir)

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
		if err := extractZipFile(file, target); err != nil {
			return zero, err
		}
	}

	m, err := LoadManifest(filepath.Join(tempDir, "plugin.json"))
	if err != nil {
		return zero, err
	}
	dest := filepath.Join(pluginsDir, m.Name)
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

func extractZipFile(file *zip.File, target string) error {
	source, err := file.Open()
	if err != nil {
		return err
	}
	defer source.Close()

	output, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(output, source); err != nil {
		output.Close()
		return err
	}
	return output.Close()
}

// ImportDir 把文件夹插件拷进 pluginsDir。
func ImportDir(srcDir, pluginsDir string) (Manifest, error) {
	var zero Manifest
	m, err := LoadManifest(filepath.Join(srcDir, "plugin.json"))
	if err != nil {
		return zero, err
	}
	dest := filepath.Join(pluginsDir, m.Name)
	if _, err := os.Stat(dest); err == nil {
		return zero, fmt.Errorf("插件已存在：%s", m.Name)
	} else if !os.IsNotExist(err) {
		return zero, err
	}
	if err := copyDir(srcDir, dest); err != nil {
		_ = os.RemoveAll(dest)
		return zero, err
	}
	copied, err := LoadManifest(filepath.Join(dest, "plugin.json"))
	if err != nil {
		_ = os.RemoveAll(dest)
		return zero, err
	}
	return copied, nil
}

func copyDir(src, dst string) error {
	return filepath.Walk(src, func(current string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("插件目录不允许符号链接：%s", current)
		}
		relative, err := filepath.Rel(src, current)
		if err != nil {
			return err
		}
		target, err := safeJoin(dst, relative)
		if err != nil {
			return err
		}
		if info.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		input, err := os.Open(current)
		if err != nil {
			return err
		}
		output, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
		if err != nil {
			input.Close()
			return err
		}
		_, copyErr := io.Copy(output, input)
		inputErr := input.Close()
		outputErr := output.Close()
		if copyErr != nil {
			return copyErr
		}
		if inputErr != nil {
			return inputErr
		}
		return outputErr
	})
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
