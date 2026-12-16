package live

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"

	"github.com/andybalholm/brotli"
)

// WS 帧头 16 字节，大端。来源：E:\OpenCode\B站API整理\B站API文档.md §十八。
const HeaderLen = 16

const (
	maxDecompressedSize  = 16 << 20
	maxCompressionDepth  = 4
	maxPacketsPerFrame   = 512
)

type packetBudget struct {
	remaining int64
	count     int
}

func (b *packetBudget) claimBytes(n int64) error {
	if n > b.remaining {
		return fmt.Errorf("解压后数据超过总上限")
	}
	b.remaining -= n
	return nil
}

func (b *packetBudget) claimPacket() error {
	b.count++
	if b.count > maxPacketsPerFrame {
		return fmt.Errorf("单帧子包数量超过上限 (%d)", maxPacketsPerFrame)
	}
	return nil
}

type Header struct {
	PacketLen uint32
	HeaderLen uint16
	Ver       uint16
	Op        uint32
	Seq       uint32
}

func EncodePacket(ver uint16, op uint32, body []byte) []byte {
	h := Header{PacketLen: uint32(HeaderLen + len(body)), HeaderLen: HeaderLen, Ver: ver, Op: op, Seq: 1}
	buf := new(bytes.Buffer)
	binary.Write(buf, binary.BigEndian, h.PacketLen)
	binary.Write(buf, binary.BigEndian, h.HeaderLen)
	binary.Write(buf, binary.BigEndian, h.Ver)
	binary.Write(buf, binary.BigEndian, h.Op)
	binary.Write(buf, binary.BigEndian, h.Seq)
	buf.Write(body)
	return buf.Bytes()
}

func DecodeHeader(b []byte) (Header, error) {
	var h Header
	if len(b) < HeaderLen {
		return h, fmt.Errorf("帧太短")
	}
	h.PacketLen = binary.BigEndian.Uint32(b[0:4])
	h.HeaderLen = binary.BigEndian.Uint16(b[4:6])
	h.Ver = binary.BigEndian.Uint16(b[6:8])
	h.Op = binary.BigEndian.Uint32(b[8:12])
	h.Seq = binary.BigEndian.Uint32(b[12:16])
	return h, nil
}

// SplitPackets 切分粘连包，支持明文、zlib、Brotli 和有界递归解压。
func SplitPackets(frame []byte) ([][]byte, []Header, error) {
	budget := &packetBudget{remaining: maxDecompressedSize}
	return splitPackets(frame, 0, budget)
}

func splitPackets(frame []byte, depth int, budget *packetBudget) ([][]byte, []Header, error) {
	if depth > maxCompressionDepth {
		return nil, nil, fmt.Errorf("压缩嵌套层级超过上限")
	}

	var bodies [][]byte
	var headers []Header
	off := 0
	for off < len(frame) {
		if len(frame)-off < HeaderLen {
			return nil, nil, fmt.Errorf("帧尾不完整")
		}
		h, err := DecodeHeader(frame[off:])
		if err != nil {
			return nil, nil, err
		}
		if h.PacketLen < HeaderLen || h.HeaderLen < HeaderLen || uint32(h.HeaderLen) > h.PacketLen {
			return nil, nil, fmt.Errorf("包长非法")
		}
		packetEnd := off + int(h.PacketLen)
		if packetEnd < off || packetEnd > len(frame) {
			return nil, nil, fmt.Errorf("包长非法")
		}
		body := frame[off+int(h.HeaderLen) : packetEnd]
		switch h.Ver {
		case 0, 1:
			if err := budget.claimPacket(); err != nil {
				return nil, nil, err
			}
			bodies = append(bodies, body)
			headers = append(headers, h)
		case 2, 3, 4:
			if h.Op == 3 && len(body) == 4 {
				if err := budget.claimPacket(); err != nil {
					return nil, nil, err
				}
				bodies = append(bodies, body)
				headers = append(headers, h)
				break
			}
			raw, err := decompressPacket(h.Ver, body, budget)
			if err != nil {
				return nil, nil, err
			}
			sub, subH, err := splitPackets(raw, depth+1, budget)
			if err != nil {
				return nil, nil, err
			}
			bodies = append(bodies, sub...)
			headers = append(headers, subH...)
		default:
			return nil, nil, fmt.Errorf("不支持的协议版本 ver=%d", h.Ver)
		}
		off += int(h.PacketLen)
	}
	return bodies, headers, nil
}

func decompressPacket(ver uint16, body []byte, budget *packetBudget) ([]byte, error) {
	switch ver {
	case 2:
		zr, err := zlib.NewReader(bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		defer zr.Close()
		return readDecompressed(zr, budget)
	case 3, 4:
		return readDecompressed(brotli.NewReader(bytes.NewReader(body)), budget)
	default:
		return nil, fmt.Errorf("不支持的压缩协议 ver=%d", ver)
	}
}

func readDecompressed(reader io.Reader, budget *packetBudget) ([]byte, error) {
	limit := budget.remaining
	if limit <= 0 {
		return nil, fmt.Errorf("解压后数据超过上限")
	}
	raw, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > limit {
		return nil, fmt.Errorf("解压后数据超过上限")
	}
	if err := budget.claimBytes(int64(len(raw))); err != nil {
		return nil, err
	}
	return raw, nil
}

func AuthBody(uid int64, roomID int64, buvid, token string) []byte {
	m := map[string]any{"uid": uid, "roomid": roomID, "protover": 3, "platform": "web", "type": 2, "buvid": buvid, "key": token}
	b, _ := json.Marshal(m)
	return b
}

func RoomInitURL(room string) string {
	return "https://api.live.bilibili.com/room/v1/Room/room_init?id=" + room
}

func DanmuInfoURL(realRoom string) string {
	return "https://api.live.bilibili.com/xlive/web-room/v1/index/getDanmuInfo?id=" + realRoom + "&type=0"
}
