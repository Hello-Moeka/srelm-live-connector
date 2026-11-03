package plugin

import (
	"io"
	"sync"
	"testing"
)

// TestConcurrentEnsureWriterAndSnapshotNoRace 让多个 goroutine 同时走
// 首次 Send（并发创建单写者）、读统计与读配置快照。
// 在 -race 下运行，用于回归 Running.ensureWriter 与 enqueueAndWait 的数据竞争。
func TestConcurrentEnsureWriterAndSnapshotNoRace(t *testing.T) {
	reader, writer := io.Pipe()
	running := &Running{Stdin: writer}
	go func() {
		buf := make([]byte, 64*1024)
		for {
			if _, err := reader.Read(buf); err != nil {
				return
			}
		}
	}()

	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 25; j++ {
				_ = running.SendCommand("reload-config")
				_ = running.Stats()
				_ = running.snapshotOpts()
			}
		}()
	}
	wg.Wait()
	running.Stop()
	_ = reader.Close()
}
