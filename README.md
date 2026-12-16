<p align="center">
  <img src="./assets/readme/hero.svg" width="100%" alt="Srelm B站玩法连接器：把直播事件变成可配置、可扩展的插件能力">
</p>

<p align="center">
  <a href="https://github.com/Hello-Moeka/srelm-live-connector/releases/latest"><img alt="Release v1.2.14" src="https://img.shields.io/badge/release-v1.2.14-2ec4b6?style=flat-square"></a>
  <a href="LICENSE"><img alt="License: AGPL-3.0-only" src="https://img.shields.io/badge/license-AGPL--3.0--only-2ec4b6?style=flat-square"></a>
  <img alt="Go 1.26.5" src="https://img.shields.io/badge/Go-1.26.5-00ADD8?style=flat-square&logo=go&logoColor=white">
  <img alt="Windows 10 and 11" src="https://img.shields.io/badge/Windows-10%20%7C%2011-0078D4?style=flat-square&logo=windows11&logoColor=white">
  <img alt="Plugin API 1" src="https://img.shields.io/badge/plugin%20API-1-9a6bff?style=flat-square">
</p>

<p align="center">
  面向 B 站直播互动的 Windows 桌面连接底座（<code>SrelmB站玩法连接器</code>）。<br>
  接收弹幕、礼物、上舰、醒目留言与互动事件并归一化，交给独立插件执行可编排玩法。
</p>

<p align="center">
  <strong><a href="https://github.com/Hello-Moeka/srelm-live-connector/releases/latest">下载最新版本</a></strong>
  ·
  <a href="#快速开始">快速开始</a>
  ·
  <a href="./contracts/protocol.md">插件协议</a>
  ·
  <a href="./docs/PLUGINS.md">插件开发文档</a>
  ·
  <a href="./docs/PLUGIN-AGENT-PLAYBOOK.md">AI Agent 手册</a>
</p>

## 看得见的工作流

<p align="center">
  <img src="./assets/readme/app-main.png" width="100%" alt="SrelmB站玩法连接器直播连接页，包含扫码登录、直播间配置和插件运行状态">
</p>

底座只处理 B 站直播接入、事件标准化、插件进程托管、通用管理界面渲染和在线更新调度。每个插件都是独立原生子进程，拥有自己的异步写入队列、配置表单、事件规则页和业务状态；单个慢插件或异常插件会被隔离，不会阻塞其他插件接收事件。

<details>
<summary><strong>查看插件管理页面</strong></summary>
<br>
<p align="center">
  <img src="./assets/readme/app-plugins.png" width="100%" alt="SrelmB站玩法连接器插件管理页，显示插件版本、状态、订阅事件和启动入口">
</p>
</details>

## 发布包与安装程序

首次使用推荐 `Setup` 安装程序或 `bundle` 便携合集；已有底座只需升级单个插件时使用对应 `plugin` 包；仅需连接器核心或自行开发插件时使用 `base`。

| 发布产物 | 适合场景 | 内容 |
| --- | --- | --- |
| `Setup` | 桌面一键安装与覆盖升级 | 安装向导，可选预装 `Srelm锁链整蛊 v1.1.11`、`直播间大富翁 v1.0.5`、`捡叶子模拟器 v1.0.4` |
| `bundle` | 绿色便携、开箱即用 | 底座 `v1.2.14` + 上述三个官方插件全部预装启用 |
| `base` | 只使用底座或自研插件 | 底座 `v1.2.14`，不含官方插件 |
| `plugin` | 已有底座，单独安装或更新 | 分别对应三个官方插件的独立 ZIP 包 |

压缩包解压后请保留完整目录。程序为便携模式，配置、登录会话和插件数据都会保存在主程序所在目录（`plugin-data/<插件名>/`）。运行日志当前仅保留在本次进程内存中，退出程序后不落盘。

## 底座核心能力

