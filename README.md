<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://shieldcn.dev/header/graph.svg?title=Srelm+Live+Connector&subtitle=Bilibili+Live+Plugin+Host+%26+Event+Router&align=left&mode=dark" />
    <img alt="Srelm Live Connector — Srelm B站玩法连接器" src="https://shieldcn.dev/header/graph.svg?title=Srelm+Live+Connector&subtitle=Bilibili+Live+Plugin+Host+%26+Event+Router&align=left&mode=light" />
  </picture>
</p>

<p align="center">
  <a href="https://github.com/Hello-Moeka/srelm-live-connector/releases/latest"><img alt="GitHub release" src="https://shieldcn.dev/github/release/Hello-Moeka/srelm-live-connector.svg?variant=branded&theme=blue" /></a>
  <a href="./LICENSE"><img alt="License AGPL-3.0-only" src="https://shieldcn.dev/github/license/Hello-Moeka/srelm-live-connector.svg?variant=secondary" /></a>
  <img alt="Platform Windows 10 and 11" src="https://shieldcn.dev/badge/Platform-Windows%2010%20%7C%2011-zinc.svg?variant=secondary&logo=windows11" />
  <img alt="Go 1.26.5" src="https://shieldcn.dev/badge/Go-1.26.5-zinc.svg?variant=secondary&logo=go" />
  <a href="./contracts/protocol.md"><img alt="Plugin API v1" src="https://shieldcn.dev/badge/Plugin%20API-v1-zinc.svg?variant=secondary" /></a>
</p>

<p align="center">
  面向 B 站直播互动玩法的 Windows 桌面连接底座（<code>SrelmB站玩法连接器 v1.4.6</code>）。<br />
  统一处理扫码登录、WSS 弹幕解包、事件归一化与独立插件托管，把直播互动变成可编排、可热更新的插件能力。
</p>

<p align="center">
  <strong><a href="https://github.com/Hello-Moeka/srelm-live-connector/releases/latest">下载最新版本</a></strong>
  ·
  <a href="./docs/manuals/01-SrelmB站玩法连接器-新手图文手册.md">零基础图文手册</a>
  ·
  <a href="https://app.srelm.cn/guides">官网图文教程</a>
  ·
  <a href="https://app.srelm.cn">官方门户</a>
  ·
  <a href="#发布包与快速开始">快速开始</a>
  ·
  <a href="#系统架构与事件流">架构设计</a>
  ·
  <a href="#官方插件生态">官方插件</a>
  ·
  <a href="./contracts/protocol.md">协议契约</a>
  ·
  <a href="./docs/PLUGIN-AGENT-PLAYBOOK.md">AI Agent 手册</a>
</p>

> [!TIP]
> **新手主播零基础入口**：第一次使用？直接打开图文并茂的 👉 **[Srelm B站玩法连接器 新手图文手册](./docs/manuals/01-SrelmB站玩法连接器-新手图文手册.md)**（含 **OBS Studio** 与 **哔哩哔哩直播姬展开【高级设置】填写宽高** 实机标注图！），以及各免费玩法手册：[把你电脑锁起来](./docs/manuals/02-把你电脑锁起来-新手图文手册.md) · [我爱捡叶子](./docs/manuals/03-我爱捡叶子-新手图文手册.md) · [数字炸弹](./docs/manuals/04-数字炸弹-新手图文手册.md)。

---

## 界面一览

<p align="center">
  <img src="./assets/readme/app-main.png" width="100%" alt="SrelmB站玩法连接器直播连接页，包含扫码登录、直播间配置和插件运行状态" />
</p>

> [!NOTE]
> 底座本身不包含任何特定玩法的硬编码逻辑，只承担 B 站接入、事件标准化、插件生命周期托管、通用管理界面渲染与在线更新调度。每个插件都是独立原生子进程，拥有各自的异步队列、配置表单、事件规则页与运行数据目录；单个慢插件或崩溃插件会被自动隔离，不影响其他插件与直播间主链路。

<details>
<summary><strong>查看插件管理与详情托管界面截图</strong></summary>
<br />
<p align="center">
  <img src="./assets/readme/app-plugins.png" width="100%" alt="SrelmB站玩法连接器插件管理页，显示插件版本、状态、订阅事件与启停入口" />
</p>
</details>

