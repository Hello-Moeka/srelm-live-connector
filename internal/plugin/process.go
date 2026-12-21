package plugin

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"lockchain-base/internal/ipc"
)

// 写入队列与健康检查相关的可复用错误，调用方可使用 errors.Is 识别类别。
var (
	// ErrQueueFull 表示插件有界写入队列已满（入队等待超时），事件已被丢弃。
	ErrQueueFull = errors.New("插件写入队列已满")
	// ErrWriteTimeout 表示单次写入在限时内未完成。
	ErrWriteTimeout = errors.New("插件写入超时")
	// ErrPluginStopped 表示插件正在停止、已停止或尚未启动。
	ErrPluginStopped = errors.New("插件已停止")
	// ErrPluginCrashed 表示插件已崩溃。
	ErrPluginCrashed = errors.New("插件已崩溃")
)

// BaseVersion 是握手 hello 中声明的底座版本，可通过 -ldflags 注入。
var BaseVersion = "1.4.3"

// 默认写入队列与健康检查参数。
const (
	// DefaultQueueSize 是每插件异步写入队列的默认容量。
	DefaultQueueSize = 128
	// DefaultEnqueueTimeout 是队列满时入队等待的默认上限。
	DefaultEnqueueTimeout = 5 * time.Second
	// DefaultWriteTimeout 是单次 stdin 写的默认超时上限。
	DefaultWriteTimeout = 5 * time.Second
	// DefaultHeartbeatInterval 是默认 ping 周期。
	DefaultHeartbeatInterval = 10 * time.Second
	// DefaultHeartbeatTimeout 是无 pong 即判失联的默认时长。
	DefaultHeartbeatTimeout = 30 * time.Second

	// heartbeatMissThreshold 是连续未收到 pong 即判失联的次数，
	// 与默认 10s 周期配合约 30s 触发，和 DefaultHeartbeatTimeout 对齐。
	heartbeatMissThreshold = 3
)

// Options 配置插件进程的写入队列与健康检查，零值全部取默认。
type Options struct {
	// QueueSize 是每插件异步写入队列容量。
	QueueSize int
	// EnqueueTimeout 是队列满时入队等待上限。
	EnqueueTimeout time.Duration
	// WriteTimeout 是单次 stdin 写超时上限。
	WriteTimeout time.Duration
	// HeartbeatInterval 是 ping 周期。
	HeartbeatInterval time.Duration
	// HeartbeatTimeout 是无 pong 即判失联的时长。
	HeartbeatTimeout time.Duration
	// RequireKeyboardMouse/RequireOverlay/RequireNetwork 是本次启动要求插件
	// 必须声明的能力；缺声明即拒绝启动。零值表示不额外要求。
	RequireKeyboardMouse bool
	RequireOverlay       bool
	RequireNetwork       bool
	// Env 覆盖继承环境（nil 表示取 os.Environ 再按 allowlist 过滤）。
	Env []string
	// ExtraEnv 是显式追加或覆盖的变量，仍受秘密类 deny 规则约束。
	ExtraEnv map[string]string
	// OnExit 在进程回收后触发；通过 Options 传入可避免在读取 goroutine
	// 启动后写 Running.OnExit 造成竞态。
	OnExit func(plugin string, err error)
}

// DefaultOptions 返回全部取默认值的 Options。
func DefaultOptions() Options {
	return Options{
		QueueSize:         DefaultQueueSize,
		EnqueueTimeout:    DefaultEnqueueTimeout,
		WriteTimeout:      DefaultWriteTimeout,
		HeartbeatInterval: DefaultHeartbeatInterval,
		HeartbeatTimeout:  DefaultHeartbeatTimeout,
	}
}

func (o Options) withDefaults() Options {
	if o.QueueSize <= 0 {
		o.QueueSize = DefaultQueueSize
	}
	if o.EnqueueTimeout <= 0 {
		o.EnqueueTimeout = DefaultEnqueueTimeout
	}
	if o.WriteTimeout <= 0 {
		o.WriteTimeout = DefaultWriteTimeout
	}
	if o.HeartbeatInterval <= 0 {
		o.HeartbeatInterval = DefaultHeartbeatInterval
	}
	if o.HeartbeatTimeout <= 0 {
		o.HeartbeatTimeout = DefaultHeartbeatTimeout
	}
	return o
}

// Stats 是插件运行统计快照，供底座读取。内部互斥保护，可并发调用。
type Stats struct {
	// EventsSent 是成功写入插件 stdin 的 event/command 计数（不含 hello/ping/shutdown）。
	EventsSent uint64
	// EventsDropped 是因队列满、写入失败或停止而丢弃的 event/command 计数。
	EventsDropped uint64
	// QueueDepth 是当前队列堆积深度。
	QueueDepth int
	// QueueCapacity 是队列容量（写者尚未初始化时为 0）。
	QueueCapacity int
	// AverageWriteLatency 是成功写入 event/command 的平均耗时。
	AverageWriteLatency time.Duration
	// LastHeartbeatAt 是最近一次收到 pong 的时间（启动时初始化为启动时刻）。
	LastHeartbeatAt time.Time
	// HeartbeatFailures 是心跳失败累计（ping 发送失败与未收到 pong）。
	HeartbeatFailures uint64
	// HeartbeatsSent 是成功发出的 ping 计数。
	HeartbeatsSent uint64
	// HeartbeatsAcked 是收到的 pong 计数。
	HeartbeatsAcked uint64
}

