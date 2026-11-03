# SrelmB站玩法连接器

## What This Is

SrelmB站玩法连接器是一个 Windows 桌面底座，负责连接 B 站直播间、维护插件生命周期，并把归一化直播事件分发给独立插件进程。锁链整蛊是首个插件，插件业务配置和效果只在插件启动后的子页面中操作。

## Core Value

真实 B 站直播事件必须稳定、可辨识、无凭据泄露地送达插件，并最终能够驱动锁链效果。

## Requirements

### Validated

- 底座、stdio 插件协议、模拟器和锁链插件已经完成本地验证。
- 全屏、窗口和浏览器源 overlay 路径已经完成实现级验证，真实游戏内视觉验收仍由用户执行。
- 插件事件已冻结为 `schemaVersion=1`，底座、模拟器和 chain 插件使用同一套字段映射。

### Active

- [ ] 使用 B 站二维码完成登录、会话恢复和退出。
- [ ] 接入真实直播间的房间解析、WebSocket 认证、心跳、压缩解码和断线重连。
- [ ] 将真实直播事件归一化并分发给订阅插件。
- [ ] 使用真实直播间完成事件到锁链效果的端到端验收。

### Out of Scope

- 密码登录、短信登录和手机号绑定流程。
- 发送弹幕、送礼、下单、转账或其他 B 站写操作。
- 插件读取 Cookie、认证 token、二维码轮询凭证或原始 WebSocket 连接。
- 自动执行涉及真实游戏键鼠的验收操作。

## Context

- GUI 使用 Wails v2、React、TypeScript 和 WebView2。
- 底座和插件均为 Go 进程，通过 stdio JSON Lines v1 通信。
- B 站接口资料来自本地第三方逆向整理，协议可能变化，必须由适配器层隔离。
- 真实 B 站登录、直播间连接和事件分发已实现；最终断网恢复、真实 SC/上舰、分享和盲盒表现仍待真人验收。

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

---
*Last updated: 2026-11-03 after Phase 03 planning*
