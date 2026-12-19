package ipc

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestScanLinesRecoveringSkipsBadLine(t *testing.T) {
	var buf bytes.Buffer
	if err := Encode(&buf, Message{Type: "ping", ID: "1"}); err != nil {
		t.Fatal(err)
	}
	buf.WriteString("this is not json\n")
	if err := Encode(&buf, Message{Type: "ping", ID: "2"}); err != nil {
		t.Fatal(err)
	}
	buf.WriteString("{}\n") // missing type
	if err := Encode(&buf, Message{Type: "pong", ID: "3"}); err != nil {
		t.Fatal(err)
	}

	var got []string
	bad := 0
	err := ScanLinesRecovering(&buf, func(m Message) error {
		got = append(got, m.ID)
		return nil
	}, func(line []byte, err error) { bad++ })
	if err != nil {
		t.Fatalf("recovering scan stopped: %v", err)
	}
	if strings.Join(got, ",") != "1,2,3" {
		t.Fatalf("good messages = %v, want [1 2 3]", got)
	}
	if bad != 2 {
		t.Fatalf("bad lines = %d, want 2", bad)
	}
}

func TestScanLinesRecoveringSkipsOverlongLine(t *testing.T) {
	var buf bytes.Buffer
	if err := Encode(&buf, Message{Type: "ping", ID: "1"}); err != nil {
		t.Fatal(err)
	}
	buf.Write(bytes.Repeat([]byte("x"), MaxLineBytes+8))
	buf.WriteByte('\n')
	if err := Encode(&buf, Message{Type: "ping", ID: "2"}); err != nil {
		t.Fatal(err)
	}

	var got []string
	bad := 0
	if err := ScanLinesRecovering(&buf, func(m Message) error {
		got = append(got, m.ID)
		return nil
	}, func(line []byte, err error) { bad++ }); err != nil {
		t.Fatalf("overlong line stopped the scan: %v", err)
	}
	if strings.Join(got, ",") != "1,2" {
		t.Fatalf("good messages = %v, want [1 2]", got)
	}
	if bad != 1 {
		t.Fatalf("bad lines = %d, want 1", bad)
	}
}

func TestScanLinesRecoveringHandlerErrorStops(t *testing.T) {
	var buf bytes.Buffer
	if err := Encode(&buf, Message{Type: "ping", ID: "1"}); err != nil {
		t.Fatal(err)
	}
	sentinel := errors.New("handler boom")
	calls := 0
	if err := ScanLinesRecovering(&buf, func(m Message) error {
		calls++
		return sentinel
	}, nil); err != sentinel {
		t.Fatalf("scan error = %v, want handler error", err)
	}
	if calls != 1 {
		t.Fatalf("handler calls = %d, want 1", calls)
	}
}

func TestScanLinesRecoveringExactMaxLineBytes(t *testing.T) {
	prefix := `{"v":1,"type":"action","id":"exact","payload":"`
	suffix := `"}`
	padLen := MaxLineBytes - len(prefix) - len(suffix)
	if padLen <= 0 {
		t.Fatal("invalid pad length")
	}
	exact := prefix + strings.Repeat("a", padLen) + suffix
	if len(exact) != MaxLineBytes {
		t.Fatalf("exact line len = %d, want %d", len(exact), MaxLineBytes)
	}

	for _, ending := range []string{"\n", "\r\n"} {
		buf := bytes.NewBufferString(exact + ending)
		var got []string
		bad := 0
		if err := ScanLinesRecovering(buf, func(m Message) error {
			got = append(got, m.ID)
			return nil
		}, func(_ []byte, _ error) { bad++ }); err != nil {
			t.Fatalf("ending %q failed: %v", ending, err)
		}
		if len(got) != 1 || got[0] != "exact" || bad != 0 {
			t.Fatalf("ending %q: got=%v bad=%d", ending, got, bad)
		}
	}

	tooLong := prefix + strings.Repeat("a", padLen+1) + suffix + "\n"
	bad := 0
	if err := ScanLinesRecovering(bytes.NewBufferString(tooLong), func(_ Message) error {
		t.Fatal("oversized line must not be delivered")
		return nil
	}, func(_ []byte, _ error) { bad++ }); err != nil {
		t.Fatal(err)
	}
	if bad != 1 {
		t.Fatalf("bad = %d, want 1", bad)
	}
}
