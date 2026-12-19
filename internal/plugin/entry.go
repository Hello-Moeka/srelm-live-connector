package plugin

import (
	"fmt"
	"os"
	"path/filepath"

	"lockchain-base/internal/fsutil"
)

// validateEntryPaths 校验插件入口命令与工作目录：
//   - entry.command[0] 必须是插件目录内的相对路径，拒绝绝对路径与目录逃逸；
//   - 入口可执行文件必须真实存在于插件目录内（不存在即拒绝，避免 PATH 劫持到系统程序）；
//   - workdir 为空表示插件根目录；非空时必须是插件目录内的相对路径。
//
// 返回解析后的绝对路径，供启动路径直接使用，避免“检查与使用不一致”。
func validateEntryPaths(m Manifest) (binAbs, workAbs string, err error) {
	if len(m.Entry.Command) == 0 || m.Entry.Command[0] == "" {
		return "", "", fmt.Errorf("清单缺少 entry.command")
	}
	bin := m.Entry.Command[0]
	if isAbsoluteLike(bin) {
		return "", "", fmt.Errorf("entry.command 必须是插件目录内的相对路径：%s", bin)
	}
	if m.Dir == "" {
		return "", "", fmt.Errorf("插件 %s 目录缺失，拒绝启动", m.Name)
	}
	target, err := safeJoin(m.Dir, filepath.FromSlash(bin))
	if err != nil {
		return "", "", fmt.Errorf("entry.command 路径越界：%s", bin)
	}
	if err := fsutil.EnsureNoReparseInChain(m.Dir, target); err != nil {
		return "", "", fmt.Errorf("entry.command %w", err)
	}
	st, err := os.Lstat(target)
	if err != nil {
		if os.IsNotExist(err) {
			return "", "", fmt.Errorf("入口可执行文件不存在：%s", bin)
		}
		return "", "", fmt.Errorf("入口可执行文件不可访问：%s", bin)
	}
	if fsutil.IsFileInfoReparseOrSymlink(st) {
		return "", "", fmt.Errorf("entry.command 不允许符号链接或目录联接点：%s", bin)
	}
	if st.IsDir() {
		return "", "", fmt.Errorf("入口可执行文件是目录：%s", bin)
	}
	if !st.Mode().IsRegular() {
		return "", "", fmt.Errorf("入口可执行文件必须是常规文件：%s", bin)
	}
	absBin, err := filepath.Abs(target)
	if err != nil {
		return "", "", fmt.Errorf("入口路径解析失败：%s", bin)
	}
	if m.Entry.Workdir == "" {
		absDir, err := filepath.Abs(m.Dir)
		if err != nil {
			return "", "", fmt.Errorf("插件目录解析失败：%s", m.Name)
		}
		return absBin, absDir, nil
	}
	if isAbsoluteLike(m.Entry.Workdir) {
		return "", "", fmt.Errorf("entry.workdir 必须是插件目录内的相对路径：%s", m.Entry.Workdir)
	}
	workTarget, err := safeJoin(m.Dir, filepath.FromSlash(m.Entry.Workdir))
	if err != nil {
		return "", "", fmt.Errorf("entry.workdir 路径越界：%s", m.Entry.Workdir)
	}
	if err := fsutil.EnsureNoReparseInChain(m.Dir, workTarget); err != nil {
		return "", "", fmt.Errorf("entry.workdir %w", err)
	}
	wst, werr := os.Lstat(workTarget)
	if werr != nil {
		if os.IsNotExist(werr) {
			return "", "", fmt.Errorf("entry.workdir 不存在：%s", m.Entry.Workdir)
		}
		return "", "", fmt.Errorf("entry.workdir 不可访问：%s", m.Entry.Workdir)
	}
	if fsutil.IsFileInfoReparseOrSymlink(wst) {
		return "", "", fmt.Errorf("entry.workdir 不允许符号链接或目录联接点：%s", m.Entry.Workdir)
	}
	if !wst.IsDir() {
		return "", "", fmt.Errorf("entry.workdir 不是目录：%s", m.Entry.Workdir)
	}
	absWork, err := filepath.Abs(workTarget)
	if err != nil {
		return "", "", fmt.Errorf("工作目录解析失败：%s", m.Entry.Workdir)
	}
	return absBin, absWork, nil
}
