<p align="center">
  <img src="./assets/readme/hero.svg" width="100%" alt="Srelm B站玩法连接器：把直播事件变成可配置、可扩展的插件能力">
</p>

<p align="center">
  <a href="https://github.com/Hello-Moeka/srelm-live-connector/releases/latest"><img alt="Release v1.2.13" src="https://img.shields.io/badge/release-v1.2.13-2ec4b6?style=flat-square"></a>
  <a href="LICENSE"><img alt="License: AGPL-3.0-only" src="https://img.shields.io/badge/license-AGPL--3.0--only-2ec4b6?style=flat-square"></a>
  <img alt="Go 1.26.5" src="https://img.shields.io/badge/Go-1.26.5-00ADD8?style=flat-square&logo=go&logoColor=white">
  <img alt="Windows 10 and 11" src="https://img.shields.io/badge/Windows-10%20%7C%2011-0078D4?style=flat-square&logo=windows11&logoColor=white">
  <img alt="Plugin API 1" src="https://img.shields.io/badge/plugin%20API-1-9a6bff?style=flat-square">
</p>

<p align="center">
  为 B 站直播互动的 Windows 桌面连接底座。<br>
  接收弹幕、礼物、上舰、醒目留言与互动事件，交给独立插件执行可编排玩法。
</p>

<p align="center">
  <strong><a href="https://github.com/Hello-Moeka/srelm-live-connector/releases/latest">下载最新版本</a></strong>
  ·
  <a href="#快速开始">快速开始</a>
  ·
  <a href="./contracts/protocol.md">插件协议</a>
  ·
  <a href="./docs/EVENT-RULES.md">事件规则</a>
</p>

## 看得见的工作流

<p align="center">
  <img src="./assets/readme/app-main.png" width="100%" alt="SrelmB站玩法连接器直播连接页，包含扫码登录、直播间配置和插件运行状态">
</p>

底座只处理直播接入、事件标准化、插件生命周期和本地运行数据。插件拥有自己的配置页、规则页和业务状态；每个插件使用独立进程、写入队列和异步事件分发队列，慢插件不会阻塞其他插件接收事件。

<details>
<summary><strong>查看插件管理页面</strong></summary>
<br>
<p align="center">
  <img src="./assets/readme/app-plugins.png" width="100%" alt="SrelmB站玩法连接器插件管理页，显示插件版本、状态、订阅事件和启动入口">
</p>
</details>

## 发布包与安装程序

首次使用推荐 `Setup` 安装程序或 `bundle` 便携合集。已有底座、只需升级单个插件时使用对应 `plugin` 包；只需要连接器核心、自行开发插件时使用 `base`。

| 发布产物 | 适合场景 | 内容 |
| --- | --- | --- |
| `Setup` | 桌面一键安装与覆盖升级 | 安装向导，可选预装 `Srelm锁链整蛊 v1.1.10`、`直播间大富翁 v1.0.3`、`捡叶子模拟器 v1.0.2` |
| `bundle` | 绿色便携、开箱即用 | 底座 `v1.2.13` + 上述三个官方插件全部预装启用 |
| `base` | 只使用底座或自研插件 | 底座 `v1.2.13`，不含官方插件 |
| `plugin` | 已有底座，单独安装或更新 | 分别对应三个官方插件的独立 ZIP 包 |

压缩包解压后请保留完整目录。程序是便携模式，配置、登录会话和插件数据都会保存在主程序所在目录。运行日志当前只保存在本次进程内，退出程序后不会保留。

## 它解决什么

| 能力 | 实现 |
| --- | --- |
| 直播接入 | B 站客户端扫码登录、直播间解析、WSS 事件连接、静默检测与自动重连 |
| 事件分发 | 弹幕、礼物、上舰、醒目留言和互动事件统一为 `schemaVersion=1` |
| 插件宿主 | 扫描、导入、启用、启动、停止、更新、卸载和独立插件页 |
| 可编排规则 | UID 过滤、条件匹配、顺序执行、草稿、应用和单项模拟 |
| 运行保障 | 独立写入队列、容量与延迟统计、心跳、失联隔离、Windows Job Object 进程树回收 |
| 桌面体验 | 按程序目录隔离的单实例、系统托盘、关闭确认、浅色工作台和高密度状态信息 |

## 事件如何流动

