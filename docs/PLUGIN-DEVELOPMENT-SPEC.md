<!-- generated-by: gsd-doc-writer -->
# Srelm 插件开发规范

## 1. 范围与术语

本规范定义 Srelm 直播底座插件在清单、目录、进程协议、事件处理、配置、权限、打包和验收方面的最低要求。

规范用语：

- **必须**：不符合即不能发布或不应加载。
- **不得**：明确禁止。
- **应**：除非有可审查的理由，否则必须遵守。
- **可以**：允许的可选能力。

当前规范对应：

- 底座版本：`1.2.13`
- 插件 API：`1`
- 事件 schema：`1`
- 传输协议：`1`
- 运行平台：Windows 10/11 x64

发生冲突时，以当前 `contracts/protocol.md`、`contracts/plugin.schema.json`、`contracts/event.schema.json`、`contracts/onboarding.schema.json`、宿主实现和可执行测试为准。

## 2. 插件目录与交付物

### 2.1 目录结构

插件安装目录必须至少包含：

```text
<plugin-name>/
  plugin.json
  <entry executable>
  <dependencies and assets>
```

入口、依赖和资源都必须位于插件目录内。不得依赖插件目录外的固定机器路径。

一个可发布的 ZIP 可以有两种结构：

```text
plugin-name/
  plugin.json
  plugin-name.exe
  bin/
    helper.exe
```

或：

```text
plugin.json
plugin-name.exe
bin/
  helper.exe
```

ZIP 必须只包含一个 `plugin.json`。所有文件必须位于同一个插件根目录下，但允许在根目录内继续使用 `bin/`、`assets/` 等子目录；不要同时放入两个插件根目录。

### 2.2 目录名与插件 ID

