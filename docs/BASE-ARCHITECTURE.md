# Srelm 直播底座架构、能力全景与更新运维规范

本文档面向底座维护者、插件开发者及 AI Coding Agent，系统说明 `SrelmB站玩法连接器`（当前底座 **`v1.4.6`**）的架构边界、宿主能力全景、数据隔离与防幻觉清单、单向兼容策略、独立在线更新机制及工程代码地图。

---

## 1. 核心定位与彻底解耦原则

`SrelmB站玩法连接器` 是一个面向 B 站直播互动玩法的 **Windows 桌面连接底座与插件宿主**（`cmd/gui-wails/`）：

1. **宿主与插件严格解耦**：
   - **底座只做通用基础设施**：B 站扫码登录与会话保护、WBI/WSS 弹幕流接入、事件清洗归一化、插件进程托管与 Job Object 进程树回收、通用宿主 UI（配置表单、快捷操作、状态看板、可视化事件规则、可编辑文件、新手引导）渲染以及签名在线更新调度。
   - **插件是独立原生子进程**：每个插件拥有独立的 `go.mod` 或自包含运行目录，通过 `stdin/stdout` JSON Lines v1 与底座通信，**严禁反向依赖底座 `internal/*` 包**。
   - **零插件硬编码红线**：底座 Go 后端、React 前端与统一构建打包脚本严禁硬编码具体插件 ID（`name`）或掺杂插件专属业务逻辑。
2. **独立演进与热更新**：
   - 底座升级与插件迭代相互解耦：修复或发布单个插件无需重新打包底座，升级底座也不会强制旧插件同步发版。

---

## 2. 底座当前完整能力全景

### 2.1 B 站鉴权与会话托管（`internal/live/auth.go` / `session_store_windows.go`）

- **客户端扫码登录**：调用 B 站扫码接口生成二维码并在前端轮询确认状态。
- **DPAPI 加密持久化**：使用 Windows 当前用户 DPAPI 加密保存 `session.dat` 至主程序目录；启动时自动校验并恢复本地会话。
- **健壮性保护**：临时网络抖动、超时或服务端 5xx 不会误删仍有效的本地会话（界面提供“重试会话校验”与“清除本地登录”恢复入口）；通过 `generation` 与独立 CookieJar 门控防止已退出会话被旧轮询请求写回。

### 2.2 WSS 弹幕连接与协议解包（`internal/live/client.go` / `supervisor.go` / `packet.go` / `wbi.go`）

- **WBI 签名接入**：自动解析直播间真实 `realRoom` 与主播 `anchorUid`，通过 WBI 签名请求弹幕服务器列表与认证 Token。
- **连接监管（`Supervisor`）**：支持主备弹幕 Host 轮换、`op=2` 心跳维持与 `op=3` 人气值解析、静默超时检测、退避重连及连接状态机推送（`idle` / `connecting` / `authenticated` / `reconnecting` / `disconnected` / `error`）。
- **有界防炸弹解压**：支持明文、zlib、Brotli 及多层嵌套压缩粘连包切分，强制执行四重预算控制：单次解压累计上限 `16 MiB`、最大递归深度 `4`、单帧子包上限 `512` 个、单包体上限 `1 MiB`。

### 2.3 事件清洗、去重与头像补全（`internal/live/dispatch.go` / `avatar_cache.go` / `cmd/gui-wails/live_dispatch.go`）

- **多版本协议归一化**：同时解析 B 站传统 JSON 包与 `SEND_GIFT_V2` / `INTERACT_WORD_V2` Protobuf 包及 `USER_TOAST_MSG_V2` 嵌套包，统一归一化为 `schemaVersion=1` 六类事件：`danmu`、`gift`、`guard`、`superchat`、`interact`、`system`（映射详情见 [EVENT-MAPPING.md](./EVENT-MAPPING.md)）。
- **噪声过滤与幂等防重**：直接丢弃 `COMBO_SEND`、`COMBO_END`、`GIFT_STAR_PROCESS`、`LIKE_INFO_V3_UPDATE` 等派生汇总包；桌面端分发器内置 `2 分钟` 滑动窗口按事件 `id` 去重，并在出站前对每条事件执行严格 `events.Validate`。
- **头像提取与按需补全（`AvatarResolver`）**：
  - 优先从原始业务包提取 `user.face`（将 `http://*.hdslb.com` 升级为 `https://`）并写入内存缓存（容量上限 `2048` 条，正缓存 TTL `6h`，失败负缓存 TTL `60s`，并发同 UID 请求 `inflight` 去重）。
  - **仅当 `danmu`、`gift`、`guard`、`superchat` 四类事件缺失 `face` 时**，在 `800ms` 超时内通过无 Cookie 公开名片接口（`api.bilibili.com/x/web-interface/card`）异步补全；`interact` 与 `system` 不触发远程补全（仅透传原始包自带头像）。

