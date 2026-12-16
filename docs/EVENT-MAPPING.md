# B 站事件映射与数据契约

本文档对应底座 **`v1.2.14`**、事件契约 `schemaVersion: 1`（机器可读约束见 [event.schema.json](../contracts/event.schema.json)，源码实现见 `internal/live/dispatch.go`、`internal/live/avatar_cache.go`、`internal/events/events.go` 与 `cmd/gui-wails/live_dispatch.go`）。

底座只向插件下发执行玩法所需的归一化最小字段，绝不透传登录 Cookie、弹幕认证 Token、二维码会话或完整原始 WebSocket 包。

---

## 1. 归一化事件信封结构

```json
{
  "schemaVersion": 1,
  "id": "bili-a1b2c3d4e5f60718293a4b5c6d7e8f90",
  "kind": "gift",
  "source": "bilibili",
  "ts": "2026-12-16T05:00:00Z",
  "room": "23617630",
  "user": {
    "uid": 10450385,
    "uname": "桃桃摩卡呼呼大睡zzZ",
    "face": "https://i0.hdslb.com/bfs/face/example.jpg"
  },
  "data": {
    "giftName": "爱心抱枕",
    "blindGiftName": "心动盲盒",
    "quantity": 1,
    "unitPrice": 1
  }
}
```

| 字段 | 位置 | 必填 | 类型 | 说明 |
| --- | --- | --- | --- | --- |
| `schemaVersion` | 顶层 | 是 | integer | 固定为 `1` |
| `id` | 顶层 | 是 | string | 底座生成的稳定去重 ID（如 `bili-...` / `sim-...` / `gui-...`） |
| `kind` | 顶层 | 是 | string | 枚举：`danmu`、`gift`、`guard`、`superchat`、`interact`、`system` |
| `source` | 顶层 | 是 | string | 枚举：`bilibili`（真实直播间）或 `sim`（模拟触发 / `cmd/base -sim`） |
| `ts` | 顶层 | 是 | string | RFC 3339 UTC 时间戳 |
| `room` | 顶层 | 否 | string | B 站直播间号；`sim` 模式或部分场景可能省略 |
| `user` | 顶层 | 否 | object | 发送者唯一身份源：`uid`（正整数）、`uname`（非空字符串）、可选 `face`（`http`/`https` 公开头像 URL）；`system` 事件通常省略 |
| `data` | 顶层 | 是 | object | 对应 `kind` 的纯业务字段（绝不在 `data` 中重复 `uid`/`uname`） |

> **消费端解析要求**：虽然底座出站受 `additionalProperties: false` 约束，但插件入站解析时必须遵循 **Tolerant Reader**（宽容读取）原则，忽略未来可能新增的顶层、`user` 或 `data` 可选键，严禁开启拒绝未知字段的严格反序列化。

---

## 2. B 站原始命令到六类事件的映射表

带冒号参数的原始命令先去掉冒号后缀再匹配（例如 `DANMU_MSG:4:0:2:2:2:0` 按 `DANMU_MSG` 处理，命令基础名上限 160 runes）。