- `plugin.json` 的 `name` 是稳定插件 ID。
- `name` 必须与安装后的插件目录名完全一致。
- `name` 不得为空、不得有首尾空白、不得以句点结尾、不得等于 `.` 或 `..`、不得是绝对路径，且不得包含 `/`、`\` 或 `:`。
- `name` 不得使用 `.plugin-` 保留前缀、`plugin-data` 保留名称或 Windows 设备名（如 `CON`、`NUL`、`COM1`）。
- 发布后不应更改 `name`。更新包使用 `name` 识别目标插件。
- 面向用户的名称使用 `displayName`，不要为了改名而修改稳定的 `name`。

### 2.3 入口程序

- `entry.command` 必须是字符串数组，至少包含一个元素。
- `entry.command[0]` 必须是插件目录内已经存在的常规文件。
- `entry.command[0]` 不得是绝对路径、盘符路径、目录逃逸路径或系统命令名。
- 宿主不会通过 `PATH` 查找入口程序。
- `entry.command` 的其余元素作为进程参数传入。
- `entry.workdir` 为空时，工作目录为插件根目录。
- `entry.workdir` 非空时，必须是插件目录内存在的目录。

以下写法均不合格：

```json
{"entry":{"command":["python","main.py"]}}
{"entry":{"command":["C:\\Python\\python.exe","main.py"]}}
{"entry":{"command":["..\\outside.exe"]}}
```

脚本语言插件必须编译为本机可执行文件，或把所需解释器和启动器作为插件目录内的本地文件一起交付。

### 2.4 发布包限制

当前导入器对 ZIP 和目录导入应用以下限制：

- 最多 `2048` 个文件。
- 解压后总大小最多 `256 MiB`。
- 不允许符号链接。
- 不允许设备文件、管道或其他非常规文件。
- 不允许路径穿越、绝对路径或 `:` 盘符路径。
- 更新包必须属于同一个 `name`。

发布包不得包含：

- `plugin-data/`、日志、缓存、草稿或测试数据库。
- `config.json` 中的个人配置。
- Cookie、令牌、私钥、账号会话或带访问能力的 URL。
- 构建目录、临时文件和本机绝对路径。

## 3. 清单规范

`plugin.json` 必须是单个 UTF-8 JSON 对象。允许带 UTF-8 BOM，但推荐不写 BOM。

顶层和带固定结构的已知嵌套对象不允许未知字段。`permissions`、`lifecycle` 和 `configSchema` 是映射型字段，其中 `permissions` 的键会在启动校验时限制为当前三种权限，`lifecycle` 当前只校验已支持的 `uninstallCleanup` 值。插件私有配置必须放入 `configSchema`，不得自行扩展清单。

### 3.1 必填字段

| 字段 | 类型 | 约束 |
|---|---|---|
| `name` | string | 稳定 ID，必须与目录名一致 |
| `version` | string | 非空；应使用 SemVer，例如 `1.2.0`。桌面端更新流程只接受更高的 `x.y.z` 版本 |
| `pluginApiVersion` | integer | 当前必须为 `1` |
| `eventSchemaVersion` | integer | 当前必须为 `1` |
| `entry.command` | string[] | 至少一项；第一项为插件目录内相对文件 |
| `subscribe` | string[] | 应只使用当前事件类型；可以为空 |

### 3.2 可选字段

| 字段 | 类型 | 说明 |
|---|---|---|
| `displayName` | string | 界面显示名；`name` 仍是稳定 ID |
| `minBaseVersion` | string | 可选最低底座 SemVer 版本（`x.y.z`）；省略时兼容同契约版本的所有底座 |
| `entry.workdir` | string | 插件目录内的相对工作目录 |
| `permissions` | object | 只允许 `keyboardMouse`、`overlay`、`network` |
| `configSchema` | object | 配置表单和配置校验用的受限 schema |
| `configReloadCommand` | string | 配置保存后发送给插件的命令 |
| `actions` | object[] | 用户可点击的操作 |
| `status.fields` | object[] | 详情页状态字段 |
| `editableFiles` | object[] | 允许在插件数据目录中编辑的文件 |
| `eventRules` | object | 可视化事件规则编辑器声明 |
| `enabled` | boolean | 可选初始提示；最终启用状态由底座配置覆盖 |
| `lifecycle.uninstallCleanup` | string[] | 卸载前清理的安全相对路径 |

### 3.3 已移除字段

以下历史字段不得使用：

- `sourceDir`
- 任何未在当前 Schema 或宿主清单结构声明的字段

### 3.4 订阅

`subscribe` 只能包含：

- `danmu`
- `gift`
- `guard`
- `superchat`
- `interact`
- `system`

插件应只订阅实际需要的事件。未订阅的事件不会分发。`system` 可能包含未归一的低频命令，只有明确需要时才应订阅。

当前宿主只校验 `subscribe` 是字符串数组，尚未在加载阶段拒绝拼错或未知的事件名；这些值不会匹配任何实际事件。发布前必须按上面的枚举和验收清单自行校验。

### 3.5 权限声明

`permissions` 只接受以下键：

| 键 | 表示的能力 |
|---|---|
| `keyboardMouse` | 键盘、鼠标钩子或输入接管 |
| `overlay` | 覆盖窗口或其他置顶显示 |
| `network` | 网络访问或本地网络服务 |

缺失或 `false` 表示未声明。不得拼写扩展权限名。

权限声明不是操作系统沙箱。需要能力时必须在清单中声明，但声明本身不会阻止同一 Windows 用户下的其他进程行为。使用者只应安装来源可信的插件。

### 3.6 操作按钮

`actions` 中每一项：

| 字段 | 要求 |
|---|---|
| `id` | 必填、非空、在插件内唯一，对应命令名。当前宿主只自动校验非空，唯一性属于发布硬要求 |
| `label` | 必填、面向用户 |
| `description` | 可选，说明操作结果或风险 |
| `confirm` | 可选；危险或不可逆操作应设为 `true` |

宿主发送操作命令时使用 `{"cmd":"<action.id>"}`。无参数动作的消息 `id` 通常等于动作 ID；带参数动作使用类似 `action:<插件名>:<动作ID>:<UnixNano>` 的请求 ID。插件返回命令响应时必须原样复用请求 `id`，普通状态上报可以使用自己的消息 ID。

### 3.7 状态字段

`status.fields` 中每一项：

| 字段 | 要求 |
|---|---|
| `key` | 必填，对应状态 payload 的键 |
| `label` | 必填，面向用户 |
| `values` | 可选，字符串值到显示文案的映射 |

插件通过 `action` 消息的 payload 上报状态。当前 Wails 桌面端会合并状态键，并限制：

- 最多 `64` 个状态键。
- 合并后的状态 JSON 最大 `64 KiB`。

超过限制时，新键或整次更新可能被丢弃。插件应只上报稳定、必要的状态字段。

### 3.8 可编辑文件

`editableFiles` 中每一项：

| 字段 | 要求 |
|---|---|
| `path` | 必填，插件数据目录内的相对路径 |
| `label` | 必填，界面标签 |
| `description` | 可选，说明文件用途 |
| `reloadCommand` | 可选，保存后发送的命令 |

`path` 不得是绝对路径，不得包含目录逃逸，不得指向符号链接。`.json` 文件在保存前必须通过 JSON 语法检查。宿主以 `0600` 权限原子写入，并在声明了 `reloadCommand` 时发送命令。

### 3.9 事件规则声明

`eventRules` 必须是对象，当前字段如下：

| 字段 | 必须 | 说明 |
|---|---|---|
| `schemaVersion` | 是 | 当前必须为 `1` |
| `path` | 是 | 插件数据目录内的安全相对路径，例如 `rules.json` |
| `resultTitle` | 是 | 规则测试和结果区域标题 |
| `reloadCommand` | 建议 | 规则文件写入后发送的命令 |
| `testCommand` | 建议 | 单条规则测试命令 |
| `resultUnit` | 否 | 结果单位 |
| `defaultValue` | 否 | 规则测试页“当前次数”的默认输入值，不代表插件真实业务初始数量 |
| `defaultRules` | 否 | 首次使用的规则数组，加载清单时必须通过规则校验 |

字段名必须精确为 `reloadCommand`；拼写错误会因未知字段被拒绝。

### 3.10 新手引导侧车（`onboarding.json`）

插件可以在目录根位置附带可选的 `onboarding.json`（完整约束见 `contracts/onboarding.schema.json`），文件大小上限 `256 KiB`，顶层与步骤对象均不允许未知字段：

- `version`（必填）：固定为 `1`。
- `badge` / `title`（可选）：引导卡片徽标与标题。
- `steps`（必填非空数组）：每项包含必填 `id`（文件内唯一）、`targetId`（详情页 DOM `data-tour-id`）、`title`、`content`，以及可选 `tab`（`""` / `overview` / `config` / `rules` / `files`）、`tip`、`preferredSide`（`top` / `bottom` / `left` / `right`，默认 `bottom`）。

## 4. 进程协议

### 4.1 传输

- 使用进程标准输入和标准输出。
- 编码必须为 UTF-8。
- 每条消息必须是单行 JSON 对象，并以换行结束。
- 单行最大 `1 MiB`。
- 输出后必须刷新。
- 标准输出不得输出横幅、调试文本、彩色字符或多行 JSON。
- 标准错误不进入应用的结构化日志，插件应使用 `log` 消息上报可诊断信息。

消息信封：

```json
{"v":1,"type":"event","id":"ev-123","payload":{}}
```

| 字段 | 要求 |
|---|---|
| `v` | 当前必须为 `1` |
| `type` | 必填消息类型 |
| `id` | 请求和响应必须使用同一个 `id` 关联 |
| `payload` | JSON 对象或该消息约定的 JSON 值 |

### 4.2 宿主发送给插件的消息

| `type` | 用途 |
|---|---|
| `hello` | 启动握手，声明底座版本和协议版本 |
| `event` | 分发归一化直播事件 |
| `command` | 配置重载、操作按钮、扫描选项和事件规则命令 |
| `ping` | 心跳请求 |
| `shutdown` | 请求正常退出 |

插件必须采用宽容读取（Tolerant Reader）策略解析宿主下发的 `ipc` 消息、`command`、事件信封、`user` 与 `data`，**不得**启用拒绝未知字段的严格反序列化模式，也**不得**直接复用底座出站的严格校验函数；遇到新增可选字段或未知消息类型时必须忽略多余字段并继续正常处理，不得因未来扩展字段拒收消息或崩溃。

### 4.3 插件发送给宿主的消息

| `type` | 用途 | 关键要求 |
|---|---|---|
| `ready` | 声明已启动 | 启动后 `5s` 内发送 |
| `action` | 上报状态或响应命令 | 命令响应必须复用请求 `id` |
| `log` | 结构化日志 | payload 应包含 `level` 和 `msg` |
| `pong` | 心跳响应 | 必须原样返回 `ping` 的 `id` |

### 4.4 握手与就绪

底座启动进程后发送 `hello`，并最多等待 `5s` 接收 `ready`。

推荐的 `ready`：

```json
{"v":1,"type":"ready","id":"r1","payload":{"plugin":"example-plugin","version":"1.0.0"}}
```

`hello` 中的 `base` 只用于运行时诊断。插件能否加载由清单中的 `pluginApiVersion` 和 `eventSchemaVersion` 决定，不由插件自行猜测底座版本决定。

### 4.5 命令响应

宿主发送：

```json
{"v":1,"type":"command","id":"reload-config","payload":{"cmd":"reload-config"}}
```

插件应返回：

```json
{"v":1,"type":"action","id":"reload-config","payload":{"applied":true}}
```

对于需要宿主等待结果的能力，例如选项扫描和事件规则重载，必须返回相同 `id`。否则宿主可能超时或无法关联结果。

### 4.6 日志

推荐格式：

```json
{"v":1,"type":"log","id":"log-1","payload":{"level":"info","msg":"rules reloaded"}}
```

日志文本应简洁、可检索，不得包含 Cookie、令牌、私钥、完整配置或其他秘密。插件日志过长会被当前桌面端截断。

## 5. 生命周期与健康

### 5.1 启动

- 应在进程启动后尽快发送 `ready`，最迟不得超过 `5s`。
- 初始化失败时应输出结构化错误日志并退出，而不是保持无响应进程。
- 不得在 `ready` 前等待外部网络、账号登录或人工输入。
- 需要长时间准备的能力应在 `ready` 后异步初始化，并在状态中展示进度。

### 5.2 事件处理顺序

- 同一插件的事件和命令通过单写者队列串行写入。
- 插件只需顺序读取标准输入，不需要处理并发输入行。
- 全局事件顺序不由本协议保证。
- 插件处理单个事件必须足够快，不得等待人工操作、长时间网络请求或无界磁盘写入。

### 5.3 队列与背压

当前默认值：

- 每插件队列容量：`128`。
- 异步直播事件分发队列已满时立即丢弃并计入统计（同步 `SendEvent`/`SendCommand` 写入队列满时最多等待 `5s` 后丢弃）。
- 单次写入标准输入超过 `5s`，宿主将该插件标记为异常并终止进程树。

异步分发队列满时立即丢弃并计数，避免慢插件阻塞其他插件接收事件；同步命令队列满时最多等待 `5s`。每个插件拥有独立的事件分发队列，因此慢插件不会阻塞其他插件接收事件。插件仍应使用内部短队列、工作协程或状态机处理慢操作，但不得让标准输入读取长期停顿。

### 5.4 心跳

- 底座每 `10s` 发送一次 `ping`。
- 插件必须返回相同 `id` 的 `pong`。
- 超过 `30s` 没有有效 `pong`，或约连续 `3` 次未响应，插件会被隔离并终止进程树。

心跳处理应放在标准输入主循环的快速分支中，不得排队等待耗时业务。

### 5.5 退出

- 收到 `shutdown` 后应立即刷新必要数据并退出。
- 宿主先排空写入队列，然后发送 `shutdown`。
- 发出 `shutdown` 后宽限 `2s`；仍未退出时终止插件整棵进程树。
- 插件不得在正常业务过程中自行退出。主动退出会被视为崩溃，即使退出码为 `0`。

## 6. 事件规范

### 6.1 事件信封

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
  "data": {"giftName": "爱心抱枕", "quantity": 1, "unitPrice": 1}
}
```

