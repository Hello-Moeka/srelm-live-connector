# Srelm 插件开发规范

本规范定义 Srelm 直播底座插件在目录结构、清单、协议、事件消费、配置、UI 扩展、数据持久化、权限与验收方面的硬性要求。

规范用语：
- **必须**：不满足即不能发布或会被底座拒绝加载。
- **不得**：明确禁止。
- **应**：除非有可审查的工程理由，否则必须遵守。
- **可以**：允许的可选能力。

当前基线：底座 `1.4.2` · `pluginApiVersion=1` · `eventSchemaVersion=1` · `protocol=1` · Windows 10/11 x64 · Go `1.26.5`。发生冲突时，以 `contracts/` 与宿主源码/测试为准。

---

## 1. 插件目录、命名与入口要求

### 1.1 目录结构与 ZIP 形态

插件安装目录至少包含 `plugin.json` 与 `entry.command[0]` 声明的入口文件，所有依赖和资源均必须位于插件目录内，不得依赖目录外固定路径：

```text
<plugin-name>/
  plugin.json
  onboarding.json        # 可选新手引导侧车
  <entry executable>
  bin/                   # 可选子目录
  assets/                # 可选子目录
```

发布 ZIP 只允许两种形态，且只能包含**一个** `plugin.json`：
1. 单个插件根目录 `<plugin-name>/plugin.json`；
2. 文件直接位于 ZIP 根路径 `./plugin.json`（与入口、资源在同一根目录）。

### 1.2 目录名与稳定 ID（`name`）

