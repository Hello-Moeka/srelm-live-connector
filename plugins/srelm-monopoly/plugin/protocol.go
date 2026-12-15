package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	protocolVersion = 1
	maxIPCLineBytes = 1 << 20
)

type ipcMessage struct {
	V       int             `json:"v"`
	Type    string          `json:"type"`
	ID      string          `json:"id,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

type pluginEvent struct {
	SchemaVersion int            `json:"schemaVersion"`
	ID            string         `json:"id"`
	Kind          string         `json:"kind"`
	Source        string         `json:"source"`
	TS            string         `json:"ts"`
	Room          string         `json:"room,omitempty"`
	User          *pluginUser    `json:"user,omitempty"`
	Data          map[string]any `json:"data"`
}

type pluginUser struct {
	UID   int64  `json:"uid"`
	Uname string `json:"uname"`
	Face  string `json:"face,omitempty"`
}

type pluginCommand struct {
	Cmd string `json:"cmd"`
}

func validatePluginEvent(ev pluginEvent) error {
	if ev.SchemaVersion != 1 {
		return fmt.Errorf("unsupported schemaVersion: %d", ev.SchemaVersion)
	}
	if strings.TrimSpace(ev.ID) == "" {
		return fmt.Errorf("missing id")
	}
	if strings.TrimSpace(ev.Kind) == "" {
		return fmt.Errorf("missing kind")
	}
	if ev.Data == nil {
		return fmt.Errorf("missing data")
	}
	if ev.Kind == "gift" {
		giftName, ok := ev.Data["giftName"].(string)
		if !ok || strings.TrimSpace(giftName) == "" {
			return fmt.Errorf("missing data.giftName")
		}
		if _, err := parseGiftQuantity(ev.Data); err != nil {
			return err
		}
	}
	return nil
}

func parseGiftQuantity(data map[string]any) (int64, error) {
	raw, exists := data["quantity"]
	if !exists {
		return 0, fmt.Errorf("missing data.quantity")
	}
	var val float64
	switch typed := raw.(type) {
	case json.Number:
		n, err := typed.Float64()
		if err != nil {
			return 0, fmt.Errorf("data.quantity must be a number")
		}
		val = n
	case float64:
		val = typed
	case float32:
		val = float64(typed)
	case int:
		val = float64(typed)
	case int64:
		val = float64(typed)
	default:
		return 0, fmt.Errorf("data.quantity must be a number")
	}
	if math.IsNaN(val) || math.IsInf(val, 0) || math.Trunc(val) != val {
		return 0, fmt.Errorf("data.quantity must be an integer")
	}
	if val < 1 || val > float64(math.MaxInt32) {
		return 0, fmt.Errorf("data.quantity out of range: %v", val)
	}
	return int64(val), nil
}

var stdoutMu sync.Mutex

func mustPayload(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

func emitIPC(w io.Writer, msg ipcMessage) error {
	msg.V = protocolVersion
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	if len(data) > maxIPCLineBytes {
		return fmt.Errorf("ipc line exceeds 1 MiB: %d", len(data))
	}
	stdoutMu.Lock()
	defer stdoutMu.Unlock()
	_, err = fmt.Fprintln(w, string(data))
	return err
}

func emitStdout(msg ipcMessage) error {
	return emitIPC(os.Stdout, msg)
}

func emitReady(pluginName, version string) error {
	return emitStdout(ipcMessage{
		Type:    "ready",
		ID:      fmt.Sprintf("ready-%d", time.Now().UnixNano()),
		Payload: mustPayload(map[string]any{"plugin": pluginName, "version": version}),
	})
}

func emitLog(level, message string) {
	_ = emitStdout(ipcMessage{
		Type: "log",
		ID:   fmt.Sprintf("log-%d", time.Now().UnixNano()),
		Payload: mustPayload(map[string]any{
			"level": level,
			"msg":   message,
		}),
	})
}

func emitAction(id string, payload map[string]any) error {
	if id == "" {
		id = fmt.Sprintf("state-%d", time.Now().UnixNano())
	}
	return emitStdout(ipcMessage{
		Type:    "action",
		ID:      id,
		Payload: mustPayload(payload),
	})
}

func scanIPCLines(r io.Reader, handle func(ipcMessage) error) error {
	reader := bufio.NewReaderSize(r, 64*1024)
	for {
		raw, tooLong, err := readBoundedLine(reader)
		if len(raw) > 0 {
			trimmed := bytes.TrimSpace(bytes.TrimRight(raw, "\r\n"))
			if len(trimmed) > 0 {
				if tooLong {
					emitLog("warn", "收到超过 1 MiB 的 IPC 行，已跳过")
				} else {
					var msg ipcMessage
					if uerr := json.Unmarshal(trimmed, &msg); uerr != nil || msg.V != protocolVersion || msg.Type == "" {
						emitLog("warn", "收到无效 IPC 行，已跳过")
					} else if herr := handle(msg); herr != nil {
						return herr
					}
				}
			}
		} else if tooLong {
			emitLog("warn", "收到超过 1 MiB 的 IPC 行，已跳过")
		}

		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
	}
}

func readBoundedLine(reader *bufio.Reader) ([]byte, bool, error) {
	line := make([]byte, 0, 4096)
	tooLong := false
	for {
		fragment, err := reader.ReadSlice('\n')
		if !tooLong && len(fragment) > 0 {
			if len(line)+len(fragment) > maxIPCLineBytes {
				tooLong = true
				line = nil
			} else {
				line = append(line, fragment...)
			}
		}
		switch err {
		case nil:
			return line, tooLong, nil
		case bufio.ErrBufferFull:
			continue
		default:
			return line, tooLong, err
		}
	}
}
