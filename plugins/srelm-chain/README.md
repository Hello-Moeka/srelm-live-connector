# 把你电脑锁起来 (`Srelm锁链整蛊`)

`把你电脑锁起来` 是 `SrelmB站玩法连接器` 的官方原生独立插件，将直播间的弹幕、礼物、上舰、醒目留言与互动事件转换为可编排的计数规则，并通过全屏覆盖、窗口跟随或 OBS 浏览器源实时呈现锁链计数与控场效果。

当前版本：`v1.1.19` · 稳定 ID (`name`)：`Srelm锁链整蛊`

> [!TIP]
> **新手主播零基础入门**：请先阅读 [把你电脑锁起来 · 新手图文手册](../../docs/manuals/02-把你电脑锁起来-新手图文手册.md)（重点记住 **`F12` 急停救命键**，含 **OBS Studio** 与 **哔哩哔哩直播姬【高级设置】填写 `1920×1080`** 实机图解）。

---

## 运行与兼容要求

| 项目 | 要求 / 基线 |
| --- | --- |
| 运行平台 | Windows 10 / 11 x64 |
| 契约基线 | `pluginApiVersion: 1` · `eventSchemaVersion: 1`（未声明 `minBaseVersion`，兼容同契约版本全部底座；搭配底座 `v1.2.10+` 展示 9 步新手引导） |
| 订阅事件 | `danmu`、`gift`、`guard`、`superchat`、`interact` |
| 权限声明 | `keyboardMouse`、`overlay`、`network` |
| 技术栈 | 独立 Go Module（`plugins/srelm-chain/go.mod`，Go `1.26.5` + `golang.org/x/sys`） |

---

## 安装与在线热更新

- **在线安装 / 热更新**：在底座「插件」页直接点击「在线安装」或「热更新」，可在不断开 B 站直播连接的前提下秒级切换版本并按原状态拉起。
- **离线导入 / 覆盖更新**：在底座「插件」页选择「导入 ZIP」或「更新 ZIP」，导入 `srelm-chain-prank-v1.1.19-plugin.zip`（与 `Setup` / `bundle` 预装同源）。更新自动保留启用状态与 `plugin-data/Srelm锁链整蛊/` 下的规则、配置和运行状态。

---

## 核心功能与宿主控制面

### 1. 三种锁定形态

| 形态 (`mode`) | 行为说明 |
| --- | --- |
| `fullscreen`（全屏覆盖） | 为每台显示器创建透明置顶覆盖层；锁定期间接管键鼠，仅减数键（默认 `Space`）与急停键（默认 `F12`）生效 |
| `window`（窗口跟随） | 仅当选定目标窗口（含其子窗口）处于前台时显示覆盖层并响应按键，其余时间普通键鼠直通 |
| `browser`（仅浏览器源） | 仅通过 `http://127.0.0.1:<端口>/overlay?token=<token>` 向 OBS 输出浏览器源（SSE + 轮询降级），不接管本地键鼠 |

### 2. 配置项（`configSchema`）与快捷操作（`actions`）

- **配置表单**：
  - `mode`：锁定形态（`fullscreen` / `window` / `browser`）
  - `unlockKey`：减数按键（支持 `x-keyCapture` 一键录制，默认 `Space`，不可与急停键相同）
  - `emergencyKey`：急停按键（支持 `x-keyCapture` 一键录制，默认 `F12`，按下立即隐藏覆盖层并释放键鼠、保留剩余次数）
  - `overlayPort`：本地浏览器源端口（默认 `17880`，支持 `1024-65535`，端口被占用时自动向上顺延并在状态快照中上报最新 `browserSourceUrl`，同步至配置页浏览器源复制卡片）
  - `targetTitle`：目标窗口标题（`window` 形态下显示，支持点击「扫描」下发 `scan-windows` 获取当前窗口列表）
- **快捷操作**：
  - **10 秒后继续本轮（`resume`）**：启动 10 秒倒计时（期间继续隐藏并放行输入），倒计时结束后恢复剩余次数与锁定；
  - **手动设置数量（`set-count`）**：输入 `0..2147483647` 非负整数立即更新剩余次数；
  - **结束本轮（`end`，需确认）**：清零次数、释放输入、重置近 10 分钟均速窗口并隐藏覆盖层。