| B 站原始 `cmd` | 原始载荷格式 | 归一化 `kind` | `data` 字段 | 映射说明 |
| --- | --- | --- | --- | --- |
| `DANMU_MSG` | JSON 数组 | `danmu` | `text` | 取 `info[1]` 弹幕原文 |
| `SEND_GIFT` | JSON | `gift` | `giftName`、`quantity`、`unitPrice` | 传统 JSON 礼物包 |
| `SEND_GIFT_V2` | Protobuf | `gift` | `giftName`、`quantity`、`unitPrice`，盲盒额外含 `blindGiftName` | 一次盲盒批次内每个 `gift_items` 结果拆分为独立礼物事件 |
| `GUARD_BUY` | JSON | `guard` | `guardLevel`、`quantity` | 上舰 |
| `USER_TOAST_MSG` | JSON | `guard` | `guardLevel`、`quantity` | 上舰提示包 |
| `USER_TOAST_MSG_V2` | 嵌套 JSON | `guard` | `guardLevel`、`quantity` | 上舰提示 V2 包（优先读 `guard_info`/`pay_info`/`sender_uinfo`） |
| `SUPER_CHAT_MESSAGE` | JSON | `superchat` | `text`、`amount` | SC 原文（`message`）与人民币金额（`amount` 或 `price`） |
| `INTERACT_WORD` | JSON | `interact` | `msgType` | 传统互动包 |
| `INTERACT_WORD_V2` | Protobuf | `interact` | `msgType` | 当前主流互动 Protobuf 包 |
| `WELCOME` | JSON | `interact` | `msgType`（缺省补 `1`） | 观众入场 |
| `WELCOME_GUARD` | JSON | `interact` | `msgType`（缺省补 `1`） | 舰长入场 |
| `LIKE_INFO_V3_CLICK` | JSON | `interact` | `msgType=6` | 直播间点赞 |
| 其他未显式忽略命令 | JSON | `system` | `command`、`unknown=true` | 仅保留命令基础名，不转发原始包体 |

---

## 3. 六类事件 `data` 业务字段与取值规范

| `kind` | 必填字段 | 可选字段 | 字段类型与约束 |
| --- | --- | --- | --- |
| `danmu` | `text` | 无 | 非空字符串（已做首尾 Trim） |
| `gift` | `giftName`、`quantity`、`unitPrice` | `blindGiftName` | `giftName` 非空；`quantity` 整数 `1..2147483647`；`unitPrice` 非负浮点数（单件人民币元，银瓜子为 `0`）；盲盒时 `blindGiftName` 非空 |
| `guard` | `guardLevel`、`quantity` | 无 | `guardLevel` 整数 `0..3`（`1`=总督、`2`=提督、`3`=舰长、`0`=未知）；`quantity` 整数 `1..2147483647` |
| `superchat` | `text`、`amount` | 无 | `text` 非空；`amount` 非负浮点数（人民币元） |
| `interact` | `msgType` | 无 | 整数 `1..6`：`1` 入场、`2` 关注、`3` 分享、`4` 特别关注、`5` 互相关注、`6` 点赞 |
| `system` | `command`、`unknown` | 无 | `command` 非空字符串；`unknown` 为布尔值 `true` |

### 礼物单价与盲盒拆项细节

- **单价计算**：银瓜子（`coin_type` 忽略大小写等于 `"silver"`）`unitPrice` 恒为 `0`。金瓜子按 `total_coin / 1000 / quantity` 换算为单件人民币元（缺失 `total_coin` 时依次回退至 `discount_price` / `price`）。
- **批量礼物**：单次批量赠送只发 **1 条**事件，通过 `data.quantity` 表达数量；插件或规则如需按数量计算，请自行读取 `quantity`。
- **盲盒礼物**：`data.giftName` 为**爆出礼物名**，`data.blindGiftName` 为**盲盒名**；插件或事件规则可同时支持匹配两者。

---

## 4. `user.face` 头像提取与按需补全规则

底座自 `v1.2.9` 起在 `user` 中提供可选 `face` 字段（合法性约束：非空、`http://` 或 `https://`、无控制字符/空白、长度 `<= 512` 字节；若为 `http://*.hdslb.com` 自动升级为 `https://`）。

1. **包内直取（全事件通用）**：
   - `DANMU_MSG`：从 `info[0][15]`（对象或内嵌 JSON 字符串）的 `user.base.face` 提取；
   - `SEND_GIFT` / `SEND_GIFT_V2`：取 `data.face`、`sender_uinfo.base.face` 或 Protobuf 字段；
   - `GUARD_BUY` / `USER_TOAST_MSG*`：取 `sender_uinfo.base.face` 或 `data.face`；
   - `SUPER_CHAT_MESSAGE`：取 `user_info.face` 或 `data.face`；
   - `INTERACT_WORD` / `INTERACT_WORD_V2`：取 `uinfo.base.face`、`data.face` 或 Protobuf 字段。