| 能力领域 | 实际实现 |
| --- | --- |
| 直播接入 | B 站客户端扫码登录（DPAPI 加密 `session.dat`）、WBI 签名解析、多节点 WSS 连接、有界解压与断线重连监管 |
| 事件归一化 | 将 JSON 与 V2 Protobuf 原始包统一为 `schemaVersion=1` 六类事件，丢弃重复汇总包并自动提取/按需补全 `user.face` 头像 |
| 插件宿主 | 清单扫描、`minBaseVersion` 门禁、ZIP/文件夹导入更新卸载、独立详情页、表单配置、快捷操作与可视化事件规则 |
| 进程保障 | 128 条独立有界队列、5s 写入超时、10s/30s 心跳失联隔离、`CREATE_NO_WINDOW` 静默无黑框、Windows Job Object 进程树回收 |
| 在线更新 | 基于 Ed25519 签名验证与 SHA-256 校验，支持底座原地热重启（`.exe.old` + `--wait-pid`）与插件不断播秒级热更新 |
| 桌面体验 | 按程序目录隔离的单实例、系统托盘与关闭确认、8 步底座引导与 `onboarding.json` 插件聚光灯引导、内置模拟触发器 |

## 事件如何流动

<p align="center">
  <img src="./assets/readme/event-pipeline.svg" width="100%" alt="事件从B站直播经过底座归一化、独立队列和插件规则，最终输出到全屏、窗口或OBS浏览器源">
</p>

1. 底座登录 B 站并接入直播间 WSS 流，拦截重解析点/恶意帧并去重。
2. 原始数据被归一化为精简事件信封；Cookie、认证 Token 与完整原始 WS 包绝不进入插件。
3. 每个插件使用独立的异步有界写入队列与事件分发队列；单个慢插件不会拖慢其他插件。
4. 插件根据事件规则更新状态，并输出全屏覆盖、窗口跟随或 OBS 浏览器源。

## 快速开始

### 1. 运行环境

- Windows 10 或 Windows 11 x64
- Microsoft Edge WebView2 Runtime
- 解压或安装目录对当前用户可写

### 2. 启动流程

```text
解压发布 ZIP（或运行 Setup 安装）
启动 SrelmB站玩法连接器.exe
使用手机 B 站客户端扫码登录
输入直播间号并点击连接
```

- 使用 `bundle` 时，三个官方插件已预装并启用，可直接启动并点击“进入插件”调整配置与规则。
- 使用 `base` 时，可在“插件 → 在线安装”（官方插件）或“插件 → 导入 ZIP”导入插件包；本地导入的插件默认停用，需先启用再启动。
- 离线覆盖更新插件时，选中目标插件并点击“更新 ZIP”，包内 `name` 必须一致且版本须为更高的 `x.y.z`；更新会保持原有启用状态与 `plugin-data/<name>` 数据，完成后手动重启即可。
- 没有连接真实直播间时，可在“模拟触发”页面构造 5 类模拟业务事件联调，不会访问 B 站。

## 官方插件

本工作区统一维护三个基于 `Plugin API 1` / `Event Schema 1` 的独立插件（均拥有独立 `go.mod` 与构建脚本）：

| 插件 | `name`（稳定 ID） | 版本 | 说明 | 文档 |
| --- | --- | --- | --- | --- |
| `Srelm锁链整蛊` | `Srelm锁链整蛊` | `v1.1.11` | 直播事件换算为锁链计数，支持全屏覆盖、窗口跟随与 OBS 浏览器源 | [插件 README](./plugins/srelm-chain/README.md) |
| `直播间大富翁` | `srelm-monopoly` | `v1.0.5` | 双窗口大富翁棋盘互动玩法，支持 5 套造型、自定义配色、头像代理与 OBS 透明源 | [插件 README](./plugins/srelm-monopoly/README.md) |
| `捡叶子模拟器` | `捡叶子模拟器` | `v1.0.4` | 直播事件驱动的捡叶子互动游戏，包含 25 节点技能树、特殊叶连锁、SSE 补发与调试面板 | [插件 README](./plugins/srelm-leaf/README.md) |

## 文档导航（四层体系 + AI Agent 入口）

- **AI Agent 入口**：
  - [工作区行为守则与开发红线（AGENTS.md）](./AGENTS.md)
  - [AI Agent 插件开发执行手册](./docs/PLUGIN-AGENT-PLAYBOOK.md)
