# stdio JSON Lines v1 进程协议

UTF-8 编码，每行一条完整 JSON，单行上限 `1 MiB`（`1048576` 字节），每次写入后必须立即 `Flush()`。所有请求与响应均携带 `id` 字段，用于关联指令、回调及异步操作结果。

当前底座基线版本：`1.3.1` · `protocol=1` · `pluginApiVersion=1` · `eventSchemaVersion=1`。

---

## 1. 底座 → 插件（Host to Plugin）

### 1.1 启动握手（`hello`）

```json
{"v":1,"type":"hello","id":"hello-1","payload":{"base":"1.3.1","protocol":1}}
```

`hello` 仅用于声明当前底座版本与传输协议版本（只作诊断参考，不得用于拒载更高版本的底座）。插件是否允许加载与运行，由 `plugin.json` 中的 `pluginApiVersion`、`eventSchemaVersion` 与可选的 `minBaseVersion`（SemVer `x.y.z`）共同决定，完整约束见 [plugin.schema.json](./plugin.schema.json)：

- `pluginApiVersion` 与 `eventSchemaVersion` 必须显式声明为 `1`，缺失、其他值或包含未声明字段都会被严格拒绝。
- 若声明 `minBaseVersion`，当底座版本低于该值时，宿主会在在线更新/安装、离线 ZIP/文件夹导入更新以及启动扫描阶段拦截并引导用户先升级底座。
- 插件目录内可附带可选的 `onboarding.json` 新手引导侧车文件（契约见 [onboarding.schema.json](./onboarding.schema.json)）。

### 1.2 归一化事件（`event`）

```json
{
  "v": 1,
  "type": "event",
  "id": "ev-bili-1001",
  "payload": {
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
}
```

归一化事件只承载插件执行玩法所需的最小业务字段：

| `kind` | 业务字段（`data`） | 说明 |
| --- | --- | --- |
| `danmu` | `text` | 弹幕原文（非空字符串） |
| `gift` | `giftName`、`quantity`、`unitPrice`、可选 `blindGiftName` | `quantity` 为批次数量，`unitPrice` 为单件人民币元（银瓜子为 `0`）；盲盒拆出礼物时同时携带 `blindGiftName` |
| `guard` | `guardLevel`、`quantity` | `guardLevel` 为 `0..3`（`1` 总督、`2` 提督、`3` 舰长、`0` 未知） |
| `superchat` | `text`、`amount` | SC 留言原文与人民币金额 |
| `interact` | `msgType` | `1` 进入、`2` 关注、`3` 分享、`4` 特别关注、`5` 互相关注、`6` 点赞 |
| `system` | `command`、`unknown` | 未显式忽略的平台命令基础名与 `unknown: true`（不转发原始包体） |

通用字段与发送者规范：

- 所有事件均包含 `schemaVersion=1`、`id`、`kind`、`source`（`bilibili` 或 `sim`）、`ts`（RFC 3339 UTC）、`data` 及可选 `room`。
- 平台提供发送者信息时，事件包含唯一身份对象 `user: {"uid": 10001, "uname": "昵称", "face": "https://..."}`。`face` 为可选字段（底座 `v1.2.9+` 在 B 站业务包中提取，并在 `danmu`/`gift`/`guard`/`superchat` 缺失时通过无 Cookie 公开名片接口 `800ms` 限时按需补全；`interact` 与 `system` 不触发远程补全）。
- 业务字段 `data` 中不重复 `uid`、`uname` 或昵称；底座绝不向插件发送 Cookie、认证 Token 或完整原始 WebSocket 包。
- 批量礼物仅发一条事件并通过 `data.quantity` 表达数量；`SEND_GIFT_V2` 盲盒按每个 `gift_items` 拆分为独立 `gift` 事件；`COMBO_SEND`、`COMBO_END`、`GIFT_STAR_PROCESS` 与 `LIKE_INFO_V3_UPDATE` 由底座直接丢弃。带冒号后缀的 `cmd` 先按基础命令归类。完整映射见 [EVENT-MAPPING.md](../docs/EVENT-MAPPING.md) 与 [event.schema.json](./event.schema.json)。

### 1.3 前向兼容与消费端宽容读取原则（Producer vs Consumer）