2. **有界内存缓存与无凭据按需补全（`AvatarResolver`）**：
   - 任何事件只要提取到合法 `face`，立即写入内存缓存（容量上限 `2048` 条，成功缓存 TTL `6h`，失败负缓存 TTL `60s`，并发同 UID 请求合并 `inflight` 去重）。
   - **仅当 `danmu`、`gift`、`guard`、`superchat` 四类核心事件缺失 `face` 时**，桌面端在 `800ms` 超时内异步请求无 Cookie 公开接口 `https://api.bilibili.com/x/web-interface/card?mid=<uid>&photo=false` 补全头像；超时或失败则省略 `face`，不阻塞事件主链路。
   - **`interact` 与 `system` 事件不触发远程补全**（若原始互动包未携带头像且缓存未命中，则省略 `user.face`）。

---

## 5. 已知忽略包与去重机制

### 底座直接丢弃的噪声包

| 原始 `cmd` | 丢弃原因 |
| --- | --- |
| `COMBO_SEND` | 与 `SEND_GIFT` / `SEND_GIFT_V2` 重复 |
| `COMBO_END` | 连击结束汇总展示包 |
| `GIFT_STAR_PROCESS` | 礼物星进度派生状态 |
| `LIKE_INFO_V3_UPDATE` | 点赞汇总数值，主事件已由 `LIKE_INFO_V3_CLICK` 承载 |

### 去重与语义 ID

- **桌面端去重器**：实时分发链路内置 `2 分钟` 滑动窗口，按事件 `id` 去重（`cmd/base -sim` 无此窗口去重；推荐插件自身也维护有界去重集保证幂等）。
- **语义 ID 生成规则**：
  - `DANMU_MSG` / 传统 JSON `SEND_GIFT`：`sha256(room + "\x00" + rawBody)` 前 16 字节十六进制（前缀 `bili-`）；
  - `SEND_GIFT_V2`：按 `room + uid + tid + giftId + giftName + timestamp + index` 生成独立语义 ID；
  - `GUARD_BUY` / `USER_TOAST_MSG*`：按 `room + uid + guardLevel + num + (startTime 或 payflowID)` 合并去重；
  - `SUPER_CHAT_MESSAGE`：按 `room + scID` 去重；
  - `INTERACT_*` / `LIKE_INFO_V3_CLICK`：按 `room + uid + msgType + timestamp` 去重。
- 只有 `plugin.json` 的 `subscribe` 中包含对应 `kind` 的**运行中**插件才会收到该事件；桌面端“真实业务事件”历史列表只展示前五类业务事件，不展示 `system`。

---

## 6. 废弃字段与「未提供给插件的数据」清单

### 严禁读取的废弃旧字段

| 已废弃字段 | 当前规范字段 |
| --- | --- |
| 顶层 `text` | `data.text` |
| `data.num` | `data.quantity` |
| 礼物 `data.price` | `data.unitPrice` |
| SC `data.price` | `data.amount` |
| `data.guard_level` | `data.guardLevel` |
| `data.msg_type` | `data.msgType` |

### 当前明确未提供给插件的数据（防幻觉边界）

以下信息虽然 B 站原始包或底座内部可能存在，但**当前事件契约 v1 并未下发给插件**：

- 粉丝勋章（粉丝牌名称、等级、点亮状态）与用户大航海/房管身份标识（非上舰事件中无法从 `danmu`/`gift` 得知发送者当前是否舰长或房管）；
- 礼物数字 ID（`giftId`）、货币类型原始字符串（`coin_type`，仅能通过 `unitPrice == 0` 识别银瓜子/免费礼物）；
- 弹幕表情包图片 URL、弹幕颜色、回复/艾特目标 UID；
- 直播间实时人气值（`op=3`）、直播间开播/下播状态通知、`realRoom` / `anchorUid` 独立推送；
- B 站登录 Cookie、弹幕认证 Token 或任何原始 JSON/Protobuf 载荷。
