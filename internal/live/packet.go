package live

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
)

// WS 帧头 16 字节，大端。来源：E:\OpenCode\B站API整理\B站API文档.md §十八。
const HeaderLen = 16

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

// SplitPackets 切分粘连包，支持 ver=0/1 明文与 ver=2 zlib；brotli 留到联调加依赖。
func SplitPackets(frame []byte) ([][]byte, []Header, error) {
	var bodies [][]byte
	var headers []Header
	off := 0
	for off+HeaderLen <= len(frame) {
		h, err := DecodeHeader(frame[off:])
		if err != nil {
			return nil, nil, err
		}
		if h.PacketLen < HeaderLen || off+int(h.PacketLen) > len(frame) {
			return nil, nil, fmt.Errorf("包长非法")
		}
		body := frame[off+HeaderLen : off+int(h.PacketLen)]
		switch h.Ver {
		case 0, 1:
			bodies = append(bodies, body)
			headers = append(headers, h)
		case 2:
			if h.Op == 3 && len(body) == 4 {
				bodies = append(bodies, body)
				headers = append(headers, h)
				break
			}
			zr, err := zlib.NewReader(bytes.NewReader(body))
			if err != nil {
				return nil, nil, err
			}
			raw, err := io.ReadAll(zr)
			zr.Close()
			if err != nil {
				return nil, nil, err
			}
			sub, subH, err := SplitPackets(raw)
			if err != nil {
				return nil, nil, err
			}
			bodies = append(bodies, sub...)
			headers = append(headers, subH...)
		default:
			return nil, nil, fmt.Errorf("brotli(ver=%d)需联调加依赖，骨架先拒绝", h.Ver)
		}
		off += int(h.PacketLen)
	}
	return bodies, headers, nil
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
