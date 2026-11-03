//go:build windows

package plugin

import (
	"os"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// jobHandle 持有 Windows Job Object 句柄，用于管理整棵插件进程树。
// Job 启用 JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE：最后一个 Job 句柄关闭时，
// 内核自动终止 Job 内所有进程，保证插件停止、底座退出或写入失败时
// 不残留子进程或孙子进程。
type jobHandle struct {
	mu     sync.Mutex
	handle windows.Handle
}

// newJob 创建启用 KILL_ON_JOB_CLOSE 的 Job Object。
func newJob() (*jobHandle, error) {
	h, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	j := &jobHandle{handle: h}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, err = windows.SetInformationJobObject(
		h,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	)
	if err != nil {
		_ = windows.CloseHandle(h)
		j.handle = 0
		return nil, err
	}
	return j, nil
}

// assign 把已启动的子进程纳入 Job 管理。必须在进程启动后尽快调用，
// 以缩小子进程先派生孙子进程的时间窗口；该窗口是已知的残留风险，
// 插件停止与底座退出路径会再次终止整棵树。
func (j *jobHandle) assign(proc *os.Process) error {
	if j == nil || proc == nil {
		return nil
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.handle == 0 {
		return nil
	}
	// Go 的 os.Process 不暴露子进程 HANDLE，按 PID 重新打开一个
	// 具备 SET_QUOTA 与 TERMINATE 权限的句柄用于纳入 Job。
	const access = windows.PROCESS_SET_QUOTA | windows.PROCESS_TERMINATE
	h, err := windows.OpenProcess(access, false, uint32(proc.Pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	return windows.AssignProcessToJobObject(j.handle, h)
}

// terminate 终止 Job 内整棵进程树（含子进程派生的孙子进程）。
func (j *jobHandle) terminate() error {
	if j == nil {
		return nil
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.handle == 0 {
		return nil
	}
	return windows.TerminateJobObject(j.handle, 1)
}

// close 关闭 Job 句柄。在 KILL_ON_JOB_CLOSE 语义下，关闭最后一个句柄时
// 内核会终止树内尚未退出的进程，因此 close 本身就是最终兜底。
// 可重复调用，只有首次生效，避免重复 CloseHandle 误关重用的句柄值。
func (j *jobHandle) close() {
	if j == nil {
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.handle == 0 {
		return
	}
	_ = windows.CloseHandle(j.handle)
	j.handle = 0
}