---

## 底座核心能力

| 能力域 | 实现要点 |
| --- | --- |
| **直播接入与会话保护** | B 站客户端扫码登录、Windows 当前用户 DPAPI 加密 `session.dat`、WBI 签名解析、多节点 WSS 监管、有界防炸弹解压（累计 `<= 16 MiB` / 深度 `<= 4` / 子包 `<= 512`）与断线退避重连 |
| **事件归一化与头像补全** | 将 JSON 与 `SEND_GIFT_V2` / `INTERACT_WORD_V2` Protobuf 及 `USER_TOAST_MSG_V2` 统一映射为 `schemaVersion=1` 六类事件，过滤重复连击/汇总包，提取并 `800ms` 按需补全 `user.face` |
| **通用插件宿主界面** | 仅凭 `plugin.json`（与可选 `onboarding.json`）零前端代码渲染配置表单（8 个 `x-*` 扩展）、快捷操作按钮、状态看板、结构化日志、可编辑文件、可视化事件规则及聚光灯新手引导 |
| **声明式授权宿主（v1.3.0+）** | 支持插件在清单中可选声明 `license` 元数据（购买页 / 控制台地址），自动渲染通用激活、授权状态与解绑卡片，通过 stdio `command` 透传 `license-status` / `license-activate` / `license-unbind` 并全程对敏感凭据日志脱敏 |
| **进程隔离与资源回收** | 每插件 `128` 条独立异步有界队列、5s 写入超时、10s/30s 心跳失联隔离、Windows `CREATE_NO_WINDOW` 静默无黑框启动、Windows Job Object 整棵进程树 `2s` 优雅退场回收 |
| **签名在线更新与热更新** | 对接 `https://update.srelm.cn` 更新源并与官方门户 `https://app.srelm.cn` 协同（发布更新服务后官网与客户端自动同步最新底座及插件状态），内置 Ed25519 公钥（`srelm-ed25519-2026-01`）Fail-Closed 验签与 SHA-256 校验，支持底座 `.exe.old` 原地热重启及插件不断播秒级热更新 |
| **桌面运维与离线联调** | 按程序目录隔离的单实例互斥、按需一键「开启游戏兼容（管理员重启）」（仅在启用 `permissions.keyboardMouse` 插件且当前未提权时提示，UAC 取消零破坏且自动恢复运行中插件）、系统托盘与关闭确认、`minBaseVersion` 全链路门禁、2 分钟事件去重窗口以及内置 5 类业务事件「开播前试玩（模拟触发）」联调器 |

---

## 系统架构与事件流

![Srelm B站玩法连接器宿主与插件解耦架构](./assets/readme/architecture.svg)

![直播事件全链路处理流程](./assets/readme/event-pipeline.svg)

1. **接入与防御**：底座登录 B 站并接入直播间 WSS 流，拦截恶意重解析点/超限压缩帧，并丢弃 `COMBO_SEND`、`COMBO_END`、`GIFT_STAR_PROCESS`、`LIKE_INFO_V3_UPDATE` 等派生汇总噪声包。
2. **最小化归一化**：原始包被清洗为精简事件信封（`danmu`、`gift`、`guard`、`superchat`、`interact`、`system`），桌面端在 `2 分钟` 窗口内按事件 `id` 去重，并在出站前执行严格校验。
3. **异步隔离投递**：每个运行中插件拥有独立的 `128` 条异步写入队列与单写者 goroutine，仅接收其 `subscribe` 声明的事件类型；慢插件或异常插件被隔离，绝不拖慢其他插件。
4. **宽容消费与多端输出**：插件以 **Tolerant Reader**（宽容读取）方式解析事件并原子持久化到 `SRELM_PLUGIN_DATA_DIR`，再输出为 Win32 覆盖层、独立交互窗或 `127.0.0.1` OBS 浏览器源。

> [!IMPORTANT]
> **凭据与隐私红线**：登录 `session.dat`（Cookie）、弹幕认证 Token、原始 WebSocket 帧及粉丝勋章/房管标识**绝不会**通过事件、环境变量或配置文件发送给插件。插件与底座的通信边界详见 [contracts/protocol.md](./contracts/protocol.md) 与 [B 站事件映射](./docs/EVENT-MAPPING.md)。

---

## 官方插件生态

