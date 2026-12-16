# stdio JSON Lines v1

UTF-8，一行一条 JSON，单行上限 1 MiB，必须刷新输出。所有请求和响应都携带 `id`，用于关联操作及其结果。

当前底座版本：`1.2.13`。传输协议版本仍为 `protocol=1`，归一化事件 `schemaVersion=1`，插件 API 版本为 `1`。

## 底座 -> 插件

握手：

```json
{"v":1,"type":"hello","id":"hello-1","payload":{"base":"1.2.13","protocol":1}}
```

`hello` 只声明底座版本与传输协议版本。插件是否可以运行，由 `plugin.json` 中的 `pluginApiVersion`、`eventSchemaVersion` 与可选的 `minBaseVersion`（SemVer `x.y.z`）共同决定，详见 `contracts/plugin.schema.json`。`pluginApiVersion` 与 `eventSchemaVersion` 必须显式声明；缺失、其他值或未声明字段都会被拒绝；若声明 `minBaseVersion`，底座低于该版本时会在在线更新、离线导入/更新与启动扫描阶段拦截并引导升级底座。插件目录内可附带可选的 `onboarding.json` 新手引导侧车文件（契约见 `contracts/onboarding.schema.json`）。

事件：

```json
{"v":1,"type":"event","id":"ev-...","payload":{"schemaVersion":1,"id":"bili-...","kind":"gift","source":"bilibili","ts":"2026-11-03T17:00:00Z","room":"23617630","user":{"uid":10450385,"uname":"桃桃摩卡呼呼大睡zzZ","face":"https://i0.hdslb.com/bfs/face/..."},"data":{"giftName":"爱心抱枕","quantity":1,"unitPrice":1}}}
```

归一化事件只承载插件执行业务所需的字段：

| `kind` | 业务字段 |
|--------|----------|
| `danmu` | `data.text`：弹幕原文 |
| `gift` | `data.giftName`、`data.quantity`（本次批次数量）、`data.unitPrice`（单件人民币价格）；盲盒可含 `data.blindGiftName` |
| `guard` | `data.guardLevel`、`data.quantity` |
| `superchat` | `data.text`：SC 原文；`data.amount`：SC 金额 |
| `interact` | `data.msgType`：1 进入、2 关注、3 分享、4 特别关注、5 互相关注、6 点赞 |
| `system` | `data.command`、`data.unknown` |

所有事件另含 `schemaVersion=1`、`id`、`kind`、`source`、`ts`、`data` 和可选 `room`。平台提供发送者信息时，事件还包含唯一身份字段 `user: {"uid": 10001, "uname": "昵称", "face": "https://..."}`（`face` 为可选字段，v1.2.9 起在B站业务包中自动提取并在缺失时通过公开名片缓存按需补全，无头像时省略）；业务字段中不重复 UID、昵称或用户名。插件可用它判断特定用户送礼、上舰、发 SC 或互动及展示玩家头像。底座不向插件发送 Cookie、认证 token 或完整原始 WebSocket 包。完整规则见 `docs/EVENT-MAPPING.md` 和 `contracts/event.schema.json`。

批量礼物只用一条事件表示，`data.quantity` 是该批数量。`SEND_GIFT_V2` 的盲盒结果按每个 `gift_items` 项分别分发，`data.giftName` 是爆出礼物名，`data.blindGiftName` 是盲盒名。`COMBO_SEND`、`COMBO_END`、`GIFT_STAR_PROCESS` 和点赞汇总包属于重复展示或派生状态，由底座丢弃，不再次发给插件。带冒号参数的 `cmd` 先按基础命令归类。

### 前向兼容与字段解析原则（生产端 vs 消费端）

- **单向向后兼容原则**：底座与插件独立演进。**新版底座必须 100% 兼容旧版插件**（底座升级不得破坏既有插件功能或逼迫旧插件同步发版）；**新插件不要求兼容旧版底座**（新插件可直接使用新底座能力，旧底座用户升级底座即可）。
- **清单严格校验不变**：底座对插件交付的 `plugin.json` 与 `onboarding.json` 保持 `DisallowUnknownFields()` 严格校验不变。
- **底座出站校验与 Additive-Only 演进（Producer）**：在 `protocol=1` / `eventSchemaVersion=1` 生命周期内，底座只做 Additive-Only 演进（只增可选字段与可选能力，不删改既有字段）；`contracts/event.schema.json` 中声明的 `"additionalProperties": false` 仅用于约束**底座自身出站事件**，确保不向插件输出未定义字段或泄露敏感信息。
- **插件宽容读取铁律（Consumer / Tolerant Reader）**：插件解析来自底座的 `ipc` 消息、`event` 信封、`user`、`data`、`command` 时，**禁止启用拒绝未知字段的严格反序列化模式**（例如 Go `json.Decoder.DisallowUnknownFields()`、Python Pydantic `extra="forbid"` 等），也**不得直接复用底座出站的严格 `events.Validate`**；只需校验必需字段与数值范围，遇到已知事件携带额外可选字段（如 v1.2.9 新增的 `user.face` 或未来扩展字段）时，**必须忽略多余字段并继续正常处理当前事件**，不得把整条事件判为无效并丢弃。
- **按需订阅与状态节流**：`plugin.json` 的 `subscribe` 应只声明插件实际消费的事件类型，避免空转接收高频 `danmu` / `interact` 事件并挤占写入队列与 stdout；高频事件下状态回包应做适当节流/合批。