- `schemaVersion` 必须为 `1`。
- `id` 是稳定去重标识。
- `source` 为 `bilibili` 或 `sim`。
- `ts` 为 RFC 3339 时间。
- `room` 可能缺失。
- `user` 在系统事件中可能缺失；`user.face` 为可选 `http`/`https` 公开头像 URL（v1.2.9 起透传/按需补全，无头像时省略；无需展示头像的插件必须忽略该字段，不得拒收）。
- 用户身份只从顶层 `user` 读取，不得要求 `data.uid` 或 `data.uname`。

### 6.2 事件类型

| `kind` | `data` 必填字段 | 可选字段 |
|---|---|---|
| `danmu` | `text` | 无 |
| `gift` | `giftName`、`quantity`、`unitPrice` | `blindGiftName` |
| `guard` | `guardLevel`、`quantity` | 无 |
| `superchat` | `text`、`amount` | 无 |
| `interact` | `msgType` | 无 |
| `system` | `command`、`unknown` | 无 |

字段细节：

- `gift.quantity` 是该批次数量，范围为 `1..2147483647`，不是件数与连击展示数。
- `gift.unitPrice` 是单件人民币价格。
- `guard.guardLevel`：`1` 总督、`2` 提督、`3` 舰长、`0` 未知。
- `interact.msgType`：`1` 入场、`2` 关注、`3` 分享、`4` 特别关注、`5` 互相关注、`6` 点赞。
- 不得使用旧字段 `data.num`、`data.price`、`data.guard_level` 或 `data.msg_type`。

