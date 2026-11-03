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
	GiftName      string
	Num           int64
	Price         int64
	TotalCoin     int64
	DiscountPrice int64
	CoinType      string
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
		case field == 10 && wire == 2:
			value, err := reader.bytes()
			if err != nil {
				return giftV2Decoded{}, err
			}
			if err := decodeGiftV2Gift(value, &decoded); err != nil {
				return giftV2Decoded{}, err
			}
		default:
			if err := reader.skip(wire); err != nil {
				return giftV2Decoded{}, err
			}
		}
	}

	if decoded.Num <= 0 {
		decoded.Num = 1
	}
	decoded.GiftName = strings.TrimSpace(decoded.GiftName)
	decoded.CoinType = strings.ToLower(strings.TrimSpace(decoded.CoinType))
	if decoded.CoinType == "" {
		decoded.CoinType = "gold"
	}
	if decoded.UID <= 0 || decoded.Uname == "" || decoded.GiftName == "" {
		return giftV2Decoded{}, fmt.Errorf("礼物 V2 protobuf 缺少发送者或礼物名")
	}
	return decoded, nil
}

func decodeGiftV2Gift(data []byte, decoded *giftV2Decoded) error {
	reader := protoReader{data: data}
	for reader.remaining() > 0 {
		tag, err := reader.varint()
		if err != nil {
			return err
		}
		field, wire := int(tag>>3), int(tag&7)
		switch {
		case field == 2 && wire == 2:
			value, err := reader.bytes()
			if err != nil {
				return err
			}
			decoded.GiftName = strings.TrimSpace(string(value))
		case field == 3 && wire == 0:
			value, err := reader.varint()
			if err != nil {
				return err
			}
			decoded.Num = int64(value)
		case field == 5 && wire == 0:
			value, err := reader.varint()
			if err != nil {
				return err
			}
			decoded.Price = int64(value)
		case field == 6 && wire == 0:
			value, err := reader.varint()
			if err != nil {
				return err
			}
			decoded.TotalCoin = int64(value)
		case field == 7 && wire == 0:
			value, err := reader.varint()
			if err != nil {
				return err
			}
			decoded.DiscountPrice = int64(value)
		case field == 8 && wire == 2:
			value, err := reader.bytes()
			if err != nil {
				return err
			}
			decoded.CoinType = strings.TrimSpace(string(value))
		default:
			if err := reader.skip(wire); err != nil {
				return err
			}
		}
	}
	return nil
}

func giftV2Protobuf(data map[string]any) string {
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
