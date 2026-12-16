# Srelm 插件开发总览

本套文档面向需要为 **Srelm 直播底座**（`SrelmB站玩法连接器 v1.2.14`）设计、开发、联调、审核或发布插件的**人类开发者**与 **AI Coding Agent**。

---

## 1. 按角色选择阅读路径

| 读者角色 | 推荐阅读路径 |
| --- | --- |
| **AI Coding Agent** | [工作区规则 AGENTS.md](../AGENTS.md) → [AI Agent 插件执行手册](./PLUGIN-AGENT-PLAYBOOK.md) → [插件开发规范](./PLUGIN-DEVELOPMENT-SPEC.md) → [contracts/protocol.md](../contracts/protocol.md) |
| **人类开发者（实战上手）** | 本文档 → [插件开发指南](./PLUGIN-DEVELOPMENT-GUIDE.md) → [最小可运行示例](./examples/minimal-plugin/README.md) → [插件验收清单](./PLUGIN-ACCEPTANCE-CHECKLIST.md) |
| **底座维护者 / 架构审查** | [底座架构与能力全景](./BASE-ARCHITECTURE.md) → [B 站事件映射](./EVENT-MAPPING.md) → [可视化事件规则](./EVENT-RULES.md) |

> **事实冲突裁决顺序**：`contracts/`（Schema 与 `protocol.md`）与底座 Go 源码/测试为最高事实标准；若说明文档与源码不一致，以源码与契约测试为准并同步更新文档。

---

## 2. 一页纸速查：底座提供什么 & 不提供什么

### 底座提供的宿主能力（插件零前端代码即可获得）

- **实时直播事件流**：扫码登录、WBI/WSS 连接、断线重连、包去重、头像 `user.face` 提取与按需补全，经每插件独立异步队列分发。
- **进程与生命周期托管**：`128` 条独立异步写入队列、心跳失联隔离、Windows `CREATE_NO_WINDOW` 静默无黑框启动、Windows Job Object 整棵进程树回收。
- **自动渲染管理界面**：配置表单（支持 8 个 `x-*` UI 扩展与动态扫描）、快捷操作按钮（含二次确认与整数输入）、实时状态看板、结构化日志面板、安全可编辑文件（`editableFiles`）、可视化事件规则编辑器（`eventRules`）与聚光灯新手引导（`onboarding.json`）。
- **包管理与在线更新**：ZIP/文件夹导入、`minBaseVersion` 版本门禁、不断播热更新与卸载清理。

### 底座提供给插件的数据

1. **归一化事件（`type: "event"`）**：`danmu`、`gift`、`guard`、`superchat`、`interact`、`system`（仅按 `subscribe` 订阅分发，带 `schemaVersion=1`、`id`、`kind`、`source`、`ts`、可选 `room`、可选 `user.{uid,uname,face}` 及对应 `data`）。
2. **宿主控制消息（`type: "hello" | "command" | "ping" | "shutdown"`）**：启动握手、配置/文件/规则重载命令、动态选项扫描命令、快捷动作、规则单条试算、心跳探测、退出通知。
3. **运行目录与过滤环境**：自动创建并注入 `SRELM_PLUGIN_DATA_DIR=<程序目录>/plugin-data/<插件名>`（桌面端与 `cmd/base` 均注入），宿主表单/规则/编辑文件直接写入该目录。

### 底座明确不提供的数据（禁止假设）

- 不提供 B 站 Cookie（`SESSDATA`）、弹幕认证 Token、完整原始 WS 包；
- 不提供粉丝牌等级、弹幕发送者舰长/房管身份、礼物数字 ID、弹幕颜色/表情包 URL、房间人气值与开播状态推送；
- 不提供代发弹幕、禁言等反向 B 站写接口。

---

## 3. 当前兼容基线与硬性数值上限

