# SrelmB站玩法连接器

## What This Is

SrelmB站玩法连接器是一个 Windows 桌面底座，负责连接 B 站直播间、维护插件生命周期，并把归一化直播事件分发给独立插件进程。锁链整蛊是首个插件，插件业务配置和效果只在插件启动后的子页面中操作。

## Core Value

真实 B 站直播事件必须稳定、可辨识、无凭据泄露地送达插件，并最终能够驱动锁链效果。

## Current State

- v1 首次公开发布已于 2026-11-04 完成归档。
- 3 个阶段、6 个计划、24 个任务和 10 条需求全部完成。
- 里程碑审计通过；10/10 实机 UAT 通过，0 个阻塞问题。
- 下一阶段从新的里程碑定义开始，不沿用已关闭的 v1 范围。

## Requirements

### Validated

- ✓ **BASE-01** — 可运行底座、stdio 插件边界、六类事件、模拟器和进程隔离完成验证。
- ✓ **CHAIN-01** — 三形态 overlay、输入捕获、规则引擎和插件子页完成验证。
- ✓ **LIVE-01 至 LIVE-08** — 二维码登录、DPAPI 会话、真实 WSS、事件归一化、重连和实机端到端验收全部通过。

### Active

None. v1 已关闭，下一里程碑由 `$gsd-new-milestone` 重新定义。

### Out of Scope

- 密码登录、短信登录和手机号绑定流程。
- 发送弹幕、送礼、下单、转账或其他 B 站写操作。
- 插件读取 Cookie、认证 token、二维码轮询凭证或原始 WebSocket 连接。
- 自动执行涉及真实游戏键鼠的验收操作。

## Context

- GUI 使用 Wails v2、React、TypeScript 和 WebView2。
- 底座和插件均为 Go 进程，通过 stdio JSON Lines v1 通信。
- B 站接口资料来自本地第三方逆向整理，协议可能变化，必须由适配器层隔离。
- 真实 B 站登录、直播间连接、事件分发、断网恢复和游戏内链锁效果已经完成实机验收。
- 代码、契约、验证策略和安全审计已随 v1 阶段目录一并归档。

## Constraints

- **Security**: Cookie 和认证数据不得写入仓库、日志、插件目录或明文配置。
- **Architecture**: 底座拥有 B 站会话和连接，插件只接收归一化事件。
- **Compatibility**: 保持现有六类事件和 stdio v1 契约，不要求插件改动即可接收真实事件。
- **Verification**: 自动验证使用本地假服务，真实扫码、真实直播间和游戏内效果由用户验收。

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

---
*Last updated: 2026-11-04 after v1 milestone completion*
