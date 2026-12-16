package live

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
	"time"

	"lockchain-base/internal/events"
)

const (
	maxOp5BodyBytes = 1 << 20
	maxCommandRunes = 160
)

// ErrIgnoredEvent marks known display or aggregate packets that must not be
// forwarded as a second business event.
var ErrIgnoredEvent = errors.New("忽略重复或派生业务包")

// DispatchOp5 把 op=5 业务包按 cmd 归一化为插件需要的最小事件字段。
func DispatchOp5(body []byte, room string) (events.Event, error) {
	normalized, err := DispatchOp5Events(body, room)
	if err != nil {
		return events.Event{}, err
	}
	if len(normalized) == 0 {
		return events.Event{}, fmt.Errorf("业务包没有可分发事件")
	}
	return normalized[0], nil
}

// DispatchOp5Events 返回一个 op=5 业务包产生的全部事件。
// SEND_GIFT_V2 的盲盒批次可能包含多个礼物结果。
func DispatchOp5Events(body []byte, room string) ([]events.Event, error) {
	if len(body) == 0 {
		return nil, fmt.Errorf("业务包为空")
	}
	if len(body) > maxOp5BodyBytes {
		return nil, fmt.Errorf("业务包超过大小上限")
	}

	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var raw map[string]any
	if err := decoder.Decode(&raw); err != nil {
		return nil, err
	}
	if err := ensureJSONEOF(decoder); err != nil {
		return nil, err
	}
	rawCommand, _ := raw["cmd"].(string)
	cmd := commandBase(rawCommand)
	if cmd == "" {
		return nil, fmt.Errorf("缺少 cmd")
	}
	if ignoredBilibiliCmd(cmd) {
		return nil, ErrIgnoredEvent
	}

	kind := events.MapBilibiliCmd(cmd)
	e := events.Event{
		SchemaVersion: events.SchemaVersion,
		ID:            bilibiliEventID(room, body),
		Kind:          kind, Source: "bilibili", TS: time.Now().UTC().Format(time.RFC3339),
		Room: strings.TrimSpace(room), Data: map[string]any{},
	}

	switch cmd {
	case "DANMU_MSG":
		mapDanmu(&e, raw)
	case "SEND_GIFT", "SEND_GIFT_V2":
		if gifts, ok := mapGiftV2Events(e, raw); ok {
			for _, gift := range gifts {
				if err := events.Validate(gift); err != nil {
					return nil, err
				}
			}
			return gifts, nil
		}
		mapGift(&e, raw)
	case "GUARD_BUY", "USER_TOAST_MSG", "USER_TOAST_MSG_V2":
		mapGuard(&e, raw)
	case "SUPER_CHAT_MESSAGE":
		mapSuperChat(&e, raw)
	case "INTERACT_WORD", "INTERACT_WORD_V2", "WELCOME", "WELCOME_GUARD", "LIKE_INFO_V3_CLICK":
		mapInteract(&e, raw, cmd)
	default:
		e.Data["unknown"] = true
		e.Data["command"] = cmd
	}
	if err := events.Validate(e); err != nil {
		return nil, err
	}
	return []events.Event{e}, nil
}

func bilibiliEventID(room string, body []byte) string {
	hash := sha256.New()
	_, _ = hash.Write([]byte(strings.TrimSpace(room)))
	_, _ = hash.Write([]byte{0})
	_, _ = hash.Write(body)
	return "bili-" + hex.EncodeToString(hash.Sum(nil)[:16])
}

func bilibiliSemanticID(kind, room string, parts ...string) string {
	hash := sha256.New()
	_, _ = hash.Write([]byte(kind))
	_, _ = hash.Write([]byte{0})
	_, _ = hash.Write([]byte(strings.TrimSpace(room)))
	for _, part := range parts {
		_, _ = hash.Write([]byte{0})
		_, _ = hash.Write([]byte(part))
	}
	return "bili-" + hex.EncodeToString(hash.Sum(nil)[:16])
}

func ensureJSONEOF(decoder *json.Decoder) error {
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return fmt.Errorf("业务包包含多余 JSON")
		}
		return err
	}
	return nil
}

