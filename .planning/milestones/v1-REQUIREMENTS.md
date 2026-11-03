# Requirements Archive: v1 首次公开发布

**Archived:** 2026-11-04
**Status:** SHIPPED

For current requirements, see `.planning/REQUIREMENTS.md`.

---

# Requirements: SrelmB站玩法连接器

**Defined:** 2026-11-03
**Core Value:** 真实 B 站直播事件必须稳定、无凭据泄露地送达插件，并能够驱动锁链效果。

## v1 Requirements

### Foundation

- [x] **BASE-01**: 交付可运行底座、插件进程边界、六类事件和开发模拟器。

### Chain Plugin

- [x] **CHAIN-01**: 交付三形态 overlay、可配置输入控制、规则引擎、插件子页和模拟事件联调。

### Authentication

- [x] **LIVE-01**: 用户能够使用 B 站网页二维码扫码登录，并在界面上看到登录中、待确认、成功、过期和失败状态。
- [x] **LIVE-02**: 登录成功后，用户能够看到当前账号昵称和 UID；应用重启后能够恢复有效会话，并能够主动退出登录和删除本地登录态。
- [x] **LIVE-03**: B 站 Cookie、二维码轮询凭证、弹幕 token 和 WebSocket 认证 key 不得写入日志、仓库、插件目录或明文配置文件。

### Live Session

- [x] **LIVE-04**: 用户保存直播间后，底座能够完成短号到真实房号解析、Wbi 请求、`getDanmuInfo`、WSS 连接和 `op=7` 认证。
- [x] **LIVE-05**: 底座能够处理 zlib、Brotli、30 秒心跳、服务端认证回复和连接生命周期，并显示明确的连接状态和脱敏错误。

### Event Integration

- [x] **LIVE-06**: 真实弹幕、礼物、上舰、SC 和互动事件能够归一化为现有六类事件，只分发给已启动且订阅对应类型的插件。
- [x] **LIVE-07**: 断网、服务端断开、心跳失败或直播间不可用时，连接能够按有上限的退避策略重连，并避免旧连接继续分发。
- [x] **LIVE-08**: 用户能够使用真实直播间确认真实事件驱动锁链次数、overlay 和插件状态，并完成断网恢复验收。

## Out of Scope

| Feature | Reason |
|---------|--------|
| 密码、短信、APP 扫码登录 | 网页二维码足以完成游玩连接，避免额外账号处理面 |
| 发送弹幕、送礼、下单或转账 | Phase 03 只读直播事件 |
| 将 Cookie 交给插件 | 破坏底座凭据边界 |
| 自动执行真实游戏操作验收 | 必须由用户在真实键鼠和直播环境中判断 |

## Traceability

| Requirement | Phase | Plans | Status |
|-------------|-------|-------|--------|
| BASE-01 | Phase 1 | 01 | Complete |
| CHAIN-01 | Phase 2 | 02 | Complete |
| LIVE-01 | Phase 3 | 03-01 | Complete |
| LIVE-02 | Phase 3 | 03-01 | Complete |
| LIVE-03 | Phase 3 | 03-01, 03-02, 03-03, 03-04 | Complete |
| LIVE-04 | Phase 3 | 03-02 | Complete |
| LIVE-05 | Phase 3 | 03-02 | Complete |
| LIVE-06 | Phase 3 | 03-03 | Complete |
| LIVE-07 | Phase 3 | 03-04 | Complete |
| LIVE-08 | Phase 3 | 03-04 | Complete |

**Coverage:**
- v1 requirements: 10 total
- Mapped to phases: 10
- Unmapped: 0

---
*Requirements defined: 2026-11-03*
*Last updated: 2026-11-03 after Phase 03 planning*
