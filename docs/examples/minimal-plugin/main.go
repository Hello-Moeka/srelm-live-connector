package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	protocolVersion = 1
	maxLineBytes    = 1 << 20
	maxSeenIDs      = 1024
	pluginName      = "minimal-plugin"
	pluginVersion   = "0.1.0"
)

type message struct {
	Version int             `json:"v"`
	Type    string          `json:"type"`
	ID      string          `json:"id,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

type plugin struct {
	outMu    sync.Mutex
	out      *bufio.Writer
	dataDir  string
	step     int64
	announce bool
	count    int64
	seenSet  map[string]struct{}
	seenList []string
}

type config struct {
	Step     int64 `json:"step"`
	Announce bool  `json:"announce"`
}

func main() {
	p := newPlugin(os.Stdout, os.Getenv("SRELM_PLUGIN_DATA_DIR"))
	if err := p.loadConfig(); err != nil {
		_ = p.log("warn", err.Error())
	}
	if err := p.send("ready", "r1", map[string]any{
		"plugin":  pluginName,
		"version": pluginVersion,
	}); err != nil {
		os.Exit(1)
	}

	if err := p.runLoop(os.Stdin); err != nil {
		_ = p.log("error", "stdin closed: "+err.Error())
	}
}

func newPlugin(out io.Writer, dataDir string) *plugin {
	return &plugin{
		out:      bufio.NewWriterSize(out, 64*1024),
		dataDir:  dataDir,
		step:     1,
		announce: true,
		seenSet:  make(map[string]struct{}),
	}
}

func (p *plugin) runLoop(r io.Reader) error {
	// Fast-path ping handling: read loop answers pong directly so slow business
	// commands can never block base heartbeat checks. Commands and events use
	// separate queues with command priority so event floods cannot drop commands.
	commandCh := make(chan message, 64)
	eventCh := make(chan message, 256)
	doneCh := make(chan struct{})
	go func() {
		defer close(doneCh)
		cmdQ := commandCh
		evQ := eventCh
		for cmdQ != nil || evQ != nil {
			if cmdQ != nil {
				select {
				case msg, ok := <-cmdQ:
					if !ok {
						cmdQ = nil
						continue
					}
					if herr := p.handle(msg); herr != nil {
						_ = p.log("error", herr.Error())
					}
					continue
				default:
				}
			}
			select {
			case msg, ok := <-cmdQ:
				if !ok {
					cmdQ = nil
					continue
				}
				if herr := p.handle(msg); herr != nil {
					_ = p.log("error", herr.Error())
				}
			case msg, ok := <-evQ:
				if !ok {
					evQ = nil
					continue
				}
				if herr := p.handle(msg); herr != nil {
					_ = p.log("error", herr.Error())
				}
			}
		}
	}()
	finish := func() {
		close(commandCh)
		close(eventCh)
		select {
		case <-doneCh:
		case <-time.After(1 * time.Second):
		}
	}

	reader := bufio.NewReaderSize(r, 64*1024)
	for {
		raw, tooLong, err := readLineBounded(reader)
		if len(raw) > 0 || tooLong {
			trimmed := bytes.TrimSpace(bytes.TrimRight(raw, "\r\n"))
			if tooLong {
				_ = p.log("warn", fmt.Sprintf("line exceeds %d bytes, skipped", maxLineBytes))
			} else if len(trimmed) > 0 {
				var msg message
				if uerr := json.Unmarshal(trimmed, &msg); uerr != nil {
					_ = p.log("warn", "invalid JSON line: "+uerr.Error())
				} else if msg.Version != protocolVersion || msg.Type == "" {
					_ = p.log("warn", "unsupported protocol envelope, skipped")
				} else {
					switch msg.Type {
					case "ping":
						if herr := p.send("pong", msg.ID, nil); herr != nil {
							_ = p.log("error", herr.Error())
						}
					case "shutdown":
						finish()
						return nil
					case "command":
						select {
						case commandCh <- msg:
						default:
							_ = p.log("warn", "command queue full, dropped: "+msg.ID)
							_ = p.send("action", msg.ID, map[string]any{"error": "command queue full"})
						}
					case "event":
						select {
						case eventCh <- msg:
						default:
							_ = p.log("warn", "event queue full, dropped: "+msg.ID)
						}
					default:
						select {
						case commandCh <- msg:
						default:
							_ = p.log("warn", "message queue full, dropped: "+msg.Type)
						}
					}
				}
			}
		}
		if err != nil {
			finish()
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

func readLineBounded(reader *bufio.Reader) ([]byte, bool, error) {
	const maxRawLineBytes = maxLineBytes + 2 // 允许行尾 \r\n 不挤占 JSON 有效载荷上限
	line := make([]byte, 0, 4096)
	tooLong := false
	for {
		fragment, err := reader.ReadSlice('\n')
		if !tooLong && len(fragment) > 0 {
			if len(line)+len(fragment) > maxRawLineBytes {
				tooLong = true
				line = nil
			} else {
				line = append(line, fragment...)
			}
		}
		switch err {
		case nil:
			trimmed := bytes.TrimRight(line, "\r\n")
			if !tooLong && len(trimmed) > maxLineBytes {
				return nil, true, nil
			}
			return trimmed, tooLong, nil
		case bufio.ErrBufferFull:
			continue
		default:
			trimmed := bytes.TrimRight(line, "\r\n")
			if !tooLong && len(trimmed) > maxLineBytes {
				return nil, true, err
			}
			return trimmed, tooLong, err
		}
	}
}

func (p *plugin) markSeen(id string) bool {
	if _, exists := p.seenSet[id]; exists {
		return false
	}
	if len(p.seenList) >= maxSeenIDs {
		oldest := p.seenList[0]
		p.seenList = p.seenList[1:]
		delete(p.seenSet, oldest)
	}
	p.seenSet[id] = struct{}{}
	p.seenList = append(p.seenList, id)
	return true
}

func (p *plugin) handle(msg message) error {
	switch msg.Type {
	case "hello":
		return nil
	case "event":
		return p.handleEvent(msg)
	case "command":
		return p.handleCommand(msg)
	case "ping":
		return p.send("pong", msg.ID, nil)
	case "shutdown":
		return nil
	default:
		return nil
	}
}

func (p *plugin) handleEvent(msg message) error {
	var event struct {
		SchemaVersion int            `json:"schemaVersion"`
		ID            string         `json:"id"`
		Kind          string         `json:"kind"`
		Data          map[string]any `json:"data"`
	}
	if err := json.Unmarshal(msg.Payload, &event); err != nil {
		return fmt.Errorf("decode event: %w", err)
	}
	if event.SchemaVersion != 1 {
		return fmt.Errorf("unsupported schema version: %d", event.SchemaVersion)
	}
	if strings.TrimSpace(event.ID) == "" {
		return errors.New("event id is empty")
	}
	if !p.markSeen(event.ID) {
		return nil
	}

	switch event.Kind {
	case "gift":
		if name, _ := event.Data["giftName"].(string); strings.TrimSpace(name) == "" {
			return errors.New("giftName is empty")
		}
		quantity, ok := positiveInteger(event.Data["quantity"])
		if !ok {
			return errors.New("quantity must be a positive integer")
		}
		if _, ok := nonNegativeNumber(event.Data["unitPrice"]); !ok {
			return errors.New("unitPrice must be a non-negative number")
		}
		p.count += p.step * quantity
	case "danmu":
		text, _ := event.Data["text"].(string)
		if strings.TrimSpace(text) == "" {
			return errors.New("text is empty")
		}
		if strings.Contains(text, "加一") {
			p.count += p.step
		}
	default:
		_ = p.log("warn", "unsupported event kind: "+event.Kind)
	}
	if p.announce {
		_ = p.log("info", "event handled: "+event.Kind)
	}
	return p.send("action", msg.ID, map[string]any{"count": p.count})
}

func (p *plugin) handleCommand(msg message) error {
	var command struct {
		Cmd string `json:"cmd"`
	}
	if err := json.Unmarshal(msg.Payload, &command); err != nil {
		_ = p.send("action", msg.ID, map[string]any{"error": "decode command: " + err.Error()})
		return fmt.Errorf("decode command: %w", err)
	}

	switch command.Cmd {
	case "add":
		p.count += p.step
	case "reset":
		p.count = 0
	case "reload-config":
		if err := p.loadConfig(); err != nil {
			return p.send("action", msg.ID, map[string]any{
				"applied": false,
				"error":   err.Error(),
			})
		}
		return p.send("action", msg.ID, map[string]any{"applied": true})
	case "scan-targets":
		return p.send("action", msg.ID, map[string]any{
			"options": map[string]any{
				"target": []string{"Window A", "Window B"},
			},
		})
	}
	return p.send("action", msg.ID, map[string]any{"count": p.count})
}

func (p *plugin) loadConfig() error {
	if strings.TrimSpace(p.dataDir) == "" {
		return nil
	}
	path := filepath.Join(p.dataDir, "config.json")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read config: %w", err)
	}

	next := config{Step: p.step, Announce: p.announce}
	if err := json.Unmarshal(data, &next); err != nil {
		bakPath := fmt.Sprintf("%s.corrupt-%d.bak", path, time.Now().UnixNano())
		if rerr := os.Rename(path, bakPath); rerr == nil {
			return fmt.Errorf("decode config (backed up to %s): %w", filepath.Base(bakPath), err)
		}
		return fmt.Errorf("decode config: %w", err)
	}
	if next.Step < 1 || next.Step > 100 {
		return fmt.Errorf("config step must be between 1 and 100")
	}
	p.step = next.Step
	p.announce = next.Announce
	return nil
}

func (p *plugin) send(kind, id string, payload any) error {
	msg := message{
		Version: protocolVersion,
		Type:    kind,
		ID:      id,
	}
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		msg.Payload = data
	}
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	if len(data) > maxLineBytes {
		return fmt.Errorf("protocol line too long: %d bytes", len(data))
	}
	p.outMu.Lock()
	defer p.outMu.Unlock()
	if _, err := p.out.Write(append(data, '\n')); err != nil {
		return err
	}
	return p.out.Flush()
}

func (p *plugin) log(level, text string) error {
	id := "log-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	return p.send("log", id, map[string]any{
		"level": level,
		"msg":   text,
	})
}

func positiveInteger(value any) (int64, bool) {
	switch typed := value.(type) {
	case float64:
		if !math.IsNaN(typed) && !math.IsInf(typed, 0) && typed > 0 && typed <= float64(math.MaxInt32) && math.Trunc(typed) == typed {
			return int64(typed), true
		}
	case float32:
		v := float64(typed)
		if !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0 && v <= float64(math.MaxInt32) && math.Trunc(v) == v {
			return int64(v), true
		}
	case int:
		if typed > 0 && typed <= math.MaxInt32 {
			return int64(typed), true
		}
	case int64:
		if typed > 0 && typed <= math.MaxInt32 {
			return typed, true
		}
	case json.Number:
		number, err := typed.Int64()
		if err == nil && number > 0 && number <= math.MaxInt32 {
			return number, true
		}
	}
	return 0, false
}

func nonNegativeNumber(value any) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, !math.IsNaN(typed) && !math.IsInf(typed, 0) && typed >= 0
	case float32:
		v := float64(typed)
		return v, !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0
	case int:
		return float64(typed), typed >= 0
	case int64:
		return float64(typed), typed >= 0
	case json.Number:
		number, err := typed.Float64()
		return number, err == nil && !math.IsNaN(number) && !math.IsInf(number, 0) && number >= 0
	default:
		return 0, false
	}
}
