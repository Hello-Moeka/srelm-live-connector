package live

import (
	"encoding/base64"
	"fmt"
	"strings"
)

const maxGiftV2DecodedBytes = 64 << 10

type giftV2Decoded struct {
	UID           int64
	Uname         string
	Face          string
	BlindGiftName string
	Items         []giftV2Item
}

type giftV2Item struct {
	GiftID     int64
	GiftName   string
	Num        int64
	Price      int64
	CoinField6 int64
	TotalCoin  int64
	CoinType   string
	TID        string
	Timestamp  int64
	Action     string
}

func decodeGiftV2(pb string) (giftV2Decoded, error) {
	data, err := base64.StdEncoding.DecodeString(strings.TrimSpace(pb))
	if err != nil {
		return giftV2Decoded{}, fmt.Errorf("礼物 V2 protobuf 不是有效 base64")
	}
	if len(data) == 0 || len(data) > maxGiftV2DecodedBytes {
		return giftV2Decoded{}, fmt.Errorf("礼物 V2 protobuf 大小非法")
	}

	reader := protoReader{data: data}
	var decoded giftV2Decoded
	for reader.remaining() > 0 {
		tag, err := reader.varint()
		if err != nil {
			return giftV2Decoded{}, err
		}
		field, wire := int(tag>>3), int(tag&7)
		switch {
		case field == 1 && wire == 0:
			value, err := reader.varint()
			if err != nil {
				return giftV2Decoded{}, err
			}
			decoded.UID = int64(value)
		case field == 2 && wire == 2:
			value, err := reader.bytes()
			if err != nil {
				return giftV2Decoded{}, err
			}
			decoded.Uname = strings.TrimSpace(string(value))
		case field == 3 && wire == 2:
			value, err := reader.bytes()
			if err != nil {
				return giftV2Decoded{}, err
			}
			if face := normalizeAvatarURL(string(value)); face != "" {
				decoded.Face = face
			}
		case field == 9 && wire == 2:
			value, err := reader.bytes()
			if err != nil {
				return giftV2Decoded{}, err
			}
			if err := decodeGiftV2Blind(value, &decoded); err != nil {
				return giftV2Decoded{}, err
			}
		case field == 10 && wire == 2:
			value, err := reader.bytes()
			if err != nil {
				return giftV2Decoded{}, err
			}
			item, err := decodeGiftV2Gift(value)
			if err != nil {
				return giftV2Decoded{}, err
			}
			decoded.Items = append(decoded.Items, item)
		default:
			if wire == 2 && decoded.Face == "" {
				value, err := reader.bytes()
				if err != nil {
					return giftV2Decoded{}, err
				}
				if face := scanProtobufAvatarURL(value, 0); face != "" {
					decoded.Face = face
				}
			} else if err := reader.skip(wire); err != nil {
				return giftV2Decoded{}, err
			}
		}
	}

	for index := range decoded.Items {
		item := &decoded.Items[index]
		if item.Num <= 0 {
			item.Num = 1
		}
		item.GiftName = strings.TrimSpace(item.GiftName)
		item.CoinType = strings.ToLower(strings.TrimSpace(item.CoinType))
		if item.CoinType == "" {
			item.CoinType = "gold"
		}
		if item.GiftName == "" {
			return giftV2Decoded{}, fmt.Errorf("礼物 V2 protobuf 缺少礼物名")
		}
	}
	decoded.BlindGiftName = strings.TrimSpace(decoded.BlindGiftName)
	if decoded.UID <= 0 || decoded.Uname == "" || len(decoded.Items) == 0 {
		return giftV2Decoded{}, fmt.Errorf("礼物 V2 protobuf 缺少发送者或礼物名")
	}
	return decoded, nil
}