// writeReq 是投递给单写者 goroutine 的写入请求。
// 同一插件的所有消息经同一队列串行写入，保证事件顺序。
type writeReq struct {
	msg      ipc.Message
	kind     string // "event" | "command" | "ping"
	res      chan error
	timedOut *atomic.Bool
}

type dispatchRequest struct {
	payload any
	onError func(error)
}

type Running struct {
	Manifest Manifest
	Cmd      *exec.Cmd
	Stdin    io.WriteCloser

	OnAction func(plugin, messageID string, payload []byte)
	OnLog    func(plugin string, payload []byte)
	OnExit   func(plugin string, err error)

	mu           sync.RWMutex
	exitOnce     sync.Once
	exitCallback func(plugin string, err error)
	crashed      bool
	crashErr     string
	stopping     bool
	done         chan struct{}

	opts Options

	queue      chan writeReq
	writerDone chan struct{}
	closeOnce  sync.Once

	dispatchMu     sync.Mutex
	dispatchQueue  chan dispatchRequest
	dispatchDone   chan struct{}
	dispatchClosed bool
	dispatchError  func(plugin string, err error)

	job *jobHandle

	statsMu           sync.Mutex
	eventsSent        uint64
	eventsDropped     uint64
	writeCount        uint64
	totalWriteLatency time.Duration
	lastHeartbeat     time.Time
	hbFailures        uint64
	hbSent            uint64
	hbAcked           uint64
	hbPending         bool
	hbPendingID       string
	hbPendingIDs      map[string]struct{}

	hbStop chan struct{}
	hbDone chan struct{}
	stderr *stderrRingBuffer
	msgSeq atomic.Uint64
}

// stderrRingBuffer 线程安全地缓存插件 stderr 最近 maxBytes 字节输出，
// 避免 GUI 子系统下直接继承无效 os.Stderr 或丢失插件崩溃堆栈。
type stderrRingBuffer struct {
	mu   sync.Mutex
	max  int
	data []byte
}

func newStderrRingBuffer(maxBytes int) *stderrRingBuffer {
	if maxBytes <= 0 {
		maxBytes = 8192
	}
	return &stderrRingBuffer{max: maxBytes}
}

func (b *stderrRingBuffer) Write(p []byte) (int, error) {
	if b == nil || len(p) == 0 {
		return len(p), nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(p) >= b.max {
		b.data = append(b.data[:0], p[len(p)-b.max:]...)
		return len(p), nil
	}
	over := len(b.data) + len(p) - b.max
	if over > 0 {
		copy(b.data, b.data[over:])
		b.data = b.data[:len(b.data)-over]
	}
	b.data = append(b.data, p...)
	return len(p), nil
}

func (b *stderrRingBuffer) TailString() string {
	if b == nil {
		return ""
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.TrimSpace(string(b.data))
}

func (r *Running) Crashed() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.crashed
}

func (r *Running) CrashError() string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.crashErr
}

func (r *Running) markCrashed(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopping || r.crashed {
		return
	}
	r.crashed = true
	if err == nil {
		r.crashErr = "插件进程已退出"
	} else {
		r.crashErr = err.Error()
	}
}

// fireOnExit 保证 OnExit 只触发一次；回调时不持有任何内部锁。
func (r *Running) fireOnExit(err error) {
	r.exitOnce.Do(func() {
		r.mu.RLock()
		callback := r.exitCallback
		legacy := r.OnExit
		r.mu.RUnlock()
		if callback == nil {
			callback = legacy
		}
		if callback != nil {
			callback(r.Manifest.Name, err)
		}
	})
}

// SetOnExit 是线程安全的退出回调设置方式；保留 OnExit 字段只是为了兼容旧调用方。
func (r *Running) SetOnExit(callback func(plugin string, err error)) {
	r.mu.Lock()
	r.exitCallback = callback
	r.mu.Unlock()
}

func (r *Running) isStoppingOrCrashed() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.stopping || r.crashed
}

// Stats 返回当前运行统计快照，可并发调用。
func (r *Running) Stats() Stats {
	r.dispatchMu.Lock()
	dispatchDepth, dispatchCap := 0, 0
	if r.dispatchQueue != nil {
		dispatchDepth = len(r.dispatchQueue)
		dispatchCap = cap(r.dispatchQueue)
	}
	r.dispatchMu.Unlock()

	r.statsMu.Lock()
	defer r.statsMu.Unlock()
	avg := time.Duration(0)
	if r.writeCount > 0 {
		avg = r.totalWriteLatency / time.Duration(r.writeCount)
	}
	r.mu.RLock()
	depth, capacity := 0, 0
	if r.queue != nil {
		depth = len(r.queue)
		capacity = cap(r.queue)
	}
	r.mu.RUnlock()
	depth += dispatchDepth
	if capacity == 0 && dispatchCap > 0 {
		capacity = dispatchCap
	}
	return Stats{
		EventsSent:          r.eventsSent,
		EventsDropped:       r.eventsDropped,
		QueueDepth:          depth,
		QueueCapacity:       capacity,
		AverageWriteLatency: avg,
		LastHeartbeatAt:     r.lastHeartbeat,
		HeartbeatFailures:   r.hbFailures,
		HeartbeatsSent:      r.hbSent,
		HeartbeatsAcked:     r.hbAcked,
	}
}