### 6.3 处理要求

- **区分生产端与消费端校验边界**：`contracts/event.schema.json` 中的 `"additionalProperties": false` 仅用于约束**底座出站校验**；插件作为消费端必须采用宽容读取（Tolerant Reader），**禁止**在解析 `ipc` 消息、`command`、事件信封、`user` 或 `data` 时开启拒绝未知字段的严格模式（如 Go `DisallowUnknownFields()`、Pydantic `extra="forbid"`），也**不得直接复用底座出站的严格 `events.Validate`**（该校验会拒绝 `data` 中未来新增的未知键）。
- 插件必须验证 `schemaVersion`、`kind`、必填业务字段类型与数值范围；拒绝旧协议字段（`data.num`、`data.price`、`data.guard_level`、`data.msg_type`）应通过必填字段缺失校验拦截，而不是禁止一切未知键。
- 已知事件携带新增可选字段（如 `user.face` 或未来扩展字段）时，插件**必须忽略未知字段并继续正常执行当前事件业务**；仅遇到不认识的 `kind` 或损坏帧时忽略当前条并记录有限频次诊断日志。
- 事件 ID 可能因为测试或兼容路径重复出现，关键业务应做幂等处理。
- `unitPrice` 和 `amount` 是 JSON 数字，不要直接断言为整数；`quantity` 是整数，但仍需校验范围和转换失败。
- 规则测试命令不得修改真实计数、覆盖层、键鼠状态或持久数据。

