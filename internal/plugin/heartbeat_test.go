package plugin

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// helperPluginEnv 是假插件子进程的开关：测试通过 ExtraEnv 注入，
// 此时 TestHelperPlugin 不再 Skip，而是扮演插件进程。
const helperPluginEnv = "LOCKCHAIN_TEST_HELPER_PLUGIN"

// TestHelperPlugin 不是普通测试：当被测试拉起的子进程执行到这里时，
// 它扮演一个“握手成功但永远不回 pong”的假插件，用于验证健康检查超时。
func TestHelperPlugin(t *testing.T) {
	if os.Getenv(helperPluginEnv) == "" {
		t.Skip("仅供子进程扮演假插件")
	}
	ready, _ := json.Marshal(map[string]any{
		"v":    1,
		"type": "ready",
		"id":   "r1",
		"payload": map[string]any{
			"plugin":  "helper-no-pong",
			"version": "0.0.1",
		},
	})
	fmt.Fprintln(os.Stdout, string(ready))
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		var m map[string]any
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			continue
		}
		// hello 照单全收，ping 故意不回，shutdown 则退出。
		if m["type"] == "shutdown" {
			return
		}
	}
}

func waitForCondition(timeout time.Duration, cond func() bool) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return cond()
}

func TestHeartbeatTimeoutMarksLostAndKillsTree(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// 入口边界要求可执行文件位于插件目录内：用测试二进制所在目录作插件目录，
	// 命令写相对名，避免绝对路径被拒绝。
	m := Manifest{
		Name:  "helper-no-pong",
		Dir:   filepath.Dir(exe),
		Entry: Entry{Command: []string{filepath.Base(exe), "-test.run=TestHelperPlugin"}},
	}
	opts := Options{
		QueueSize:         16,
		EnqueueTimeout:    time.Second,
		WriteTimeout:      time.Second,
		HeartbeatInterval: 50 * time.Millisecond,
		HeartbeatTimeout:  300 * time.Millisecond,
		ExtraEnv:          map[string]string{helperPluginEnv: "1"},
	}
	running, err := StartWithOptions(m, opts, nil, nil)
	if err != nil {
		t.Fatalf("StartWithOptions() error = %v", err)
	}
	defer running.Stop()

	if !waitForCondition(8*time.Second, running.Crashed) {
		t.Fatal("心跳超时后插件未被标记失联")
	}
	msg := running.CrashError()
	if !strings.Contains(msg, "心跳") && !strings.Contains(msg, "pong") {
		t.Fatalf("失联原因 = %q，期望提及心跳/pong", msg)
	}
	stats := running.Stats()
	if stats.HeartbeatFailures == 0 {
		t.Fatal("HeartbeatFailures = 0，期望心跳失败被计数")
	}
	if stats.HeartbeatsSent == 0 {
		t.Fatal("HeartbeatsSent = 0，期望至少发出过 ping")
	}
	if stats.HeartbeatsAcked != 0 {
		t.Fatalf("HeartbeatsAcked = %d，假插件从不回 pong，期望 0", stats.HeartbeatsAcked)
	}
	// 读循环退出意味着子进程已被 Wait 回收，即进程树终止完成。
	select {
	case <-running.done:
	case <-time.After(5 * time.Second):
		t.Fatal("失联后读循环未退出，进程树可能残留")
	}
}

func TestHeartbeatWithEchoPluginReportsStats(t *testing.T) {
	m := buildEchoPluginManifest(t)
	opts := DefaultOptions()
	opts.HeartbeatInterval = 100 * time.Millisecond
	opts.HeartbeatTimeout = 2 * time.Second
	running, err := StartWithOptions(m, opts, nil, nil)
	if err != nil {
		t.Fatalf("StartWithOptions() error = %v", err)
	}
	defer running.Stop()

	// 心跳正常时应持续收到 pong。
	if !waitForCondition(5*time.Second, func() bool {
		return running.Stats().HeartbeatsAcked >= 2
	}) {
		t.Fatalf("未收到 pong，统计=%+v", running.Stats())
	}
	// 心跳并存时数据通路仍可用。
	if err := running.SendEvent(map[string]string{"id": "stats-probe"}); err != nil {
		t.Fatalf("SendEvent() error = %v", err)
	}
	stats := running.Stats()
	if running.Crashed() {
		t.Fatalf("健康插件被误判崩溃：%s", running.CrashError())
	}
	if stats.EventsSent < 1 {
		t.Fatalf("EventsSent = %d，期望 >= 1", stats.EventsSent)
	}
	if stats.EventsDropped != 0 {
		t.Fatalf("EventsDropped = %d，期望 0", stats.EventsDropped)
	}
	if stats.QueueCapacity != DefaultQueueSize {
		t.Fatalf("QueueCapacity = %d，期望 %d", stats.QueueCapacity, DefaultQueueSize)
	}
	if stats.QueueDepth != 0 {
		t.Fatalf("QueueDepth = %d，期望已排空为 0", stats.QueueDepth)
	}
	if stats.LastHeartbeatAt.IsZero() {
		t.Fatal("LastHeartbeatAt 为零值，期望收到 pong 后被刷新")
	}
	if stats.AverageWriteLatency < 0 {
		t.Fatalf("AverageWriteLatency = %s，不应为负", stats.AverageWriteLatency)
	}
}