<p align="center">
  <img src="./assets/readme/event-pipeline.svg" width="100%" alt="事件从B站直播经过底座归一化、独立队列和插件规则，最终输出到全屏、窗口或OBS浏览器源">
</p>

1. 底座登录 B 站并接收直播事件。
2. 原始数据被转换为稳定、精简的事件信封，登录 Cookie 与认证 token 不进入插件事件。
3. 每个插件使用自己的异步有界写入队列和事件分发队列；单个慢插件不会阻塞其他插件接收事件。
4. 插件根据事件规则更新状态，并输出全屏覆盖、窗口跟随或 OBS 浏览器源。

## 快速开始

### 1. 运行环境

- Windows 10 或 Windows 11 x64
- Microsoft Edge WebView2 Runtime
- 解压目录需要当前用户可写

### 2. 启动

```text
解压发布 ZIP
运行 SrelmB站玩法连接器.exe
使用手机 B 站客户端扫码登录
输入直播间号并连接
```

使用 `bundle` 时，插件已经预装并启用。进入“插件”页启动 `Srelm锁链整蛊`，再点击“进入插件”调整锁定形态、按键、窗口目标和事件规则。

使用 `base` 时，在“插件 → 导入 ZIP”选择 `srelm-chain-prank-v1.1.10-plugin.zip`。新导入插件默认停用，需要手动启用和启动。

已有底座更新插件时，先在插件列表中选中已安装的 `Srelm锁链整蛊`，再点击“更新 ZIP”。更新包必须使用相同 `name`，且版本必须是更高的 `x.y.z`；同版本和降级会被拒绝。更新会停止插件，保留现有启用状态和 `plugin-data/<name>` 数据，完成后需要手动重新启动。

> 没有连接真实直播间时，可以使用“模拟触发”发送模拟事件；模拟事件不会访问 B 站。

## 官方插件

本工作区统一维护三个基于 `Plugin API 1` / `Event Schema 1` 的官方插件：

| 插件 | 版本 | 说明 | 文档 |
| --- | --- | --- | --- |
| `Srelm锁链整蛊` | `v1.1.10` | 直播事件换算为锁链计数，支持全屏覆盖、窗口跟随与 OBS 浏览器源 | [插件 README](./plugins/srelm-chain/README.md) |
| `直播间大富翁` (`srelm-monopoly`) | `v1.0.3` | 双窗口大富翁棋盘互动玩法，支持 5 套造型、自定义配色、头像代理与 OBS 透明源 | [插件 README](./plugins/srelm-monopoly/README.md) |
| `捡叶子模拟器` (`srelm-leaf`) | `v1.0.2` | 直播事件驱动的捡叶子互动游戏，包含 25 节点技能树、特殊叶连锁与调试面板 | [插件 README](./plugins/srelm-leaf/README.md) |

### Srelm锁链整蛊要点

- 全屏覆盖：每台显示器独立显示，锁定期间接管键鼠。
- 窗口跟随：目标窗口及其子窗口位于前台时启用，其他时间普通键鼠直通。
- 仅浏览器源：供 OBS 采集，不全局占用键鼠。
- 减数键和急停键通过实际按键录制，不要求手工输入键名。
- 发布版默认不带触发规则；规则由主播或维护者显式创建、校验并应用。

## 文档导航（四层体系）

- **契约层（最高优先级）**：
  - [stdio JSON Lines 进程协议](./contracts/protocol.md)
  - [插件清单 Schema](./contracts/plugin.schema.json) · [新手引导 Schema](./contracts/onboarding.schema.json) · [事件信封 Schema](./contracts/event.schema.json)
- **底座层**：
  - [底座架构与独立更新规范](./docs/BASE-ARCHITECTURE.md) · [B 站事件映射](./docs/EVENT-MAPPING.md) · [可视化事件规则](./docs/EVENT-RULES.md)
- **插件开发层**：
  - [插件开发总览](./docs/PLUGINS.md) · [插件开发规范](./docs/PLUGIN-DEVELOPMENT-SPEC.md) · [插件开发指南](./docs/PLUGIN-DEVELOPMENT-GUIDE.md) · [插件验收清单](./docs/PLUGIN-ACCEPTANCE-CHECKLIST.md) · [最小可运行示例](./docs/examples/minimal-plugin/README.md)