- **单向向后兼容**：底座与插件独立演进。**新版底座必须 100% 兼容旧版插件**；新插件若依赖高版本底座特性，可通过 `minBaseVersion` 显式声明。
- **清单严格校验不变**：底座加载与校验插件交付的 `plugin.json` 和 `onboarding.json` 时保持 `DisallowUnknownFields()` 严格模式。
- **底座出站严格校验（Producer）**：在 `protocol=1` / `eventSchemaVersion=1` 生命周期内，底座仅做 Additive-Only 演进（只增可选字段与可选能力，不删改既有字段语义）；`contracts/event.schema.json` 中的 `"additionalProperties": false` 仅用于约束**底座自身出站事件**，防止输出未定义字段或泄露凭据。
- **插件宽容读取铁律（Consumer / Tolerant Reader）**：插件解析来自底座的 `ipc` 消息、`event` 信封、`user`、`data`、`command` 时，**严禁启用拒绝未知字段的严格反序列化模式**（例如 Go `json.Decoder.DisallowUnknownFields()`、Pydantic `extra="forbid"` 等），也**不得直接复用底座出站的 `events.Validate`**；只需校验自身必需字段与合法数值范围，遇到额外可选字段时**必须忽略多余键并继续正常处理事件**。
- **按需订阅与状态节流**：`plugin.json` 的 `subscribe` 应只声明实际消费的事件类型，避免空转接收高频 `danmu` / `interact` 事件；高频事件下状态回包应做合适节流或合并。

### 1.4 控制命令（`command`）

无参操作或扫描命令：

```json
{"v":1,"type":"command","id":"scan-windows","payload":{"cmd":"scan-windows"}}
```

带整数参数的操作命令（`plugin.json` 的 `actions[].input` 由底座预先校验整数类型与 `min`/`max`）：

```json
{"v":1,"type":"command","id":"action:Srelm锁链整蛊:set-count:1","payload":{"cmd":"set-count","value":12}}
```

可视化事件规则命令：

```json
{"v":1,"type":"command","id":"event-rules:apply","payload":{"cmd":"reload-rules"}}
{"v":1,"type":"command","id":"event-rules:test","payload":{"cmd":"test-rules","rule":{"id":"gift-1","title":"人气票","enabled":true,"event":"gift","userFilter":{"enabled":false},"match":{"giftName":"人气票","minQuantity":1},"action":{"type":"add","value":10,"allowNegative":false}},"input":{"giftName":"人气票","quantity":10,"current":0}}}
```

插件必须在相同 `id` 的 `action` 消息中返回命令结果（宿主同步等待上限 `8s`）。其中 `test-rules` 等规则试算命令**只能执行纯计算，严禁修改插件真实运行状态或落盘文件**。

声明式授权交互命令（仅当插件在 `plugin.json` 声明 `license.required: true` 时由宿主按需转发；底座自身不参与任何授权校验）：

```json
{"v":1,"type":"command","id":"license:demo:status:1","payload":{"cmd":"license-status"}}
{"v":1,"type":"command","id":"license:demo:activate:2","payload":{"cmd":"license-activate","key":"<license-key>"}}
{"v":1,"type":"command","id":"license:demo:unbind:3","payload":{"cmd":"license-unbind"}}
```

上述命令在 `protocol=1` 下遵循 Additive-Only 演进与消费端宽容读取原则：未使用授权能力的插件无需处理这些命令；声明 `license.required: true` 的插件必须在复用请求 `id` 的 `action` 消息中返回最新 `license` 状态快照（授权状态查询等待上限 `8s`，激活/解绑联网请求等待上限 `15s`）。

### 1.5 心跳探测与优雅退出（`ping` / `shutdown`）

```json
{"v":1,"type":"ping","id":"ping-1"}
{"v":1,"type":"shutdown","id":"bye"}
```

---

## 2. 写入队列与健康检查

底座与每个插件之间维护独立的异步有界写入队列与单写者 goroutine：

- **队列容量与背压**：每插件默认容量为 `128` 条消息。
  - 直播高并发异步分发路径（`EnqueueEvent`）在队列满时立即丢弃并计数，避免阻塞主分发循环影响其他插件；
  - 同步控制命令或 `SendEvent` 在队列满时最多等待 `5s`，超时后丢弃并计数；
  - 单次写入插件 `stdin` 的超时上限为 `5s`。
- **串行保序**：同一插件的全部消息由同一队列串行写入 `stdin`，到达顺序与分发顺序一致，插件只需逐行读取、逐行解析。
- **心跳保活**：底座默认每 `10s` 向运行中插件发送一次 `ping`，插件必须在快速通道原样回复相同 `id` 的 `pong`。超过 `30s`（约连续 `3` 次 `ping`）未收到匹配 `pong`，底座判定该插件失联并隔离。插件的存活状态、发送数、丢弃数、队列深度、平均写入延迟及心跳失败次数均可在插件详情页查看。

