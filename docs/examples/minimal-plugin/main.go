package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	protocolVersion = 1
	maxLineBytes    = 1 << 20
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
	out      *bufio.Writer
	dataDir  string
	step     int64
	announce bool
	count    int64
}

type config struct {
	Step     int64 `json:"step"`
	Announce bool  `json:"announce"`
}

func main() {
	p := &plugin{
		out:      bufio.NewWriterSize(os.Stdout, 64*1024),
		dataDir:  os.Getenv("SRELM_PLUGIN_DATA_DIR"),
		step:     1,
		announce: true,
	}
	if err := p.loadConfig(); err != nil {
		_ = p.log("warn", err.Error())
	}
	if err := p.send("ready", "r1", map[string]any{
		"plugin":  pluginName,
		"version": pluginVersion,
	}); err != nil {
		os.Exit(1)
	}

	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 64*1024), maxLineBytes)
	for scanner.Scan() {
		var msg message
		if err := json.Unmarshal(scanner.Bytes(), &msg); err != nil {
			_ = p.log("warn", "invalid JSON line: "+err.Error())
			continue
		}
		if err := p.handle(msg); err != nil {
			_ = p.log("error", err.Error())
		}
		if msg.Type == "shutdown" {
			return
		}
	}
	if err := scanner.Err(); err != nil && !errors.Is(err, os.ErrClosed) {
		_ = p.log("error", "stdin closed: "+err.Error())
	}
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
		if typed > 0 && typed == float64(int64(typed)) {
			return int64(typed), true
		}
	case float32:
		if typed > 0 && typed == float32(int64(typed)) {
			return int64(typed), true
		}
	case int:
		if typed > 0 {
			return int64(typed), true
		}
	case int64:
		if typed > 0 {
			return typed, true
		}
	case json.Number:
		number, err := typed.Int64()
		if err == nil && number > 0 {
			return number, true
		}
	}
	return 0, false
}

func nonNegativeNumber(value any) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, typed >= 0
	case float32:
		return float64(typed), typed >= 0
	case int:
		return float64(typed), typed >= 0
	case int64:
		return float64(typed), typed >= 0
	case json.Number:
		number, err := typed.Float64()
		return number, err == nil && number >= 0
	default:
		return 0, false
	}
}