- **零基础文案与图文引导升级（v1.1.19）**：全面重构用户端配置项与 9 步新手引导文案，补充 OBS Studio 与哔哩哔哩直播姬【高级设置】宽高（`1920×1080`）指引及零基础图文手册。
- **近 10 分钟平均速度与预计完成时间（v1.1.18）**：
  - 按 600 秒滚动窗口统计解锁键扣减速率（前 10 分钟按实际活跃时长计算，避免热身期失真），自然归零时保留窗口以便下一轮衔接，显式「结束本轮」时清零；
  - 实时展示于 **原生置顶覆盖层** 铭牌页脚、**OBS 浏览器源** 铭牌页脚及底座插件详情状态看板（`avgSpeed` 近10分均速 / `eta` 预计完成），窄屏自动切换紧凑文案防止溢出；
  - 随 `runtime-state.json` 持久化 `paceWindow`（向后兼容旧版状态文件），重启后自动恢复近 10 分钟速率与预计时间。
- **可视化事件规则与新手引导**：
  - 接入底座 `eventRules`（`rules.json`），支持盲盒名称/爆出礼物名双匹配、UID 过滤、**翻倍/乘倍（`multiply`）连乘计数**、**按事件分类导入导出（JSON 文件与剪贴板双通道，支持合并/覆盖至编辑区预览）**、单条无副作用测试与 `.bak` 失败自动回滚；
  - 内置 9 步聚光灯新手引导（`onboarding.json`）。

---

## 数据目录与持久化机制

运行时数据全部写入底座注入的 `SRELM_PLUGIN_DATA_DIR`（`plugin-data/Srelm锁链整蛊/`）：

| 文件 | 作用与健壮性保障 |
| --- | --- |
| `config.json` | 锁定形态、按键、目标窗口与浏览器源端口配置 |
| `rules.json` | 可视化事件规则文件（默认空规则；使用原子写入并配合底座 `.bak` 回滚） |
| `runtime-state.json` | 剩余次数、近 10 分钟速率窗口（`paceWindow`）与事件去重快照（原子双写保留 `.prev.bak`；防抖合并写盘、失败后 15s 自动重试，`main()` 挂载 `defer flushRuntimeState()` 及 `shutdown` 优先刷盘；主文件损坏时自动隔离为 `.corrupt-*.bak` 并优先从 `.prev.bak` 恢复且回写主路径） |

> **注意**：更新插件不会删除上述数据目录；**卸载插件会删除整个数据目录**，卸载前请先导出或备份规则。

---

## 管理员权限与 UIPI 隔离排障

当目标游戏或软件以**管理员权限**运行、而底座与锁链插件以**普通权限**运行时，受 Windows UIPI（用户界面特权隔离）限制，置顶覆盖层虽然可见且鼠标穿透，但底层键鼠钩子（`WH_KEYBOARD_LL` / `WH_MOUSE_LL`）不会收到该前台窗口的输入消息，表现就是「**看得到锁链，但减数键/急停键没反应，也不会锁住键鼠**」。

- 插件自 `v1.1.15` 起在状态字段中实时上报 **运行权限（`elevated`）** 与 **前台权限隔离（`uipiBlocked`）**，并在首次切入高权限前台窗口时输出一条告警日志（避免重复刷屏）。
- 遇到该情况时，只需点击底座顶栏或插件详情页横幅中的 **「开启游戏兼容（管理员重启）」** 并通过 UAC 授权；底座会自动保留登录态、配置与插件数据，并恢复重启前正在运行的插件。
- 若已以管理员身份运行仍无法锁住特定游戏，可能是游戏使用 RawInput / DirectInput 或内核反作弊组件绕过了用户态钩子。

---

## 本地开发、测试与构建

本插件为完全独立的 Go Module（不依赖底座 `internal/*`）：

```powershell
# 1. 运行单元测试与静态检查（在 plugins\srelm-chain 目录）
Set-Location plugins\srelm-chain
go test -race -count=1 ./...
go vet ./...

# 2. 在仓库根目录构建带 Windows 版本资源的插件 EXE
Set-Location ..\..
powershell -ExecutionPolicy Bypass -File .\plugins\srelm-chain\scripts\build.ps1
```

产物输出为 `plugins\srelm-chain\Srelm锁链整蛊.exe`，并已纳入仓库根 `.\scripts\test-all.ps1`、`.\scripts\build-all.ps1`、`.\scripts\package-release.ps1` 与安装程序构建。

---

## 许可证与相关文档

- 许可证：遵循仓库根目录 [`LICENSE`](../../LICENSE)（`AGPL-3.0-only`）。
- 协议与规范：[stdio JSON Lines 协议](../../contracts/protocol.md) · [插件开发规范](../../docs/PLUGIN-DEVELOPMENT-SPEC.md) · [可视化事件规则手册](../../docs/EVENT-RULES.md)
