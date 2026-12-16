package live

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"strings"
	"testing"

	"github.com/andybalholm/brotli"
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
	_, _ = zw.Write(EncodePacket(1, 5, []byte(`{"cmd":"A"}`)))
	_, _ = zw.Write(EncodePacket(1, 5, []byte(`{"cmd":"B"}`)))
	_ = zw.Close()
	f := EncodePacket(2, 5, zbuf.Bytes())
	bodies, _, err := SplitPackets(f)
	if err != nil || len(bodies) != 2 {
		t.Fatalf("zlib fail: %v %d", err, len(bodies))
	}
}

func TestBrotliSplit(t *testing.T) {
	for _, ver := range []uint16{3, 4} {
		var compressed bytes.Buffer
		writer := brotli.NewWriter(&compressed)
		_, _ = writer.Write(EncodePacket(1, 5, []byte(`{"cmd":"A"}`)))
		_, _ = writer.Write(EncodePacket(1, 5, []byte(`{"cmd":"B"}`)))
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}

		bodies, headers, err := SplitPackets(EncodePacket(ver, 5, compressed.Bytes()))
		if err != nil {
			t.Fatalf("ver=%d: %v", ver, err)
		}
		if len(bodies) != 2 || headers[0].Op != 5 || headers[1].Op != 5 {
			t.Fatalf("ver=%d: bodies=%d headers=%+v", ver, len(bodies), headers)
		}
	}
}

func TestBrotliNestedSplit(t *testing.T) {
	inner := EncodePacket(1, 5, []byte(`{"cmd":"NESTED"}`))
	var middle bytes.Buffer
	brotliWriter := brotli.NewWriter(&middle)
	_, _ = brotliWriter.Write(inner)
	_ = brotliWriter.Close()

	var outer bytes.Buffer
	zlibWriter := zlib.NewWriter(&outer)
	_, _ = zlibWriter.Write(EncodePacket(3, 5, middle.Bytes()))
	_ = zlibWriter.Close()

	bodies, headers, err := SplitPackets(EncodePacket(2, 5, outer.Bytes()))
	if err != nil || len(bodies) != 1 || headers[0].Op != 5 {
		t.Fatalf("nested split: bodies=%d headers=%+v err=%v", len(bodies), headers, err)
	}
}

func TestPacketLimit(t *testing.T) {
	var compressed bytes.Buffer
	writer := brotli.NewWriter(&compressed)
	_, _ = writer.Write(bytes.Repeat([]byte{'x'}, maxDecompressedSize+1))
	_ = writer.Close()

	_, _, err := SplitPackets(EncodePacket(3, 5, compressed.Bytes()))
	if err == nil || !strings.Contains(err.Error(), "超过上限") {
		t.Fatalf("oversized packet error = %v", err)
	}
}

func TestPopularityPacketSkippedCompression(t *testing.T) {
	var popularity [4]byte
	binary.BigEndian.PutUint32(popularity[:], 4321)
	for _, ver := range []uint16{2, 3, 4} {
		bodies, headers, err := SplitPackets(EncodePacket(ver, 3, popularity[:]))
		if err != nil {
			t.Fatalf("ver=%d: %v", ver, err)
		}
		if len(bodies) != 1 || headers[0].Op != 3 {
			t.Fatalf("ver=%d: bodies=%d headers=%+v", ver, len(bodies), headers)
		}
	}
}

func TestSplitPacketsSharedDecompressionBudget(t *testing.T) {
	// 构造两个同帧粘连包，每个各解压 9 MiB（单包 < 16 MiB），累计 18 MiB > 16 MiB 共享预算
	chunk := bytes.Repeat([]byte{'a'}, 9<<20)
	var c1, c2 bytes.Buffer
	w1 := zlib.NewWriter(&c1)
	_, _ = w1.Write(chunk)
	_ = w1.Close()
	w2 := zlib.NewWriter(&c2)
	_, _ = w2.Write(chunk)
	_ = w2.Close()

	var frame bytes.Buffer
	frame.Write(EncodePacket(2, 5, c1.Bytes()))
	frame.Write(EncodePacket(2, 5, c2.Bytes()))

	if _, _, err := SplitPackets(frame.Bytes()); err == nil {
		t.Fatal("cumulative decompression exceeding shared budget must fail")
	}
}

func TestDispatchUnknownToSystem(t *testing.T) {
	e, err := DispatchOp5([]byte(`{"cmd":"SOME_NEW_CMD","data":{}}`), "1")
	if err != nil || e.Kind != "system" {
		t.Fatalf("want system: %v %+v", err, e)
	}
}