## 7. 运行数据与配置

### 7.1 数据目录

正式桌面端启动插件时会传入：

```text
SRELM_PLUGIN_DATA_DIR=<程序目录>/plugin-data/<name>
```

该目录在启动前创建。插件必须：

- 从环境变量读取该路径。
- 将 `config.json`、规则、日志、缓存和运行状态写入该目录。
- 不把可变数据写入插件安装目录。
- 不创建或依赖其他固定绝对路径。

当前 `cmd/base -sim` 开发入口不会注入该变量，因此本地协议演练时插件应能接受空值并回退到当前工作目录或使用内存默认值。正式配置行为以桌面端为准。

### 7.2 配置文件

配置由宿主写入：

```text
<SRELM_PLUGIN_DATA_DIR>/config.json
```

插件应：

- 启动时读取 `config.json`。
- 文件不存在时使用 `configSchema.properties.*.default` 或代码默认值。
- 收到 `configReloadCommand` 时重新读取并校验。
- 配置无效时保留上一份可用状态，并记录明确错误。

宿主保存配置时会先合并当前配置和表单值，再按 `configSchema` 校验。声明了 `configReloadCommand` 时，保存后发送该命令。

### 7.3 配置 Schema 支持范围

配置 schema 使用 JSON Schema 的一个受限子集，不是完整的 JSON Schema 实现。宿主当前支持：