func (r *Running) addSent(latency time.Duration) {
	r.statsMu.Lock()
	defer r.statsMu.Unlock()
	r.eventsSent++
	r.writeCount++
	r.totalWriteLatency += latency
}

func (r *Running) addDropped() {
	r.statsMu.Lock()
	defer r.statsMu.Unlock()
	r.eventsDropped++
}

func (r *Running) addHeartbeatSent() {
	r.statsMu.Lock()
	defer r.statsMu.Unlock()
	r.hbSent++
}

func (r *Running) addHeartbeatFailure() {
	r.statsMu.Lock()
	defer r.statsMu.Unlock()
	r.hbFailures++
}

// notePong 确认匹配任一近期 pending ping，刷新最近心跳时间。
func (r *Running) notePong(id string) {
	r.statsMu.Lock()
	defer r.statsMu.Unlock()
	if id == "" {
		return
	}
	matched := id == r.hbPendingID
	if !matched && r.hbPendingIDs != nil {
		_, matched = r.hbPendingIDs[id]
	}
	if !matched {
		return
	}
	r.lastHeartbeat = time.Now()
	r.hbAcked++
	r.hbPending = false
	r.hbPendingID = ""
	clear(r.hbPendingIDs)
}

func Start(m Manifest) (*Running, error) {
	return start(m, nil, nil)
}

// StartWithCallbacks registers message handlers before the handshake starts so
// plugins can report state or logs immediately after process launch.
func StartWithCallbacks(
	m Manifest,
	onAction func(plugin, messageID string, payload []byte),
	onLog func(plugin string, payload []byte),
) (*Running, error) {
	return start(m, onAction, onLog)
}

// StartWithOptions 使用自定义写入队列与健康检查参数启动插件。
// opts 零值字段全部取默认；Env 为 nil 时继承过滤后的底座环境。
func StartWithOptions(
	m Manifest,
	opts Options,
	onAction func(plugin, messageID string, payload []byte),
	onLog func(plugin string, payload []byte),
) (*Running, error) {
	if len(m.Entry.Command) == 0 {
		return nil, fmt.Errorf("空启动命令")
	}
	// 权限声明门禁：未知键与缺声明都在创建进程前拒绝。
	if err := ValidatePermissionDeclarations(m); err != nil {
		return nil, err
	}
	if err := CheckPermissions(m, opts.RequireKeyboardMouse, opts.RequireOverlay, opts.RequireNetwork); err != nil {
		return nil, err
	}
	// 入口边界：绝对路径、目录逃逸、入口不在插件目录内都在创建进程前拒绝。
	binAbs, workAbs, err := validateEntryPaths(m)
	if err != nil {
		return nil, err
	}
	o := opts.withDefaults()
	job, err := newJob()
	if err != nil {
		return nil, fmt.Errorf("创建插件进程 Job 失败：%w", err)
	}
	c := exec.Command(binAbs, m.Entry.Command[1:]...)
	c.Dir = workAbs
	configurePluginCmd(c)
	// 插件不再完整继承底座环境，只透过安全 allowlist，
	// 并显式排除 BILI_*、SRELM_* 与 token/secret/password/cookie 类变量。
	c.Env = buildPluginEnv(opts.Env, opts.ExtraEnv)
	stdin, err := c.StdinPipe()
	if err != nil {
		job.close()
		return nil, err
	}
	stdout, err := c.StdoutPipe()
	if err != nil {
		job.close()
		_ = stdin.Close()
		return nil, err
	}
	stderrBuf := newStderrRingBuffer(8192)
	c.Stderr = stderrBuf
	if err := c.Start(); err != nil {
		job.close()
		_ = stdin.Close()
		_ = stdout.Close()
		return nil, err
	}
	// 启动后尽快纳入 Job 管理，使整棵子进程树随 Job 终止。
	if err := job.assign(c.Process); err != nil {
		_ = c.Process.Kill()
		_ = stdin.Close()
		_ = stdout.Close()
		_ = c.Wait()
		job.close()
		return nil, fmt.Errorf("插件进程纳入 Job 管理失败：%w", err)
	}

	r := &Running{
		Manifest:     m,
		Cmd:          c,
		Stdin:        stdin,
		OnAction:     onAction,
		OnLog:        onLog,
		exitCallback: o.OnExit,
		done:         make(chan struct{}),
		opts:         o,
		job:          job,
		stderr:       stderrBuf,
	}
	r.statsMu.Lock()
	r.lastHeartbeat = time.Now()
	r.statsMu.Unlock()
	ready := make(chan error, 1)
	go r.readProtocol(stdout, ready)

	select {
	case err := <-ready:
		if err != nil {
			r.markCrashed(err)
			r.killTree()
			r.closeJob()
			r.drainWriter()
			_ = stdin.Close()
			return nil, err
		}
		r.startHeartbeat()
		return r, nil
	case <-time.After(5 * time.Second):
		timeoutErr := fmt.Errorf("握手超时")
		r.markCrashed(timeoutErr)
		r.killTree()
		r.closeJob()
		r.drainWriter()
		_ = stdin.Close()
		return nil, timeoutErr
	}
}