---

## 3. 运行环境与数据目录隔离

- **环境变量白名单**：插件子进程仅继承定位系统与运行时所需的基础变量（如 `PATH`、`SYSTEMROOT`、`TEMP`、`LOCALAPPDATA` 等）。`BILI_*`、`SRELM_*` 以及名称含 `TOKEN`、`SECRET`、`PASSWORD`、`COOKIE` 的变量全部过滤不继承；登录会话、Cookie 与弹幕认证 Token 绝不会通过环境变量、事件或配置发给插件。
- **同用户进程边界**：插件当前仍与底座运行在同一 Windows 用户权限下，并非操作系统级文件系统沙箱；底座只应安装来源可信的插件。
- **插件可写数据目录**：桌面端与 `cmd/base` 启动插件前均会创建并显式注入：

```text
SRELM_PLUGIN_DATA_DIR=<程序目录>/plugin-data/<插件名>
```

插件必须将配置文件、状态、规则、缓存与上传资源写入 `SRELM_PLUGIN_DATA_DIR`，禁止写入只读的插件安装目录（在脱离底座单独调试时若该变量为空，应安全回退到本地临时或工作目录）。

---

## 4. 插件 → 底座（Plugin to Host）

### 4.1 就绪声明（`ready`）

```json
{"v":1,"type":"ready","id":"r1","payload":{"plugin":"Srelm锁链整蛊","version":"1.1.12"}}
```

### 4.2 状态上报与命令响应（`action`）

主动推送状态快照（宿主合并存储，单插件上限 `64` 个键且合并 JSON `<= 64 KiB`）：

```json
{"v":1,"type":"action","id":"state-1","payload":{"count":10,"locked":true,"hidden":false}}
```

动态选项扫描响应（必须原样复用请求 `id`）：

```json
{"v":1,"type":"action","id":"options:chain:targetTitle:1","payload":{"options":{"targetTitle":["窗口 A","窗口 B"]}}}
```

授权状态上报或授权命令响应（主动推送或原样复用 `license-*` 请求 `id`，由宿主合并跟踪而不占用 `status.fields` 的 `64` 键配额）：

```json
{
  "v": 1,
  "type": "action",
  "id": "license:demo:status:1",
  "payload": {
    "license": {
      "state": "active",
      "maskedKey": "XXXX-****-****-ABCD",
      "activatedAt": "2026-12-17T04:00:00Z",
      "unbindAvailableAt": "2027-01-16T04:00:00Z",
      "message": "授权有效"
    }
  }
}
```

- `license.state`：插件上报的状态标识（常见值：`unlicensed`、`active`、`offline_locked`、`revoked`；宿主按通用字符串透传，遇到未知值时降级展示）。
- `license.maskedKey`：脱敏授权码（禁止上报完整明文授权码）。
- `license.activatedAt` / `license.unbindAvailableAt`：RFC 3339 时间戳（可选，后者用于提示自助解绑冷却时间）。
- `license.message`：可选的面向用户提示或错误说明；命令失败时还可同时返回顶层 `"error"` 字段。

### 4.3 结构化日志与心跳回包（`log` / `pong`）

```json
{"v":1,"type":"log","id":"log-1","payload":{"level":"info","msg":"rules reloaded"}}
{"v":1,"type":"pong","id":"ping-1"}
```

- `log.level` 支持 `debug`、`info`、`warn`、`error`，宿主单条最多保留 `4000` runes，不得在日志中包含凭据或密钥。
- `pong` 必须原样返回 `ping` 的 `id`，用于底座刷新插件最近心跳时间戳。

---

## 5. 生命周期约束

1. **启动超时**：插件进程启动后 `5s` 内必须在 `stdout` 发送 `ready`，超时判启动失败。
2. **无黑框静默运行**：Windows GUI 宿主通过 `HideWindow` 与 `CREATE_NO_WINDOW` 启动插件；插件禁止向 `stdout` 打印普通文本、调试横幅或 ANSI 字符。
3. **故障隔离**：单个插件崩溃或超长行断流时，底座仅隔离该插件，不影响底座及其他插件运行（收集最近 `8 KiB` `stderr` 尾栈用于诊断）。
4. **进程树回收**：底座通过 Windows Job Object 托管整棵插件进程树；发送 `shutdown` 后排空写队列并等待最多 `2s`，超时仍未退出时强杀该插件及其全部子进程，确保零残留进程。
