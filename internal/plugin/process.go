package plugin

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"lockchain-base/internal/ipc"
)

type Running struct {
	Manifest Manifest
	Cmd      *exec.Cmd
	Stdin    io.WriteCloser

	OnAction func(plugin, messageID string, payload []byte)
	OnLog    func(plugin string, payload []byte)
	OnExit   func(plugin string, err error)

	writeMu  sync.Mutex
	mu       sync.RWMutex
	crashed  bool
	crashErr string
	stopping bool
	done     chan struct{}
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

func Start(m Manifest) (*Running, error) {
	if len(m.Entry.Command) == 0 {
		return nil, fmt.Errorf("空启动命令")
	}
	bin := resolveEntryCommand(m)
	c := exec.Command(bin, m.Entry.Command[1:]...)
	if m.Entry.Workdir != "" {
		c.Dir = resolveWorkdir(m)
	} else if m.Dir != "" {
		c.Dir = m.Dir
	}
	stdin, err := c.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := c.StdoutPipe()
	if err != nil {
		return nil, err
	}
	c.Stderr = os.Stderr
	if err := c.Start(); err != nil {
		return nil, err
	}

	r := &Running{
		Manifest: m,
		Cmd:      c,
		Stdin:    stdin,
		done:     make(chan struct{}),
	}
	ready := make(chan error, 1)
	go r.readProtocol(stdout, ready)

	select {
	case err := <-ready:
		if err != nil {
			_ = c.Process.Kill()
			return r, err
		}
		return r, nil
	case <-time.After(5 * time.Second):
		_ = c.Process.Kill()
		return r, fmt.Errorf("握手超时")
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

	_ = r.writeMessage(ipc.Message{
		Type:    "hello",
		ID:      "hello-1",
		Payload: ipc.MustPayload(map[string]any{"base": "1.0.0", "protocol": 1}),
	})

	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 64*1024), ipc.MaxLineBytes)
	for sc.Scan() {
		msg, err := ipc.DecodeLine(sc.Bytes())
		if err != nil {
			if !readySent {
				sendReady(err)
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
			fmt.Fprintf(os.Stderr, "[%s] action %s\n", r.Manifest.Name, string(msg.Payload))
		case "log":
			if r.OnLog != nil {
				r.OnLog(r.Manifest.Name, append([]byte(nil), msg.Payload...))
			}
			fmt.Fprintf(os.Stderr, "[%s] log %s\n", r.Manifest.Name, string(msg.Payload))
		case "pong":
		}
	}

	waitErr := r.Cmd.Wait()
	if !readySent {
		if waitErr == nil {
			waitErr = fmt.Errorf("插件在握手前退出")
		}
		sendReady(waitErr)
	}
	r.markCrashed(waitErr)
	if r.OnExit != nil {
		r.OnExit(r.Manifest.Name, waitErr)
	}
	close(r.done)
}

func (r *Running) SendEvent(payload any) error {
	if r.Crashed() {
		return fmt.Errorf("插件已崩溃")
	}
	b, _ := json.Marshal(payload)
	return r.writeMessage(ipc.Message{
		Type:    "event",
		ID:      fmt.Sprintf("ev-%d", time.Now().UnixNano()),
		Payload: b,
	})
}

func (r *Running) SendCommand(cmd string) error {
	return r.SendCommandWithID(cmd, cmd)
}

func (r *Running) SendCommandWithID(cmd, id string) error {
	if r.Crashed() {
		return fmt.Errorf("plugin crashed")
	}
	if id == "" {
		id = cmd
	}
	return r.writeMessage(ipc.Message{
		Type:    "command",
		ID:      id,
		Payload: ipc.MustPayload(map[string]any{"cmd": cmd}),
	})
}

func (r *Running) writeMessage(message ipc.Message) error {
	r.writeMu.Lock()
	defer r.writeMu.Unlock()

	r.mu.RLock()
	unavailable := r.stopping || r.crashed
	r.mu.RUnlock()
	if unavailable {
		return fmt.Errorf("插件已停止")
	}
	return ipc.Encode(r.Stdin, message)
}

func (r *Running) Stop() {
	if r == nil || r.Cmd == nil || r.Cmd.Process == nil {
		return
	}

	r.mu.Lock()
	if r.stopping {
		r.mu.Unlock()
		<-r.done
		return
	}
	r.stopping = true
	done := r.done
	r.mu.Unlock()

	r.writeMu.Lock()
	_ = ipc.Encode(r.Stdin, ipc.Message{Type: "shutdown", ID: "bye"})
	_ = r.Stdin.Close()
	r.writeMu.Unlock()

	select {
	case <-done:
		return
	case <-time.After(2 * time.Second):
		_ = r.Cmd.Process.Kill()
	}

	select {
	case <-done:
	case <-time.After(2 * time.Second):
	}
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func resolveEntryCommand(m Manifest) string {
	bin := m.Entry.Command[0]
	if filepath.IsAbs(bin) {
		return bin
	}
	if full := filepath.Join(m.Dir, bin); fileExists(full) {
		if abs, err := filepath.Abs(full); err == nil {
			return abs
		}
	}
	return bin
}

func resolveWorkdir(m Manifest) string {
	workdir := m.Entry.Workdir
	if filepath.IsAbs(workdir) {
		return workdir
	}
	if full := filepath.Join(m.Dir, workdir); full != "" {
		if abs, err := filepath.Abs(full); err == nil {
			return abs
		}
	}
	return workdir
}