// NewDetached 构造无子进程的 Running，用于测试写入队列与统计逻辑。
// 只启动单写者循环，不做握手与心跳；用 Stop 回收写者 goroutine。
func NewDetached(stdin io.WriteCloser, opts Options) *Running {
	o := opts.withDefaults()
	r := &Running{
		Stdin:      stdin,
		opts:       o,
		queue:      make(chan writeReq, o.QueueSize),
		writerDone: make(chan struct{}),
	}
	r.statsMu.Lock()
	r.lastHeartbeat = time.Now()
	r.statsMu.Unlock()
	go r.writeLoop(r.queue, r.writerDone)
	return r
}

func start(
	m Manifest,
	onAction func(plugin, messageID string, payload []byte),
	onLog func(plugin string, payload []byte),
) (*Running, error) {
	return StartWithOptions(m, DefaultOptions(), onAction, onLog)
}

// ensureWriter 启动单写者 goroutine；重复调用只有首次生效。
// 参数默认值合并与队列创建都在同一互斥临界区内完成，
// 因此可被并发的首次 Send 安全调用，也可用于握手 hello 成功之后。
func (r *Running) ensureWriter() error {
	if r.Stdin == nil {
		return fmt.Errorf("发送失败，插件未启动：%w", ErrPluginStopped)
	}
	// 注意：opts 在启动后视为不可变，不在这里回写默认值，
	// 避免与心跳/读循环的并发读取形成数据竞争；
	// 队列容量按本地默认值解释零值。
	r.mu.Lock()
	if r.stopping || r.crashed {
		r.mu.Unlock()
		if r.crashed {
			return fmt.Errorf("发送失败，插件 %s 已崩溃：%w", r.Manifest.Name, ErrPluginCrashed)
		}
		return fmt.Errorf("发送失败，插件 %s 已停止：%w", r.Manifest.Name, ErrPluginStopped)
	}
	if r.queue == nil && r.Stdin != nil {
		size := r.opts.QueueSize
		if size <= 0 {
			size = DefaultQueueSize
		}
		r.queue = make(chan writeReq, size)
		r.writerDone = make(chan struct{})
		go r.writeLoop(r.queue, r.writerDone)
	}
	q := r.queue
	r.mu.Unlock()
	if q == nil {
		return fmt.Errorf("发送失败，插件未启动：%w", ErrPluginStopped)
	}
	return nil
}

// tryEnqueue 尝试把请求投入有界队列，满则等待至超时。
// 返回 closed=true 仅表示 Stop 已关闭队列（此时入队会 panic，已兜底），
// 调用方应将其视为“已停止”，不计为队列满丢弃。
func (r *Running) tryEnqueue(queue chan writeReq, req writeReq, timeout time.Duration) (sent, closed bool) {
	if queue == nil {
		return false, true
	}
	defer func() {
		if recover() != nil {
			sent, closed = false, true
		}
	}()
	select {
	case queue <- req:
		return true, false
	case <-time.After(timeout):
		return false, false
	}
}

// snapshotOpts 返回 opts 的不可变快照，可安全并发读取。
func (r *Running) snapshotOpts() Options {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.opts
}

func (r *Running) writerSnapshot() (chan writeReq, time.Duration, time.Duration, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.queue == nil {
		return nil, 0, 0, fmt.Errorf("发送失败，插件未启动：%w", ErrPluginStopped)
	}
	enqueueTimeout := r.opts.EnqueueTimeout
	if enqueueTimeout <= 0 {
		enqueueTimeout = DefaultEnqueueTimeout
	}
	writeTimeout := r.opts.WriteTimeout
	if writeTimeout <= 0 {
		writeTimeout = DefaultWriteTimeout
	}
	return r.queue, enqueueTimeout, writeTimeout, nil
}

// writeLoop 是唯一的 stdin 写者，按入队顺序串行写入，保证同一插件事件顺序。
// 单次写入是否超时由 enqueueAndWait 判定；超时后插件会被隔离并终止进程树，
// 这里不再把随后被管道解除阻塞的写入误计为成功或重复计入失败。
func (r *Running) writeLoop(queue chan writeReq, done chan struct{}) {
	defer close(done)
	for req := range queue {
		start := time.Now()
		err := ipc.Encode(r.Stdin, req.msg)
		latency := time.Since(start)
		if req.timedOut != nil && req.timedOut.Load() {
			continue
		}
		if err != nil {
			err = fmt.Errorf("插件写入失败：%w", err)
			if req.kind != "ping" {
				r.addDropped()
			}
			select {
			case req.res <- err:
			default:
			}
			r.onWriteFailure(err)
			continue
		}
		if req.kind == "ping" {
			r.addHeartbeatSent()
		} else {
			r.addSent(latency)
		}
		select {
		case req.res <- nil:
		default:
		}
	}
}

