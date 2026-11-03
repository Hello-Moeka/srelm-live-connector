---
gsd_state_version: "1.0"
current_phase: 03
current_phase_name: 真实直播接入与联调
status: executing
stopped_at: 03-04 Tasks 1-3 complete; awaiting Task 4 real live acceptance
last_updated: "2026-11-03T17:55:00Z"
last_activity: 2026-11-03
last_activity_desc: Plugin event schema v1 frozen; GUI and chain artifacts rebuilt; awaiting real live acceptance
state_head: 13523ad
progress:
  total_phases: 3
  completed_phases: 2
  total_plans: 6
  completed_plans: 3
  percent: 50
---

# Project State

## Project Reference

See: `.planning/PROJECT.md` (updated 2026-11-03)

**Core value:** 真实 B 站直播事件必须稳定、无凭据泄露地送达插件，并能够驱动锁链效果。
**Current focus:** Phase 03 — 真实直播接入与联调

## Current Position

Phase: 03 (真实直播接入与联调) — EXECUTING
Plan: 4 of 4
Status: Awaiting real live acceptance
Last activity: 2026-11-03 — 03-04 Tasks 1-3 completed, Task 4 blocked on human verification

Progress: [█████░░░░░] 50%

## Performance Metrics

**Velocity:**
- Total plans completed: 2
- Average duration: not measured
- Total execution time: not measured

**By Phase:**

| Phase | Plans | Total | Avg/Plan |
|-------|-------|-------|----------|
| 1 | 1 | 1 | not measured |
| 2 | 1 | 1 | not measured |
| 3 | 0 | 4 | - |
**Per-Plan Metrics:**

| Plan | Duration | Tasks | Files |
|------|----------|-------|-------|
| Phase 03 P02 | unmeasured | 3 tasks | 22 files |
| Phase 03 P03 | unmeasured | 3 tasks | 20 files |

## Accumulated Context

### Decisions

- Phase 1: B 站会话和连接属于底座，插件只接收归一化事件。
- Phase 2: GUI 使用 Wails/React，插件业务配置只在插件启动后的子页出现。
- Phase 3: 登录使用二维码，Cookie 使用 Windows DPAPI 按当前用户加密。
- Phase 3: 插件永远不接触 Cookie、二维码轮询凭证或 WSS 认证 token。
- [Phase 03]: 平台提供的发送者统一映射为 user.uid 和 user.uname，事件业务字段不再重复携带用户身份。
- [Phase 03]: 只要事件包含 user 对象，标准 JSON 契约就同时包含 uid 与 uname；无发送者的 system 事件不带 user。
- [Phase 03]: SEND_GIFT 批次只转发一次并携带 data.quantity 与单价 data.unitPrice；COMBO_SEND、COMBO_END 和派生汇总包被丢弃。
- [Phase 03]: 当前房间使用 SEND_GIFT_V2，礼物运行数据位于 data.pb base64 protobuf；V2 与旧 SEND_GIFT 归一化为同一 gift 契约。
- [Phase 03]: SEND_GIFT_V2 字段 7 作为总价，字段 6 仅作兼容兜底；插件收到的是按数量换算后的单件人民币价格。
- [Phase 03]: 真实事件历史只保留业务事件；相同原始包在 2 分钟窗口内按稳定哈希去重，系统包不覆盖最近业务事件。
- [Phase 03]: 当前互动主命令为 INTERACT_WORD_V2，pb 字段 5 为类型（3=分享）；旧 INTERACT_WORD 保留兼容并按 UID+类型+时间合并。
- [Phase 03]: USER_TOAST_MSG / V2 与 GUARD_BUY 都归为上舰；同一 UID、等级、月份和开始时间在底座按语义身份去重。
- [Phase 03]: DANMU_MSG、SUPER_CHAT_MESSAGE、LIKE_INFO_V3_CLICK 仍使用 JSON；SC 使用消息 ID 作为稳定身份。
- [Phase 03]: SEND_GIFT_V2 盲盒字段 9 提供 blindGiftName，字段 10 的每个 gift_items 结果单独分发；规则 giftName 可匹配盲盒名或爆出礼物名。
- [Phase 03]: 插件只接收执行业务所需的最小归一化字段；完整 raw 包、头像和认证材料保留在底座。
- [Phase 03]: 插件事件冻结为 schemaVersion=1；顶层只放信封字段和 user，所有业务字段位于 data，旧字段别名不再发送。

### Pending Todos

None yet.

### Blockers/Concerns

- B 站直播接口来自第三方逆向资料，真实字段和压缩协议需要执行阶段用录制包与直播验收确认。
- 03-04 Task 4 为 blocking-human：真实扫码、真实直播间、断网恢复、事件身份字段和游戏内键鼠效果必须由用户验收。

## Deferred Items

| Category | Item | Status | Deferred At | Milestone |
|----------|------|--------|-------------|-----------|
| Authentication | 密码和短信登录 | Deferred | 2026-11-03 | v1 |
| Live write actions | 发弹幕、送礼等写操作 | Out of scope | 2026-11-03 | v1 |

## Session Continuity

Last session: 2026-11-03T14:29:23.599Z
Stopped at: 03-04 Tasks 1-3 implemented; Task 4 awaiting real live acceptance
Resume file: None
