# Phase 4 Summary: 通用声明式授权契约、清单门禁与宿主 IPC 转发

**Completed:** 2026-12-17
**Plans:** `04-01`, `04-02` (2/2 Complete)
**Requirements Covered:** `LIC-BASE-01`, `LIC-BASE-02`, `LIC-BASE-03`, `LIC-BASE-05`

---

## 核心变更

1. **声明式协议与 Schema 扩展 (`contracts/plugin.schema.json`, `contracts/protocol.md`)**
   - 在 `plugin.json` Schema 中以 Additive-Only 方式新增可选 `license` 对象（`additionalProperties: false`：`required`、`purchaseUrl`、`consoleUrl`）。
   - 在 `protocol.md` 中将底座基线升级为 `1.3.0`，补充通用 `license-status`、`license-activate`、`license-unbind` 命令与 `action.payload.license` 状态快照说明，保持 `protocol=1` / `pluginApiVersion=1` / `eventSchemaVersion=1` 单向向后兼容。
2. **清单校验与版本门禁 (`internal/plugin/`, `cmd/base/`)**
   - `internal/plugin/manifest.go` 与 `process.go`：支持解析并校验可选 `license` 声明（`DisallowUnknownFields` 严格模式，`purchaseUrl`/`consoleUrl` 非空时校验 `http://`/`https://`），将 `BaseVersion` 更新为 `1.3.0`。
   - `internal/plugin/manifest_test.go`、`contract_test.go`、`cmd/base/main_test.go`：覆盖 `license` 字段合法性校验与 `minBaseVersion: "1.3.0"` 门禁。
3. **在线清单元数据与宿主绑定 (`internal/updater/`, `cmd/gui-wails/`)**
   - `internal/updater/manifest.go` 与 `cmd/gui-wails/updater_actions.go`：宽容读取 `PluginRelease` 可选 `licenseRequired` 与 `purchaseUrl` 并暴露至 `PluginUpdateView` 和 `InstallablePluginView`。
   - `cmd/gui-wails/app.go` 与 `plugin_actions.go`：将 `appVersion` 升级为 `1.3.0`，新增通用 Wails Go 绑定 `GetPluginLicenseStatus`、`ActivatePluginLicense`、`UnbindPluginLicense`（仅透传命令给声明 `license.required=true` 的运行中插件，绝不在底座内判定授权真伪），并将插件 `action.payload.license` 独立合并追踪并触发 `"plugin:license"` 运行时事件。