func mapDanmu(e *events.Event, raw map[string]any) {
	info := sliceValue(raw["info"])
	if len(info) > 1 {
		e.Data["text"] = textValue(info[1])
	}
	var face string
	if len(info) > 0 {
		meta := sliceValue(info[0])
		if len(meta) > 15 {
			var extra map[string]any
			switch typed := meta[15].(type) {
			case map[string]any:
				extra = typed
			case string:
				_ = json.Unmarshal([]byte(typed), &extra)
			}
			if extra != nil {
				user := mapValue(extra["user"])
				base := mapValue(user["base"])
				face = textValue(base["face"])
			}
		}
	}
	if len(info) > 2 {
		sender := sliceValue(info[2])
		var uid int64
		var uname string
		if len(sender) > 0 {
			uid, _ = int64Value(sender[0])
		}
		if len(sender) > 1 {
			uname = textValue(sender[1])
		}
		setEventUserWithFace(e, uid, uname, face)
	}
}

func mapGift(e *events.Event, raw map[string]any) {
	data := mapValue(raw["data"])
	face := textValue(data["face"])
	if face == "" {
		senderBase := mapValue(mapValue(data["sender_uinfo"])["base"])
		face = textValue(senderBase["face"])
	}
	uid, _ := int64Value(data["uid"])
	setEventUserWithFace(e, uid, textValue(data["uname"]), face)
	giftName := textValue(data["giftName"])
	if giftName != "" {
		e.Data["giftName"] = giftName
	}
	num, _ := int64Value(data["num"])
	if num <= 0 {
		num = 1
	}
	totalCoin, _ := int64Value(data["total_coin"])
	discountPrice, _ := int64Value(data["discount_price"])
	price, _ := int64Value(data["price"])
	coinType, _ := data["coin_type"].(string)
	e.Data["quantity"] = float64(num)
	e.Data["unitPrice"] = giftUnitPriceYuan(totalCoin, discountPrice, price, num, coinType)
}

func mapGiftV2Events(base events.Event, raw map[string]any) ([]events.Event, bool) {
	data := mapValue(raw["data"])
	pb := eventV2Protobuf(data)
	if pb == "" {
		return nil, false
	}
	decoded, err := decodeGiftV2(pb)
	if err != nil {
		return nil, false
	}

	normalized := make([]events.Event, 0, len(decoded.Items))
	for index, item := range decoded.Items {
		e := base
		e.Data = map[string]any{}
		setEventUserWithFace(&e, decoded.UID, decoded.Uname, decoded.Face)
		e.Data["giftName"] = item.GiftName
		if decoded.BlindGiftName != "" {
			e.Data["blindGiftName"] = decoded.BlindGiftName
		}
		e.Data["quantity"] = float64(item.Num)
		e.Data["unitPrice"] = giftUnitPriceYuan(
			item.TotalCoin,
			item.CoinField6,
			item.Price,
			item.Num,
			item.CoinType,
		)
		if item.Timestamp > 0 {
			e.TS = time.Unix(item.Timestamp, 0).UTC().Format(time.RFC3339)
		}
		e.ID = bilibiliSemanticID(
			"gift",
			e.Room,
			strconv.FormatInt(decoded.UID, 10),
			item.TID,
			strconv.FormatInt(item.GiftID, 10),
			item.GiftName,
			strconv.FormatInt(item.Timestamp, 10),
			strconv.Itoa(index),
		)
		normalized = append(normalized, e)
	}
	return normalized, true
}

func giftUnitPriceYuan(totalCoin, fallbackTotalCoin, unitCoin, quantity int64, coinType string) float64 {
	if strings.EqualFold(strings.TrimSpace(coinType), "silver") {
		return 0
	}
	if quantity <= 0 {
		quantity = 1
	}
	if totalCoin <= 0 && fallbackTotalCoin > 0 {
		if unitCoin > 0 && fallbackTotalCoin <= unitCoin {
			return float64(fallbackTotalCoin) / 1000
		}
		totalCoin = fallbackTotalCoin
	}
	if totalCoin > 0 {
		return float64(totalCoin) / 1000 / float64(quantity)
	}
	if unitCoin > 0 {
		return float64(unitCoin) / 1000
	}
	return 0
}

