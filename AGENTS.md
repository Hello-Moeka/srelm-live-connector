# 工作区行为守则（Srelm 直播底座）

## 版本更新与发布确认（强制执行）

本工作区承载**公开开源底座与官方开源免费插件**。每当完成功能开发、Bug 修复或版本迭代，同步更新版本号与文档并通过 `.\scripts\test-all.ps1` 全量测试后，**必须先停止并主动向用户询问以下两项**（在获得用户明确答复前，严禁擅自执行 `git push` 或远端更新部署）：

1. **是否提交并推送到公开 GitHub 仓库**：
   - 目标仓库：`Hello-Moeka/srelm-live-connector`（含代码提交、Tag 或 GitHub Release 产物）。
2. **是否打包并发布到自建上海阿里云在线更新服务器**：
   - 更新服务地址：`https://update.srelm.cn`（契约见 `e:\OpenCode\上海Aliyun在线更新服务\docs\PROTOCOL.md`）。
   - 全量构建与发布命令：`.\scripts\build-all.ps1 -Version <新版本> -Package` 后运行 `.\scripts\publish-release.ps1 -Version <新版本>`；
   - 单插件增量热更新发布：`.\scripts\publish-release.ps1 -Version <底座版本> -OnlyPlugin <插件名>`；
   - 仅发布底座：`.\scripts\publish-release.ps1 -Version <新版本> -OnlyBase`。
   - **官网自动同步**：发布至 `https://update.srelm.cn` 后，底座客户端在线更新与官方门户 `https://app.srelm.cn` 会自动读取签名清单（`catalog.json` / `manifest.json`）同步展示最新底座与插件状态，**无需修改或重新部署官网**。

> **跨仓分工提示**：商业闭源插件（如 `srelm-copybook`、`srelm-monopoly`）归属私有商业化平台工作区 `e:\OpenCode\Srelm商业化平台`，遵循「测试与混淆打包 → 询问是否自动注册 `CEK`（或手动登记）→ 询问是否推送私有 GitHub 与发布阿里云」流程。

---

## Git Commit 提交信息规范（强制执行）

本工作区所有 `git commit` 提交信息必须使用**全中文**，**禁止**使用英文 `feat(...)` / `fix(...)` / `chore:` 等前缀，统一采用以下格式（使用中文全角冒号 `：`）：

- **插件变更**：`插件名：更新内容`
- **底座/公共变更**：`主程序：更新内容`

示例：
- `我爱捡叶子：新增界面自由拖拽定位与字体大小调节`
- `我爱捡叶子：修复指针被界面遮挡的问题`
- `把你电脑锁起来：优化事件规则导入导出校验`
- `数字炸弹：修复联机房间重连状态同步`
- `主程序：优化插件配置自动保存与更新校验`

---

## 当前版本基线与契约总览

| 组件 | 标识 / 目录 | 当前版本 | 核心协议与运行环境 |
| --- | --- | --- | --- |
| 桌面底座 | `SrelmB站玩法连接器`（`cmd/gui-wails/`） | `1.4.4` | Windows 10/11 x64，Go `1.26.5`，Wails `v2.10.1` + WebView2 |
| CLI 底座 | `cmd/base/` | `1.4.4` | 本地协议演练（`-sim`）与离线导入（`import`） |
| 传输与契约 | `contracts/` | `protocol=1` / `pluginApiVersion=1` / `eventSchemaVersion=1` | `eventRules.schemaVersion=1`，`onboarding.version=1` |
| 官方插件 1 | `把你电脑锁起来`（`plugins/srelm-chain/`） | `1.1.18` | 独立 `go.mod`，键鼠钩子 + 原生覆盖层 + OBS 浏览器源 + 近10分均速与预计完成时间 |
| 官方插件 2 | `我爱捡叶子`（`plugins/srelm-leaf/`） | `1.0.15` | Go 后端 + Vue/PixiJS 前端 + 可拖拽缩放 HUD（含近10分均速与预计完成时间） + 顶部浏览器操控页 + 全量重置同步 + SSE 补发 + 合批渲染 + 端口顺延持久化 |
| 官方插件 3 | `数字炸弹`（`plugins/srelm-bomb/`） | `1.0.4` | 纯 Go 后端 + React 纯网页控制台/OBS 源（桌游毛玻璃/悬浮极简双 UI 切换 + 紧凑小卡片）+ 7 消除模式 + 6 主题自定义 + 云端联机大厅 `bomb.app.srelm.cn`（宝塔 Go 项目 `srelm_bomb`） |

---

## 代码目录与所有权边界

```text
cmd/gui-wails/          Wails 桌面应用与 React 前端（底座唯一 GUI，旧 cmd/gui 已移除）
cmd/base/               CLI 调试与离线导入工具（-sim / import）
internal/               底座核心模块（appdirs/config/eventrules/events/fsutil/ipc/live/plugin/sim/updater）
contracts/              Layer 1 机器可读契约（protocol.md 与 *.schema.json，最高优先级）
docs/                   Layer 2~3 底座架构、事件映射、规则、插件开发与 Agent 手册
plugins/                Layer 4 各官方独立插件（含独立 go.mod/构建脚本/README.md）及联调示例 _echo-go
scripts/                test-all.ps1、build-app.ps1、build-plugin.ps1、build-all.ps1、package-release.ps1、build-installer.ps1、publish-release.ps1
```

