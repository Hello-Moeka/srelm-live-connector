# Requirements: SrelmB站玩法连接器 (Milestone v2.0)

**Defined:** 2026-12-17
**Core Value:** 真实 B 站直播事件必须稳定、可辨识、无凭据泄露地送达插件，并通过通用声明式宿主协议驱动各类独立插件安全运行。

## v2.0 Requirements

### 通用声明式授权契约与 IPC 转发

- [x] **LIC-BASE-01**: `contracts/plugin.schema.json` 与 `internal/plugin/` 以 Additive-Only 方式支持可选 `license` 声明对象（`required`、`purchaseUrl`、`consoleUrl`），保持清单 `DisallowUnknownFields()` 严格校验且零插件名硬编码。
- [x] **LIC-BASE-02**: 插件在 `plugin.json` 中声明 `"minBaseVersion": "1.3.0"` 时，旧版底座在在线更新/安装、离线导入与启动扫描全链路拦截并引导升级底座。
- [x] **LIC-BASE-03**: 宿主支持向声明 `license.required=true` 的插件转发标准 `license-status`、`license-activate`、`license-unbind` `command` 消息，并接收合并插件主动上报的 `license` 状态快照；底座自身不参与任何授权真假校验。
- [x] **LIC-BASE-05**: 底座在线插件更新与安装模型（`internal/updater/` / `cmd/gui-wails/updater_actions.go`）以向后兼容方式读取可选 `licenseRequired` 与 `purchaseUrl` 清单元数据。

### 宿主激活界面与兼容验证

- [x] **LIC-BASE-04**: Wails React 插件详情页顶部为声明 `license.required=true` 的插件渲染统一激活状态卡片（显示状态文本、脱敏卡密、解绑冷却时间提示、激活码输入提交、解绑确认与购买/控制台跳转按钮），所有状态均直接反映插件 IPC 响应。
- [x] **LIC-BASE-06**: 在线插件列表向用户清晰标注 `licenseRequired` 需激活标识与购买引导链接，保持原有的一键安装、不断播热更新与全部现有开源插件 100% 向后兼容，并通过 `.\scripts\test-all.ps1` 全量测试。

## v3 Requirements (Deferred)

- **LIC-BASE-V3-01**: 后续如扩展更多声明式宿主交互能力（如多维度试用提示），继续沿 Additive-Only 演进。

## Out of Scope

| Feature | Reason |
| --- | --- |
| 在底座硬编码特定付费插件 ID | 违反底座与插件彻底解耦架构红线 |
| 在底座实现卡密验证或解密逻辑 | 开源代码无法承担密钥与真伪判定责任，必须由插件自身进程完成 |

## Traceability

| Requirement | Phase | Status |
| --- | --- | --- |
| LIC-BASE-01 | Phase 4 | Complete |
| LIC-BASE-02 | Phase 4 | Complete |
| LIC-BASE-03 | Phase 4 | Complete |
| LIC-BASE-05 | Phase 4 | Complete |
| LIC-BASE-04 | Phase 5 | Complete |
| LIC-BASE-06 | Phase 5 | Complete |

**Coverage:**
- v2.0 requirements: 6 total
- Mapped to phases: 6
- Unmapped: 0 ✓

---
*Requirements defined: 2026-12-17*
*Last updated: 2026-12-17 after milestone v2.0 initialization*