// writeWithTimeout 带超时执行单次 IPC 行同步写入，用于 hello/shutdown 等
// 控制面消息。超时后 Encode 仍可能阻塞在后台，直到插件退出或管道断开。
func writeWithTimeout(w io.Writer, message ipc.Message, timeout time.Duration) error {
	if w == nil {
		return fmt.Errorf("插件写入失败：stdin 未初始化")
	}
	done := make(chan error, 1)
	go func() { done <- ipc.Encode(w, message) }()
	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("插件写入失败：%w", err)
		}
		return nil
	case <-time.After(timeout):
		return fmt.Errorf("插件写入失败：%w", ErrWriteTimeout)
	}
}

// enqueueAndWait 把消息投入有界队列并等待写者完成。
// 队列满（入队超时）或写入超时都返回明确错误，绝不无限阻塞。
// Stop 关闭队列的竞态窗口由 recover 兜底，转为“已停止”错误。
func (r *Running) enqueueAndWait(message ipc.Message, kind string) error {
	r.mu.RLock()
	stopping := r.stopping
	crashed := r.crashed
	r.mu.RUnlock()
	if stopping {
		return fmt.Errorf("发送失败，插件 %s 已停止：%w", r.Manifest.Name, ErrPluginStopped)
	}
	if crashed {
		return fmt.Errorf("发送失败，插件 %s 已崩溃：%w", r.Manifest.Name, ErrPluginCrashed)
	}
	if err := r.ensureWriter(); err != nil {
		return err
	}
	queue, enqueueTimeout, writeTimeout, err := r.writerSnapshot()
	if err != nil {
		return err
	}
	req := writeReq{
		msg:      message,
		kind:     kind,
		res:      make(chan error, 1),
		timedOut: &atomic.Bool{},
	}
	sent, closed := r.tryEnqueue(queue, req, enqueueTimeout)
	switch {
	case closed:
		return fmt.Errorf("发送失败，插件 %s 已停止：%w", r.Manifest.Name, ErrPluginStopped)
	case !sent:
		// ping 的失败计数归心跳循环，避免与写者重复计数。
		if kind != "ping" {
			r.addDropped()
		}
		return fmt.Errorf("发送失败，插件 %s 写入队列已满：%w", r.Manifest.Name, ErrQueueFull)
	}
	select {
	case err := <-req.res:
		return err
	case <-time.After(writeTimeout):
		req.timedOut.Store(true)
		if kind != "ping" {
			r.addDropped()
		}
		r.onWriteTimeout(fmt.Errorf(
			"插件 %s 写入超过 %s，已隔离并终止进程树",
			r.Manifest.Name,
			writeTimeout,
		))
		return fmt.Errorf("发送失败，插件 %s 写入超时：%w", r.Manifest.Name, ErrWriteTimeout)
	}
}

// onWriteTimeout 将写入超时视为插件失联：继续等待可能永久卡住事件分发，
// 因此立即标记崩溃并终止整棵进程树。读循环随后会回收进程并触发 OnExit。
func (r *Running) onWriteTimeout(err error) {
	r.mu.RLock()
	stopping := r.stopping
	r.mu.RUnlock()
	if stopping {
		return
	}
	r.markCrashed(err)
	r.killTree()
}

// onWriteFailure 处理 stdin 写入失败：标记崩溃并终止整棵进程树，
// 读循环随后会观察到进程退出并触发 OnExit。
func (r *Running) onWriteFailure(err error) {
	r.mu.RLock()
	stopping := r.stopping
	r.mu.RUnlock()
	if stopping {
		return
	}
	r.markCrashed(fmt.Errorf("插件写入失败：%w", err))
	r.killTree()
}

// killTree 终止插件整棵进程树：Windows 下先终止 Job（覆盖所有子孙进程），
// 再补一次直接 Kill；非 Windows 下退化为直接 Kill。
func (r *Running) killTree() {
	if r == nil {
		return
	}
	if r.job != nil {
		_ = r.job.terminate()
	}
	if r.Cmd != nil && r.Cmd.Process != nil {
		_ = r.Cmd.Process.Kill()
	}
}

func (r *Running) closeJob() {
	if r == nil || r.job == nil {
		return
	}
	r.job.close()
}

// drainWriter 关闭队列并等待写者把已入队消息处理完（有界等待）。
// 写者未启动或已全部排空返回 true；超时仍有在途写阻塞时返回 false。
func (r *Running) drainWriter() bool {
	r.closeOnce.Do(func() {
		r.mu.RLock()
		q := r.queue
		r.mu.RUnlock()
		if q != nil {
			close(q)
		}
	})
	r.mu.RLock()
	wd := r.writerDone
	timeout := r.opts.WriteTimeout
	if timeout <= 0 {
		timeout = DefaultWriteTimeout
	}
	timeout += 2 * time.Second
	r.mu.RUnlock()
	if wd == nil {
		return true
	}
	select {
	case <-wd:
		return true
	case <-time.After(timeout):
		return false
	}
}

