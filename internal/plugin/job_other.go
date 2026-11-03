//go:build !windows

package plugin

import "os"

// jobHandle 是非 Windows 平台的空实现：仅保留直接子进程管理能力
// （由调用方的 Process.Kill 负责），不支持整棵进程树终止。
type jobHandle struct{}

// newJob 在非 Windows 平台返回空 Job，始终成功。
func newJob() (*jobHandle, error) { return &jobHandle{}, nil }

// assign 在非 Windows 平台无操作。
func (j *jobHandle) assign(proc *os.Process) error { return nil }

// terminate 在非 Windows 平台无操作，由调用方执行 Process.Kill。
func (j *jobHandle) terminate() error { return nil }

// close 在非 Windows 平台无操作。
func (j *jobHandle) close() {}