本工作区统一维护基于 `Plugin API 1` / `Event Schema 1` 的独立官方插件（均拥有独立 `go.mod`，严禁反向依赖底座内部包）：

| 插件 | `name`（稳定 ID） | 版本 | 订阅事件 | 核心能力 | 打包归属 | 文档 |
| --- | --- | --- | --- | --- | --- | --- |
| `把你电脑锁起来` | `Srelm锁链整蛊` | `v1.1.19` | `danmu` / `gift` / `guard` / `superchat` / `interact` | 直播事件换算为锁链计数，支持全屏覆盖、窗口跟随与 OBS 浏览器源，近 10 分钟均速与预计完成时间实时展示，接入 `eventRules`（含翻倍与导入导出）、运行权限/UIPI 实时诊断与 9 步引导 | 已纳入 `Setup` / `bundle` / 在线更新 | [README](./plugins/srelm-chain/README.md) |
| `我爱捡叶子` | `捡叶子模拟器` | `v1.0.16` | `gift` / `guard` / `superchat` | Vue 3 + PixiJS v8 互动挂机游戏，含 25 节点技能树、可拖拽缩放 HUD（含近 10 分钟均速与预计完成时间）、顶部浏览器操控页（实时同步 OBS）、底座一键重置所有数据、特殊叶合批渲染、SSE `Last-Event-ID` 补发、`pending-events.json` 队列、`.prev.bak` 恢复与端口顺延回写（仅计费礼物/SC/大航海触发） | 已纳入 `Setup` / `bundle` / 在线更新 | [README](./plugins/srelm-leaf/README.md) |
| `数字炸弹` | `数字炸弹` | `v1.0.5` | `danmu` | 纯网页架构（免装客户端可分享链接联机 `bomb.app.srelm.cn`），含精致桌游毛玻璃 / 悬浮极简双套可切换 UI、交互式新手向导、单机对局持久化恢复、紧凑竖版居中控制台、OBS `3:4`/`4:3`/`16:9` 小卡片、7 种消除模式（纯色单格冷热雷达）与 6 主题自定义 | 已纳入 `Setup` / `bundle` / 在线更新 | [README](./plugins/srelm-bomb/README.md) |