func (r *Running) readProtocol(stdout io.Reader, ready chan<- error) {
	readySent := false
	sendReady := func(err error) {
		if readySent {
			return
		}
		readySent = true
		ready <- err
	}

	// 握手 hello 仍必须先发：同步直写，写者在此之后才启动，
	// 因此 hello 一定排在所有队列消息之前。
	baseVer := strings.TrimSpace(BaseVersion)
	if baseVer == "" {
		baseVer = "1.4.1"
	}
	hello := ipc.Message{
		Type:    "hello",
		ID:      "hello-1",
		Payload: ipc.MustPayload(map[string]any{"base": baseVer, "protocol": 1}),
	}
	helloTimeout := r.snapshotOpts().WriteTimeout
	if helloTimeout <= 0 {
		helloTimeout = DefaultWriteTimeout
	}
	if err := writeWithTimeout(r.Stdin, hello, helloTimeout); err != nil {
		sendReady(err)
	} else if err := r.ensureWriter(); err != nil {
		sendReady(err)
	}

	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 64*1024), ipc.MaxLineBytes+2)
	var badLineCount int
	var lastBadLineLog time.Time
	var oversizedErr error
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		if len(line) > ipc.MaxLineBytes {
			oversizedErr = fmt.Errorf("line too long: %d", len(line))
			break
		}
		msg, err := ipc.DecodeLine(line)
		if err != nil {
			if !readySent {
				sendReady(err)
			} else {
				badLineCount++
				now := time.Now()
				if r.OnLog != nil && (lastBadLineLog.IsZero() || now.Sub(lastBadLineLog) >= time.Second) {
					msgText := fmt.Sprintf("插件输出了非法 IPC 行（已累计跳过 %d 行）：%v", badLineCount, err)
					lastBadLineLog = now
					r.OnLog(r.Manifest.Name, ipc.MustPayload(map[string]any{
						"level": "warn",
						"msg":   msgText,
					}))
				}
			}
			continue
		}
		if msg.Type == "ready" && !readySent {
			sendReady(nil)
			continue
		}
		switch msg.Type {
		case "action":
			if r.OnAction != nil {
				r.OnAction(r.Manifest.Name, msg.ID, append([]byte(nil), msg.Payload...))
			}
		case "log":
			if r.OnLog != nil {
				r.OnLog(r.Manifest.Name, append([]byte(nil), msg.Payload...))
			}
		case "pong":
			r.notePong(msg.ID)
		}
	}

	scanErr := sc.Err()
	if scanErr == nil && oversizedErr != nil {
		scanErr = oversizedErr
	}
	if scanErr != nil {
		scanErr = fmt.Errorf("插件输出读取失败：%w", scanErr)
		r.markCrashed(scanErr)
		// Scanner 在超长行后会停止读取，必须主动终止进程，否则插件的
		// stdout 管道可能一直阻塞，Cmd.Wait 永远无法返回。
		r.killTree()
	}
	waitErr := r.Cmd.Wait()
	if !readySent {
		if scanErr != nil {
			waitErr = scanErr
		} else if waitErr == nil {
			waitErr = fmt.Errorf("插件在握手前退出")
		}
		sendReady(waitErr)
	}
	if scanErr != nil {
		if waitErr == nil {
			waitErr = scanErr
		} else if !errors.Is(waitErr, scanErr) {
			waitErr = errors.Join(scanErr, waitErr)
		}
	}
	if waitErr != nil && r.stderr != nil {
		if tail := r.stderr.TailString(); tail != "" {
			if len(tail) > 512 {
				tail = tail[len(tail)-512:]
				for len(tail) > 0 && (tail[0]&0xc0) == 0x80 {
					tail = tail[1:]
				}
			}
			tail = strings.ToValidUTF8(tail, "")
			waitErr = fmt.Errorf("%w（stderr: %s）", waitErr, tail)
		}
	}
	r.markCrashed(waitErr)
	r.fireOnExit(waitErr)
	close(r.done)
}

func (r *Running) SendEvent(payload any) error {
	if r.Crashed() {
		return fmt.Errorf("发送失败，插件 %s 已崩溃：%w", r.Manifest.Name, ErrPluginCrashed)
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("编码插件事件失败：%w", err)
	}
	return r.enqueueAndWait(ipc.Message{
		Type:    "event",
		ID:      fmt.Sprintf("ev-%d-%d", time.Now().UnixNano(), r.msgSeq.Add(1)),
		Payload: b,
	}, "event")
}

// EnqueueEvent 将事件放入插件自己的串行分发队列，避免一个慢插件阻塞其他
// 插件。队列满、插件停止或崩溃时立即返回明确错误；真正写入失败通过
// SetDispatchErrorHandler 异步上报。
func (r *Running) EnqueueEvent(payload any) error {
	return r.EnqueueEventWithHandler(payload, nil)
}

