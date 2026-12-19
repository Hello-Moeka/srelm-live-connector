package ipc

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sync"
)

const (
	Version      = 1
	MaxLineBytes = 1 << 20
)

type Message struct {
	V       int             `json:"v"`
	Type    string          `json:"type"`
	ID      string          `json:"id,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

// Writer serializes single-line UTF-8 JSON frames onto stdout and flushes each line.
type Writer struct {
	mu sync.Mutex
	w  io.Writer
}

func NewWriter(w io.Writer) *Writer {
	return &Writer{w: w}
}

func (wr *Writer) Send(m Message) error {
	wr.mu.Lock()
	defer wr.mu.Unlock()
	return Encode(wr.w, m)
}

func (wr *Writer) Ready(id, plugin, version string) error {
	return wr.Send(Message{
		Type:    "ready",
		ID:      id,
		Payload: MustPayload(map[string]any{"plugin": plugin, "version": version}),
	})
}

func (wr *Writer) Pong(id string) error {
	return wr.Send(Message{
		Type: "pong",
		ID:   id,
	})
}

func (wr *Writer) Action(id string, payload any) error {
	return wr.Send(Message{
		Type:    "action",
		ID:      id,
		Payload: MustPayload(payload),
	})
}

func (wr *Writer) Log(id, level, msg string) error {
	return wr.Send(Message{
		Type:    "log",
		ID:      id,
		Payload: MustPayload(map[string]any{"level": level, "msg": msg}),
	})
}

func Encode(w io.Writer, m Message) error {
	m.V = Version
	buf, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if len(buf) > MaxLineBytes {
		return fmt.Errorf("ipc: line too long (%d bytes)", len(buf))
	}
	if _, err := w.Write(append(buf, '\n')); err != nil {
		return err
	}
	if flusher, ok := w.(interface{ Flush() error }); ok {
		return flusher.Flush()
	}
	return nil
}

// DecodeLine uses tolerant JSON unmarshaling (never DisallowUnknownFields).
func DecodeLine(line []byte) (Message, error) {
	var m Message
	if len(line) > MaxLineBytes {
		return m, fmt.Errorf("ipc: line too long (%d bytes)", len(line))
	}
	if err := json.Unmarshal(line, &m); err != nil {
		return m, err
	}
	if m.V != Version {
		return m, fmt.Errorf("ipc: unsupported protocol version %d", m.V)
	}
	if m.Type == "" {
		return m, fmt.Errorf("ipc: missing message type")
	}
	return m, nil
}

func ScanLinesRecovering(r io.Reader, fn func(Message) error, onBadLine func(line []byte, err error)) error {
	reader := bufio.NewReaderSize(r, 64*1024)
	for {
		raw, tooLong, err := readLineBounded(reader)
		if len(raw) > 0 || tooLong {
			switch line := bytes.TrimRight(raw, "\r\n"); {
			case tooLong:
				if onBadLine != nil {
					reportBadLine(onBadLine, nil, fmt.Errorf("ipc: line exceeds %d bytes, discarded", MaxLineBytes))
				}
			case len(bytes.TrimSpace(line)) == 0:
			default:
				m, derr := DecodeLine(line)
				if derr != nil {
					if onBadLine != nil {
						reportBadLine(onBadLine, line, derr)
					}
				} else if ferr := fn(m); ferr != nil {
					return ferr
				}
			}
		}
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
	}
}

func reportBadLine(onBadLine func(line []byte, err error), line []byte, err error) {
	defer func() { _ = recover() }()
	onBadLine(line, err)
}

func readLineBounded(reader *bufio.Reader) (line []byte, tooLong bool, err error) {
	const maxRawLineBytes = MaxLineBytes + 2
	buf := make([]byte, 0, 4096)
	for {
		var fragment []byte
		fragment, err = reader.ReadSlice('\n')
		if !tooLong && len(fragment) > 0 {
			if len(buf)+len(fragment) > maxRawLineBytes {
				tooLong = true
				buf = nil
			} else {
				buf = append(buf, fragment...)
			}
		}
		if err == nil {
			trimmed := bytes.TrimRight(buf, "\r\n")
			if !tooLong && len(trimmed) > MaxLineBytes {
				return nil, true, nil
			}
			return buf, tooLong, nil
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		trimmed := bytes.TrimRight(buf, "\r\n")
		if !tooLong && len(trimmed) > MaxLineBytes {
			return nil, true, err
		}
		return buf, tooLong, err
	}
}

func MustPayload(v any) json.RawMessage {
	raw, _ := json.Marshal(v)
	return raw
}