> 本工作区仅维护官方开源免费插件；官方精选商业闭源插件由官方门户 [https://app.srelm.cn/plugins](https://app.srelm.cn/plugins) 与底座内置在线安装/热更新统一分发。

---

## 发布包与快速开始

### 1. 发布产物选型

首次使用推荐 `Setup` 安装程序或 `bundle` 便携合集；已有底座仅需升级单个插件时使用对应 `plugin` 包；仅需连接器核心或自研插件时使用 `base`。

| 发布产物 | 适合场景 | 包含内容 |
| --- | --- | --- |
| `Setup` | Windows 一键安装与覆盖升级 | 安装向导，可选预装 `把你电脑锁起来 v1.1.19`、`我爱捡叶子 v1.0.16`、`数字炸弹 v1.0.5` |
| `bundle` | 绿色便携、开箱即用 | 底座 `v1.4.6` + 上述 3 个官方插件全部预装启用 |
| `base` | 仅用底座或开发第三方插件 | 底座 `v1.4.6` 核心程序，不含预装插件 |
| `plugin` | 已有底座单独安装或更新 | 各官方插件的独立 ZIP 包 |

> 压缩包解压后请保留完整目录。程序默认以**便携模式**运行：配置、DPAPI 加密登录会话与插件数据均保存在主程序所在目录（`plugin-data/<插件名>/`）。运行日志当前仅保留在本次进程内存中，退出程序后不自动落盘。

### 2. 运行环境与启动四步

- **运行环境**：Windows 10 / 11 x64 · Microsoft Edge WebView2 Runtime · 主程序所在目录对当前用户可写

```text
1. 解压发布 ZIP（或运行 SrelmB站玩法连接器-Setup-v1.4.6.exe 安装）
2. 启动 SrelmB站玩法连接器.exe
3. 在「直播连接」页使用手机 B 站客户端扫码登录
4. 输入直播间号并点击连接
```

> [!TIP]
> - `base` 版或独立构建插件可在「插件管理 → 在线安装」或「插件管理 → 导入 ZIP」引入；本地导入的插件默认处于停用状态，需手动启用后再启动。
> - 离线覆盖更新时点击「更新 ZIP」，包内 `name` 必须一致且版本需为更高的 `x.y.z`；更新会保留启用状态与 `plugin-data/<name>/` 全部规则和存档。
> - 未开播或未连接真实直播间时，可直接在「开播前试玩（模拟触发）」页构造 5 类业务事件与 `face` / `blindGiftName` 进行离线联调（或通过 `go run .\cmd\base -dir <临时目录> -sim` 演练）。

---

## 技术栈与硬性协议指标

| 组件 | 核心技术栈 |
| --- | --- |
| **桌面底座 (`cmd/gui-wails`)** | Go `1.26.5` · Wails `v2.10.1` · React `18.2.0` · TypeScript `5.8.3` · Vite `6.4.6` · Vitest `5.1.2` |
| **网络与 Windows 集成 (`internal/`)** | `gorilla/websocket` · `andybalholm/brotli` · `skip2/go-qrcode` · `golang.org/x/sys`（Job Object / DPAPI / 重解析点防护） |
| **官方插件生态 (`plugins/`)** | `把你电脑锁起来`（纯 Go + Win32）· `我爱捡叶子`（Go `1.26` + Vue `3.5` + PixiJS `8.9`）· `数字炸弹`（Go `1.26` + React `18.2` 纯网页 + WebSocket 联机大厅） |

<details>
<summary><strong>查看协议与运行时硬性数值上限表（核实自源码）</strong></summary>

| 指标项 | 硬性限制 | 源码位置 |
| --- | --- | --- |
| stdio 消息单行上限 | `1 MiB`（UTF-8 JSON Lines） | `internal/ipc/protocol.go` |
| 启动 `ready` 超时 | `5s` | `internal/plugin/process.go` |
| 心跳发送周期 / 失联判死 | 每 `10s` 发送 `ping` / 超 `30s`（约 3 次未回 `pong`）判失联 | `internal/plugin/process.go` |
| 异步写入队列 / 写入超时 | 每插件 `128` 条；同步入队 wait `5s`（直播异步满立即丢弃）；单次写 `5s` | `internal/plugin/process.go` |
| `shutdown` 优雅退出宽限 | `2s`，超时强杀整棵 Windows Job Object 进程树 | `internal/plugin/process.go` |
| 命令同步等待上限 | `8s`（`x-optionsCommand` / `eventRules` 重载与试算） | `cmd/gui-wails/plugin_actions.go` / `event_rules.go` |
| 状态快照与日志保留上限 | 单插件最多 `64` 个键 / `64 KiB`；单条日志 `4000` runes | `cmd/gui-wails/plugin_actions.go` |
| 清单 / 引导 / 可编辑文件 | `plugin.json <= 4 MiB`；`onboarding.json <= 256 KiB`；`editableFiles <= 2 MiB` | `importer.go` / `onboarding.go` / `plugin_actions.go` |
| ZIP 导入安全限制 | 最多 `2048` 个文件；解压总大小 `<= 256 MiB`；禁止重解析点 | `internal/plugin/importer.go` / `internal/fsutil/` |

</details>

---

## 文档导航（四层体系 + AI Agent 入口）

- **AI Agent 入口**：
  - [工作区行为守则与发布红线（AGENTS.md）](./AGENTS.md)
  - [AI Agent 插件开发执行手册（Playbook）](./docs/PLUGIN-AGENT-PLAYBOOK.md)
- **Layer 1 · 契约层（最高优先级）**：
  - [stdio JSON Lines v1 进程协议](./contracts/protocol.md)
  - [插件清单 Schema](./contracts/plugin.schema.json) · [新手引导 Schema](./contracts/onboarding.schema.json) · [事件信封 Schema](./contracts/event.schema.json)
- **Layer 2 · 底座层**：
  - [底座架构、能力全景与更新运维规范](./docs/BASE-ARCHITECTURE.md) · [桌面端说明](./cmd/gui-wails/README.md)
  - [B 站事件映射与数据契约](./docs/EVENT-MAPPING.md) · [可视化事件规则手册](./docs/EVENT-RULES.md)
- **Layer 3 · 插件开发层**：
  - [插件开发总览](./docs/PLUGINS.md) · [插件开发规范](./docs/PLUGIN-DEVELOPMENT-SPEC.md) · [插件开发指南](./docs/PLUGIN-DEVELOPMENT-GUIDE.md) · [插件验收清单](./docs/PLUGIN-ACCEPTANCE-CHECKLIST.md) · [最小可运行示例](./docs/examples/minimal-plugin/README.md)
- **Layer 4 · 独立插件文档**：
  - [把你电脑锁起来](./plugins/srelm-chain/README.md) · [我爱捡叶子](./plugins/srelm-leaf/README.md) · [数字炸弹](./plugins/srelm-bomb/README.md)

---

## 本地开发、测试与构建

工作区级一键测试与全量打包（Windows PowerShell 5.1，**在仓库根目录执行**）：

```powershell
# 1. 运行底座、前端、三个官方插件（把你电脑锁起来 / 我爱捡叶子 / 数字炸弹）与最小示例的全量检查
powershell -ExecutionPolicy Bypass -File .\scripts\test-all.ps1

# 2. 一键构建底座、三个官方插件并生成发布 ZIP 与 Setup 安装程序
powershell -ExecutionPolicy Bypass -File .\scripts\build-all.ps1 -Version 1.4.6 -Package
```

<details>
<summary><strong>查看分模块检查、独立插件构建与 dist 产物清单</strong></summary>

```powershell
# 底座 Go 静态检查与竞态测试
go vet ./...
go test -race -count=1 ./internal/... ./cmd/base ./cmd/gui-wails

# 单独构建底座桌面端（需先在 cmd/gui-wails/frontend 执行 npm ci && npm run build）
powershell -ExecutionPolicy Bypass -File .\scripts\build-app.ps1 -Version 1.4.6

# 单独构建各官方插件
powershell -ExecutionPolicy Bypass -File .\plugins\srelm-chain\scripts\build.ps1
powershell -ExecutionPolicy Bypass -File .\plugins\srelm-leaf\scripts\build.ps1
powershell -ExecutionPolicy Bypass -File .\plugins\srelm-bomb\scripts\build.ps1

# 单独执行统一发布打包（生成 base / bundle / 三个官方插件 ZIP / Setup / SHA256SUMS.txt）
powershell -ExecutionPolicy Bypass -File .\scripts\package-release.ps1 -Version 1.4.6
```

`package-release.ps1` 会校验版本号、`README.md` 与 `docs/BASE-ARCHITECTURE.md` 存在性及敏感运行数据隔离，在 `dist/` 生成：

```text
dist/srelm-live-connector-v1.4.6-base.zip
dist/srelm-live-connector-v1.4.6-bundle.zip
dist/srelm-chain-prank-v1.1.19-plugin.zip
dist/srelm-leaf-simulator-v1.0.16-plugin.zip
dist/srelm-number-bomb-v1.0.5-plugin.zip
dist/SrelmB站玩法连接器-Setup-v1.4.6.exe
dist/SHA256SUMS.txt
```

</details>

---

## 安全与隐私边界

> [!WARNING]
> **同用户进程模型**：插件目前与底座运行在同一 Windows 用户权限下，**并非操作系统内核级或 AppContainer 文件系统沙箱**；请仅导入与运行来源完全可信的插件。

- `session.dat` 使用 Windows 当前用户 DPAPI 加密存储在主程序目录；Cookie 与弹幕认证 Token 绝不会发给插件。
- `!dev` 正式生产构建屏蔽 `SRELM_UPDATE_BASE_URL` / `SRELM_UPDATE_KEY_ID` / `SRELM_UPDATE_PUBKEY_B64` 环境变量覆盖，仅信任内置 `https://update.srelm.cn` 与内置 Ed25519 公钥。
- 本地浏览器源地址（如 `overlay?token=...`）可能包含访问密钥，请勿在直播画面、截图或公开日志中泄露完整 URL。
- 详情见 [插件开发规范安全要求](./docs/PLUGIN-DEVELOPMENT-SPEC.md#9-安全要求) 与 [进程协议运行环境](./contracts/protocol.md#3-运行环境与数据目录隔离)。

---

## 许可证

本项目采用 [`AGPL-3.0-only`](./LICENSE) 开源许可。第三方依赖与字体各自遵循原许可证；底座前端内置字体许可见 [`OFL.txt`](./OFL.txt)。
