package ipc

import (
  "bytes"
  "testing"
)

func TestRoundTrip(t *testing.T) {
  var buf bytes.Buffer
  if err := Encode(&buf, Message{Type: "ping", ID: "1"}); err != nil {
    t.Fatal(err)
  }
  m, err := DecodeLine(bytes.TrimSpace(buf.Bytes()))
  if err != nil {
    t.Fatal(err)
  }
  if m.Type != "ping" || m.V != Version {
    t.Fatal("bad roundtrip")
  }
}
