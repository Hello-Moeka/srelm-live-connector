package ipc

import (
	"bytes"
	"strings"
	"testing"
)

func TestEncodeAndScanRecovering(t *testing.T) {
	var buf bytes.Buffer
	w := NewWriter(&buf)
	if err := w.Ready("r1", "捡叶子模拟器", "1.0"); err != nil {
		t.Fatalf("Ready: %v", err)
	}
	if err := w.Pong("p1"); err != nil {
		t.Fatalf("Pong: %v", err)
	}

	input := "not-json\n" + buf.String() + `{"v":2,"type":"ping","id":"bad"}` + "\n"
	var frames []Message
	var badCount int
	err := ScanLinesRecovering(strings.NewReader(input), func(m Message) error {
		frames = append(frames, m)
		return nil
	}, func(_ []byte, _ error) {
		badCount++
	})
	if err != nil {
		t.Fatalf("ScanLinesRecovering: %v", err)
	}
	if badCount != 2 {
		t.Fatalf("expected 2 bad lines, got %d", badCount)
	}
	if len(frames) != 2 || frames[0].Type != "ready" || frames[1].ID != "p1" {
		t.Fatalf("unexpected frames: %+v", frames)
	}
}