### 2.4 插件子进程托管、隔离与安全防护（`internal/plugin/` / `internal/fsutil/`）

- **进程树托管与无黑框静默启动**：
  - Windows 下启动插件强制附加 `HideWindow` 与 `CREATE_NO_WINDOW`（`internal/plugin/process_windows.go`），消除控制台子系统插件弹出黑框或闪烁的问题；
  - 整棵插件进程树纳入 Windows Job Object 托管，停止、崩溃隔离或宿主退出时先发 `shutdown`（排空写队列并宽限 `2s`），超时后整棵进程树强杀清理，不残留子进程。
- **独立异步队列与心跳健康检查**：
  - 每插件拥有独立的异步有界写入队列（默认 `128` 条）与单写者 goroutine 串行写入 `stdin`，单个慢插件不会阻塞其他插件；
  - 直播高并发异步分发（`EnqueueEvent`）队列满时立即丢弃并计数；同步控制命令或 `SendEvent` 入队最多等待 `5s`；单次 `stdin` 写超时上限 `5s`；
  - 启动 `5s` 内未收到 `ready` 判启动失败；运行时每 `10s` 发送 `ping`，超过 `30s`（约连续 `3` 次）无匹配 `id` 的 `pong` 判失联并隔离；收集最近 `8 KiB` `stderr` 环形缓冲用于崩溃诊断；前端实时展示发送数、丢弃数、队列深度、平均写入延迟与心跳失败次数。
- **安全边界与 NTFS 重解析点防御**：
  - **环境变量白名单过滤**（`internal/plugin/env.go`）：只继承定位系统/运行时/Go 工具链所需基础变量，显式剔除 `BILI_*`、`SRELM_*` 与含 `TOKEN`/`SECRET`/`PASSWORD`/`COOKIE` 的变量；仅显式注入 `SRELM_PLUGIN_DATA_DIR=<程序目录>/plugin-data/<插件名>`（桌面端与 `cmd/base` 均提前创建并注入）。
  - **NTFS 重解析点/联接点拦截**（`internal/fsutil/reparse_windows.go`）：在插件目录、清单、ZIP/目录导入、数据目录、配置文件与可编辑文件全路径阻止符号链接、目录联接点与路径穿越；导入 ZIP 限制文件数 `<= 2048`、解压体积 `<= 256 MiB`。
  - **声明式权限门禁**（`internal/plugin/permissions.go`）：仅允许声明 `keyboardMouse`、`overlay`、`network`；未声明对应能力时拒绝启动（属于安装/启动声明门禁，**非 OS 内核沙箱**）。

### 2.5 通用宿主 UI 能力（`cmd/gui-wails/`）

插件只需在 `plugin.json`（及可选 `onboarding.json`）声明结构，即可零前端代码获得完整桌面管理界面：

- **配置表单（`configSchema` + `configReloadCommand`）**：支持受限 JSON Schema 渲染与校验、8 种 `x-*` 交互扩展（`x-order`、`x-enumLabels`、`x-secret`、`x-keyCapture`、`x-optionsCommand`、`x-showWhen`、`x-copyUrlTemplate`、`x-copyTitle`），原子写入 `config.json` 并按需下发重载命令。
- **快捷操作（`actions`）**：支持普通动作按钮、危险操作二次确认（`confirm`）及整数范围输入（`input`）。
- **状态与日志看板（`status.fields` + `log`）**：合并展示插件状态字段（单插件最多 `64` 个键、合并 JSON `<= 64 KiB`），并汇聚结构化日志（单条最多保留 `4000` runes，仅驻留进程内存、不自动落盘）。
- **可编辑文件（`editableFiles`）**：安全读写数据目录内相对路径文本或 JSON 文件（单文件 `<= 2 MiB`，`.json` 保存前校验语法），可选触发 `reloadCommand`。
- **可视化事件规则（`eventRules`）**：自动渲染规则编辑器，支持 UID 过滤、5 类业务事件条件匹配、纯内存脏状态与离开/关闭三选一确认（已移除 `event-rules.draft.json` 草稿模式）、覆盖备份回滚（`rules.json.bak`）、应用重载（`reloadCommand`）及无副作用单条试算（`testCommand`）。
- **插件新手引导（`onboarding.json`）**：自动加载并在用户首次进入详情页时驱动聚光灯分步引导（支持跨分页自动切换定位，可随时点击「使用引导」重温）。
- **声明式授权展示与指令转发（`license`）**：当插件声明 `license.required: true` 时，详情页顶部渲染统一激活卡片，宿主通过 `license-status`、`license-activate`、`license-unbind` 命令转发授权交互并合并展示插件上报的 `license` 快照，底座自身不参与任何授权校验。