- **Layer 1 · 契约层（最高优先级）**：
  - [stdio JSON Lines 进程协议](./contracts/protocol.md)
  - [插件清单 Schema](./contracts/plugin.schema.json) · [新手引导 Schema](./contracts/onboarding.schema.json) · [事件信封 Schema](./contracts/event.schema.json)
- **Layer 2 · 底座层**：
  - [底座架构、完整能力与更新运维规范](./docs/BASE-ARCHITECTURE.md)
  - [B 站事件映射与数据契约](./docs/EVENT-MAPPING.md)
  - [可视化事件规则手册](./docs/EVENT-RULES.md)
- **Layer 3 · 插件开发层**：
  - [插件开发总览](./docs/PLUGINS.md) · [插件开发规范](./docs/PLUGIN-DEVELOPMENT-SPEC.md) · [插件开发指南](./docs/PLUGIN-DEVELOPMENT-GUIDE.md) · [插件验收清单](./docs/PLUGIN-ACCEPTANCE-CHECKLIST.md) · [最小可运行示例](./docs/examples/minimal-plugin/README.md)
- **Layer 4 · 独立插件文档**：
  - [Srelm锁链整蛊](./plugins/srelm-chain/README.md) · [直播间大富翁](./plugins/srelm-monopoly/README.md) · [捡叶子模拟器](./plugins/srelm-leaf/README.md)

## 本地构建与测试

工作区级一键测试与全量打包（Windows PowerShell 5.1）：

```powershell
# 运行底座、前端与全部官方插件及最小示例的测试
powershell -ExecutionPolicy Bypass -File .\scripts\test-all.ps1

# 一键构建底座、三个官方插件并打包全套发布包与安装程序
powershell -ExecutionPolicy Bypass -File .\scripts\build-all.ps1 -Version 1.2.14 -Package
```

也可按组件单独执行：

```powershell
go test -count=1 ./...
go vet ./...

Set-Location cmd/gui-wails/frontend
npm ci
npm run build
Set-Location ../../..

powershell -ExecutionPolicy Bypass -File .\scripts\build-app.ps1 -Version 1.2.14
powershell -ExecutionPolicy Bypass -File .\plugins\srelm-chain\scripts\build.ps1
powershell -ExecutionPolicy Bypass -File .\plugins\srelm-monopoly\scripts\build-plugin.ps1
powershell -ExecutionPolicy Bypass -File .\plugins\srelm-leaf\scripts\build.ps1
powershell -ExecutionPolicy Bypass -File .\scripts\package-release.ps1 -Version 1.2.14
```

`package-release.ps1` 会校验版本号、ZIP 单根目录结构、必需文档与敏感运行数据隔离，并生成以下产物：

```text
dist/srelm-live-connector-v1.2.14-base.zip
dist/srelm-live-connector-v1.2.14-bundle.zip
dist/srelm-chain-prank-v1.1.11-plugin.zip
dist/srelm-monopoly-v1.0.5-plugin.zip
dist/srelm-leaf-simulator-v1.0.4-plugin.zip
dist/SrelmB站玩法连接器-Setup-v1.2.14.exe
dist/SHA256SUMS.txt
```

## 安全与隐私边界

- `session.dat` 使用 Windows 当前用户 DPAPI 加密保存在主程序目录。
- Cookie、登录会话和认证 Token 绝不会通过插件事件、配置或环境变量下发给插件。
- 插件仍运行在当前 Windows 用户身份下，并非操作系统内核级沙箱；底座只应安装来源可信的插件。
- 浏览器源地址可能包含随机访问 Token，请勿在直播画面、截图或公开日志中泄露完整 URL。
- 安全边界详情见[插件开发规范的安全要求](./docs/PLUGIN-DEVELOPMENT-SPEC.md#9-安全要求)与[进程协议说明](./contracts/protocol.md#运行环境与数据目录)。

## 许可证

本项目采用 [`AGPL-3.0-only`](./LICENSE)。第三方依赖和字体继续遵循各自许可证；前端内置字体许可见 [`OFL.txt`](./OFL.txt)。