| 项目 | 当前值 | 源码依据 |
| --- | --- | --- |
| 目标平台与运行时 | Windows 10/11 x64，Go `1.26.5` | `go.mod` |
| 底座版本 | `1.2.14` | `cmd/gui-wails/app.go` / `internal/plugin/process.go` |
| 传输 / API / 事件 / 规则 / 引导版本 | 全部为 `1` | `contracts/*.json` / `protocol.md` |
| 进程通信与单行上限 | UTF-8 stdio JSON Lines，最大 `1 MiB` | `internal/ipc/protocol.go` |
| 启动 `ready` 超时 | `5s` | `internal/plugin/process.go` |
| 心跳周期 / 失联判死阈值 | 每 `10s` 发 `ping` / 约 `30s`（3 次未回 `pong`）判失联 | `internal/plugin/process.go` |
| 单插件写入队列 / 写超时 | `128` 条；同步入队等待 `5s`（直播异步队列满立即丢弃）；单次写 `5s` | `internal/plugin/process.go` |
| 命令同步等待上限 | `8s`（`x-optionsCommand` / `eventRules` 重载与试算） | `cmd/gui-wails/plugin_actions.go` / `event_rules.go` |
| 退出宽限 | `shutdown` 后 `2s`，超时强杀整棵 Job Object 进程树 | `internal/plugin/process.go` |
| 状态上报上限 | 最多 `64` 个键，合并 JSON 最大 `64 KiB` | `cmd/gui-wails/plugin_actions.go` |
| 单条日志上限 | `4000` runes | `cmd/gui-wails/plugin_actions.go` |
| 清单 / 引导 / 可编辑文件上限 | `plugin.json <= 4 MiB`；`onboarding.json <= 256 KiB`；`editableFiles <= 2 MiB` | `importer.go` / `onboarding.go` / `plugin_actions.go` |
| 发布包导入上限 | 最多 `2048` 个文件，解压后总大小 `<= 256 MiB` | `internal/plugin/importer.go` |

---

## 4. 官方插件与示例能力参考矩阵

开发者与 AI Agent 可直接参考工作区内置插件的成熟工程实现：

| 插件 | `name`（稳定 ID） | 版本 | 构建状态 | 适合借鉴的模式 | 独立文档 |
| --- | --- | --- | --- | --- | --- |
| `minimal-plugin` | `minimal-plugin` | `0.1.0` | 已纳入 `test-all.ps1` | 零第三方依赖最小 Go 协议闭环、Tolerant Reader、`x-optionsCommand`、未来底座未知字段测试 | [README](./examples/minimal-plugin/README.md) |
| `Srelm锁链整蛊` | `Srelm锁链整蛊` | `v1.1.11` | 已纳入全量构建与发布包 | 原生覆盖层 + 键鼠钩子、`x-keyCapture`、`x-showWhen`、`x-optionsCommand`、`eventRules`、`onboarding.json`、原子状态防抖落盘与 `defer flush` | [README](../plugins/srelm-chain/README.md) |
| `直播间大富翁` | `srelm-monopoly` | `v1.0.5` | 已纳入全量构建与发布包 | 本地 HTTP/SSE 双窗口 UI、本机头像代理、双文件配置/会话拆分与乐观锁、端口顺延自动回写 `config.json`、`onboarding.json` | [README](../plugins/srelm-monopoly/README.md) |
| `捡叶子模拟器` | `捡叶子模拟器` | `v1.0.6` | 已纳入全量构建与发布包 | Go + Vue + PixiJS 嵌入打包、SSE `Last-Event-ID` 5 分钟断线补发、200ms 节流、端口顺延回写、`onboarding.json` | [README](../plugins/srelm-leaf/README.md) |
| `鼠标写字帖` | `srelm-copybook` | `v1.0.0` | 已纳入全量构建与发布包 | Go + Wails 独立原生写字窗 + 本地 WS OBS 横竖屏同步、礼后弹幕定向采集、双向 `eventRules`、离线汉字笔顺资源嵌入、`onboarding.json` | [README](../plugins/srelm-copybook/README.md) |
