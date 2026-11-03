package live

import (
  "bytes"
  "compress/zlib"
  "encoding/binary"
  "testing"
)

func TestPlainRoundTrip(t *testing.T) {
  body := []byte(`{"cmd":"DANMU_MSG"}`)
  f := EncodePacket(1, 5, body)
  bodies, hs, err := SplitPackets(f)
  if err != nil || len(bodies) != 1 || hs[0].Op != 5 {
    t.Fatalf("plain fail: %v", err)
  }
  if !bytes.Equal(bodies[0], body) {
    t.Fatal("body mismatch")
  }
}

func TestHeartbeatPopularity(t *testing.T) {
  var b [4]byte
  binary.BigEndian.PutUint32(b[:], 1234)
  f := EncodePacket(1, 3, b[:])
  bodies, hs, err := SplitPackets(f)
  if err != nil || hs[0].Op != 3 {
    t.Fatalf("hb fail: %v", err)
  }
  n, err := HeartbeatPopularity(bodies[0])
  if err != nil || n != 1234 {
    t.Fatalf("pop fail: %v %d", err, n)
  }
}

func TestZlibSplit(t *testing.T) {
  var zbuf bytes.Buffer
  zw := zlib.NewWriter(&zbuf)
  zw.Write(EncodePacket(1, 5, []byte(`{"cmd":"A"}`)))
  zw.Write(EncodePacket(1, 5, []byte(`{"cmd":"B"}`)))
  zw.Close()
  f := EncodePacket(2, 5, zbuf.Bytes())
  bodies, _, err := SplitPackets(f)
  if err != nil || len(bodies) != 2 {
    t.Fatalf("zlib fail: %v %d", err, len(bodies))
  }
}

func TestDispatchUnknownToSystem(t *testing.T) {
  e, err := DispatchOp5([]byte(`{"cmd":"SOME_NEW_CMD","data":{}}`), "1")
  if err != nil || e.Kind != "system" {
    t.Fatalf("want system: %v %+v", err, e)
  }
}
