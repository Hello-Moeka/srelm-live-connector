# Project Retrospective

*Living record updated after each shipped milestone.*

## Milestone: v1 - 首次公开发布

**Shipped:** 2026-11-04
**Phases:** 3 | **Plans:** 6 | **Sessions:** not measured

### What Was Built

- Go 底座、stdio JSON Lines 插件协议、六类事件模型和模拟器。
- Wails/React 桌面界面，以及全屏、窗口跟随和 OBS 浏览器源三种锁链形态。
- B 站二维码登录、DPAPI 会话、真实 WSS、事件归一化、有界重连和插件分发。
- 单底座、单插件和完整包三种发布形式，以及公开 GitHub Release。

### What Worked

- 先冻结事件契约，再让底座、模拟器和插件复用同一分发路径。
- 协议解析集中在 `internal/live`，把平台漂移限制在单一适配层。
- 原生探针、自动化测试和用户实机验收分别记录，避免把不同证据混为一谈。
- 二维码登录让底座持有全部平台凭据，插件只接收最小业务事件。

### What Was Inefficient

- 早期 Walk GUI 的闪烁问题在多次局部修复后才通过迁移 Wails 解决。
- 真实协议字段经过多轮现场样本修正，说明仅依赖逆向文档不足以完成联调。
- GSD 的摘要命名、UAT 指纹和安全/验证后置门禁在发布后才补齐，增加了收口成本。

### Patterns Established

- 平台凭据永不跨入 Wails 前端或插件进程。
- 所有真实直播事件都通过同一套 `schemaVersion=1` 归一化契约。
- 重连由单一 supervisor 管理，旧 generation 永久失去分发资格。
- 发布包与包含个人会话/日志的运行目录分离。

### Key Lessons

1. 需求 ID 必须在 ROADMAP、REQUIREMENTS、SUMMARY 和 VERIFICATION 四处同时存在，否则无法形成可审计的三源覆盖。
2. 真实平台验收必须尽早进入计划，但凭据与原始包不能进入验收记录。
3. UI 技术栈迁移应由可复现问题驱动，并在迁移前保留回滚参考。

### Cost Observations

- Model mix: not measured
- Sessions: not measured
- Notable: 真实协议联调和 UI 重绘问题占用了主要返工时间。

---

## Cross-Milestone Trends

### Process Evolution

| Milestone | Sessions | Phases | Key Change |
|-----------|----------|--------|------------|
| v1 | not measured | 3 | Established evidence-separated live acceptance and GSD closeout gates |

### Cumulative Quality

| Milestone | Tests | Coverage | Zero-Dep Additions |
|-----------|-------|----------|--------------------|
| v1 | Full Go, targeted race, frontend build | 10/10 requirements | 0 |

### Top Lessons

1. Freeze cross-process contracts before implementing a second producer.
2. Treat credentials as a boundary property, not a logging convention.
3. Keep automated behavior verification separate from human environment acceptance.
