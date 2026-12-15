# Srelm 事件契约与 B 站映射表

本文档对应插件事件 `schemaVersion: 1`（底座 `v1.2.10`）。底座只向插件发送执行玩法所需的归一化字段，并在 v1.2.9 起向后兼容地支持可选 `user.face` 头像 URL 透传（不发送 Cookie、认证 token、二维码凭证或完整原始 WebSocket 包）。

## 信封

```json
{
  "schemaVersion": 1,
  "id": "bili-a1b2c3d4",
  "kind": "gift",
  "source": "bilibili",
  "ts": "2026-11-03T17:00:00Z",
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

| 字段 | 位置 | 说明 |
|---|---|---|
| `schemaVersion` | 顶层 | 固定为 `1` |
| `id` | 顶层 | 底座生成的稳定去重标识 |
| `kind` | 顶层 | 六类事件之一 |
| `source` | 顶层 | `bilibili` 或 `sim` |
| `ts` | 顶层 | RFC 3339 时间 |
| `room` | 顶层 | B 站真实房间号；模拟事件可省略 |
| `user` | 顶层 | 发送者身份唯一来源，包含必填 `uid`、`uname` 与可选 `face`（v1.2.9 起透传/补全的公开头像 URL） |
| `data` | 顶层 | 对应事件类型的全部业务字段 |

有发送者时 `user.uid` 和 `user.uname` 必须同时存在。`system` 等没有发送者的事件可以省略 `user`。用户身份不会重复写入 `data`。

## 已支持事件

| B 站原始命令 | 原始编码 | `kind` | `data` 字段 | 说明 |
|---|---|---|---|---|
| `DANMU_MSG` | JSON | `danmu` | `text` | `data.text` 是弹幕原文 |
| `SEND_GIFT` | JSON | `gift` | `giftName`、`quantity`、`unitPrice` | 传统 JSON 礼物包 |
| `SEND_GIFT_V2` | protobuf | `gift` | `giftName`、`quantity`、`unitPrice`，盲盒额外含 `blindGiftName` | 一个 `gift_items` 结果产生一个礼物事件 |
| `GUARD_BUY` | JSON | `guard` | `guardLevel`、`quantity` | 上舰 |
| `USER_TOAST_MSG` | JSON | `guard` | `guardLevel`、`quantity` | 上舰提示 JSON 包 |
| `USER_TOAST_MSG_V2` | 嵌套 JSON | `guard` | `guardLevel`、`quantity` | 上舰提示 V2 包 |
| `SUPER_CHAT_MESSAGE` | JSON | `superchat` | `text`、`amount` | SC 原文与人民币金额 |
| `INTERACT_WORD` | JSON | `interact` | `msgType` | 互动类型 |
| `INTERACT_WORD_V2` | protobuf | `interact` | `msgType` | 当前主要互动命令 |
| `WELCOME` | JSON | `interact` | `msgType=1` | 入场 |
| `WELCOME_GUARD` | JSON | `interact` | `msgType=1` | 舰长入场 |
| `LIKE_INFO_V3_CLICK` | JSON | `interact` | `msgType=6` | 点赞 |
| 其他未显式忽略的命令 | JSON | `system` | `command`、`unknown=true` | 保留命令名，不转发完整包 |

带参数的原始命令先去掉冒号后缀再匹配，例如 `DANMU_MSG:4:0:2:2:2:0` 按 `DANMU_MSG` 处理。

## 业务字段

| `kind` | 必填业务字段 | 可选字段 | 规则 |
|---|---|---|---|
| `danmu` | `data.text` | 无 | 弹幕原文，不能为空 |
| `gift` | `data.giftName`、`data.quantity`、`data.unitPrice` | `data.blindGiftName` | `quantity` 是本次事件数量，范围为 `1..2147483647`；`unitPrice` 是单件人民币价格 |
| `guard` | `data.guardLevel`、`data.quantity` | 无 | `quantity` 范围为 `1..2147483647`；`1=总督`、`2=提督`、`3=舰长`，未知等级为 `0` |
| `superchat` | `data.text`、`data.amount` | 无 | `amount` 是人民币金额 |
| `interact` | `data.msgType` | 无 | 见下方互动类型表 |
| `system` | `data.command`、`data.unknown` | 无 | `unknown=true` 表示未归一的命令 |

礼物价格由底座按“总价 ÷ 数量”换算成单件人民币价格。一次批量赠送只产生一个礼物事件，`quantity` 保留批次数量。规则需要按数量计算时由插件读取 `quantity`，底座不会把同一批次拆成多行。

盲盒礼物同时携带盲盒名和爆出礼物名：

```json
{
  "giftName": "爱心抱枕",
  "blindGiftName": "心动盲盒",
  "quantity": 1,
  "unitPrice": 1
}
```

插件规则既可以匹配 `giftName=爱心抱枕`，也可以匹配 `blindGiftName=心动盲盒`。

## 互动类型

| `data.msgType` | 含义 |
|---:|---|
| `1` | 入场 |
| `2` | 关注 |
| `3` | 分享 |
| `4` | 特别关注 |
| `5` | 互相关注 |
| `6` | 点赞 |

## 已知忽略包

以下包属于重复展示、连击汇总或派生 UI 状态，底座直接丢弃：

| 原始命令 | 原因 |
|---|---|
| `COMBO_SEND` | 与 `SEND_GIFT`/`SEND_GIFT_V2` 重复 |
| `COMBO_END` | 连击结束汇总 |
| `GIFT_STAR_PROCESS` | 礼物星进度派生状态 |
| `LIKE_INFO_V3_UPDATE` | 点赞汇总，主事件使用 `LIKE_INFO_V3_CLICK` |

其他系统命令如 `ONLINE_RANK_COUNT`、`ONLINE_RANK_V3`、`STOP_LIVE_ROOM_LIST`、`WATCHED_CHANGE`、`WIDGET_*` 会按 `system` 归一化并只有在插件订阅 `system` 时才分发。基础 GUI 的“真实事件”历史只展示五类业务事件，因此这些系统包不会出现在业务事件列表。

## 分发与去重

- 只有已启动且 `plugin.json` 的 `subscribe` 包含对应 `kind` 的插件才会收到事件。
- `Srelm锁链整蛊` 订阅 `danmu`、`gift`、`guard`、`superchat`、`interact`，不订阅 `system`。
- 仓库中的 `_echo-go` 订阅全部六类，可用于当前入口规则下的契约联调；`_echo-py` 依赖 `PATH` 中的 `python`，不符合 `entry.command[0]` 必须是插件目录内相对文件的规则，不属于受支持的发布或联调示例。
- 桌面底座的实时分发器会在 2 分钟窗口内按 `id` 去重；`cmd/base -sim` 演练不带同样的时间去重器，插件自身也可以维护独立去重集合。
- 桌面底座对弹幕和传统 JSON 礼物包使用“房间 + 原始包字节”的 SHA-256 哈希，不进行 JSON 规范化重编码。
- `SEND_GIFT_V2` 每个爆出结果使用独立语义 ID。
- SC 使用 SC 消息 ID。
- 互动使用“房间 + UID + 类型 + 时间”。
- 上舰的新旧命令按“房间 + UID + 等级 + 数量 + 开始时间/流水号”合并。

## 字段约束

当前契约只接受以下规范字段，不接受别名：

| 旧字段 | v1 字段 |
|---|---|
| 顶层 `text` | `data.text` |
| `data.num` | `data.quantity` |
| 礼物 `data.price` | `data.unitPrice` |
| SC `data.price` | `data.amount` |
| `data.guard_level` | `data.guardLevel` |
| `data.msg_type` | `data.msgType` |

机器可读契约见 `contracts/event.schema.json`。