// EnqueueEventWithHandler 与 EnqueueEvent 相同，但把本次事件的异步写入错误
// 交给该事件自己的回调，避免多个事件共享回调时日志归因错误。
func (r *Running) EnqueueEventWithHandler(payload any, onError func(error)) error {
	if r == nil {
		return fmt.Errorf("发送失败，插件未启动：%w", ErrPluginStopped)
	}
	r.mu.RLock()
	stopping := r.stopping
	crashed := r.crashed
	r.mu.RUnlock()
	if stopping {
		return fmt.Errorf("发送失败，插件 %s 已停止：%w", r.Manifest.Name, ErrPluginStopped)
	}
	if crashed {
		return fmt.Errorf("发送失败，插件 %s 已崩溃：%w", r.Manifest.Name, ErrPluginCrashed)
	}

	r.dispatchMu.Lock()
	if r.dispatchClosed {
		r.dispatchMu.Unlock()
		return fmt.Errorf("发送失败，插件 %s 已停止：%w", r.Manifest.Name, ErrPluginStopped)
	}
	if r.dispatchQueue == nil {
		size := r.snapshotOpts().QueueSize
		if size <= 0 {
			size = DefaultQueueSize
		}
		r.dispatchQueue = make(chan dispatchRequest, size)
		r.dispatchDone = make(chan struct{})
		go r.dispatchLoop(r.dispatchQueue, r.dispatchDone)
	}
	queue := r.dispatchQueue
	select {
	case queue <- dispatchRequest{payload: payload, onError: onError}:
		r.dispatchMu.Unlock()
		return nil
	default:
		r.dispatchMu.Unlock()
		r.addDropped()
		return fmt.Errorf("发送失败，插件 %s 分发队列已满：%w", r.Manifest.Name, ErrQueueFull)
	}
}

// SetDispatchErrorHandler 设置异步分发失败的日志回调，可重复调用。
func (r *Running) SetDispatchErrorHandler(handler func(plugin string, err error)) {
	if r == nil {
		return
	}
	r.dispatchMu.Lock()
	r.dispatchError = handler
	r.dispatchMu.Unlock()
}

func (r *Running) dispatchLoop(queue chan dispatchRequest, done chan struct{}) {
	defer close(done)
	for request := range queue {
		if err := r.SendEvent(request.payload); err != nil {
			if request.onError != nil {
				request.onError(err)
				continue
			}
			r.dispatchMu.Lock()
			callback := r.dispatchError
			r.dispatchMu.Unlock()
			if callback != nil {
				callback(r.Manifest.Name, err)
			}
		}
	}
}

func (r *Running) stopDispatch() {
	if r == nil {
		return
	}
	r.dispatchMu.Lock()
	queue := r.dispatchQueue
	done := r.dispatchDone
	if queue != nil && !r.dispatchClosed {
		r.dispatchClosed = true
		close(queue)
	}
	r.dispatchMu.Unlock()
	if done == nil {
		return
	}
	select {
	case <-done:
	case <-time.After(DefaultWriteTimeout + 2*time.Second):
	}
}

// StopDispatch 关闭插件的异步事件分发队列，并等待当前写入在有限时间内返回。
func (r *Running) StopDispatch() {
	r.stopDispatch()
}

func (r *Running) SendCommand(cmd string) error {
	return r.SendCommandWithID(cmd, cmd)
}

func (r *Running) SendCommandWithID(cmd, id string) error {
	return r.SendCommandPayloadWithID(cmd, id, nil)
}

// SendCommandPayloadWithID sends a command with additional JSON fields while
// preserving the standard {"cmd": ...} shape.
func (r *Running) SendCommandPayloadWithID(cmd, id string, payload map[string]any) error {
	if r.Crashed() {
		return fmt.Errorf("发送失败，插件 %s 已崩溃：%w", r.Manifest.Name, ErrPluginCrashed)
	}
	if id == "" {
		id = cmd
	}
	body := make(map[string]any, len(payload)+1)
	for key, value := range payload {
		body[key] = value
	}
	body["cmd"] = cmd
	return r.enqueueAndWait(ipc.Message{
		Type:    "command",
		ID:      id,
		Payload: ipc.MustPayload(body),
	}, "command")
}

// sendPing 发送一次心跳 ping。走同一写入队列以避免与事件并发写，
// 但失败计数归心跳循环，避免与写者重复计数。
func (r *Running) sendPing() error {
	id := fmt.Sprintf("ping-%d-%d", time.Now().UnixNano(), r.msgSeq.Add(1))
	r.statsMu.Lock()
	r.hbPending = true
	r.hbPendingID = id
	if r.hbPendingIDs == nil {
		r.hbPendingIDs = make(map[string]struct{}, 4)
	}
	if len(r.hbPendingIDs) > 8 {
		clear(r.hbPendingIDs)
	}
	r.hbPendingIDs[id] = struct{}{}
	r.statsMu.Unlock()
	err := r.enqueueAndWait(ipc.Message{
		Type: "ping",
		ID:   id,
	}, "ping")
	if err != nil {
		r.statsMu.Lock()
		delete(r.hbPendingIDs, id)
		if r.hbPendingID == id {
			r.hbPendingID = ""
			r.hbPending = len(r.hbPendingIDs) > 0
		}
		r.statsMu.Unlock()
	}
	return err
}

// startHeartbeat 启动主动 ping/pong 健康检查；重复调用只有首次生效。
func (r *Running) startHeartbeat() {
	r.mu.Lock()
	if r.hbStop != nil || r.stopping || r.crashed {
		r.mu.Unlock()
		return
	}
	r.hbStop = make(chan struct{})
	r.hbDone = make(chan struct{})
	r.mu.Unlock()
	go r.heartbeatLoop()
}

// stopHeartbeat 停止健康检查 goroutine（有界等待）。
func (r *Running) stopHeartbeat() {
	r.mu.Lock()
	hbStop := r.hbStop
	hbDone := r.hbDone
	r.hbStop = nil
	r.mu.Unlock()
	if hbStop == nil {
		return
	}
	close(hbStop)
	if hbDone != nil {
		select {
		case <-hbDone:
		case <-time.After(2 * time.Second):
		}
	}
}