- `type`：`string`、`integer`、`number`、`boolean`、`array`、`object`
- `required`
- `properties`
- `additionalProperties`：布尔值
- `enum`、`const`
- `default`
- `minLength`、`maxLength`、`pattern`
- `minimum`、`maximum`、`exclusiveMinimum`、`exclusiveMaximum`
- `minItems`、`maxItems`、`items`

应避免使用 `$ref`、复杂 `oneOf`/`anyOf` 或依赖外部 schema 文件。需要复杂结构时，优先提供简单字段加可编辑 JSON 文件。

### 7.4 UI 扩展字段

| 扩展 | 作用 |
|---|---|
| `title` | 字段标题 |
| `description` | 字段说明 |
| `x-order` | 数字排序，越小越靠前 |
| `x-enumLabels` | `enum` 值到显示文案的映射 |
| `x-secret` | 在界面读取时显示掩码；不会加密磁盘文件 |
| `x-keyCapture` | 捕获单个键盘按键 |
| `x-optionsCommand` | 提供“扫描”按钮并发送动态选项命令 |
| `x-showWhen` | 按其他字段值显示或隐藏字段 |
| `x-copyUrlTemplate` | 使用配置值展开可复制 URL |

`x-secret` 只防止界面直接回显，不是密钥保管方案。除非确有必要，不应在配置中保存长期秘密。确实需要时，必须提示用户该值会以当前用户可读文件形式保存在本机。

### 7.5 动态选项

声明：

```json
{
  "target": {
    "type": "string",
    "title": "目标窗口",
    "x-optionsCommand": "scan-targets"
  }
}
```

宿主发送带随机 `id` 的 `command`。插件必须在当前桌面端等待窗口内返回：

```json
{
  "v": 1,
  "type": "action",
  "id": "options:example:target:...",
  "payload": {
    "options": {
      "target": ["窗口 A", "窗口 B"]
    }
  }
}
```

推荐始终使用 `payload.options.<字段名>` 结构。当前桌面端等待上限为 `8s`。

### 7.6 可复制 URL

`x-copyUrlTemplate` 会把 `{fieldName}` 替换为持久化配置值，并进行 URL 编码。插件也可以通过状态上报 `browserSourceUrl`，运行时的该值优先于模板展开结果。

如果 URL 包含访问 token，不得把完整 URL 写入日志、清单、截图或公开文档。

## 8. 事件规则集成

事件规则的通用语义见 [EVENT-RULES.md](./EVENT-RULES.md)。插件声明示例：

```json
{
  "eventRules": {
    "schemaVersion": 1,
    "path": "rules.json",
    "reloadCommand": "reload-rules",
    "testCommand": "test-rules",
    "resultTitle": "剩余次数",
    "resultUnit": "次",
    "defaultValue": 10,
    "defaultRules": []
  }
}
```

### 8.1 应用规则

宿主校验并写入 `eventRules.path`，旧文件存在时先写入 `rules.json.bak`。如果声明了 `reloadCommand`，宿主发送带随机 `id` 的命令并等待最多 `8s`。

成功响应：

```json
{"v":1,"type":"action","id":"event-rules:...","payload":{"eventRules":{"ok":true}}}
```

失败响应：

```json
{"v":1,"type":"action","id":"event-rules:...","payload":{"eventRules":{"ok":false,"error":"invalid rules"}}}
```

也可以在 payload 顶层使用 `error`。如果宿主收到失败或超时，会尝试恢复旧规则文件并重新加载。

### 8.2 测试规则

宿主发送的 `command.payload` 包含 `rule` 和 `input`。插件必须：

- 只计算匹配条件、倍率、前后值和变化量。
- 不修改真实计数、覆盖层、键鼠状态或持久状态。
- 在 `8s` 内返回相同 `id`。
- 将结果放在 payload 的 `result` 字段。

结果应兼容 `internal/eventrules.TestResult`：

