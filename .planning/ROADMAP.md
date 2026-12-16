# Roadmap: SrelmB站玩法连接器

## Milestones

- ✅ **v1 首次公开发布** — Phases 1-3 (shipped 2026-11-04)
- ✅ **v2.0 通用声明式插件授权协议与底座 v1.3.0** — Phases 4-5 (completed 2026-12-17)

## Phases

<details>
<summary>✅ v1 首次公开发布 (Phases 1-3) — SHIPPED 2026-11-04</summary>

- [x] Phase 1: 能力底座 (1/1 plans) — completed 2026-11-03
- [x] Phase 2: 锁链插件 (1/1 plans) — completed 2026-11-03
- [x] Phase 3: 真实直播接入与联调 (4/4 plans) — completed 2026-11-04

</details>

### ✅ v2.0 通用声明式插件授权协议与底座 v1.3.0 (Complete)

**Milestone Goal:** 扩展通用声明式插件 `license` 契约、宿主 `license-*` IPC 转发、统一激活卡片 UI 与在线清单付费标识，交付兼容旧插件的底座 `v1.3.0`。

- [x] **Phase 4: 通用声明式授权契约、清单门禁与宿主 IPC 转发** - 完成 Schema/文档更新、清单严格校验、`minBaseVersion` 联动、`license-*` 命令转发与在线清单可选字段读取
- [x] **Phase 5: 底座统一激活卡片 UI、在线列表付费标识与全量兼容验证** - 完成 Wails React 统一激活 UI、在线插件列表付费标识以及 `test-all.ps1` 与旧插件兼容性回归

## Phase Details

### Phase 4: 通用声明式授权契约、清单门禁与宿主 IPC 转发
**Goal**: 在保持 `protocol=1` / `pluginApiVersion=1` / `eventSchemaVersion=1` 单向向后兼容的前提下，扩展 `plugin.json` 可选 `license` 声明、在线清单可选字段与宿主标准 `license-*` 命令转发通道。
**Depends on**: Phase 3 (v1 shipped)
**Requirements**: [LIC-BASE-01, LIC-BASE-02, LIC-BASE-03, LIC-BASE-05]
**Success Criteria** (what must be TRUE):
  1. `contracts/plugin.schema.json`、`contracts/protocol.md` 与 `internal/plugin/` 支持可选 `license` 声明对象，同时未知字段仍被 `DisallowUnknownFields` 严格拒绝。
  2. 声明 `minBaseVersion: "1.3.0"` 的插件在低版本底座下被正确拦截，未声明 `license` 的既有插件行为 100% 不受影响。
  3. 底座 Go 后端可向声明 `license.required=true` 的运行中插件透传 `license-status`、`license-activate`、`license-unbind` 命令，并合并插件回传的 `license` 状态快照。
  4. `internal/updater/` 可宽容读取在线清单中的可选 `licenseRequired` 与 `purchaseUrl` 字段。
**Plans**: 2 plans

Plans:
- [x] 04-01: 更新 `contracts/` 契约文档、Schema 与 `internal/plugin/` 清单及 `license-*` IPC 转发
- [x] 04-02: 更新 `internal/updater/` 在线清单元数据解析与 Wails Go 绑定方法

### Phase 5: 底座统一激活卡片 UI、在线列表付费标识与全量兼容验证
**Goal**: 在 Wails React 前端提供零硬编码的插件统一激活交互界面与在线列表付费引导标识，并通过全量测试与契约兼容回归。
**Depends on**: Phase 4
**Requirements**: [LIC-BASE-04, LIC-BASE-06]
**Success Criteria** (what must be TRUE):
  1. 声明 `license.required=true` 的插件详情页顶部自动渲染统一激活卡片，支持输入激活码、发起激活/解绑操作、查看脱敏卡密与状态提示。
  2. 未声明 `license` 的旧插件详情页不出现激活卡片，交互体验零变化。
  3. 在线插件管理列表中带 `licenseRequired` 的插件展示「需激活」标识与购买/控制台引导链接，一键安装与不断播热更新流程正常。
  4. `.\scripts\test-all.ps1`、`go vet ./...` 与 `go test -race -count=1 ./internal/... ./cmd/base ./cmd/gui-wails` 全部通过。
**Plans**: 1 plan

Plans:
- [x] 05-01: Wails React 统一激活卡片与在线列表标识实现，及全量兼容性回归测试

## Progress

**Execution Order:**
Phases execute in numeric order: 4 → 5

| Phase | Milestone | Plans Complete | Status | Completed |
| --- | --- | --- | --- | --- |
| 1. 能力底座 | v1 | 1/1 | Complete | 2026-11-03 |
| 2. 锁链插件 | v1 | 1/1 | Complete | 2026-11-03 |
| 3. 真实直播接入与联调 | v1 | 4/4 | Complete | 2026-11-04 |
| 4. 通用声明式授权契约与 IPC 转发 | v2.0 | 2/2 | Complete | 2026-12-17 |
| 5. 底座统一激活卡片 UI 与兼容验证 | v2.0 | 1/1 | Complete | 2026-12-17 |