**架构红线（严禁违反）**：
1. **彻底解耦**：插件是独立原生子进程，严禁反向依赖 `lockchain-base/internal/*`；底座 Go 代码、前端组件及构建打包脚本严禁硬编码具体插件 `name` 或掺杂插件专属业务。
2. **契约优先与单向兼容**：`contracts/` 定义最高优先级接口契约。若修改协议或清单字段，必须同步更新 Schema、文档与契约测试。
3. **打包必选文件不可删除/改名**：`scripts/package-release.ps1` 硬性校验存在 [README.md](./README.md)、[docs/BASE-ARCHITECTURE.md](./docs/BASE-ARCHITECTURE.md)、[LICENSE](./LICENSE)、[OFL.txt](./OFL.txt) 与 [assets/readme/hero.svg](./assets/readme/hero.svg)，严禁移动、重命名或删除。

---

## 按任务类型直达必读文档

| 任务类型 | 必读文档（按顺序） |
| --- | --- |
| 从零开发或改造插件（AI Agent 首选） | [AI Agent 插件执行手册](./docs/PLUGIN-AGENT-PLAYBOOK.md) → [插件开发规范](./docs/PLUGIN-DEVELOPMENT-SPEC.md) → [contracts/protocol.md](./contracts/protocol.md) |
| 从零开发或改造插件（人类开发者） | [插件开发总览](./docs/PLUGINS.md) → [插件开发指南](./docs/PLUGIN-DEVELOPMENT-GUIDE.md) → [插件验收清单](./docs/PLUGIN-ACCEPTANCE-CHECKLIST.md) |
| 修改底座能力、连接、进程托管或更新器 | [底座架构与独立更新规范](./docs/BASE-ARCHITECTURE.md) → [B 站事件映射与数据契约](./docs/EVENT-MAPPING.md) |
| 接入或调试可视化事件规则编辑器 | [可视化事件规则手册](./docs/EVENT-RULES.md) |
| 底座与插件测试（静态 + 网页/桌面实机） | [底座与插件测试规范](./docs/TESTING-SOP.md) |
| 参考最小示例或官方插件实现 | [minimal-plugin](./docs/examples/minimal-plugin/README.md)、[把你电脑锁起来](./plugins/srelm-chain/README.md)、[我爱捡叶子](./plugins/srelm-leaf/README.md) |

---

## AI Agent 工程铁律

1. **单向向后兼容 + Tolerant Reader（消费端铁律）**：
   - 新版底座对 `protocol=1` / `eventSchemaVersion=1` 仅做 Additive-Only 演进，100% 兼容旧版插件。
   - 插件解析来自底座的 `ipc` 消息、`event`、`user`、`data`、`command` 时，**禁止启用拒绝未知字段的严格反序列化**（如 Go `DisallowUnknownFields()`、Pydantic `extra="forbid"`），**禁止直接复用底座出站的 `events.Validate`**；必须忽略未知可选字段并继续执行业务。
   - 插件必须包含“未来底座未知字段夹具”自动化测试（顶层、`user`、`data` 均带未知键时业务零丢弃）。
2. **清单与目录严格校验**：`plugin.json` 与 `onboarding.json` 由底座以 `DisallowUnknownFields()` 严格校验；`name` 必须等于目录名且避开保留名/符号链接/NTFS 联接点；`entry.command[0]` 必须是插件目录内存在的常规相对路径，不通过 `PATH` 查找。
3. **进程协议纪律**：`stdout` 只能写 UTF-8 单行 JSON（单行 `<= 1 MiB`）且每次写入后 `Flush()`；禁止向 `stdout` 输出普通日志或横幅；启动后 `5s` 内必须发 `ready`；`ping` 必须在快速通道原样回复相同 `id` 的 `pong`（超过 `30s` 无响应判失联）；`shutdown` 宽限 `2s` 后强制回收整棵 Windows Job Object 进程树。
4. **Windows 静默启动与路径隔离**：底座桌面端通过 `CREATE_NO_WINDOW` / `HideWindow` 启动插件消除黑框；正式运行时桌面端与 `cmd/base` 均创建并注入 `SRELM_PLUGIN_DATA_DIR`，但插件仍应在单独直接运行（环境变量为空）时提供安全的本地回退路径。
5. **持久化与端口顺延**：插件写入配置/状态必须使用“写临时文件 + `Sync` + 原子重命名”；读取损坏 JSON 时先备份 `.corrupt-*.bak` 并上报结构化日志后再回退默认值；本地 HTTP/OBS 插件若配置端口冲突并自动顺延，必须将实际端口原子回写 `SRELM_PLUGIN_DATA_DIR/config.json` 并通过状态上报 `browserSourceUrl`。
6. **生产更新安全边界**：`!dev` 生产构建会忽略 `SRELM_UPDATE_BASE_URL`、`SRELM_UPDATE_KEY_ID`、`SRELM_UPDATE_PUBKEY_B64` 环境变量，仅信任内置 `https://update.srelm.cn` 与内置 Ed25519 公钥（调试覆盖需 `-tags dev`）。
7. **禁止虚假数据与幻觉**：底座明确不向插件提供 Cookie/Token、原始 WS 包、粉丝勋章/房管标识、礼物 ID、房间人气推送或代发弹幕等 B 站写 API。开发插件时严禁假设或依赖这些字段。

---

## 常用测试、联调与构建命令（PowerShell 5.1）

```powershell
# 1. 全量验证（底座 Go + 前端 + 全部官方插件 + minimal-plugin）
powershell -ExecutionPolicy Bypass -File .\scripts\test-all.ps1

# 2. 底座关键包竞态测试与静态检查
go vet ./...
go test -race -count=1 ./internal/... ./cmd/base ./cmd/gui-wails

# 3. 使用 CLI 底座进行插件模拟事件联调（会创建并注入 SRELM_PLUGIN_DATA_DIR）
go run .\cmd\base -dir <临时测试根目录> -sim

# 4. 全量构建并打包发布产物与安装程序（当前底座版本 1.4.4）
powershell -ExecutionPolicy Bypass -File .\scripts\build-all.ps1 -Version 1.4.4 -Package
```