### 2.6 在线签名更新、离线包管理与桌面体验

- **Ed25519 签名在线更新（`internal/updater/` / `cmd/gui-wails/updater_actions.go`）**：
  - 对接统一更新服务（`https://update.srelm.cn`），内置 `srelm-ed25519-2026-01` 公钥 Fail-Closed 验签、SHA-256 完整性校验、PoW 防刷票据及 GitHub Releases 回退镜像。
  - **生产环境防劫持（`!dev`）**：`internal/updater/keys_prod.go` 在正式生产构建中屏蔽 `SRELM_UPDATE_BASE_URL`、`SRELM_UPDATE_CHANNEL`、`SRELM_UPDATE_KEY_ID`、`SRELM_UPDATE_PUBKEY_B64` 环境变量覆盖，仅信任内置源、内置公钥与白名单通道（调试覆盖需显式传入 `-tags dev`）。
  - **稳定/测试双通道与版本状态表（一次打包晋级）**：发布端通过独立版本状态表（`state/srelm-releases.json`）按「底座 / 插件 + 版本号」标记 `stable`、`beta` 或 `yanked`，自动派生 `stable`（供普通用户与官网门户）与 `beta`（供手动切换测试通道的用户）双签名清单，无需改动 `plugin.json` 或重复打包；底座 `updater.json` 通过 `channelStates` 按通道独立保存 `ETag` 与 `lastGeneratedAt` 防回滚时间戳；**测试通道保持完全静默**（启动自动检查不弹常规更新提示，仍可手动更新测试版或稳定版）。
  - **撤回版本（`yanked`）强制回退**：当签名清单的 `yankedVersions` 命中当前本地运行的底座或插件版本时（无论处于 `stable` 或 `beta` 通道），底座触发不可忽略的强制回退弹窗，特许回退至上一可用 `stable` 版本；回退过程仅替换二进制程序文件，严格保留用户登录态（`session.dat`）、配置文件（`config.json`）与插件数据（`plugin-data/`）。
  - **底座原地热重启**：下载校验并暂存后记录运行中插件，停止服务并以 `.exe.old` 替换与 `--wait-pid` 绕过单实例互斥完成秒级重启，新实例启动后自动恢复原运行中插件。
  - **插件不断播热更新 & 在线安装**：在保持 B 站 WSS 连接与其他插件正常运行的前提下，后台预检验并原子交换插件目录后按原运行状态拉起，支持插件页多选一键批量热更新（含进度追踪、停止剩余与失败项重试）；`base` 版用户也可在界面在线直接安装官方插件。
  - **官网自动同步机制**：官方门户（`https://app.srelm.cn`）直接通过 `/api/update/v1/catalog.json` 与 `/api/update/v1/apps/srelm/manifest.json` 实时拉取签名清单（Nginx 静态直出 `max-age=60`，前端 `cache: 'no-store'`）；后续发版只需发布至 `https://update.srelm.cn`，官网与底座客户端即自动同步最新底座及插件状态，无需改动或重新部署官网。
- **桌面端运行保障**：按程序目录隔离的 Windows 单实例互斥、系统托盘常驻、关闭前确认弹窗、最近真实业务事件流水列表及内置 5 类业务事件模拟触发器（`SendSimulator`）。
- **按需以管理员身份重启（`cmd/gui-wails/elevation_*.go`）**：底座默认保持普通权限运行以避免每次启动弹出 UAC；`AppInfo.isElevated` 上报当前进程令牌提权状态。仅当未提权且存在启用中（顶栏）或正在查看（详情页）的插件声明通用权限 `permissions.keyboardMouse: true` 时（不硬编码具体插件名），提示并允许点击「以管理员重启」。重启流程先通过 `ShellExecute("runas", exe, "--wait-pid <pid>")` 请求 UAC（若用户取消或启动失败，自动清理 `.update-resume.json` 且不中断直播连接与插件）；授权成功后写入 `ResumeState{Reason: "elevation"}` 并优雅停止现场，新管理员实例等待旧 PID 退出（最长 `20s`）后自动恢复原运行中插件。