- **独立插件文档**：
  - [Srelm锁链整蛊](./plugins/srelm-chain/README.md) · [直播间大富翁](./plugins/srelm-monopoly/README.md) · [捡叶子模拟器](./plugins/srelm-leaf/README.md)

插件目录至少包含 `plugin.json` 和入口程序。当前契约要求显式声明 `pluginApiVersion: 1` 与 `eventSchemaVersion: 1`（可选 `minBaseVersion` 声明最低底座版本）。兼容性不一致、声明缺失或包含未知顶层字段的插件不会加载。

## 本地构建与测试

工作区级一键测试与全量构建：

```powershell
# 运行底座与全部官方插件的 Go / 前端检查与测试
powershell -ExecutionPolicy Bypass -File scripts/test-all.ps1

# 一键构建底座、三个官方插件并打包全套发布包与安装程序
powershell -ExecutionPolicy Bypass -File scripts/build-all.ps1 -Version 1.2.13 -Package
```

也可按组件分别执行：

```powershell
go test -count=1 ./...
go vet ./...

Set-Location cmd/gui-wails/frontend
npm ci
npm run build
Set-Location ../../..

powershell -ExecutionPolicy Bypass -File scripts/build-app.ps1 -Version 1.2.13
powershell -ExecutionPolicy Bypass -File plugins/srelm-chain/scripts/build.ps1
powershell -ExecutionPolicy Bypass -File plugins/srelm-monopoly/scripts/build-plugin.ps1
powershell -ExecutionPolicy Bypass -File plugins/srelm-leaf/scripts/build.ps1
powershell -ExecutionPolicy Bypass -File scripts/package-release.ps1 -Version 1.2.13
```

`package-release.ps1` 会校验版本、ZIP 根目录、必要文件与敏感运行数据，并生成以下发布产物：

```text
dist/srelm-live-connector-v1.2.13-base.zip
dist/srelm-live-connector-v1.2.13-bundle.zip
dist/srelm-chain-prank-v1.1.10-plugin.zip
dist/srelm-monopoly-v1.0.3-plugin.zip
dist/srelm-leaf-simulator-v1.0.2-plugin.zip
dist/SrelmB站玩法连接器-Setup-v1.2.13.exe
dist/SHA256SUMS.txt
```

## 安全与隐私边界

- `session.dat` 使用 Windows 当前用户 DPAPI 加密并保存在程序目录。
- Cookie、登录会话和认证 token 不会通过插件事件或环境变量下发。
- 插件仍是与底座相同的 Windows 用户下运行的原生进程，并非文件系统安全沙箱。
- 恶意插件理论上仍可能尝试读取当前用户可访问的本地数据，因此只应安装来源可信的插件。
- 浏览器源地址包含随机访问 token，不要公开转发带 token 的完整 URL。

安全边界与残余风险详见[插件开发规范的安全要求](./docs/PLUGIN-DEVELOPMENT-SPEC.md#9-安全要求)和[进程协议的数据目录说明](./contracts/protocol.md#运行环境与数据目录)。

## 当前验收范围

本地已执行 Go 单元/集成测试、`go vet`、关键包竞态测试、前端构建、Wails 生产构建和发布包校验。

真实账号扫码、B 站线上事件长连接、双屏键鼠覆盖、OBS 浏览器源与长时间运行仍需在实际直播环境验收。发布包不包含个人直播间号、登录会话、运行日志或插件规则。

## 目录

```text
cmd/base/                 CLI 入口
cmd/gui/                  原生 GUI 实验入口
cmd/gui-wails/            Wails 桌面应用与 React 前端
internal/                 配置、直播、插件宿主和事件规则
plugins/srelm-chain/      官方插件：Srelm锁链整蛊
plugins/srelm-monopoly/   官方插件：直播间大富翁
plugins/srelm-leaf/       官方插件：捡叶子模拟器
contracts/                插件协议、清单和事件 Schema
docs/                     事件映射、规则与插件开发文档
assets/readme/            README 视觉与真实界面截图
scripts/                  测试、构建、打包与安装程序脚本（含 test-all / build-all）
```

## 许可证

本项目采用 [`AGPL-3.0-only`](./LICENSE)。第三方依赖和字体继续遵循各自许可证；前端内置字体许可见 [`OFL.txt`](./OFL.txt)。