func decodeGiftV2Gift(data []byte) (giftV2Item, error) {
	reader := protoReader{data: data}
	var decoded giftV2Item
	for reader.remaining() > 0 {
		tag, err := reader.varint()
		if err != nil {
			return giftV2Item{}, err
		}
		field, wire := int(tag>>3), int(tag&7)
		switch {
		case field == 1 && wire == 0:
			value, err := reader.varint()
			if err != nil {
				return giftV2Item{}, err
			}
			decoded.GiftID = int64(value)
		case field == 2 && wire == 2:
			value, err := reader.bytes()
			if err != nil {
				return giftV2Item{}, err
			}
			decoded.GiftName = strings.TrimSpace(string(value))
		case field == 3 && wire == 0:
			value, err := reader.varint()
			if err != nil {
				return giftV2Item{}, err
			}
			decoded.Num = int64(value)
		case field == 5 && wire == 0:
			value, err := reader.varint()
			if err != nil {
				return giftV2Item{}, err
			}
			decoded.Price = int64(value)
		case field == 6 && wire == 0:
			value, err := reader.varint()
			if err != nil {
				return giftV2Item{}, err
			}
			decoded.CoinField6 = int64(value)
		case field == 7 && wire == 0:
			value, err := reader.varint()
			if err != nil {
				return giftV2Item{}, err
			}
			decoded.TotalCoin = int64(value)
		case field == 8 && wire == 2:
			value, err := reader.bytes()
			if err != nil {
				return giftV2Item{}, err
			}
			decoded.CoinType = strings.TrimSpace(string(value))
		case field == 9 && wire == 2:
			value, err := reader.bytes()
			if err != nil {
				return giftV2Item{}, err
			}
			decoded.TID = strings.TrimSpace(string(value))
		case field == 10 && wire == 0:
			value, err := reader.varint()
			if err != nil {
				return giftV2Item{}, err
			}
			decoded.Timestamp = int64(value)
		case field == 18 && wire == 2:
			value, err := reader.bytes()
			if err != nil {
				return giftV2Item{}, err
			}
			decoded.Action = strings.TrimSpace(string(value))
		default:
			if err := reader.skip(wire); err != nil {
				return giftV2Item{}, err
			}
		}
	}
	return decoded, nil
}

func decodeGiftV2Blind(data []byte, decoded *giftV2Decoded) error {
	reader := protoReader{data: data}
	for reader.remaining() > 0 {
		tag, err := reader.varint()
		if err != nil {
			return err
		}
		field, wire := int(tag>>3), int(tag&7)
		switch {
		case field == 3 && wire == 2:
			value, err := reader.bytes()
			if err != nil {
				return err
			}
			decoded.BlindGiftName = strings.TrimSpace(string(value))
		default:
			if err := reader.skip(wire); err != nil {
				return err
			}
		}
	}
	return nil
}

func eventV2Protobuf(data map[string]any) string {
	if value, _ := data["pb"].(string); strings.TrimSpace(value) != "" {
		return value
	}
	nested := mapValue(data["data"])
	value, _ := nested["pb"].(string)
	return value
}

type protoReader struct {
	data []byte
	pos  int
}

func (r *protoReader) remaining() int {
	return len(r.data) - r.pos
}

func (r *protoReader) varint() (uint64, error) {
	var value uint64
	for shift := uint(0); shift < 64; shift += 7 {
		if r.pos >= len(r.data) {
			return 0, fmt.Errorf("protobuf varint 截断")
		}
		current := r.data[r.pos]
		r.pos++
		if shift == 63 && current > 1 {
			return 0, fmt.Errorf("protobuf varint 溢出")
		}
		value |= uint64(current&0x7f) << shift
		if current < 0x80 {
			return value, nil
		}
	}
	return 0, fmt.Errorf("protobuf varint 过长")
}

func (r *protoReader) bytes() ([]byte, error) {
	length, err := r.varint()
	if err != nil {
		return nil, err
	}
	if length > uint64(r.remaining()) {
		return nil, fmt.Errorf("protobuf 字段长度越界")
	}
	start := r.pos
	r.pos += int(length)
	return r.data[start:r.pos], nil
}

func (r *protoReader) skip(wire int) error {
	switch wire {
	case 0:
		_, err := r.varint()
		return err
	case 1:
		return r.advance(8)
	case 2:
		_, err := r.bytes()
		return err
	case 5:
		return r.advance(4)
	default:
		return fmt.Errorf("protobuf wire type %d 不支持", wire)
	}
}

func (r *protoReader) advance(size int) error {
	if size < 0 || size > r.remaining() {
		return fmt.Errorf("protobuf 字段截断")
	}
	r.pos += size
	return nil
}

// scanProtobufAvatarURL 轻量扫描嵌套子消息（如 uinfo -> base -> face）中的 hdslb 头像 URL。
func scanProtobufAvatarURL(data []byte, depth int) string {
	if depth > 3 || len(data) == 0 {
		return ""
	}
	reader := protoReader{data: data}
	for reader.remaining() > 0 {
		tag, err := reader.varint()
		if err != nil {
			return ""
		}
		wire := int(tag & 7)
		if wire == 2 {
			val, err := reader.bytes()
			if err != nil {
				return ""
			}
			if face := normalizeAvatarURL(string(val)); face != "" && strings.Contains(strings.ToLower(face), "hdslb.com") {
				return face
			}
			if nested := scanProtobufAvatarURL(val, depth+1); nested != "" {
				return nested
			}
			continue
		}
		if err := reader.skip(wire); err != nil {
			return ""
		}
	}
	return ""
}
