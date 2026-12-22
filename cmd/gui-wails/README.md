# SrelmB站玩法连接器桌面端（`cmd/gui-wails`）

`SrelmB站玩法连接器` 的桌面图形界面，基于 **Go `1.26.5` + Wails `v2.10.1` + React `18.2.0` + TypeScript `5.8.3` + Vite `6.4.6`** 构建。

主界面包含**直播连接、插件管理、开播前试玩（模拟触发）、问题排查（运行日志）**四个视图，并由插件详情页动态渲染任意插件的概览状态、快捷操作、配置表单（含 8 种 `x-*` 扩展）、声明式授权激活卡片（可选 `license` 声明）、可视化事件规则编辑器、可编辑文件与 `onboarding.json` 新手引导；内置基于 Ed25519 验签的在线更新与不断播热更新管理。

---

## 目录结构

| 路径 | 说明 |
| --- | --- |
| `app.go` | 应用生命周期、单实例隔离、插件目录扫描、托盘与关闭确认 |
| `live_auth.go` / `live_dispatch.go` | B 站扫码登录、DPAPI 会话恢复、WSS 监管与事件去重分发 |
| `plugin_actions.go` / `config_schema.go` | 插件启停、导入/更新/卸载、`configSchema` 校验、声明式 `license` 命令转发（全日志脱敏）、状态与日志汇聚 |
| `event_rules.go` | 可视化事件规则读写、未保存保护、`.bak` 回滚与单条测试代理 |
| `updater_actions.go` | 对接 `https://update.srelm.cn` 的底座热重启与插件热更新绑定 |
| `frontend/` | React + TypeScript + Vite 前端源码与 Vitest 单元测试 |
| `build/` | Wails 打包清单、应用图标与输出目录（`build/bin/SrelmB站玩法连接器.exe`） |

---

## 本地开发与前端检查

在 `cmd/gui-wails` 目录运行 Wails 热重载调试：

```powershell
wails dev
```

单独运行前端类型检查、单元测试与构建（在 `cmd/gui-wails/frontend` 目录）：

```powershell
npm ci
npx tsc --noEmit
npm test
npm run build
```

---

## 生产构建（Windows x64）

在仓库**根目录**执行以下脚本（当前底座版本为 `1.4.6`）：

```powershell
# 1. 先构建前端静态资源
Set-Location cmd\gui-wails\frontend
npm ci
npm run build
Set-Location ..\..\..

# 2. 生成 Windows 版本资源并编译 Wails 桌面程序
powershell -ExecutionPolicy Bypass -File .\scripts\build-app.ps1 -Version 1.4.6
```

脚本会先通过 `tools/winresgen` 生成临时 `.syso` 资源并注入 `-X main.appVersion` 与 `-X lockchain-base/internal/plugin.BaseVersion`，构建产物位于 `cmd/gui-wails/build/bin/SrelmB站玩法连接器.exe`（构建完成后自动清理临时 `.syso`）。

- **图标更新**：Windows 图标由 `cmd/gui-wails/build/appicon.png` 生成；需要重新生成 `cmd/gui-wails/build/windows/icon.ico` 时，先删除旧 `.ico` 文件再执行构建。
- **调试更新源**：生产构建（`!dev`）默认忽略 `SRELM_UPDATE_*` 环境变量并锁定 `https://update.srelm.cn` 与内置公钥；本地对接测试更新服务需显式使用 `-tags dev`。
