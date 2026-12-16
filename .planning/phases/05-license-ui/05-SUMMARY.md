# Phase 5 Summary: 底座统一激活卡片 UI、在线列表付费标识与全量兼容验证

**Completed:** 2026-12-17
**Plans:** `05-01` (1/1 Complete)
**Requirements Covered:** `LIC-BASE-04`, `LIC-BASE-06`

---

## 核心变更

1. **Wails 前端绑定与统一激活卡片 (`cmd/gui-wails/frontend/`)**
   - `wailsjs/go/main/App.d.ts`、`App.js`、`models.ts`：同步 `GetPluginLicenseStatus`、`ActivatePluginLicense`、`UnbindPluginLicense` 及 `PluginLicenseStatus`、`LicenseConfig`、`licenseRequired`/`purchaseUrl` 模型定义。
   - `src/components/PluginLicenseCard.tsx` & `PluginLicenseCard.css`：仅对声明 `license.required === true` 的插件详情页顶部渲染统一激活状态卡片（状态徽章、脱敏卡密、激活时间与冷却提示、激活码输入提交、二次确认解绑、刷新状态及外部购买/控制台引导链接），监听 `"plugin:license"` 事件实时刷新；未声明 `license` 的既有开源插件页面保持零变化。
   - `src/components/OnlinePluginList.tsx`、`src/App.tsx`、`src/uiUtils.ts`：在在线插件安装/更新列表中对 `licenseRequired` 插件展示「需激活」标识与购买引导链接，保持一键安装与不断播热更新流程。
2. **全量兼容与自动化验证**
   - 新增 Vitest 测试 `src/components/PluginLicenseCard.test.tsx`（前端 3 个测试文件共 20 个用例全部 PASS，`tsc --noEmit` 与 `vite build` 退出码 0）。
   - `powershell -ExecutionPolicy Bypass -File .\scripts\test-all.ps1`、`go vet ./...`、`go test -race -count=1 ./internal/... ./cmd/base ./cmd/gui-wails` 全量通过。