func mapGuard(e *events.Event, raw map[string]any) {
	data := mapValue(raw["data"])
	guardInfo := mapValue(data["guard_info"])
	payInfo := mapValue(data["pay_info"])
	senderInfo := mapValue(data["sender_uinfo"])
	senderBase := mapValue(senderInfo["base"])

	var uid int64
	var uname string
	var face string
	var guardLevel int64
	var num int64
	var startTime int64
	var payflowID string
	if len(guardInfo) > 0 {
		uid, _ = int64Value(senderInfo["uid"])
		uname = textValue(senderBase["name"])
		if uname == "" {
			uname = textValue(data["username"])
		}
		face = textValue(senderBase["face"])
		if face == "" {
			face = textValue(data["face"])
		}
		guardLevel, _ = int64Value(guardInfo["guard_level"])
		startTime, _ = int64Value(guardInfo["start_time"])
		num, _ = int64Value(payInfo["num"])
		payflowID = textValue(payInfo["payflow_id"])
	} else {
		uid, _ = int64Value(data["uid"])
		uname = textValue(data["username"])
		if uname == "" {
			uname = textValue(data["uname"])
		}
		face = textValue(data["face"])
		guardLevel, _ = int64Value(data["guard_level"])
		num, _ = int64Value(data["num"])
		startTime, _ = int64Value(data["start_time"])
		payflowID = textValue(data["payflow_id"])
	}

	setEventUserWithFace(e, uid, uname, face)
	if guardLevel < 0 || guardLevel > 3 {
		guardLevel = 0
	}
	e.Data["guardLevel"] = float64(guardLevel)
	if num <= 0 {
		num = 1
	}
	e.Data["quantity"] = float64(num)
	if startTime > 0 {
		e.TS = time.Unix(startTime, 0).UTC().Format(time.RFC3339)
	}

	identityTime := strconv.FormatInt(startTime, 10)
	if identityTime == "0" {
		identityTime = payflowID
	}
	if identityTime != "" {
		e.ID = bilibiliSemanticID(
			"guard",
			e.Room,
			strconv.FormatInt(uid, 10),
			strconv.FormatInt(guardLevel, 10),
			strconv.FormatInt(num, 10),
			identityTime,
		)
	}
}

func mapSuperChat(e *events.Event, raw map[string]any) {
	data := mapValue(raw["data"])
	userInfo := mapValue(data["user_info"])
	uname := textValue(userInfo["uname"])
	if uname == "" {
		uname = textValue(data["uname"])
	}
	face := textValue(userInfo["face"])
	if face == "" {
		face = textValue(data["face"])
	}
	uid, _ := int64Value(data["uid"])
	setEventUserWithFace(e, uid, uname, face)
	e.Data["text"] = textValue(data["message"])
	copyNumericFields(e.Data, data, "amount")
	if _, exists := e.Data["amount"]; !exists {
		copyNumericFields(e.Data, data, "price")
		if price, ok := e.Data["price"]; ok {
			delete(e.Data, "price")
			e.Data["amount"] = price
		}
	}
	if timestamp, _ := int64Value(data["ts"]); timestamp > 0 {
		e.TS = time.Unix(timestamp, 0).UTC().Format(time.RFC3339)
	}
	if eventID := textValue(data["id"]); eventID != "" {
		e.ID = bilibiliSemanticID("superchat", e.Room, eventID)
	}
}

func mapInteract(e *events.Event, raw map[string]any, cmd string) {
	data := mapValue(raw["data"])
	if cmd == "INTERACT_WORD_V2" {
		if pb := eventV2Protobuf(data); pb != "" {
			if decoded, err := decodeInteractV2(pb); err == nil {
				setEventUserWithFace(e, decoded.UID, decoded.Uname, decoded.Face)
				e.Data["msgType"] = float64(decoded.MsgType)
				normalizeInteractionID(e, decoded.Timestamp)
				return
			}
		}
	}
	face := textValue(mapValue(mapValue(data["uinfo"])["base"])["face"])
	if face == "" {
		face = textValue(data["face"])
	}
	uid, _ := int64Value(data["uid"])
	setEventUserWithFace(e, uid, textValue(data["uname"]), face)
	copyNumericFields(e.Data, data, "msgType")
	if _, exists := e.Data["msgType"]; !exists {
		copyNumericFields(e.Data, data, "msg_type")
		if msgType, ok := e.Data["msg_type"]; ok {
			delete(e.Data, "msg_type")
			e.Data["msgType"] = msgType
		}
	}
	switch cmd {
	case "LIKE_INFO_V3_CLICK":
		e.Data["msgType"] = float64(events.InteractLikeMsgType)
	case "WELCOME", "WELCOME_GUARD":
		if _, exists := e.Data["msgType"]; !exists {
			e.Data["msgType"] = float64(events.InteractEnterMsgType)
		}
	}
	timestamp, _ := int64Value(data["timestamp"])
	if timestamp <= 0 {
		timestamp, _ = int64Value(data["click_time"])
	}
	normalizeInteractionID(e, timestamp)
}

