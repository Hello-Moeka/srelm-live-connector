package plugin

import (
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"lockchain-base/internal/ipc"
)

// gateWriteCloser 是可控阻塞的 WriteCloser：Write 在 release 关闭前一直阻塞，
// 用于确定性地制造队列满与写入超时。
type gateWriteCloser struct {
	startOnce sync.Once
	started   chan struct{}
	release   chan struct{}

	mu     sync.Mutex
	writes int
	closed bool
}

func newGateWriteCloser() *gateWriteCloser {
	return &gateWriteCloser{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
}

func (g *gateWriteCloser) Write(p []byte) (int, error) {
	g.startOnce.Do(func() { close(g.started) })
	<-g.release
	g.mu.Lock()
	g.writes++
	g.mu.Unlock()
	return len(p), nil
}

func (g *gateWriteCloser) Close() error {
	g.mu.Lock()
	g.closed = true
	g.mu.Unlock()
	return nil
}

func (g *gateWriteCloser) writeCount() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.writes
}

func testQueueOptions() Options {
	return Options{
		QueueSize:         1,
		EnqueueTimeout:    200 * time.Millisecond,
		WriteTimeout:      2 * time.Second,
		HeartbeatInterval: time.Hour,
		HeartbeatTimeout:  time.Hour,
	}
}

func TestSendEventQueueFullReturnsExplicitError(t *testing.T) {
	gate := newGateWriteCloser()
	running := NewDetached(gate, testQueueOptions())
	defer running.Stop()

	// 第一条占据写者（阻塞在 Write），队列回到空。
	firstDone := make(chan error, 1)
	go func() { firstDone <- running.SendEvent(map[string]string{"id": "first"}) }()
	select {
	case <-gate.started:
	case <-time.After(2 * time.Second):
		t.Fatal("写者没有开始第一次写入")
	}

	// 第二条填满容量为 1 的队列，并在后台等待写结果。
	secondDone := make(chan error, 1)
	go func() { secondDone <- running.SendEvent(map[string]string{"id": "second"}) }()
	deadline := time.Now().Add(2 * time.Second)
	for running.Stats().QueueDepth != 1 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := running.Stats().QueueDepth; got != 1 {
		t.Fatalf("队列深度 = %d，期望第二条已入队", got)
	}

	// 第三条无处可去：必须在入队超时后返回明确错误，而不是无限阻塞。
	start := time.Now()
	err := running.SendEvent(map[string]string{"id": "third"})
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("队列满时 SendEvent 阻塞 %s，超出有界等待", elapsed)
	}
	if !errors.Is(err, ErrQueueFull) {
		t.Fatalf("队列满错误 = %v，期望 errors.Is ErrQueueFull", err)
	}
	if got := running.Stats().EventsDropped; got < 1 {
		t.Fatalf("EventsDropped = %d，期望至少丢弃第三条", got)
	}

	close(gate.release)
	for _, done := range []chan error{firstDone, secondDone} {
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("放行后写入错误 = %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("放行后写入没有完成")
		}
	}
	if got := running.Stats().EventsSent; got != 2 {
		t.Fatalf("EventsSent = %d，期望 2", got)
	}
}

func TestSendEventWriteTimeoutReturnsExplicitError(t *testing.T) {
	gate := newGateWriteCloser()
	opts := testQueueOptions()
	opts.QueueSize = 4
	opts.WriteTimeout = 150 * time.Millisecond
	running := NewDetached(gate, opts)
	defer running.Stop()

	start := time.Now()
	err := running.SendEvent(map[string]string{"id": "blocked"})
	elapsed := time.Since(start)
	if !errors.Is(err, ErrWriteTimeout) {
		t.Fatalf("写入超时错误 = %v，期望 errors.Is ErrWriteTimeout", err)
	}
	if elapsed > 5*time.Second {
		t.Fatalf("写入超时等待 %s，超出有界等待", elapsed)
	}
	if !running.Crashed() {
		t.Fatal("写入超时后插件未被隔离")
	}

	// 放行后写者会从阻塞的 Write 返回，但已超时请求不得误计为成功。
	close(gate.release)
	if !waitForCondition(3*time.Second, func() bool {
		return running.Stats().EventsDropped == 1
	}) {
		t.Fatalf("超时后 EventsDropped = %d，期望 1", running.Stats().EventsDropped)
	}
	if got := running.Stats().EventsSent; got != 0 {
		t.Fatalf("超时请求放行后 EventsSent = %d，期望 0", got)
	}
}

// recordingWriteCloser 记录成功写入的消息，用于校验同一插件事件顺序。
type recordingWriteCloser struct {
	mu   sync.Mutex
	msgs []ipc.Message
}

func (w *recordingWriteCloser) Write(p []byte) (int, error) {
	// io.Pipe 式的语义不必在此模拟：调用方保证单写者串行调用。
	if len(p) == 0 {
		return 0, nil
	}
	line := p
	if line[len(line)-1] == '\n' {
		line = line[:len(line)-1]
	}
	msg, err := ipc.DecodeLine(append([]byte(nil), line...))
	if err != nil {
		return 0, err
	}
	w.mu.Lock()
	w.msgs = append(w.msgs, msg)
	w.mu.Unlock()
	return len(p), nil
}

func (w *recordingWriteCloser) Close() error { return nil }

func TestDetachedRunningPreservesEventOrder(t *testing.T) {
	rec := &recordingWriteCloser{}
	running := NewDetached(rec, Options{QueueSize: 16})
	defer running.Stop()

	const count = 20
	for i := 0; i < count; i++ {
		if err := running.SendEvent(map[string]int{"seq": i}); err != nil {
			t.Fatalf("SendEvent(%d) error = %v", i, err)
		}
	}
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if len(rec.msgs) != count {
		t.Fatalf("写入 %d 条，期望 %d", len(rec.msgs), count)
	}
	for i, msg := range rec.msgs {
		if msg.Type != "event" {
			t.Fatalf("第 %d 条类型 = %q，期望 event", i, msg.Type)
		}
		var payload map[string]int
		if err := json.Unmarshal(msg.Payload, &payload); err != nil {
			t.Fatal(err)
		}
		if payload["seq"] != i {
			t.Fatalf("第 %d 条 seq = %d，顺序被打乱", i, payload["seq"])
		}
	}
	if got := running.Stats().QueueDepth; got != 0 {
		t.Fatalf("写完后队列深度 = %d，期望 0", got)
	}
}

func TestDetachedStatsTracksLatencyAndCapacity(t *testing.T) {
	rec := &recordingWriteCloser{}
	running := NewDetached(rec, Options{QueueSize: 32})
	defer running.Stop()

	if err := running.SendEvent(map[string]string{"id": "a"}); err != nil {
		t.Fatal(err)
	}
	if err := running.SendCommand("reload-config"); err != nil {
		t.Fatal(err)
	}
	stats := running.Stats()
	if stats.EventsSent != 2 {
		t.Fatalf("EventsSent = %d，期望 2", stats.EventsSent)
	}
	if stats.EventsDropped != 0 {
		t.Fatalf("EventsDropped = %d，期望 0", stats.EventsDropped)
	}
	if stats.QueueCapacity != 32 {
		t.Fatalf("QueueCapacity = %d，期望 32", stats.QueueCapacity)
	}
	if stats.QueueDepth != 0 {
		t.Fatalf("QueueDepth = %d，期望 0", stats.QueueDepth)
	}
	if stats.AverageWriteLatency < 0 {
		t.Fatalf("AverageWriteLatency = %s，不应为负", stats.AverageWriteLatency)
	}
}
