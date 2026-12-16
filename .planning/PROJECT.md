# SrelmB站玩法连接器

## What This Is

SrelmB站玩法连接器是一个 Windows 桌面底座，负责连接 B 站直播间、维护插件生命周期、渲染通用声明式宿主管理界面，并把归一化直播事件分发给独立子进程插件。当前已交付 4 个官方开源插件（`Srelm锁链整蛊`、`直播间大富翁`、`捡叶子模拟器`、`鼠标写字帖`），所有插件均遵循彻底解耦的 stdio JSON Lines v1 协议与 `plugin.json` / `onboarding.json` 声明式规范。

## Core Value

真实 B 站直播事件必须稳定、可辨识、无凭据泄露地送达插件，并通过通用声明式宿主协议驱动各类独立插件安全运行。

## Current State

- 当前底座基线版本为 `v1.2.14`（`protocol=1` / `pluginApiVersion=1` / `eventSchemaVersion=1`）。
- 已具备：B 站扫码与 DPAPI 会话托管、WBI/WSS 连接监管、六类事件归一化、头像按需补全、Windows Job Object 进程树托管、可视化事件规则编辑器、聚光灯新手引导及 Ed25519 签名在线热更新。
- v1 首次公开发布已于 2026-11-04 完成归档（Phases 1-3）。

## Current Milestone: v2.0 通用声明式插件授权协议与底座 v1.3.0

**Goal:** 为第三方及商业扩展插件提供零硬编码、零信任的通用声明式授权协议与统一宿主激活 UI 转发能力，使底座在不参与授权真假判定、不硬编码具体插件名的前提下，统一展示激活状态并透传标准授权命令。

**Target features:**
- `plugin.json` 可选 `license` 声明字段扩展（Additive-Only，保持 `DisallowUnknownFields` 严格校验）。
- 底座 `minBaseVersion: "1.3.0"` 全链路版本门禁联动。
- 宿主通用 `license-*` stdio IPC 命令转发与插件状态快照展示。
- 底座详情页顶部统一激活状态条与交互卡片，以及在线插件列表可选付费标识与引导展示。

## Requirements

### Validated

- ✓ **BASE-01** — 可运行底座、stdio 插件边界、六类事件、模拟器和进程隔离完成验证。
- ✓ **CHAIN-01** — 三形态 overlay、输入捕获、规则引擎和插件子页完成验证。
- ✓ **LIVE-01 至 LIVE-08** — 二维码登录、DPAPI 会话、真实 WSS、事件归一化、重连和实机端到端验收全部通过。

### Active

- See `.planning/REQUIREMENTS.md` (`LIC-BASE-01` ~ `LIC-BASE-06`)。

### Out of Scope

- 密码登录、短信登录和手机号绑定流程。
- 发送弹幕、送礼、下单、转账或其他 B 站写操作。
- 插件读取 Cookie、认证 token、二维码轮询凭证或原始 WebSocket 连接。
- 在底座内部硬编码具体插件 ID、或由开源底座自身执行插件授权真假判定。
- 自动执行涉及真实游戏键鼠的验收操作。

## Context

- GUI 使用 Wails v2、React、TypeScript 和 WebView2。
- 底座和插件均为独立进程，通过 stdio JSON Lines v1 通信；底座严禁掺杂具体插件专属业务逻辑。
- `protocol=1` / `pluginApiVersion=1` / `eventSchemaVersion=1` 生命周期内遵循单向向后兼容（新版底座 100% 兼容旧版插件）。
- 底座生产构建内置 `https://update.srelm.cn` 与 Ed25519 公钥验签调度插件安装与热更新。

## Constraints

- **Security**: Cookie 和认证数据不得写入仓库、日志、插件目录或明文配置；底座不参与第三方插件授权真假校验。
- **Architecture**: 底座拥有 B 站会话和连接，插件只接收归一化事件；严禁硬编码具体插件 `name`。
- **Compatibility**: 保持现有六类事件和 stdio v1 契约，不要求旧版插件改动即可正常加载与接收真实事件。
- **Verification**: 自动验证使用本地测试与 `.\scripts\test-all.ps1` 全量套件，真实直播间交互由用户验收。

## Key Decisions

| Decision | Rationale | Outcome |
|----------|-----------|---------|
| 底座拥有 B 站登录和连接 | 插件不应获得平台凭据 | Accepted |
| 二维码登录作为首发登录方式 | 不需要在应用中处理 B 站密码 | Accepted |
| Cookie 使用 Windows DPAPI 按用户加密 | 兼顾会话恢复和本机凭据保护 | Accepted |
| WebSocket 协议细节留在 `internal/live` | B 站协议变化不能扩散到插件 | Accepted |
| 真实事件继续复用六类归一化事件 | 避免破坏现有插件契约 | Accepted |
| 插件事件顶层只放信封和 user，业务字段只放 data | 标准化用户匹配并消除跨层重复 | Accepted |
| Wails/React 取代早期 Walk GUI | 解决插件表格重绘闪烁并获得稳定的响应式界面 | Validated |
| 单一 supervisor 与 generation guard | 防止重连后旧连接继续分发事件 | Validated |
| 浏览器源使用随机会话 token | 避免本机 overlay 页被未授权读取 | Validated |
| 底座只提供通用声明式授权 UI 与 IPC 转发 | 保持开源底座零硬编码原则，真实授权校验完全交由插件进程自行负责 | Adopted |

## Evolution

This document evolves at phase transitions and milestone boundaries.

**After each phase transition** (via `$gsd-transition`):
1. Requirements invalidated? → Move to Out of Scope with reason
2. Requirements validated? → Move to Validated with phase reference
3. New requirements emerged? → Add to Active
4. Decisions to log? → Add to Key Decisions
5. "What This Is" still accurate? → Update if drifted

**After each milestone** (via `$gsd-complete-milestone`):
1. Full review of all sections
2. Core Value check — still the right priority?
3. Audit Out of Scope — reasons still valid?
4. Update Context with current state

---
*Last updated: 2026-12-17 after starting milestone v2.0*