func normalizeInteractionID(e *events.Event, timestamp int64) {
	if timestamp > 0 {
		e.TS = time.Unix(timestamp, 0).UTC().Format(time.RFC3339)
	}
	msgType, _ := e.Data["msgType"].(float64)
	uid := int64(0)
	if e.User != nil {
		uid = e.User.UID
	}
	if msgType <= 0 || timestamp <= 0 {
		return
	}
	e.ID = bilibiliSemanticID(
		"interact",
		e.Room,
		strconv.FormatInt(uid, 10),
		strconv.FormatInt(int64(msgType), 10),
		strconv.FormatInt(timestamp, 10),
	)
}

func commandBase(value string) string {
	value = strings.TrimSpace(value)
	if index := strings.IndexByte(value, ':'); index >= 0 {
		value = strings.TrimSpace(value[:index])
	}
	runes := []rune(value)
	if len(runes) > maxCommandRunes {
		value = string(runes[:maxCommandRunes])
	}
	return value
}

func ignoredBilibiliCmd(cmd string) bool {
	switch cmd {
	case "COMBO_SEND", "COMBO_END", "GIFT_STAR_PROCESS", "LIKE_INFO_V3_UPDATE":
		return true
	default:
		return false
	}
}

func setDefaultQuantity(data map[string]any, key string) {
	if value, ok := data[key].(float64); !ok || value <= 0 {
		data[key] = 1.0
	}
}

func setEventUserFromData(e *events.Event, data map[string]any, uidKey, unameKey string) {
	uid, _ := int64Value(data[uidKey])
	setEventUser(e, uid, textValue(data[unameKey]))
}

func setEventUser(e *events.Event, uid int64, uname string) {
	setEventUserWithFace(e, uid, uname, "")
}

func setEventUserWithFace(e *events.Event, uid int64, uname, face string) {
	uname = strings.TrimSpace(uname)
	if uid <= 0 || uname == "" {
		return
	}
	e.User = &events.User{
		UID:   uid,
		Uname: uname,
		Face:  normalizeAvatarURL(face),
	}
}

func normalizeAvatarURL(raw string) string {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return ""
	}
	if strings.HasPrefix(cleaned, "//") {
		cleaned = "https:" + cleaned
	}
	if len(cleaned) > 512 {
		return ""
	}
	for _, r := range cleaned {
		if r <= 0x20 || r == 0x7f {
			return ""
		}
	}
	parsed, err := url.Parse(cleaned)
	if err != nil || parsed == nil || parsed.Host == "" {
		return ""
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return ""
	}
	host := strings.ToLower(parsed.Hostname())
	if scheme == "http" && (host == "hdslb.com" || strings.HasSuffix(host, ".hdslb.com")) {
		parsed.Scheme = "https"
		cleaned = parsed.String()
		if len(cleaned) > 512 {
			return ""
		}
	}
	return cleaned
}

func copyNumericFields(target map[string]any, source map[string]any, keys ...string) {
	for _, key := range keys {
		if value, ok := numberValue(source[key]); ok {
			target[key] = value
		}
	}
}

func mapValue(value any) map[string]any {
	typed, _ := value.(map[string]any)
	return typed
}

func sliceValue(value any) []any {
	typed, _ := value.([]any)
	return typed
}

func textValue(value any) string {
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	case json.Number:
		return typed.String()
	default:
		return ""
	}
}

func numberValue(value any) (float64, bool) {
	switch typed := value.(type) {
	case json.Number:
		number, err := typed.Float64()
		return number, err == nil
	case float64:
		return typed, true
	case float32:
		return float64(typed), true
	case int:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case string:
		number, err := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		return number, err == nil
	default:
		return 0, false
	}
}

func int64Value(value any) (int64, bool) {
	switch typed := value.(type) {
	case json.Number:
		number, err := typed.Int64()
		return number, err == nil
	case float64:
		return int64(typed), typed == float64(int64(typed))
	case float32:
		number := int64(typed)
		return number, typed == float32(number)
	case int:
		return int64(typed), true
	case int64:
		return typed, true
	case string:
		number, err := strconv.ParseInt(strings.TrimSpace(typed), 10, 64)
		return number, err == nil
	default:
		return 0, false
	}
}

// HeartbeatPopularity 解析 op=3 人气值。
func HeartbeatPopularity(body []byte) (uint32, error) {
	if len(body) != 4 {
		return 0, fmt.Errorf("人气包长非法")
	}
	return binary.BigEndian.Uint32(body), nil
}
