package live

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"time"

	"lockchain-base/internal/events"
)

// DispatchOp5 把 op=5 业务包按 cmd 归一化。未知 cmd 进 system 并保留原包。
func DispatchOp5(body []byte, room string) (events.Event, error) {
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		return events.Event{}, err
	}
	cmd, _ := raw["cmd"].(string)
	if cmd == "" {
		return events.Event{}, fmt.Errorf("缺少 cmd")
	}
	kind := events.MapBilibiliCmd(cmd)
	e := events.Event{
		ID:   fmt.Sprintf("bili-%d", time.Now().UnixNano()),
		Kind: kind, Source: "bilibili", TS: time.Now().UTC().Format("2006-01-02T15:04:05Z"),
		Room: room, Data: map[string]any{"cmd": cmd, "raw": raw},
	}
	if info, ok := raw["info"].([]any); ok && len(info) > 1 {
		if s, ok := info[1].(string); ok {
			e.Text = s
		}
	}
	if data, ok := raw["data"].(map[string]any); ok {
		if s, ok := data["content"].(string); ok {
			e.Text = s
		}
		if u, ok := data["uname"].(string); ok {
			e.User = map[string]any{"uname": u}
		}
	}
	return e, events.Validate(e)
}

// HeartbeatPopularity 解析 op=3 人气值。
func HeartbeatPopularity(body []byte) (uint32, error) {
	if len(body) != 4 {
		return 0, fmt.Errorf("人气包长非法")
	}
	return binary.BigEndian.Uint32(body), nil
}
