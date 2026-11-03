package sim

import (
  "fmt"

  "lockchain-base/internal/events"
)

// Script10 生成 10 条混合模拟事件。
func Script10() []events.Event {
  kinds := []string{"danmu", "gift", "interact", "danmu", "gift", "guard", "superchat", "interact", "danmu", "system"}
  texts := []string{"来了", "送了小花", "关注了", "哈哈哈", "送了大啤酒", "开舰长了", "SC 留言", "分享了", "前排", "心跳"}
  out := make([]events.Event, 0, 10)
  for i := range 10 {
    e := events.NewSim(kinds[i], fmt.Sprintf("sim-%02d", i+1), texts[i])
    out = append(out, e)
  }
  return out
}