---

## 3. 底座不提供给插件的能力与数据边界

为避免在设计插件或由 AI 编写插件时产生接口幻觉，明确以下内容**当前底座不会下发或提供给插件**：

1. **绝不提供**：B 站登录 Cookie（`SESSDATA`）、弹幕认证 Token、二维码登录会话、`session.dat` 解密内容。
2. **绝不提供**：完整原始 WebSocket JSON / Protobuf 帧；因此**粉丝勋章/牌子等级、弹幕发送者是否为舰长/房管、礼物数字 ID、币种原始字符串、回复/艾特目标 UID、表情包图片 URL** 等均未包含在归一化事件中。
3. **不向插件推送**：直播间级状态（开播/下播状态、真实 `realRoom` / `anchorUid` 变更通知、`op=3` 实时人气值 `Popularity`）。插件只能从单条事件信封的可选 `room` 字段获知房间号。
4. **不提供反向写操作 RPC**：底座不代理发送弹幕、禁言、设置房管、修改直播间信息等任何 B 站写接口。
5. **非文件系统沙箱**：底座过滤环境变量并拦截符号链接/联接点，但插件与底座仍运行在同一 Windows 用户身份下；仅应安装来源可信的插件。

---

## 4. 单向向后兼容原则与 `minBaseVersion` 门禁

在 `protocol=1`、`pluginApiVersion=1`、`eventSchemaVersion=1` 生命周期内：

- **新版底座 100% 兼容旧版插件**：底座只做 Additive-Only 演进（只增可选字段与可选能力，不删改既有字段语义）。
- **新插件不强制兼容旧版底座**：依赖新底座特性时，可在 `plugin.json` 声明 `"minBaseVersion": "x.y.z"`；未声明时兼容同契约版本下的任意底座版本。

### 生产端严校验 vs 消费端宽容读取（Tolerant Reader）

| 边界 | 负责方 | 校验策略 | 原因 |
| --- | --- | --- | --- |
| `plugin.json` / `onboarding.json` | 底座（加载/导入/打包） | **严格拒绝未知字段**（`DisallowUnknownFields`） | 防止插件清单拼写错误或误用已移除字段静默失效 |
| `event.schema.json` 出站事件 | 底座（发给插件前） | **严格校验**（`additionalProperties: false`） | 防止底座泄露未定义字段、Cookie 或凭据 |
| 运行期 `ipc` / `event` / `command` 入站解析 | 插件（消费底座消息） | **宽容读取（Tolerant Reader）** | 忽略新增可选字段（如 `user.face` 或未来扩展键），只校验必需字段与合法范围，确保新版底座不破坏旧插件 |

### `minBaseVersion` 全链路门禁位置

1. **发布清单生成**：`srelm-release` / `scripts/publish-release.ps1` 自动读取插件 `plugin.json` 中的 `minBaseVersion`（可被 `--min-base-version` 覆盖，未声明则留空）。
2. **在线更新与安装（`cmd/gui-wails/updater_actions.go`）**：本地底座低于 `minBaseVersion` 时标记 `RequiresBaseUpdate=true`，前端阻止热更新并引导先升级底座。
3. **离线导入与覆盖更新（`cmd/gui-wails/plugin_actions.go` & `cmd/base/main.go`）**：解压/覆盖前直接拦截不满足版本要求的包。
4. **启动扫描兜底（`cmd/gui-wails/app.go` & `cmd/base/main.go`）**：阻止手动拷贝入目录的超高要求插件启动。

---

## 5. 底座源码地图与四层文档体系

### 核心源码模块速查

