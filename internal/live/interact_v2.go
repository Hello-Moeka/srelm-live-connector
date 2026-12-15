package live

import (
	"encoding/base64"
	"fmt"
	"strings"
)

const maxInteractV2DecodedBytes = 32 << 10

type interactV2Decoded struct {
	UID       int64
	Uname     string
	Face      string
	MsgType   int64
	Timestamp int64
}

func decodeInteractV2(pb string) (interactV2Decoded, error) {
	data, err := base64.StdEncoding.DecodeString(strings.TrimSpace(pb))
	if err != nil {
		return interactV2Decoded{}, fmt.Errorf("互动 V2 protobuf 不是有效 base64")
	}
	if len(data) == 0 || len(data) > maxInteractV2DecodedBytes {
		return interactV2Decoded{}, fmt.Errorf("互动 V2 protobuf 大小非法")
	}

	reader := protoReader{data: data}
	var decoded interactV2Decoded
	for reader.remaining() > 0 {
		tag, err := reader.varint()
		if err != nil {
			return interactV2Decoded{}, err
		}
		field, wire := int(tag>>3), int(tag&7)
		switch {
		case field == 1 && wire == 0:
			value, err := reader.varint()
			if err != nil {
				return interactV2Decoded{}, err
			}
			decoded.UID = int64(value)
		case field == 2 && wire == 2:
			value, err := reader.bytes()
			if err != nil {
				return interactV2Decoded{}, err
			}
			decoded.Uname = strings.TrimSpace(string(value))
		case field == 5 && wire == 0:
			value, err := reader.varint()
			if err != nil {
				return interactV2Decoded{}, err
			}
			decoded.MsgType = int64(value)
		case field == 7 && wire == 0:
			value, err := reader.varint()
			if err != nil {
				return interactV2Decoded{}, err
			}
			decoded.Timestamp = int64(value)
		case field == 22 && wire == 2:
			value, err := reader.bytes()
			if err != nil {
				return interactV2Decoded{}, err
			}
			if face := decodeInteractV2UInfoFace(value); face != "" {
				decoded.Face = face
			}
		default:
			if err := reader.skip(wire); err != nil {
				return interactV2Decoded{}, err
			}
		}
	}
	if decoded.UID <= 0 || decoded.Uname == "" || decoded.MsgType <= 0 {
		return interactV2Decoded{}, fmt.Errorf("互动 V2 protobuf 缺少用户或类型")
	}
	return decoded, nil
}

func decodeInteractV2UInfoFace(data []byte) string {
	reader := protoReader{data: data}
	for reader.remaining() > 0 {
		tag, err := reader.varint()
		if err != nil {
			return ""
		}
		field, wire := int(tag>>3), int(tag&7)
		if field == 2 && wire == 2 {
			baseBytes, err := reader.bytes()
			if err != nil {
				return ""
			}
			baseReader := protoReader{data: baseBytes}
			for baseReader.remaining() > 0 {
				bTag, err := baseReader.varint()
				if err != nil {
					break
				}
				bField, bWire := int(bTag>>3), int(bTag&7)
				if bField == 2 && bWire == 2 {
					val, err := baseReader.bytes()
					if err != nil {
						break
					}
					if face := normalizeAvatarURL(string(val)); face != "" {
						return face
					}
				} else if err := baseReader.skip(bWire); err != nil {
					break
				}
			}
		} else if err := reader.skip(wire); err != nil {
			return ""
		}
	}
	return scanProtobufAvatarURL(data, 0)
}
