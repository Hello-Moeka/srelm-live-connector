package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
)

const (
	pluginName      = "srelm-copybook"
	pluginVersion   = "1.0.0"
	maxIPCLineBytes = 1 << 20 // 1 MiB strict limit
)

// Tolerant IPC envelope: never DisallowUnknownFields
type ipcEnvelope struct {
	V       int             `json:"v"`
	Type    string          `json:"type"`
	ID      string          `json:"id"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

type ipcCommandPayload struct {
	Cmd   string          `json:"cmd"`
	Value json.RawMessage `json:"value,omitempty"`
	Rule  json.RawMessage `json:"rule,omitempty"`
	Input json.RawMessage `json:"input,omitempty"`
}

type IPCWriter struct {
	mu sync.Mutex
	w  *bufio.Writer
}

func NewIPCWriter(out io.Writer) *IPCWriter {
	return &IPCWriter{w: bufio.NewWriterSize(out, 32*1024)}
}

func (iw *IPCWriter) WriteMessage(msgType, id string, payload any) error {
	msg := struct {
		V       int    `json:"v"`
		Type    string `json:"type"`
		ID      string `json:"id"`
		Payload any    `json:"payload,omitempty"`
	}{
		V:       1,
		Type:    msgType,
		ID:      id,
		Payload: payload,
	}
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	if len(data) >= maxIPCLineBytes {
		return fmt.Errorf("ipc message too large: %d bytes", len(data))
	}
	iw.mu.Lock()
	defer iw.mu.Unlock()
	if _, err := iw.w.Write(data); err != nil {
		return err
	}
	if err := iw.w.WriteByte('\n'); err != nil {
		return err
	}
	return iw.w.Flush()
}

func (iw *IPCWriter) SendReady() error {
	return iw.WriteMessage("ready", "ready-1", map[string]any{
		"plugin":  pluginName,
		"version": pluginVersion,
	})
}

func (iw *IPCWriter) SendPong(id string) error {
	return iw.WriteMessage("pong", id, nil)
}

func (iw *IPCWriter) SendLog(level, msg string) {
	if level == "" {
		level = "info"
	}
	runes := []rune(msg)
	if len(runes) > 3800 {
		msg = string(runes[:3800]) + "..."
	}
	_ = iw.WriteMessage("log", newShortID("log"), map[string]any{
		"level": level,
		"msg":   msg,
	})
}

func (iw *IPCWriter) SendAction(id string, payload any) {
	if id == "" {
		id = newShortID("state")
	}
	_ = iw.WriteMessage("action", id, payload)
}

type StatusThrottle struct {
	writer   *IPCWriter
	provider func() map[string]any
	trigger  chan struct{}
	stop     chan struct{}
	done     chan struct{}
}

func NewStatusThrottle(writer *IPCWriter, provider func() map[string]any) *StatusThrottle {
	st := &StatusThrottle{
		writer:   writer,
		provider: provider,
		trigger:  make(chan struct{}, 1),
		stop:     make(chan struct{}),
		done:     make(chan struct{}),
	}
	go st.loop()
	return st
}

func (st *StatusThrottle) Trigger() {
	select {
	case st.trigger <- struct{}{}:
	default:
	}
}

func (st *StatusThrottle) FlushNow() {
	if st.writer == nil || st.provider == nil {
		return
	}
	st.writer.SendAction(newShortID("state"), st.provider())
}

func (st *StatusThrottle) Stop() {
	close(st.stop)
	<-st.done
}

func (st *StatusThrottle) loop() {
	defer close(st.done)
	var timer *time.Timer
	var timerCh <-chan time.Time
	for {
		select {
		case <-st.stop:
			if timer != nil {
				timer.Stop()
			}
			return
		case <-st.trigger:
			if timer == nil {
				timer = time.NewTimer(200 * time.Millisecond)
				timerCh = timer.C
			}
		case <-timerCh:
			timer = nil
			timerCh = nil
			st.FlushNow()
		}
	}
}

type ProtocolLoopCallbacks struct {
	Manager          *CopybookManager
	Writer           *IPCWriter
	Status           *StatusThrottle
	OnReloadConfig   func()
	OnOpenWindow     func()
	OnToggleTopmost  func() bool
	OnShutdownSignal func()
	IgnoreEOF        bool
}

// RunProtocolLoop reads stdin line-by-line until shutdown or EOF.
// Ping is answered immediately in the reader loop without acquiring slow locks.
func RunProtocolLoop(in io.Reader, cb ProtocolLoopCallbacks) {
	reader := bufio.NewReaderSize(in, 64*1024)
	for {
		line, isPrefix, err := readBoundedLine(reader, maxIPCLineBytes)
		if isPrefix {
			if cb.Writer != nil {
				cb.Writer.SendLog("warn", "dropped oversized ipc line (> 1 MiB)")
			}
			continue
		}
		if err != nil {
			if err == io.EOF {
				if cb.IgnoreEOF {
					return
				}
				if cb.OnShutdownSignal != nil {
					cb.OnShutdownSignal()
				}
				return
			}
			if cb.Writer != nil {
				cb.Writer.SendLog("warn", fmt.Sprintf("ipc read error: %v", err))
			}
			if cb.OnShutdownSignal != nil {
				cb.OnShutdownSignal()
			}
			return
		}

		trimmed := strings.TrimSpace(string(line))
		if trimmed == "" {
			continue
		}

		var env ipcEnvelope
		if err := json.Unmarshal([]byte(trimmed), &env); err != nil {
			if cb.Writer != nil {
				cb.Writer.SendLog("warn", fmt.Sprintf("invalid ipc json: %v", err))
			}
			continue
		}

		switch env.Type {
		case "ping":
			if cb.Writer != nil {
				_ = cb.Writer.SendPong(env.ID)
			}
		case "hello":
			// Diagnostic handshake only; never reject newer base versions.
		case "shutdown":
			if cb.OnShutdownSignal != nil {
				cb.OnShutdownSignal()
			}
			return
		case "event":
			var ev InboundEvent
			if err := json.Unmarshal(env.Payload, &ev); err != nil {
				if cb.Writer != nil {
					cb.Writer.SendLog("warn", fmt.Sprintf("invalid event payload: %v", err))
				}
				continue
			}
			if cb.Manager != nil {
				cb.Manager.ProcessInboundEvent(ev)
			}
		case "command":
			handleCommand(env.ID, env.Payload, cb)
		default:
			// Ignore unknown future message types cleanly (Tolerant Reader)
		}
	}
}

func handleCommand(reqID string, rawPayload json.RawMessage, cb ProtocolLoopCallbacks) {
	var cmd ipcCommandPayload
	if err := json.Unmarshal(rawPayload, &cmd); err != nil {
		if cb.Writer != nil {
			cb.Writer.SendLog("warn", fmt.Sprintf("invalid command payload: %v", err))
		}
		return
	}

	switch cmd.Cmd {
	case "reload-config":
		if cb.OnReloadConfig != nil {
			cb.OnReloadConfig()
		}
		if cb.Status != nil {
			cb.Status.FlushNow()
		}
	case "reload-rules":
		if cb.Manager == nil {
			return
		}
		if err := cb.Manager.ReloadRulesFromDisk(); err != nil {
			if cb.Writer != nil {
				cb.Writer.SendAction(reqID, map[string]any{
					"eventRules": map[string]any{
						"ok":    false,
						"error": err.Error(),
					},
				})
			}
			return
		}
		if cb.Writer != nil {
			cb.Writer.SendAction(reqID, map[string]any{
				"eventRules": map[string]any{"ok": true},
			})
		}
	case "test-rules":
		if cb.Manager == nil || cb.Writer == nil {
			return
		}
		var rule Rule
		if err := json.Unmarshal(cmd.Rule, &rule); err != nil {
			cb.Writer.SendAction(reqID, map[string]any{
				"eventRules": map[string]any{"ok": false, "error": err.Error()},
			})
			return
		}
		var input RuleTestInput
		if len(cmd.Input) > 0 {
			_ = json.Unmarshal(cmd.Input, &input)
		}
		res := cb.Manager.TestRule(rule, input)
		cb.Writer.SendAction(reqID, map[string]any{
			"result": res,
		})
	case "open-window":
		if cb.OnOpenWindow != nil {
			cb.OnOpenWindow()
		}
		if cb.Status != nil {
			cb.Status.FlushNow()
		}
	case "toggle-topmost":
		if cb.OnToggleTopmost != nil {
			cb.OnToggleTopmost()
		}
		if cb.Status != nil {
			cb.Status.FlushNow()
		}
	case "clear-queue":
		if cb.Manager != nil {
			cb.Manager.ClearQueue()
		}
		if cb.Status != nil {
			cb.Status.FlushNow()
		}
	default:
		if cb.Writer != nil {
			cb.Writer.SendLog("info", fmt.Sprintf("ignored unknown command: %s", cmd.Cmd))
		}
	}
}

// readBoundedLine reads up to maxBytes until '\n'. If a line exceeds maxBytes,
// it discards the remainder of that line and returns isPrefix=true without crashing.
func readBoundedLine(r *bufio.Reader, maxBytes int) ([]byte, bool, error) {
	var buf []byte
	for {
		frag, err := r.ReadSlice('\n')
		if len(frag) > 0 {
			if len(buf)+len(frag) > maxBytes {
				// Discard until '\n' or error
				for err == bufio.ErrBufferFull {
					_, err = r.ReadSlice('\n')
				}
				return nil, true, nil
			}
			buf = append(buf, frag...)
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		if err != nil {
			if err == io.EOF && len(buf) > 0 {
				return buf, false, nil
			}
			return nil, false, err
		}
		return buf, false, nil
	}
}
