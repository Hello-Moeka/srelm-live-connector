package ipc

import (
	"bufio"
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
	return err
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
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), MaxLineBytes)
	for sc.Scan() {
		m, err := DecodeLine(sc.Bytes())
		if err != nil {
			return err
		}
		if err := fn(m); err != nil {
			return err
		}
	}
	return sc.Err()
}

func MustPayload(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}