```json
{
  "matched": true,
  "conditions": [
    {"label": "事件类型", "passed": true, "detail": "需要 gift，收到 gift"}
  ],
  "valueBefore": 10,
  "valueAfter": 13,
  "delta": 3,
  "multiplier": 3
}
```

## 9. 安全要求

### 9.1 运行边界

插件是与底座使用同一 Windows 用户身份的原生进程，不是文件系统安全沙箱。宿主会过滤环境变量，但不能阻止恶意程序读取该用户可访问的本地文件。

因此：

- 发布者必须最小化依赖和外部命令。
- 只应安装经过审核的插件。
- 插件不得尝试提取登录 Cookie、会话文件、认证 token 或其他插件数据。
- 插件不得在未声明 `network` 时访问网络。
- 插件应限制本地服务监听在回环地址。

### 9.2 环境变量

插件继承环境经过 allowlist 过滤。除下文显式放行的变量外，`BILI_*`、`SRELM_*` 以及名称含 `TOKEN`、`SECRET`、`PASSWORD`、`COOKIE` 的变量不会继承。

唯一显式放行的 Srelm 变量是：

```text
SRELM_PLUGIN_DATA_DIR
```

插件不得把环境变量过滤当作安全存储。敏感值不应通过配置、日志、命令行参数或状态上报扩散。

### 9.3 输入信任

- 所有事件、命令、规则和配置输入都可能无效。
- 必须限制字符串长度、数组数量和 JSON 解析深度。
- 不得执行事件文本、弹幕内容或用户配置中的代码。
- 对外部 URL 和文件路径进行白名单或规范化校验。
- 覆盖层和键鼠操作必须提供紧急释放路径。

## 10. 兼容性与版本策略

- **单向向后兼容原则**：底座与插件独立演进。**新版底座必须 100% 兼容旧版插件**（底座升级不得破坏既有插件功能或逼迫旧插件同步发版）；**新插件不要求兼容旧版底座**（新插件可直接在 `plugin.json` 中通过可选字段 `minBaseVersion` 声明所需的最低底座版本；旧底座用户在在线更新、离线导入/覆盖更新与启动扫描阶段都会被明确拦截并引导先升级底座）。不依赖新底座能力的插件应省略 `minBaseVersion`。
- `pluginApiVersion` 或 `eventSchemaVersion` 不匹配时，宿主拒绝加载。
- 不得通过静默兼容旧字段绕过版本检查。
- 区分清单严格校验与运行期宽容解析：`plugin.json` 与 `onboarding.json` 保持宿主 `DisallowUnknownFields()` 严格校验（第三方插件不得使用自定义顶层字段）；而运行期 `ipc` / 事件 / 命令流在 `protocol=1` / `eventSchemaVersion=1` 内只做 Additive-Only 演进（只增可选字段与可选能力，不删改既有字段），插件消费端必须遵循 Tolerant Reader，忽略未知字段并正常工作。
- 破坏事件语义、命令响应结构或生命周期行为时，必须提升相应版本并更新迁移说明。
- 插件版本应遵循 SemVer：修复用 patch，向后兼容能力用 minor，破坏性变更用 major。

## 11. 最低验证要求

插件发布前至少完成：

1. 清单加载和未知字段拒绝测试。
2. 入口路径、工作目录和 ZIP 结构测试。
3. `ready`、`ping/pong`、`shutdown` 和异常退出测试。
4. 每种订阅事件的正常输入、空可选字段、非法字段测试，以及“未来底座夹具”自动化回归测试（在顶层、`user` 含 `face` 及额外键、`data` 含额外键时，当前事件必须忽略多余字段并正常触发业务、零丢弃）。
5. 队列阻塞、重复事件、未知命令和未知消息测试。
6. 配置默认值、保存、重载、非法配置和 `x-secret` 测试。
7. 操作按钮、状态字段、动态选项和事件规则响应测试。
8. 安装、停用、启用、更新、回滚和卸载测试。
9. 日志、状态、配置文件、ZIP 和命令行的秘密扫描。
10. 使用[插件验收清单](./PLUGIN-ACCEPTANCE-CHECKLIST.md)记录证据。

仅在模拟环境通过的插件，不得在发布说明中描述为已完成真实直播环境验收。
