package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

const (
	protocolVersion = 1
	maxLineBytes    = 1 << 20
	pluginName      = "_echo-go"
	pluginVersion   = "1.0.0"
)

type ipcMessage struct {
	V       int             `json:"v"`
	Type    string          `json:"type"`
	ID      string          `json:"id,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

type echoWriter struct {
	mu  sync.Mutex
	out *bufio.Writer
}

func (w *echoWriter) send(msgType, id string, payload any) error {
	msg := ipcMessage{
		V:    protocolVersion,
		Type: msgType,
		ID:   id,
	}
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		msg.Payload = raw
	}
	line, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	if len(line) > maxLineBytes {
		return fmt.Errorf("line too long: %d", len(line))
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, err := w.out.Write(append(line, '\n')); err != nil {
		return err
	}
	return w.out.Flush()
}

func readLineBounded(reader *bufio.Reader) ([]byte, bool, error) {
	line := make([]byte, 0, 4096)
	tooLong := false
	for {
		fragment, err := reader.ReadSlice('\n')
		if !tooLong && len(fragment) > 0 {
			if len(line)+len(fragment) > maxLineBytes+2 {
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

func main() {
	writer := &echoWriter{out: bufio.NewWriterSize(os.Stdout, 64*1024)}
	_ = writer.send("ready", "r1", map[string]any{
		"plugin":  pluginName,
		"version": pluginVersion,
	})

	workCh := make(chan ipcMessage, 256)
	doneCh := make(chan struct{})
	go func() {
		defer close(doneCh)
		for m := range workCh {
			switch m.Type {
			case "event":
				_ = writer.send("action", m.ID, map[string]any{"action": "echo"})
			}
		}
	}()

	reader := bufio.NewReaderSize(os.Stdin, 64*1024)
	for {
		raw, tooLong, err := readLineBounded(reader)
		if !tooLong && len(raw) > 0 {
			trimmed := bytes.TrimSpace(bytes.TrimRight(raw, "\r\n"))
			if len(trimmed) > 0 && len(trimmed) <= maxLineBytes {
				var m ipcMessage
				if uerr := json.Unmarshal(trimmed, &m); uerr == nil && m.V == protocolVersion && m.Type != "" {
					switch m.Type {
					case "hello":
						// ignore
					case "ping":
						_ = writer.send("pong", m.ID, nil)
					case "shutdown":
						close(workCh)
						select {
						case <-doneCh:
						case <-time.After(500 * time.Millisecond):
						}
						return
					case "event":
						select {
						case workCh <- m:
						default:
						}
					}
				}
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			break
		}
	}
	close(workCh)
	select {
	case <-doneCh:
	case <-time.After(500 * time.Millisecond):
	}
}
