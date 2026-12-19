package ipc

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

const Version = 1
const MaxLineBytes = 1 << 20

type Message struct {
	V       int             `json:"v"`
	Type    string          `json:"type"`
	ID      string          `json:"id,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

func Encode(w io.Writer, m Message) error {
	m.V = Version
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if len(b) > MaxLineBytes {
		return fmt.Errorf("line too long: %d", len(b))
	}
	_, err = fmt.Fprintln(w, string(b))
	if err != nil {
		return err
	}
	if flusher, ok := w.(interface{ Flush() error }); ok {
		return flusher.Flush()
	}
	return nil
}

func DecodeLine(line []byte) (Message, error) {
	var m Message
	if len(line) > MaxLineBytes {
		return m, fmt.Errorf("line too long: %d", len(line))
	}
	if err := json.Unmarshal(line, &m); err != nil {
		return m, err
	}
	if m.V != Version {
		return m, fmt.Errorf("bad protocol version: %d", m.V)
	}
	if m.Type == "" {
		return m, fmt.Errorf("missing type")
	}
	return m, nil
}

func ScanLines(r io.Reader, fn func(Message) error) error {
	return ScanLinesRecovering(r, fn, nil)
}

// ScanLinesRecovering reads newline-delimited IPC messages and never lets a
// single malformed line terminate the stream. Bad lines are reported through
// onBadLine (which may be nil to silently skip them) and the scan continues
// with the next line. Only I/O errors and errors returned by fn stop the scan.
//
// Unlike bufio.Scanner, this reader has no silent stall on over-long lines:
// lines beyond MaxLineBytes are discarded and reported as bad lines instead
// of aborting the whole stream.
func ScanLinesRecovering(r io.Reader, fn func(Message) error, onBadLine func(line []byte, err error)) error {
	reader := bufio.NewReaderSize(r, 64*1024)
	for {
		raw, tooLong, err := readLineBounded(reader)
		if len(raw) > 0 {
			line := bytes.TrimRight(raw, "\r\n")
			if len(bytes.TrimSpace(line)) == 0 {
				// Blank heartbeat lines carry no message; skip without noise.
				if len(raw) > 0 && err == nil {
					continue
				}
			} else if tooLong {
				reportBadLine(onBadLine, nil, fmt.Errorf("line too long: exceeds %d bytes", MaxLineBytes))
			} else if m, derr := DecodeLine(line); derr != nil {
				reportBadLine(onBadLine, line, derr)
			} else if ferr := fn(m); ferr != nil {
				return ferr
			}
		} else if tooLong {
			reportBadLine(onBadLine, nil, fmt.Errorf("line too long: exceeds %d bytes", MaxLineBytes))
		}
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
	}
}

func readLineBounded(reader *bufio.Reader) ([]byte, bool, error) {
	const maxRawLineBytes = MaxLineBytes + 2 // 允许行尾 \r\n 不挤占 JSON 有效载荷上限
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
			if !tooLong && len(bytes.TrimRight(line, "\r\n")) > MaxLineBytes {
				return nil, true, nil
			}
			return line, tooLong, nil
		case bufio.ErrBufferFull:
			continue
		default:
			if !tooLong && len(bytes.TrimRight(line, "\r\n")) > MaxLineBytes {
				return nil, true, err
			}
			return line, tooLong, err
		}
	}
}

func reportBadLine(onBadLine func(line []byte, err error), line []byte, err error) {
	if onBadLine == nil {
		return
	}
	defer func() { _ = recover() }()
	onBadLine(line, err)
}

func MustPayload(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}