- `name` 必须与插件安装目录名完全一致，发布后不应修改（更新包靠 `name` 匹配目标插件）。
- 面向用户的展示名称使用 `displayName`。
- `name` 不得为空、不得含首尾空白、不得以 `.` 结尾、不得等于 `.` 或 `..`、不得含 `/`、`\`、`:` 或控制字符、不得使用 `.plugin-` 前缀、`plugin-data` 保留名或 Windows 设备名（`CON`/`PRN`/`AUX`/`NUL`/`COM1..9`/`LPT1..9`）。

### 1.3 入口程序与静默启动

- `entry.command` 为非空字符串数组，`entry.command[0]` 必须是插件目录内真实存在的常规相对路径文件（不得是绝对路径、盘符路径、`..` 逃逸或 `python`/`node` 等需要查 `PATH` 的命令名）。
- `entry.workdir` 为空时工作目录为插件根目录；非空时必须是插件目录内存在的目录。
- 解释型语言插件必须编译为原生可执行文件，或将解释器与启动器一并放入插件目录。
- Windows GUI 宿主启动插件时默认附加 `HideWindow` 与 `CREATE_NO_WINDOW`，不会弹出黑框。

### 1.4 导入与安全限制

导入器对 ZIP/目录强制校验：
- 最多 `2048` 个文件；解压后总字节 `<= 256 MiB`；`plugin.json <= 4 MiB`；
- 禁止任何符号链接、Windows 重解析点/NTFS 目录联接点、设备文件或其他非常规文件；
- 禁止路径穿越、绝对路径或盘符路径；
- 发布包严禁夹带 `plugin-data/`、`config.json`、`state.json`、`rules.json*`、`event-rules.draft.json`、`logs/`、`*.corrupt-*`、Cookie 或私钥。

---

## 2. `plugin.json` 清单规范

`plugin.json` 必须是单个 UTF-8 JSON 对象。底座启用 `DisallowUnknownFields()` 严格校验顶层与固定嵌套对象，**任何拼写错误或未定义字段都会直接拒载**（含历史已移除字段 `sourceDir`）。完整 Schema 见 [plugin.schema.json](../contracts/plugin.schema.json)。

### 2.1 必填字段

| 字段 | 类型 | 约束 |
| --- | --- | --- |
| `name` | string | 稳定 ID，必须等于目录名 |
| `version` | string | 非空；桌面端更新流程要求更高的 `x.y.z` SemVer（同版本或降级拒绝） |
| `pluginApiVersion` | integer | 固定为 `1` |
| `eventSchemaVersion` | integer | 固定为 `1` |
| `entry` | object | `{"command": [...], "workdir"?: "..."}` |
| `subscribe` | string[] | 仅填写插件实际消费的事件类型（可为空数组 `[]`） |

### 2.2 可选字段

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `displayName` | string | UI 展示名称 |
| `minBaseVersion` | string | 最低底座 SemVer（`x.y.z`）；省略时兼容同契约版本下任意底座 |
| `license` | object | 可选声明式授权配置（`required`、`purchaseUrl`、`consoleUrl`） |
| `permissions` | object | 仅允许 `keyboardMouse`、`overlay`、`network` 三个布尔键 |
| `configSchema` | object | 受限 JSON Schema 配置表单定义 |
| `configReloadCommand` | string | 配置保存后下发的重载命令名 |
| `actions` | object[] | 详情页操作按钮（`id`、`label`、`description`、`confirm`、`input`） |
| `status` | object | `fields` 数组定义概览状态面板展示键与值映射 |
| `editableFiles` | object[] | 数据目录内允许用户直接编辑的文件列表 |
| `eventRules` | object | 可视化事件规则编辑器配置（`schemaVersion: 1`） |
| `lifecycle` | object | 仅支持 `uninstallCleanup: string[]`（数据目录内安全相对路径） |
| `enabled` | boolean | 初始默认启用提示；最终由底座 `config.json` 覆盖 |

### 2.3 关键子项约束

- **`subscribe`**：合法值为 `danmu`、`gift`、`guard`、`superchat`、`interact`、`system`。不得空转订阅不需要的高频事件（如无必要禁止订阅 `danmu`/`interact`/`system`）。
- **`permissions`**：声明门禁（非 OS 沙箱）。若底座以特定权限策略启动，未声明对应键的插件将被拒绝启动。
- **`actions`**：`id` 必须非空且插件内唯一。可选 `input` 当前仅支持 `{"type": "integer", "label": "...", "placeholder"?: "...", "min"?: int, "max"?: int}`，宿主会在发送前校验范围并保证 `min <= max`。
- **`status.fields`**：每项必填 `key`、`label`，可选 `values` 映射字典。底座单插件最多合并 `64` 个状态键、总 JSON 不超过 `64 KiB`，超限部分将被截断或丢弃。
- **`editableFiles`**：`path` 必须位于 `SRELM_PLUGIN_DATA_DIR` 内且不能为符号链接/重解析点；编辑文件大小上限 `2 MiB`；`.json` 文件保存前由宿主校验语法，保存后若声明 `reloadCommand` 则发给插件。

---

## 3. 新手引导侧车（`onboarding.json`）

插件目录根部可放置可选 `onboarding.json`（上限 `256 KiB`，严格拒绝未知字段，Schema 见 [onboarding.schema.json](../contracts/onboarding.schema.json)）：
- 必填：`version: 1`、`steps`（非空数组，每项含唯一 `id`、`targetId`、`title`、`content`）。
- 可选：`badge`、`title`、步骤级 `tab`（`""` / `"overview"` / `"config"` / `"rules"` / `"files"`）、`tip`、`preferredSide`（`"top"` / `"bottom"` / `"left"` / `"right"`，缺省 `"bottom"`）。

**宿主合法 `data-tour-id` 锚点枚举（`targetId` 必须从中选取）**：
- 插件详情页通用锚点：`plugin-detail-tabs`（顶部分页栏）、`plugin-status-panel`（概览状态面板）、`plugin-stats-panel`（运行统计面板）、`plugin-actions-panel`（快捷操作按钮区）、`config-save-footer`（配置保存底部栏）
- 配置表单动态锚点：`config-field-<fieldKey>`（例如 `config-field-browserPort`、`config-field-mode`）
- 事件规则分页锚点（仅声明 `eventRules` 时存在）：`er-header-panel`、`er-tabs-bar`、`er-rules-list`

---

## 4. 进程通信协议（stdio JSON Lines v1）

### 4.1 传输规范

- 通信通道：`stdin` / `stdout`，UTF-8 编码，每条消息为单行 JSON（以 `\n` 结尾），单行严格 `<= 1 MiB`，写后必须立即 `Flush()`。
- **严禁向 `stdout` 打印普通文本、调试日志或 ANSI 彩色字符**；任何诊断日志必须通过 `type: "log"` 上报。`stderr` 仅作崩溃尾栈环形缓冲（8 KiB），不进入宿主结构化日志。
- 信封格式：`{"v":1,"type":"...","id":"...","payload":{...}}`。

### 4.2 双向消息类型

- **宿主 → 插件**：
  - `hello`：`{"base":"1.4.2","protocol":1}`（仅作诊断参考，不得用于硬编码拒绝高版本底座）
  - `event`：归一化直播事件
  - `command`：操作按钮（无参 `id==cmd`，带参 `action:<插件>:<动作>:<UnixNano>` 含 `value`）、`configReloadCommand`、`editableFiles[].reloadCommand`、动态扫描 `x-optionsCommand`、规则 `reloadCommand` / `testCommand`
  - `ping`：每 `10s` 一次心跳探测
  - `shutdown`：优雅退出通知
- **插件 → 底座**：
  - `ready`：启动后 **`5s`** 内必须发送
  - `action`：主动状态上报，或对 `command` 的响应（**响应必须原样复用请求 `id`**）
  - `log`：`{"level":"debug|info|warn|error","msg":"..."}`（单条最多保留 `4000` runes，不得含凭据）
  - `pong`：收到 `ping` 后**必须在快速通道原样返回相同 `id`**

### 4.3 消费端宽容读取铁律（Tolerant Reader）

- **禁止**在解析 `ipc` 信封、`command`、`event`、`user`、`data` 时开启拒绝未知字段的严格模式（如 Go `DisallowUnknownFields()`、Pydantic `extra="forbid"`）。
- **禁止**在插件内直接复用底座出站的严格校验 `events.Validate`。
- 插件只校验自身业务所需的必填字段、类型与数值范围；遇到未知键（如 `user.face` 或未来底座新增字段）必须静默忽略并正常完成业务。

---

## 5. 生命周期、队列与健康边界

1. **启动**：`5s` 内必须发出 `ready`；禁止在 `ready` 前阻塞等待人工输入或外部网络。
2. **串行写入与背压**：每插件拥有 `128` 条异步写入队列与单写者 goroutine，单次写 `stdin` 上限 `5s`。事件处理必须快速非阻塞（慢 IO/HTTP 推送放入内部异步队列或使用节流，不得卡死 `stdin` 读取循环）。
3. **心跳保活**：`ping`/`pong` 必须在 `stdin` 主循环快速分支优先响应。连续约 3 次或超过 `30s` 未回 `pong` 会被判失联并终止整棵进程树。
4. **优雅退出**：收到 `shutdown` 后立即刷新持久化状态并在 `2s` 内退出；正常业务运行中不得主动退出（即使退出码为 `0` 也会被视为崩溃）。

---

## 6. 归一化事件规范

完整 B 站命令映射与 `user.face` 补全规则见 [EVENT-MAPPING.md](./EVENT-MAPPING.md)。
- **必须**从顶层 `user` 读取发送者信息（`uid`、`uname`、可选 `face`），`system` 等无发送者事件中 `user` 和 `room` 可能缺失。
- **不得**读取已废弃旧字段（`data.num`、`data.price`、`data.guard_level`、`data.msg_type`、顶层 `text`）。
- `unitPrice` 与 `amount` 可能是浮点数，不得直接按整数断言；`quantity` 范围为 `1..2147483647`。
- 对 `event.id` 应做幂等去重；测试命令（`testCommand`）绝不得修改真实状态。

---

## 7. 运行数据、配置表单与扩展协议

### 7.1 数据目录与持久化规范

- 桌面端与 `cmd/base` 均会提前创建并注入环境变量 `SRELM_PLUGIN_DATA_DIR=<程序目录>/plugin-data/<插件名>`。
- 插件必须将配置文件、规则、状态、缓存、上传资源写入 `SRELM_PLUGIN_DATA_DIR`（若在脱离底座直接单测或独立启动时环境变量为空，应安全回退到工作目录或内存默认态）。
- **原子写入与损坏隔离**：插件自写的持久文件应使用“写同目录临时文件 → `Sync` → `Rename`”原子落盘，并在 `shutdown`（及 `defer`）时强制刷盘；若读取既有 JSON 损坏或结构版本不兼容，应先备份为 `.corrupt-<时间戳>.bak` 并通过 `log` 报错后再回退默认状态。

### 7.2 `configSchema` 支持范围与 8 个 UI 扩展

宿主前端与后端共同支持受限 JSON Schema 子集：
- 类型：`string`、`integer`、`number`、`boolean`、`array`、`object`
- 校验关键字：`required`、`properties`、`additionalProperties`（bool）、`enum`、`const`、`default`、`minLength`、`maxLength`、`pattern`、`minimum`、`maximum`、`exclusiveMinimum`、`exclusiveMaximum`、`minItems`、`maxItems`、`items`
- 禁止使用 `$ref`、`oneOf`/`anyOf` 或外部引用。

全部 **8 个 UI 扩展字段**（已在 `App.tsx` 源码核实）：

| 扩展字段 | 类型 | 作用与精确写法 |
| --- | --- | --- |
| `x-order` | number | 排序权重，越小越靠前（缺省按 `1_000_000` 排后） |
| `x-enumLabels` | object | `enum` 取值到中文文案映射，如 `{"fullscreen":"全屏覆盖"}` |
| `x-secret` | boolean | 界面读取时脱敏为 `********`（提交占位符保留磁盘原值）；**不加密磁盘文件** |
| `x-keyCapture` | boolean | 渲染按键录制按钮，直接捕获单个键盘按键名 |
| `x-optionsCommand` | string | 渲染“扫描”按钮并向插件下发该命令，在 `8s` 内接收 `payload.options.<字段名>` 字符串数组 |
| `x-showWhen` | object | 条件显隐映射：值可为单值或数组，例如 `{"mode":["window","fullscreen"]}` |
| `x-copyUrlTemplate` | string | 使用配置值替换 `{fieldName}`（URL 编码）生成可复制卡片；若状态上报了 `browserSourceUrl`，运行时优先显示状态值 |
| `x-copyTitle` | string | 配合 `x-copyUrlTemplate` 自定义链接卡片标题（缺省显示 `"浏览器源"`） |

### 7.3 本地 HTTP 端口顺延与 OBS 浏览器源鉴权规范（Web / OBS 插件）

若插件基于配置的端口（如 `browserPort` / `overlayPort`）启动本地 HTTP 服务：
1. **回环隔离与端口顺延持久化**：
   - 必须仅监听回环地址 `127.0.0.1:<port>`，并校验 `Host`/`Origin` 为回环地址且拦截 `Sec-Fetch-Site: cross-site`（返回 `403`）；
   - 发生端口冲突自动顺延至新可用端口后，**必须**将实际监听端口原子回写持久化到 `<SRELM_PLUGIN_DATA_DIR>/config.json` 对应字段（保留其余字段不变），避免底座界面模板与下次重启端口不一致；
   - **必须**通过 `action` 状态上报实际可访问地址（如 `browserSourceUrl` / `controlUrl`）。
2. **统一持久化固定 URL Token 鉴权**：
   - 首次启动时使用 `crypto/rand` 生成至少 128-bit 高熵随机 URL-safe Token，原子持久化在插件数据目录（开源插件存 `<SRELM_PLUGIN_DATA_DIR>/config.json` 的 `browserToken`/`overlayToken`，商业插件由 `sdk.HTTPGuard` 默认存 `obs-token.txt`），后续重启保持不变，确保 OBS 浏览器源配置一次长期可用；
   - 对外上报的 `browserSourceUrl`、`controlUrl`、`copy-obs-url` 及 `x-copyUrlTemplate` 统一携带 `?token=...`；
   - 读请求（`GET`/`HEAD`、静态资源、SSE/WS）同时支持 `?token=`、`X-Srelm-Token`、`Authorization: Bearer ...` 与 HttpOnly Session Cookie；首次携显式 Token 访问页面时自动下发 30 天 HttpOnly `SameSite=Lax` Cookie 供子资源与流连接复用；未带或携带错误 Token 统一返回 **`401 Unauthorized`**（商业插件在未激活或锁定态优先返回 **`423 Locked`**）；
   - 修改本地状态/配置的写接口（`POST`/`PUT`/`DELETE`）须校验 `Sec-Fetch-Site`（空或 `same-origin`）并强制显式携带 `X-Srelm-Token` / `Authorization: Bearer ...`（不接受仅凭 Cookie 触发写操作，防本机跨站 CSRF）。

---

## 8. 事件规则集成

声明 `eventRules` 后，插件应实现 `reloadCommand` 与 `testCommand`（`8s` 超时，复用请求 `id`），详细契约与求值规则见 [EVENT-RULES.md](./EVENT-RULES.md)。

---

## 9. 安全要求

- **同用户进程边界**：插件与底座运行在同一 Windows 用户下，不是文件系统或网络沙箱。环境变量按白名单过滤（剔除 `BILI_*`、`SRELM_*` 及含 `TOKEN`/`SECRET`/`PASSWORD`/`COOKIE` 变量，仅放行 `SRELM_PLUGIN_DATA_DIR`）。
- 不得读取底座 `session.dat`、Cookie 或其他插件数据目录。
- 所有来自弹幕文本、用户名、配置文件或规则文件的输入均为不可信输入，严禁拼接执行 shell 命令；严格限制 JSON 深度与字符串长度。
- 涉及 `keyboardMouse` / `overlay` 的插件必须提供明确的急停与自动释放路径。

---

## 10. 兼容性与最低验证要求

- **单向向后兼容**：新插件依赖底座新特性（如 `user.face`、`onboarding.json`、特定修复）时，应在 `plugin.json` 填写精确 `"minBaseVersion": "x.y.z"`；否则省略该字段。
- **发布前必备验证**：
  1. 独立模块测试（`go test -count=1 ./...` 与 `go vet ./...`）通过；
  2. 包含**未来底座未知字段夹具测试**（`event` 顶层、`user`、`data` 带未知字段时业务正常执行、零丢弃）；
  3. 使用 `cmd/base -sim` 完成真实进程协议联调；
  4. 桌面端实测导入、启用、启动、配置保存与重载、动作按钮、规则编辑/测试、覆盖更新与卸载清理；
  5. 参照 [PLUGIN-ACCEPTANCE-CHECKLIST.md](./PLUGIN-ACCEPTANCE-CHECKLIST.md) 留存证据，并如实区分“模拟联调”与“真实开播环境验收”。