操作命令：

```json
{"v":1,"type":"command","id":"scan-windows","payload":{"cmd":"scan-windows"}}
```

带参数操作命令：

```json
{"v":1,"type":"command","id":"action:Srelm锁链整蛊:set-count:1","payload":{"cmd":"set-count","value":12}}
```

`plugin.json` 的 `actions[].input` 可声明整数参数；底座负责在发送前校验 `min`、`max` 和整数类型。

事件规则命令：

```json
{"v":1,"type":"command","id":"event-rules:apply","payload":{"cmd":"reload-rules"}}
{"v":1,"type":"command","id":"event-rules:test","payload":{"cmd":"test-rules","rule":{"id":"gift-1","title":"人气票","enabled":true,"event":"gift","userFilter":{"enabled":false},"match":{"giftName":"人气票","minQuantity":1},"action":{"type":"add","value":10,"allowNegative":false}},"input":{"giftName":"人气票","quantity":10,"current":0}}}
```

插件必须在相同 `id` 的 `action` 中返回应用结果或测试结果。测试命令只能计算结果，不得修改真实插件状态。

心跳和退出：

```json
{"v":1,"type":"ping","id":"ping-1"}
{"v":1,"type":"shutdown","id":"bye"}
```

### 写入队列与健康检查

底座与每个插件之间使用独立的异步有界写入队列：

- 每个插件的队列容量默认为 `128` 条消息。
- 底座向单个插件同步发送控制命令或调用 `SendEvent` 时，写入队列已满最多等待 `5` 秒，超时后丢弃并计数；而直播高并发异步分发路径（`EnqueueEvent`）在队列已满（默认 `128` 条）时会立即丢弃并计数，避免阻塞主分发循环影响其他插件。每个插件拥有独立的事件分发队列，因此某个慢插件不会阻塞其他插件接收事件。
- 单次写入插件 stdin 的超时上限为 `5` 秒。
- 同一插件的所有消息经同一队列串行写入，保证事件到达顺序与分发顺序一致。插件不需要处理并发行，只需要保证逐行读取、逐行解析。
- 底座默认每 `10` 秒向已启动的插件发送一次 `ping`。插件必须返回相同 `id` 的 `pong`。
- 超过 `30` 秒没有收到任何 `pong`（约连续 `3` 次 ping 无应答）时，底座判定该插件失联并进行隔离，界面中的运行统计会显示心跳失败次数。插件进程本身的存活状态、发送数量、丢弃数量、队列深度和平均写入延迟，都可以在插件页的运行统计中查看。

### 运行环境与数据目录

插件子进程的环境变量经过过滤，只继承定位系统与解释器所需的变量，例如 `PATH`、`SYSTEMROOT`、`TEMP`、`LOCALAPPDATA` 等。`BILI_*`、`SRELM_*` 以及名称中含有 `TOKEN`、`SECRET`、`PASSWORD`、`COOKIE` 的变量不会被继承。登录会话、Cookie 与弹幕认证 token 不会通过环境变量、事件或插件配置发送给插件。

当前插件仍与底座运行在同一 Windows 用户下，不是文件系统沙箱。恶意插件可以尝试直接读取该用户的本地数据文件；底座只应安装可信插件。真正的同用户凭据隔离需要独立安全主体、AppContainer 或专用凭据代理。

底座在启动插件时显式传入一个变量：

```text
SRELM_PLUGIN_DATA_DIR=<程序目录>/plugin-data/<插件名>
```

该目录在启动前创建，是插件唯一可写的运行时数据位置。插件应当把配置、缓存和运行时文件写在这里，不要写入插件安装目录。安装目录用于存放插件代码与清单，可能位于程序目录并需要保留为只读使用。

## 插件 -> 底座

就绪：

```json
{"v":1,"type":"ready","id":"r1","payload":{"plugin":"Srelm锁链整蛊","version":"1.1.9"}}
```

状态和普通动作：

```json
{"v":1,"type":"action","id":"state-...","payload":{"count":10,"locked":true,"hidden":false}}
```

带选项的命令响应使用请求的同一个 `id`：

```json
{"v":1,"type":"action","id":"options:chain:targetTitle:...","payload":{"options":{"targetTitle":["窗口 A","窗口 B"]}}}
```

日志和心跳：

```json
{"v":1,"type":"log","id":"log-...","payload":{"level":"info","msg":"rules reloaded"}}
{"v":1,"type":"pong","id":"ping-1"}
```

`pong` 必须原样返回 `ping` 的 `id`，用于底座更新该插件的最近心跳时间。

## 生命周期

- 插件启动后 5 秒内必须发送 `ready`，超时判启动失败。
- 插件崩溃时底座隔离该进程，不退出其他插件。
- 底座发给同一插件的并发消息必须串行写成完整 JSON 行，插件按行读取即可。
- 底座使用 Windows Job Object 管理整棵插件进程树。发送 `shutdown` 后 2 秒仍未退出时，底座终止该插件及其派生的子进程；停止插件或退出底座时同样结束整棵树，不残留子进程。
