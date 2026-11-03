# Roadmap: SrelmB站玩法连接器

## Overview

项目已经从薄底座、插件协议和锁链插件推进到真实直播接入前夜。Phase 03 补齐 B 站二维码登录、真实 WebSocket、事件归一化和直播联调，使模拟器验证过的链路可以接收真实直播事件。

## Phases

- [x] **Phase 1: 能力底座** - 底座、插件契约、模拟器和本地端到端链路
- [x] **Phase 2: 锁链插件** - GUI、锁链三形态、键鼠拦截和插件子页
- [x] **Phase 3: 真实直播接入与联调** - 二维码登录、真实 WebSocket、归一化分发和直播验收 (completed 2026-11-04)

## Phase Details

### Phase 1: 能力底座

**Goal**: 交付可运行底座、插件进程边界、六类事件和开发模拟器。
**Depends on**: Nothing
**Requirements**: BASE-01
**Success Criteria**:
  1. 模拟事件能够经过底座分发到独立插件。
  2. 插件崩溃不会终止底座。
  3. 底座和插件配置不混入锁链专用业务知识。

**Plans**: 1/1 plans complete

Plans:
- [x] 01-01: 底座、插件协议和模拟器

### Phase 2: 锁链插件

**Goal**: 交付可从插件子页操作、由模拟事件驱动的锁链整蛊插件。
**Depends on**: Phase 1
**Requirements**: CHAIN-01
**Success Criteria**:
  1. 锁链插件可以导入、启用、启动和停止。
  2. 三种 overlay 形态和键鼠交互路径完成实现级验证。
  3. 插件配置和规则只在插件启动后的子页操作。

**Plans**: 1/1 plans complete

Plans:
- [x] 02-01: 锁链插件、覆盖层和 GUI 子页

### Phase 3: 真实直播接入与联调

**Goal**: 使用 B 站二维码登录真实账号，连接真实直播间，把弹幕、礼物、上舰、SC 和互动事件稳定送入插件，并完成可与锁链效果对应的端到端验收。
**Depends on**: Phase 2
**Requirements**: [LIVE-01, LIVE-02, LIVE-03, LIVE-04, LIVE-05, LIVE-06, LIVE-07, LIVE-08]
**Success Criteria**:
  1. 用户能够扫码登录、看到账号状态，并在重启应用后恢复有效会话。
  2. 用户能够保存直播间并看到从“连接中”到“已认证”的真实连接状态。
  3. 真实礼物、上舰、SC、弹幕和互动事件能够以现有六类契约送达订阅插件。
  4. 断网、下播或服务端断开后能够自动退避重连。
  5. Cookie、二维码凭证、弹幕 token 和认证 key 不出现在日志、配置、插件目录或验收记录中。
  6. 用户使用真实直播间确认真实事件可以驱动锁链次数和 overlay。

**Plans**: 4/4 plans complete

Plans:
**Wave 1**
- [x] 03-01: 二维码登录与安全会话

**Wave 2** *(blocked on Wave 1 completion)*
- [x] 03-02: 真实房间解析与 WebSocket 会话

**Wave 3** *(blocked on Wave 2 completion)*
- [x] 03-03: 真实事件归一化与插件分发

**Wave 4** *(blocked on Wave 3 completion)*
- [x] 03-04: 重连恢复与真实直播间端到端验收

## Progress

**Execution Order:**
Phases execute in numeric order: 3

| Phase | Plans Complete | Status | Completed |
|-------|----------------|--------|-----------|
| 1. 能力底座 | 1/1 | Complete    | 2026-11-03 |
| 2. 锁链插件 | 1/1 | Complete    | 2026-11-03 |
| 3. 真实直播接入与联调 | 4/4 | Complete    | 2026-11-04 |