| 路径 | 职责 |
| --- | --- |
| `cmd/gui-wails/` | Wails v2 桌面端主程序、React 前端、托盘与绑定方法（`app.go` / `live_*.go` / `plugin_actions.go` / `updater_actions.go` / `event_rules.go` / `config_schema.go`） |
| `cmd/base/` | CLI 调试与离线导入工具（`-sim` 自动创建数据目录并注入 `SRELM_PLUGIN_DATA_DIR`、`import` 执行契约与 `minBaseVersion` 校验） |
| `internal/events/` | 归一化事件模型与严格出站校验（`schemaVersion=1`） |
| `internal/ipc/` | stdio JSON Lines v1 编解码与有界可恢复行读取器（`MaxLineBytes = 1 MiB`） |
| `internal/live/` | B 站扫码认证、DPAPI 存储、WBI、WSS 客户端、连接监管、粘连包解压、事件映射与头像缓存 |
| `internal/plugin/` | 清单加载校验、权限门禁、环境变量过滤、进程托管、Job Object、生命周期事务与 ZIP 导入导出 |
| `internal/eventrules/` | 可视化规则数据模型、合法性校验、冲突预警与防溢出求值器 |
| `internal/fsutil/` | 原子写文件与 Windows 重解析点/联接点检测 |
| `internal/updater/` | Ed25519 验签更新客户端、PoW 求解、偏好设置与原地热替换 |
| `scripts/` | `test-all.ps1`、`build-app.ps1`、`build-plugin.ps1`、`build-all.ps1`、`package-release.ps1`、`build-installer.ps1`、`publish-release.ps1` |

### 四层标准化文档体系

| 层级 | 定位 | 核心文件 |
| --- | --- | --- |
| Layer 1 · 契约层 | 机器可读 Schema 与进程协议（最高优先级） | [protocol.md](../contracts/protocol.md)、[plugin.schema.json](../contracts/plugin.schema.json)、[event.schema.json](../contracts/event.schema.json)、[onboarding.schema.json](../contracts/onboarding.schema.json) |
| Layer 2 · 底座层 | 底座能力、架构规范、事件映射与规则引擎 | [README.md](../README.md)、本文档、[EVENT-MAPPING.md](./EVENT-MAPPING.md)、[EVENT-RULES.md](./EVENT-RULES.md) |
| Layer 3 · 插件开发层 | 人类开发者指南、Agent 手册、硬规范、验收清单与示例 | [PLUGINS.md](./PLUGINS.md)、[PLUGIN-DEVELOPMENT-SPEC.md](./PLUGIN-DEVELOPMENT-SPEC.md)、[PLUGIN-DEVELOPMENT-GUIDE.md](./PLUGIN-DEVELOPMENT-GUIDE.md)、[PLUGIN-AGENT-PLAYBOOK.md](./PLUGIN-AGENT-PLAYBOOK.md)、[PLUGIN-ACCEPTANCE-CHECKLIST.md](./PLUGIN-ACCEPTANCE-CHECKLIST.md)、[minimal-plugin](./examples/minimal-plugin/README.md) |
| Layer 4 · 独立插件层 | 各官方插件的独立设计、构建与运行说明 | [把你电脑锁起来](../plugins/srelm-chain/README.md)、[我爱捡叶子](../plugins/srelm-leaf/README.md) |

---

## 6. 开源版本发布与更新工作流

公开底座与官方开源免费插件遵循以下标准发布链路（每步完成后按 [AGENTS.md](../AGENTS.md) 确认门禁执行）：

1. **开发与基线同步**：完成底座或开源插件功能修改后，同步更新对应版本号、`CHANGELOG.md` 与文档基线。
2. **全量自动化验证**：在仓库根目录运行 `powershell -ExecutionPolicy Bypass -File .\scripts\test-all.ps1`，确认 Go、前端与全部官方插件检查全绿通过。
3. **本地构建与发布打包**：运行 `powershell -ExecutionPolicy Bypass -File .\scripts\build-all.ps1 -Version <x.y.z> -Package` 生成 `base`、`bundle`、各官方开源插件 ZIP、`Setup` 安装程序及 `SHA256SUMS.txt`。
4. **停止并向用户确认两项远端发布**：
   - **公开 GitHub**：经确认后提交并推送至 `Hello-Moeka/srelm-live-connector`（及对应 Release 产物）。
   - **上海阿里云更新服务**：经确认后运行 `.\scripts\publish-release.ps1`（全量、`-OnlyBase` 或 `-OnlyPlugin <插件名>`）签名并部署至 `https://update.srelm.cn`。
5. **自动同步生效**：阿里云清单更新后，官网 `https://app.srelm.cn` 与已安装桌面底座的在线更新面板将在缓存窗口（`max-age=60`）后自动同步最新版本号与下载产物，无需额外改动官网。