// heartbeatLoop 按 HeartbeatInterval 发送 ping；约 HeartbeatTimeout
// （或连续 heartbeatMissThreshold 次）未收到 pong 则判失联：
// 标记崩溃、终止整棵进程树，读循环随后触发 OnExit。
func (r *Running) heartbeatLoop() {
	defer close(r.hbDone)
	hbOpts := r.snapshotOpts()
	interval := hbOpts.HeartbeatInterval
	if interval <= 0 {
		interval = DefaultHeartbeatInterval
	}
	timeout := hbOpts.HeartbeatTimeout
	if timeout <= 0 {
		timeout = DefaultHeartbeatTimeout
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	misses := 0
	for {
		r.mu.RLock()
		hbStop := r.hbStop
		done := r.done
		r.mu.RUnlock()
		select {
		case <-hbStop:
			return
		case <-done:
			return
		case <-ticker.C:
		}
		select {
		case <-hbStop:
			return
		default:
		}
		if r.isStoppingOrCrashed() {
			return
		}
		r.statsMu.Lock()
		sincePong := time.Since(r.lastHeartbeat)
		pending := r.hbPending
		sent := r.hbSent
		r.statsMu.Unlock()
		if sincePong >= timeout && (pending || sent > 0) {
			r.addHeartbeatFailure()
			r.onHeartbeatLost(fmt.Errorf("插件 %s 心跳失联：超过 %s 未收到 pong", r.Manifest.Name, timeout))
			return
		}
		failed := false
		if pending {
			misses++
			failed = true
			// 在未达阈值前仍周期性补发 ping，避免单次丢包导致整个超时窗口无探测机会。
			if misses < heartbeatMissThreshold {
				_ = r.sendPing()
			}
		} else {
			misses = 0
			if err := r.sendPing(); err != nil {
				if r.isStoppingOrCrashed() {
					return
				}
				misses++
				failed = true
			}
		}
		if failed {
			r.addHeartbeatFailure()
			if misses >= heartbeatMissThreshold {
				r.onHeartbeatLost(fmt.Errorf("插件 %s 心跳失联：连续 %d 次 ping 未收到 pong", r.Manifest.Name, misses))
				return
			}
		}
	}
}

// onHeartbeatLost 标记失联并终止进程树；读循环观察到退出后触发 OnExit。
func (r *Running) onHeartbeatLost(err error) {
	r.markCrashed(err)
	r.killTree()
}

func (r *Running) Stop() {
	if r == nil {
		return
	}

	r.mu.Lock()
	if r.stopping {
		done := r.done
		r.mu.Unlock()
		if done != nil {
			select {
			case <-done:
			case <-time.After(2 * time.Second):
			}
		}
		return
	}
	r.stopping = true
	done := r.done
	r.mu.Unlock()

	r.stopHeartbeat()
	r.stopDispatch()
	// 先排空队列，保证已接收的事件先于 shutdown 发出；
	// 仅在单写者已退出时直写 shutdown，避免在管道阻塞超时后并发写同一 r.Stdin。
	drained := r.drainWriter()

	if r.Stdin != nil {
		if drained {
			_ = writeWithTimeout(r.Stdin, ipc.Message{Type: "shutdown", ID: "bye"}, 2*time.Second)
		}
		_ = r.Stdin.Close()
	}

	if done == nil {
		// 无子进程的 Running（如测试构造）：回收 Job 句柄后直接返回。
		r.closeJob()
		return
	}
	select {
	case <-done:
		r.closeJob()
		return
	case <-time.After(2 * time.Second):
	}
	// shutdown 宽限后仍未退出：终止整棵进程树。
	r.killTree()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
	}
	r.closeJob()
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// resolveEntryCommand 解析插件入口为绝对路径。
// 绝对路径与目录逃逸返回空字符串；生产启动路径使用 validateEntryPaths
// （附带存在性校验），本函数仅保留给已校验清单的路径解析与测试。
func resolveEntryCommand(m Manifest) string {
	if len(m.Entry.Command) == 0 || m.Dir == "" {
		return ""
	}
	bin := m.Entry.Command[0]
	if isAbsoluteLike(bin) {
		return ""
	}
	target, err := safeJoin(m.Dir, filepath.FromSlash(bin))
	if err != nil {
		return ""
	}
	if abs, err := filepath.Abs(target); err == nil {
		return abs
	}
	return target
}

// resolveWorkdir 解析插件工作目录为绝对路径（空表示插件根目录），
// 非法时返回空字符串。
func resolveWorkdir(m Manifest) string {
	if m.Dir == "" {
		return ""
	}
	if m.Entry.Workdir == "" {
		if abs, err := filepath.Abs(m.Dir); err == nil {
			return abs
		}
		return m.Dir
	}
	if isAbsoluteLike(m.Entry.Workdir) {
		return ""
	}
	target, err := safeJoin(m.Dir, filepath.FromSlash(m.Entry.Workdir))
	if err != nil {
		return ""
	}
	if abs, err := filepath.Abs(target); err == nil {
		return abs
	}
	return target
}
