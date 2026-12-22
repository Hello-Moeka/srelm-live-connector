# Changelog

## v1.4.6 - 2026-12-23

面向零基础主播全面重构用户端文案与图文教程，并完成规则标题自动拼接与 UI 修复：

- **底座核心与桌面宿主 `v1.4.6`**：
  - 面向无电脑经验的普通用户全面重构主界面导航、按钮与引导文案（如「开播前试玩」「问题排查」「开启游戏兼容（管理员重启）」），新增 4 份实机截图零基础图文手册（完整涵盖 **OBS Studio** 与 **哔哩哔哩直播姬展开【高级设置】填写宽高** 图解）；
  - 通用事件规则编辑器（`礼物与弹幕规则`）取消手动输入规则标题，改为根据事件条件、用户过滤与结果动作**自动拼接**展示并写回 `rule.title`（兼容历史导出文件）；
  - 修复侧边栏左下角在开启「测试版」或「测试通道」徽章时，「检查更新」按钮被挤压成竖排错位的问题（拆分为独立版本行与徽章行）；
  - 同步校对公开仓 README、协议契约与插件开发手册中的版本号、技术栈与按钮名称。
- **官方开源插件同步正式发布**：
  - **把你电脑锁起来 `v1.1.19`**：重构零基础配置文案与 9 步引导、补充 OBS/直播姬【高级设置】宽高（`1920×1080`）指引与图文手册；含 `v1.1.18` 新增近 10 分钟均速与预计完成时间实时展示及持久化；
  - **我爱捡叶子 `v1.0.16`**：重构零基础文案与游戏内教程、补充双软件【高级设置】宽高指引与图文手册；含可拖拽缩放 HUD、顶部浏览器操控页、近 10 分钟均速与预计完成时间、一键重置所有数据、自定义指针置顶修复；
  - **数字炸弹 `v1.0.5`**：重构零基础文案与交互式向导、补充双软件【高级设置】小卡片宽高指引与图文手册；含桌游毛玻璃 / 悬浮极简双套可切换 UI、6 步新手向导、7 种消除模式、6 主题自定义与云端联机大厅 `bomb.app.srelm.cn`。

## v1.4.2 - 2026-12-20

全量代码审计与安全/并发/稳定性加固版本（闭环 8 项 High、16 项 Medium、14 项 Low 与 4 项 Info）：

- **底座核心与桌面宿主 `v1.4.2`**：
  - 修复更新器 `stallTimeoutReader.Read` 取消/超时后后台协程仍并发写切片的数据竞争，改为单 watchdog + `context.WithCancel`；禁止 `https -> http` 重定向降级；补充签名清单时间下界基线与损坏时间戳失败关闭校验；
  - 强化 Windows NTFS 重解析点/Junction 祖先链防护、`.plugin-import-*` 事务清理、插件导入包运行时脏文件拦截与 IPC 行边界 `\r\n` 容差及 UTF-8 安全 `stderr` 截断；
  - 修复损坏 `config.json` 在桌面端 UI 无法覆盖保存的自愈死锁（自动隔离备份 `.corrupt-*.bak`）；
  - `runPluginAction` 对齐协议契约同步等待 8s 响应，并将 `"error"` 返回前端而不污染 `states`；
  - 完善 `RestartAsAdmin` 与 `updateMgr.opMu` 互斥及 UAC 通过后的运行插件重采样；修复 `Supervisor.Stop()` 状态回写竞态、前端详情页切页竞态、`OnboardingTour` CSS 选择器转义与托盘线程 `WM_QUIT` 排空；
  - `InstallPluginOnline` 增加包内清单 `Name`/`Version` 强一致性复核；模拟器页面补齐 `face` 与 `blindGiftName` 输入项；`updater:resumed` 避免早于前端就绪发射丢 Toast；
  - 重构 `plugins/_echo-go` 为独立 `go.mod` 零底座依赖示例，并修复 `minimal-plugin` 并发写锁、快速通道 `pong` 与损坏配置隔离；
  - `srelm-setup.iss` 改为严格按 `{app}\` 可执行路径前缀检测/关闭进程（不误伤其他便携版实例）、清理 `.exe.old` 并移除仓库残留的危险 NSIS 模板；发布脚本源站地址脱敏改由 `$env:SRELM_DEPLOY_SERVER` 提供；
  - 补全 `srelm-leaf` 的 `VersionInfo` 注入校验，并排除 `docs/` 内临时编译产物进入发布包；
  - 二轮零信任复审闭环：底座自更新启动失败自动回滚并按原启用状态恢复运行中插件（`restorePluginsAfterFailedBaseUpdate`）；`EditableFile` 清单反序列化补齐 `DisallowUnknownFields()` 严格校验。
- **把你电脑锁起来 `v1.1.16`**：
  - 拆分急停专用单槽位信号通道 `hookEmergencyCh`，杜绝高频减数积压丢包导致覆盖层卡死；
  - Windows 端口顺延同时捕获 `WSAEADDRINUSE` 与 `WSAEACCES`（兼容 WSL2/Hyper-V 保留端口）；
  - 合法非重复事件立即记入去重窗口；放宽 `e.Source` 与 `rules.Load` 实现 Tolerant Reader 前向兼容；`runtime-state.json` 损坏改为重命名隔离；
  - `stdin` 读取快速直回 `pong` 与单业务 worker 分离；`waitNativeReady` 缩至 3s；OBS Cookie 按端口隔离并采用 HMAC-SHA256 派生值、`/assets/` 校验鉴权并支持纯 Cookie `EventSource`；修复 `reload-config` 缺失 `overlayToken` 未回写与高 DPI 辅助小字缩放。
- **我爱捡叶子 `v1.0.10`**：
  - 引入单写主控交互租约（`30s` TTL）与 `SaveDataV3.seenEventIds` 持久化去重水位，防止双端同开脑裂覆盖与重连重复计分；
  - Cookie 按端口隔离并仅存放 HMAC-SHA256 派生只读值，写接口拒收 Cookie，`/api/*` 拦截跨端口 `same-site` 与端口不符 `Origin`，并放行外部链接携带 `?token=` 的顶层导航；
  - SSE `id` 加入进程 `bootID` 前缀并按实际投递成功判定 `delivered`；`OnClientsChange` 串行有序上报并在 `Close` 后静默；
  - `config.json` 损坏重命名隔离自愈；收敛自定义掉落物图片校验白名单拒绝 `image/x-icon`；修复教程叶跳过导致 `onScreen` 下溢、异步贴图恢复抹脏标记与缩略图 `ObjectURL` 泄漏；独立运行补齐本地数据目录回退与高价值状态 500ms 防抖落盘。

## v1.4.1 - 2026-12-20

- **底座新增按需一键「以管理员身份重启」（解决 Windows UIPI 隔离）**：
  - `Snapshot.app.isElevated` 实时上报当前进程权限状态；仅当未提权且存在声明 `permissions.keyboardMouse: true` 的插件时（严格基于清单声明，零插件名硬编码），顶栏显示「以管理员重启」入口，插件详情页展示 UIPI 权限隔离提示横幅；已提权时顶栏显示「管理员模式」徽章。
  - `RestartAsAdmin` 先通过 `ShellExecute("runas", exe, "--wait-pid <pid>")` 请求系统 UAC 授权；若用户取消授权或启动失败，自动清理临时恢复清单，不中断当前直播连接与运行中插件；授权成功后复用 `updater.ResumeState`（新增 `reason: "elevation"`）平滑交接，新管理员实例等待旧 PID 退出（放宽至 `20s`）后自动恢复重启前运行中的插件。
- **把你电脑锁起来 `v1.1.15`**：
  - 新增运行权限（`elevated`）与前台窗口 UIPI 隔离（`uipiBlocked`）实时检测与状态字段上报（检测逻辑位于 `syncHooks()` 周期路径，不阻塞低级键鼠钩子回调）；
  - 启动时记录当前运行权限，锁定期间切入高权限前台窗口时按 PID 去重输出告警日志，引导用户点击底座「以管理员重启」。

## v1.4.0 - 2026-12-19

- **独立版本状态表（一次打包晋级）**：配合上海阿里云在线更新服务引入独立分区版本状态表 `state/srelm-releases.json`（分 `base` 与 `plugins` 两区），按 `(组件, 版本号)` 管理 `stable`、`beta`、`yanked` 三态并自动派生双通道 Ed25519 签名清单；测试通过后通过 `srelm-release set-status` / `scripts/set-release-status.ps1` 即可将同号包从 `beta` 晋级为 `stable`，无需改动插件或重新打包。
- **稳定 / 测试双更新通道（测试通道全静默）**：
  - 底座「在线更新设置」新增 `稳定版` / `测试版 (Beta)` 分段切换控件（`SetUpdateChannel`），`updater.json` 按通道独立保存 `ETag` 与 `lastGeneratedAt` 防回滚时间戳；
  - 生产构建（`!dev`）屏蔽 `SRELM_UPDATE_CHANNEL` 环境变量覆盖，确保仅用户手动切换可进入测试通道；
  - 测试通道保持完全静默，启动自动检查不弹常规更新提示（仅在界面展示并标注 `测试版` / `测试通道` 徽标，支持手动更新测试版与稳定版）。
- **撤回版本（`yanked`）强制回退**：当签名清单中的 `yankedVersions` 命中当前本地运行的底座或已安装插件时（无论位于 `stable` 或 `beta` 通道），触发不可忽略的强制回退弹窗，特许回退至上一可用稳定版；回退仅替换二进制程序文件，严格保留用户登录态（`session.dat`）、配置文件（`config.json`）与插件数据（`plugin-data/`）。

## v1.3.4 - 2026-12-19

- **插件管理页新增多选一键批量热更新（`PluginBatchUpdatePanel`）**：
  - 当检测到有在线更新的已安装插件时，在「插件」页顶部自动展示多选批量热更新工作台（默认自动勾选兼容插件且记忆用户取消勾选偏好），支持全选/反选、一键批量不断播热更新、实时进度展示与安全「停止剩余」；
  - 保留原有插件列表左侧「启用/停用」复选框语义不变；若勾选目标中包含运行中且声明 `keyboardMouse` 或 `overlay` 权限的插件，开始前会统一弹窗确认；
  - 单插件失败不阻断其余队列执行，结束后保留失败/取消汇总并支持一键「重试失败项」，对需先升级底座的不兼容项提供直达入口，并补充前后端单元测试与连续热更新集成测试。

## v1.3.3 - 2026-12-18

- **事件规则编辑器支持按分类导入导出（JSON 文件 & 剪贴板）**：
  - 在底座通用事件规则编辑器（`cmd/gui-wails/event_rules.go` 与 `EventRulesEditor.tsx`）新增「导出规则」与「导入规则」能力；
  - 导出时可按 5 类事件自由勾选分类（支持「全选」「仅当前分页」「仅选有规则分类」预设），并输出为标准 `.json` 文件或一键复制到剪贴板；
  - 导入时支持选择 `.json` 文件、读取剪贴板或直接粘贴编辑 JSON，支持「追加合并」「仅覆盖涉及分类」「覆盖全部规则」三种模式（冲突 ID 自动重命名），先写入草稿预览再由用户点击「应用规则」正式生效。
- **事件规则新增「翻倍 / 乘倍（`multiply`）」结果动作**：
  - `internal/eventrules` 支持整数倍率（`>= 2`，默认 `2`）；对礼物/上舰按发送数量连乘（如当前 `100`、倍率 `2`、一次送 `2` 个即 `100 × 2 × 2 = 400`），对弹幕/互动/醒目留言单次生效，并具备 `int64` 饱和防溢出保护。
- **把你电脑锁起来 `v1.1.13`**：
  - 同步升级插件内置规则求值引擎与 `rules.schema.json` 支持 `multiply` 翻倍动作，更新 `onboarding.json` 规则引导文案。

## v1.3.2 - 2026-12-18

- **概览长链接状态卡排版优化**：在插件详情「运行状态」网格中自动识别合法 `http://` / `https://` URL 状态值，以跨全列单行等宽胶囊形式展示并附带一键「复制链接」按钮，避免长动态链接在窄格子内折行拥挤。
- **测试工具链升级**：新增通用网页端实机批测脚本 `scripts/smoke-web-cdp.mjs` 与 `docs/TESTING-SOP.md` 三层实机测试提速规范。

## v1.3.1 - 2026-12-17

- **桌面端界面修复**：加宽插件列表名称列，避免较长中文展示名在列表页被截断。
- **商业化插件分离**：将已商业闭源化的 `srelm-monopoly`（`直播活动大富翁`）移出公开开源仓库与统一构建打包脚本；发布 `v1.3.1` 便携底座与双内置开源插件（`把你电脑锁起来 v1.1.12`、`我爱捡叶子 v1.0.7`）安装程序。

## v1.3.0 - 2026-12-17

- **声明式插件授权协议与统一激活 UI**：`plugin.json` 新增可选 `license` 元数据（`required`、`purchaseUrl`、`consoleUrl`），底座详情页自动渲染通用激活、授权状态与解绑卡片，通过 stdio `command` 透传 `license-status` / `license-activate` / `license-unbind` 并对敏感卡密凭据执行全日志脱敏。
- **商业化插件分离**：将已商业闭源化的 `srelm-copybook` 移出公开开源仓库。
- **官方开源插件品牌展示升级**：`Srelm锁链整蛊` 展示名升级为 `把你电脑锁起来`（`v1.1.12`），`捡叶子模拟器` 展示名升级为 `我爱捡叶子`（`v1.0.7`），稳定 ID（`name`）与 `plugin-data/<name>/` 存档目录保持不变；同步更新 README、架构 SVG 与版本基线文档。

## 官方插件优化（我爱捡叶子 v1.0.5 / v1.0.6）- 2026-12-16

> 底座版本保持 `v1.2.14` 不变，仅迭代 `我爱捡叶子`（稳定 ID `捡叶子模拟器`）。

- **我爱捡叶子 `v1.0.5`**：修复状态同步时已结算满袋重新生成的问题。
- **我爱捡叶子 `v1.0.6`**：引入特殊叶合批渲染与快照缓存，进一步优化后端事件处理与渲染性能。

## 官方插件端口顺延持久化修复（直播间大富翁 v1.0.5 / 捡叶子模拟器 v1.0.4）- 2026-12-16

> 底座版本保持 `v1.2.14` 不变，仅迭代 `直播间大富翁` 与 `捡叶子模拟器` 两个官方插件。

- **直播间大富翁 `v1.0.5`** & **捡叶子模拟器 `v1.0.4`**：
  - 当配置的 `browserPort` 被本机其他进程占用并触发自动顺延监听新端口时，插件自动将实际监听端口原子回写至 `SRELM_PLUGIN_DATA_DIR/config.json`（保留既有其余配置字段），确保底座配置表单、`x-copyUrlTemplate` 与下次重启时的端口保持一致；
  - 补充端口顺延回写配置及并发/空配置场景单元测试。

## v1.2.14 - 2026-12-16

### 底座 `v1.2.14` 安全与稳定性加固

- **入口收敛与 `cmd/base` 对齐**：移除已废弃的旧 `cmd/gui` 目录，桌面端统一收敛至 `cmd/gui-wails`；`cmd/base` 启动插件时对齐桌面端自动创建并注入 `SRELM_PLUGIN_DATA_DIR`，并在导入与启动扫描阶段补齐 `minBaseVersion` 门禁校验。
- **Windows 静默子进程与重解析点防护**：
  - 插件进程启动增加 `HideWindow` 与 `CREATE_NO_WINDOW`（`internal/plugin/process_windows.go`），消除 GUI 宿主启动控制台子系统插件时的黑框闪烁；
  - 新增 Windows 重解析点与 NTFS 目录联接点检测（`internal/fsutil/reparse_windows.go`），在清单加载、ZIP/目录导入、配置及可编辑文件读写全链路拦截联接点逃逸，并加固原子写入。
- **更新安全加固（生产环境防劫持）**：非 `dev` 生产构建（`internal/updater/keys_prod.go`）屏蔽 `SRELM_UPDATE_BASE_URL`、`SRELM_UPDATE_KEY_ID`、`SRELM_UPDATE_PUBKEY_B64` 环境变量覆盖，仅信任内置 `https://update.srelm.cn` 源与内置 Ed25519 公钥（调试覆盖需使用 `-tags dev`）。
- **连接、事件与规则健壮性提升**：加固 WSS 粘连包递归解压预算控制（`internal/live/packet.go`）、头像缓存并发去重、规则求值防 `int64` 整数溢出（`internal/eventrules/evaluate.go`）、异步分发队列及桌面前端交互工具函数（`uiUtils.ts`）。

### 随同发布的官方插件加固

- **Srelm锁链整蛊 `v1.1.11`**：加固覆盖层位图缓存与渲染、热键状态及运行时持久化并发保护。
- **捡叶子模拟器 `v1.0.3`**：加固本地 HTTP/SSE 服务、剪贴板操作、后端持久化存储、前端状态水合及单元测试覆盖。
- **直播间大富翁 `v1.0.4`**：加固头像代理、双窗口状态同步通道（`syncChannel.ts`）、子进程隐藏及前后端测试套件。

## 官方插件持久化加固（Srelm锁链整蛊 v1.1.10 / 直播间大富翁 v1.0.3）- 2026-12-16

> 底座版本保持 `v1.2.13` 不变，仅迭代 `Srelm锁链整蛊` 与 `直播间大富翁` 两个官方插件。

- **Srelm锁链整蛊 `v1.1.10`**：
  - `main()` 增加 `defer flushRuntimeState()` 兜底刷新，避免底座异常崩溃或 `stdin` EOF 提前退出时丢失最后 1.5s 防抖窗口内的运行状态；
  - `runtime-state.json` 解析失败或 `schemaVersion` 不兼容时自动备份为同目录 `.corrupt-*.bak` 并上报日志，再回退到空状态；
  - `rules.Save` 改用 `fsutil.WriteFileAtomic` 原子写入默认规则文件。
- **直播间大富翁 `v1.0.3`**：
  - **配置与对局状态拆分为双文件**：将原 `monopoly-state.json` 拆分为 `monopoly-config.json`（棋盘格子、礼物规则、外观，带 `schemaVersion` 与 `revision`）和 `monopoly-session.json`（玩家、进度、日志、摇骰记录及持久化 `seenEventIDs` 去重窗口），支持旧版 `monopoly-state.json` 自动拆分迁移并备份 `.migrated.bak`；
  - **分段更新与乐观锁防覆盖**：新增 `POST /api/config` 与 `POST /api/session` 接口，改造 `/api/roll`、`/api/state` 与前端 `CrossWindowSync`，彻底消除控制台调外观或改格子时冲掉并发直播礼物次数的竞态；
  - **原子落盘、损坏隔离与自动初始化**：全部持久化（含 `POST /api/font` 上传字体）统一采用 `Write` + `Sync` + `Rename` 原子写入；单文件损坏时自动备份 `.corrupt-*.bak` 并仅重置损坏部分；全新目录由后端直接初始化并落盘默认值，不再依赖前端冷启动回填。

## v1.2.13 & 底座/插件彻底解耦与四层文档体系重构 - 2026-12-15

### 底座 `v1.2.13`

- **打通 `minBaseVersion` 全链路门禁**：`contracts/plugin.schema.json` 与 `internal/plugin/manifest.go` 正式支持可选字段 `minBaseVersion`（SemVer `x.y.z`）；在在线安装/热更新（`updater_actions.go`）、离线 ZIP/文件夹导入与覆盖更新（`plugin_actions.go`）以及启动扫描（`app.go`）全部接入统一最低底座版本拦截与明确提示。
- **底座前端去插件名硬编码 + 一键引导升级**：`App.tsx` 移除对特定插件名的热更新提示硬编码，改为基于 `permissions.keyboardMouse || permissions.overlay` 通用判断；当远端插件要求更高底座版本（`requiresBaseUpdate`）时，提供可点击的「先升级底座 / 重启升级底座」引导入口；`OnboardingTour.tsx` 同步去除具体插件名文案耦合。
- **发布工具精准透传（`srelm-release`）**：`srelm-release` 与 `scripts/publish-release.ps1` 改为自动读取插件 `plugin.json` 的 `minBaseVersion`（未声明则留空，不再强行锁死最新底座版本），并增加残留旧包防呆；`base` 精简包移除插件专属文档依赖。

### 官方插件与示例升级

- **Srelm锁链整蛊 `v1.1.9`**：新增独立 `plugins/srelm-chain/go.mod` 与内聚内部包，彻底断开对底座 `lockchain-base/internal/*` 的编译期依赖；构建脚本归位 `plugins/srelm-chain/scripts/build.ps1` 并纳入 `scripts/test-all.ps1`。
- **最小示例与清理**：移除不符合入口规范的 `plugins/_echo-py`；加固 `docs/examples/minimal-plugin`（有界可恢复行读取、事件 ID 去重与未来底座夹具单元测试并纳入 `test-all.ps1`）。

### 四层文档体系重构

- 契约层新增 `contracts/onboarding.schema.json` 并补全 `contracts/plugin.schema.json`；底座层新增 `docs/BASE-ARCHITECTURE.md`；插件开发层同步 `docs/PLUGINS.md` / `PLUGIN-DEVELOPMENT-SPEC.md` / `PLUGIN-DEVELOPMENT-GUIDE.md` / `PLUGIN-ACCEPTANCE-CHECKLIST.md`；删除重复的 `docs/SRELM-CHAIN-PRANK.md` 并统一规范 `plugins/*/README.md`。

## 连接协议单向兼容规范修订 & 官方插件兼容性升级 - 2026-12-15

> 底座版本保持 `v1.2.12` 不变，仅修订连接规范与迭代三个官方插件版本。

- **连接协议与验收规范修订（单向向后兼容 + Tolerant Reader）**：更新 `contracts/protocol.md`、`docs/PLUGIN-DEVELOPMENT-SPEC.md` 与 `docs/PLUGIN-ACCEPTANCE-CHECKLIST.md`，确立底座/插件独立演进与单向向后兼容原则（新版底座 100% 兼容旧版插件；`plugin.json` / `onboarding.json` 保持 `DisallowUnknownFields()` 严校验；`event.schema.json` 的 `additionalProperties: false` 仅约束底座出站；插件入站禁止开启拒绝未知字段或直接复用 `events.Validate`），并补齐 6.1 节 `user.face` 文档与“未来底座夹具”验收要求。
- **捡叶子模拟器 `v1.0.2`**：
  - 修复真实直播间礼物/SC/上舰不触发问题：`internal/bridge/mapper.go` 补充 `user.face` 并移除入站 `DisallowUnknownFields()`，新增未来底座未知字段回归测试；
  - 收敛 `plugin.json` 的 `subscribe` 为 `["gift", "guard", "superchat"]`，同步更新 `onboarding.json`；
  - 新增端口冲突自动顺延、`browserSourceUrl` 状态字段上报与 200ms Leading+Trailing 状态回包节流；
  - 为 `/api/events` 增加 `id: <seq>`、5 分钟/256 条环形缓冲与 `Last-Event-ID`/未送达补发；
  - 新增 `internal/storage` 持久化进度、设置与自定义掉落图片到 `SRELM_PLUGIN_DATA_DIR`，启动自动合并迁移旧浏览器 `localStorage` / `IndexedDB` 数据；`plugin` 模式下关闭未使用的 `POST /api/debug/event`。
- **Srelm锁链整蛊 `v1.1.8`**：
  - 使用插件侧宽容校验 `validateIncomingEvent` 替代底座出站的 `events.Validate`，避免未来底座新增 `data` 扩展字段时拒收事件；
  - 调整 `shutdown` 流程，优先执行 `flushRuntimeState()` 落盘并收紧 HTTP/覆盖层关停超时至 800ms，确保在底座 2s 宽限内完成保存退出；补充未来底座未知字段夹具测试。
- **直播间大富翁 `v1.0.2`**：
  - 补齐入站事件 `schemaVersion == 1`、`id` 非空及礼物 `giftName` / `quantity`（`1..MaxInt32` 整数）基础校验，保持未知字段宽容忽略，补充未来底座未知字段夹具测试。

## 官方插件更新（直播间大富翁 v1.0.1 / 捡叶子模拟器 v1.0.1）- 2026-12-15

- **直播间大富翁 `v1.0.1`**：新增 `onboarding.json` 底座详情页 4 步快速引导（控制台打开与重置、运行状态监控、OBS 浏览器源端口配置），首次进入详情页自动展示并支持右上角「使用引导」随时重温。
- **捡叶子模拟器 `v1.0.1`**：新增 `onboarding.json` 底座详情页 4 步快速引导（OBS 与调试地址复制、游戏实例连接监控、端口配置），并将独立包与进程版本号统一至三段式 `1.0.1`。

## v1.2.12 - 2026-12-15

### 新手引导修复

- **修复插件引导跨分页切换回跳第 1 步问题**：使用 `useMemo` 稳定插件 `OnboardingTour` 的步骤数组引用，并将组件步骤重置依赖收敛为 `[open, tourKey]`，同时优化跨分页激活时的滚动与测量，解决从第 3 步（`overview` 分页）切换到第 4 步（`config` 分页）时误重置回第 1 步的问题。

## v1.2.11 - 2026-12-15

### 底座与插件独立在线更新（热更新 / 热重启）

- **对接上海阿里云统一更新服务（`update.srelm.cn`）**：新增 `internal/updater` 模块与独立 `updater.json` 偏好存储，内置 `srelm-ed25519-2026-01` 离线签名公钥（Fail-Closed 验签）、`SHA-256` 完整性校对、PoW 票据防刷下载以及触发限流/故障时自动回退 GitHub Releases。
- **插件不断播秒级热更新与在线安装**：支持在不中断 B 站直播间 WSS 连接及其他插件运行的前提下，后台预校验并原子替换插件目录后自动恢复运行；`base` 精简包用户也可直接在界面在线安装官方插件。
- **底座原地热重启自更新**：Windows 下通过 `.exe.old` 原地替换与 `--wait-pid` 绕过 `SingleInstanceLock` 竞态实现免向导秒级重启更新，并自动恢复重启前运行中的插件；配套新增 `scripts/publish-release.ps1` 一键发布脚本。

## v1.2.10 - 2026-12-15

### 底座与插件新手引导系统

- **底座 8 步聚光灯新手引导**：参照 `直播间大富翁` 交互体验，新增智能定位气泡与聚光灯遮罩组件（`OnboardingTour`），完整串联「直播连接（扫码登录与 DPAPI 边界、默认直播间保存、实时连接与事件分发）」「插件管理（导入/更新与启停进入）」「模拟触发」与「运行日志」，首次启动自动触发并支持通过顶部「使用引导」按钮随时重温。
- **可扩展插件 `onboarding.json` 协议侧车**：底座 `internal/plugin` 新增可选 `onboarding.json` 读取与严格校验，随 `PluginDetail` 挂载给详情页渲染，不改变 `plugin.json` 契约且 100% 兼容 `Plugin API 1` 旧插件。

## Srelm锁链整蛊 v1.1.7 - 2026-12-15

- **锁链 9 步专属新手引导**：新增 `plugins/srelm-chain/onboarding.json`，覆盖概览状态与重启安全机制、三大控场操作（10 秒继续/手动设数/结束本轮）、三种锁定形态（全屏覆盖/窗口跟随/仅浏览器源）、减数键与急停键录制、OBS 浏览器源端口与目标窗口扫描，以及事件规则草稿/应用/倍增/盲盒/UID 过滤/单项测试全流程；首次进入锁链详情页自动触发，并可在详情页右上角「使用引导」随时打开。
- **发布包同步**：发布独立包 `srelm-chain-prank-v1.1.7-plugin.zip`，并同步打包 `SrelmB站玩法连接器-Setup-v1.2.10.exe`、便携包 `srelm-live-connector-v1.2.10-bundle.zip` 与基础包 `srelm-live-connector-v1.2.10-base.zip`。

## v1.2.9 - 2026-12-15

### 底座头像透传与生态扩展

- **协议与事件契约（向后兼容 `schemaVersion=1`）**：`user` 新增可选 `face` 字段（`http`/`https` 公开头像 URL）；旧插件忽略未知字段即可无缝兼容，`Srelm锁链整蛊` 与既有契约测试保持 100% 兼容。
- **B站业务包全链路提取**：支持从 `DANMU_MSG`（`info[0][15].user.base.face`）、`SEND_GIFT` / `SEND_GIFT_V2`、`USER_TOAST_MSG_V2`、`SUPER_CHAT_MESSAGE` 与 `INTERACT_WORD` / `INTERACT_WORD_V2` 自动提取头像并升级 `*.hdslb.com` 为 `https`。
- **UID 头像缓存与按需补全**：新增线程安全 `AvatarResolver`（有界 2048 缓存 + 并发 inflight 去重 + 无 Cookie 公开名片接口 `x/web-interface/card` 800ms 限时补全），不阻塞事件分发主链路且零凭据泄露。
- **模拟器增强**：`SimulatorRequest` 新增可选 `face` 与 `blindGiftName` 字段，便于插件联调头像与盲盒规则。

## Srelm锁链整蛊 v1.1.6 - 2026-12-04

- 适配底座 `SrelmB站玩法连接器 v1.2.8`（支持已有 `v1.1.5` 通过“更新 ZIP”原地升级，保留规则、配置与运行状态）
- 缩小锁链覆盖层（原生覆盖层与 OBS 浏览器源）中央计数板及数字尺寸（1080p 由 `720×291` 缩小至 `500×202`，竖屏上限同步收紧至 `500px`）
- 发布包 `srelm-chain-prank-v1.1.6-plugin.zip`（并同步更新 `srelm-live-connector-v1.2.8-bundle.zip`）

## v1.2.8 - 2026-11-08

### 版本组成

- 底座 `SrelmB站玩法连接器 v1.2.8`
- 官方插件 `Srelm锁链整蛊 v1.1.5`
- 插件 API `1`
- 事件协议 `schemaVersion=1`

### 底座安全与可靠性

- 插件导入、更新和卸载增加来源、版本、清单大小、保留目录名与磁盘回读校验；更新失败会恢复备份，启动扫描会清理或恢复中断留下的临时目录。
- 插件进程标准输出超长时终止整棵进程树并触发退出回调；修复心跳 pong、退出回调赋值和重复停止之间的竞态与无界等待。
- 每个插件使用独立异步事件分发队列，慢插件不再阻塞其他插件接收事件；非忽略的进程错误会计数并通过 `OnError` 上报。
- 插件配置保存按插件数据写入串行化，修复并发保存丢更新；旧实例的迟到状态、日志和退出回调不会再污染新实例。
- 心跳只接受与当前 pending `ping` 相同的 `pong`，旧响应不会误刷新新心跳；更新扫描会清理中断留下的空备份目录。
- 应用配置修改与保存串行化，保存失败不再污染内存状态；CLI 导入后若启用状态保存失败会回滚插件目录。
- 刷新插件时返回清单扫描错误，并停止已从磁盘消失但仍处于运行状态的插件。
- Wails 启动失败返回非零退出码；模拟触发在没有接收插件或全部失败时返回明确错误。

### B站登录与退出

- 临时 DNS、超时或服务端 5xx 不再删除仍可能有效的 DPAPI 会话；增加“重试会话校验”入口。
- 保留“退出登录”并增加“清除本地登录”恢复路径；恢复、扫码轮询和退出统一使用 generation 与 CookieJar 门控，旧请求不能写回已退出的会话。

### 界面与模拟触发

- 模拟触发支持弹幕原文、礼物名称与单价、舰长/提督/总督、SC 内容与金额、互动类型和模拟 UID。
- 运行日志仅在用户接近底部时自动跟随，并增加“复制最新 20 条”；浏览器源复制改用 Wails 桌面剪贴板。
- 插件配置 JSON 错误会阻止保存，保存期间禁用编辑；隐藏字段的旧校验错误不再阻塞当前可见配置。
- 事件规则切换分页时保留草稿，整数输入允许删空；离开页面前的补存失败会明确提示。
- 单规则保存不再强制把已停用的规则重新启用。
- 弹窗与分页补齐键盘焦点、Escape/Enter、ARIA 和 roving tabindex。

### 锁链插件

- 覆盖层加入 revision 主动通知、SSE 浏览器源、数字过渡动画和静态资源缓存，保留 1 秒轮询降级；快速计数变化减少卡顿与合并跳数。
- 急停保持隐藏并释放键鼠；“10 秒后继续本轮”倒计时期间不接管输入，倒计时结束后恢复剩余次数。
- 浏览器源 token 保持固定；端口占用时仍会向上寻找可用端口并在状态中上报实际 URL。
- 规则严格校验 JSON、事件结构和未知字段；清零保持为独立动作，固定值明确禁止 `0`。
- 新增“手动设置数量”；剩余次数与最近事件 ID 合并持久化到 `runtime-state.json`，异常退出最多丢失约 1.5 秒内的少量变化。
- 启动时若存在剩余次数，恢复计数但保持隐藏和放行输入，必须通过“10 秒后继续本轮”恢复；正常停止会立即刷盘。

### 文档

- 统一底座 `v1.2.8`、官方插件 `v1.1.5`、发布包名和兼容基线。
- 修正事件分发为每插件独立异步队列，慢插件不再延迟其他插件。
- 修正日志持久化、带参操作 ID、ZIP 子目录、去重哈希、插件名边界和清单 Schema 的文档描述。
- 补全更新 ZIP、登录退出与恢复、手动设置数量、运行状态持久化、SSE 和真机验收边界。

### 验证

- `go test -count=1 ./...`
- `go vet ./...`
- `go test -race -count=1 ./internal/... ./cmd/base ./cmd/gui-wails ./plugins/srelm-chain/...`
- `npm test`
- `npm run build`
- Wails 生产构建和 v1.2.8 三版本 ZIP 打包校验

## v1.2.7 - 2026-11-08

### 版本组成

- 底座 `SrelmB站玩法连接器 v1.2.7`
- 官方插件 `Srelm锁链整蛊 v1.1.4`
- 插件 API `1`
- 事件协议 `schemaVersion=1`

### 底座

- 修复 Windows 插件更新确认框始终被判定为取消的问题。Wails 的 Windows 消息框实际返回 `Yes/No`，不再与自定义中文按钮文字比较。
- 更新确认框改为标准“是/否”，默认选择“否”，并继续显示当前版本、目标版本和实际安装目录。
- 取消更新确认框时返回明确的“未修改任何文件”，不再把确认框的自定义按钮结果误判为成功。
- 保留 v1.2.6 的更新包版本预检、磁盘回读校验和按目录隔离单实例锁。

### 文档

- 统一“事件演练”为当前界面名称“模拟触发”。
- 补全更新 ZIP、同版本/降级拒绝、更新后保持停止和数据目录保留规则。
- 修正浏览器源实际端口、规则备份、固定值禁止 `0`、插件构建和发布包文件名说明。
- 明确当前事件分发按插件顺序同步投递，以及插件更新尚不具备断电事务恢复能力。

### 验证

- `go test -count=1 ./...`
- `go vet ./...`
- `go test -race -count=1 ./internal/... ./cmd/base ./cmd/gui-wails ./plugins/srelm-chain/...`
- Wails 生产构建和 v1.2.7 ZIP 打包校验

## v1.2.6 - 2026-11-08

### 版本组成

- 底座 `SrelmB站玩法连接器 v1.2.6`
- 官方插件 `Srelm锁链整蛊 v1.1.4`
- 插件 API `1`
- 事件协议 `schemaVersion=1`

### 底座

- 单实例锁改为按 EXE 所在目录隔离，不同便携测试目录不再互相抢占窗口，也不会让更新写到另一个实例目录。
- 更新 ZIP 与更新文件夹会先读取来源清单，并在确认框中显示当前版本、目标版本和实际安装目录。
- 同版本重装和版本降级会在停止插件、替换文件前被拒绝，不再出现选择旧包却提示更新成功的情况。
- 更新完成后重新读取磁盘清单并核对界面快照；失败时给出明确的安装目录和版本，不再静默保留旧版本。
- 更新日志改为记录完整版本变化、安装目录和更新来源，并忽略残留的 `.plugin-*` 临时目录。

### 验证

- `go test -count=1 ./...`
- `go vet ./...`
- `go test -race -count=1 ./internal/... ./cmd/base ./cmd/gui-wails ./plugins/srelm-chain/...`
- Wails 生产构建和三版本 ZIP 打包校验

## v1.2.5 - 2026-11-08

### 版本组成

- 底座 `SrelmB站玩法连接器 v1.2.5`
- 官方插件 `Srelm锁链整蛊 v1.1.4`
- 插件 API `1`
- 事件协议 `schemaVersion=1`

### 底座

- “设为默认直播间”调整为“下次启动自动连接”；关闭时仍保留直播间号。
- 模拟触发支持结构化填写弹幕、礼物名称与单价、上舰等级、SC 内容与金额、互动类型和模拟 UID。
- 运行日志在达到上限后仍会继续自动滚动，并增加“复制最新 20 条”。
- 事件规则整数输入支持删空后重新输入；固定值动作继续禁止 `0`，归零统一使用清零动作。
- 插件操作支持声明整数参数，锁链插件增加“手动设置数量”。

### 锁链插件

- 覆盖层改为深色工业金属风：无缝长链贴图等比重复铺设，四种链轨不再随画布比例拉伸或错位。
- 中央计数板统一为切角锻银边框、黑铁面板、薄荷绿锁定信号与赤铜释放状态；原生覆盖层和 OBS 浏览器源共用同一视觉语义。
- 超长剩余次数优先缩小字号，接近可读下限时自动拆分为两行，避免移出计数板。
- 缓存静态覆盖层、字体和每位显示器的背景位图，只重绘计数区域并主动唤醒状态变化。
- “继续本轮”改为 10 秒倒计时，倒计时期间保持隐藏并释放键鼠。
- 剩余数量合并写入 `runtime-state.json`；异常退出最多丢失约 1.5 秒内的少量变化。
- 重启时若存在剩余数量，恢复计数但保持隐藏，需通过“10 秒后继续本轮”恢复。

### 验证

- `go test -count=1 ./...`
- `go vet ./...`
- `go test -race -count=1 ./internal/... ./cmd/base ./cmd/gui-wails ./plugins/srelm-chain/...`
- `npm run build`
- Wails 生产构建和三版本 ZIP 打包校验

## v1.2.4 - 2026-11-04

首次公开发布。

### 发布组成

- 底座 `SrelmB站玩法连接器 v1.2.4`
- 官方插件 `Srelm锁链整蛊 v1.1.2`
- 插件 API `1`
- 事件协议 `schemaVersion=1`
- `srelm-live-connector-v1.2.4-base.zip`
- `srelm-chain-prank-v1.1.2-plugin.zip`
- `srelm-live-connector-v1.2.4-bundle.zip`

### 主要变更

- 完成 B 站扫码登录、直播间连接、归一化事件分发与断线重连。
- 支持弹幕、礼物、上舰、醒目留言和互动事件。
- 提供插件扫描、导入、启停、更新、卸载、配置、状态、日志和事件规则编辑。
- 加入独立插件写入队列、心跳、失联隔离和 Windows Job Object 进程树回收。
- 锁链插件支持全屏多显示器覆盖、窗口跟随、OBS 浏览器源和按键录制。
- 发布包拆分为 `base`、`plugin`、`bundle` 三种形态。
- 增加 AGPL-3.0-only 许可证、发布说明和 GitHub README。

### 验证

- `go test -count=1 ./...`
- `go vet ./...`
- `go test -race ./internal/... ./cmd/base ./cmd/gui-wails ./plugins/srelm-chain/...`
- `npm run build`
- Wails production build
- 三版本 ZIP 内容、版本与 SHA-256 校验

### 已知边界

- 插件与底座运行在同一 Windows 用户下，不是文件系统安全沙箱。
- 真实 B 站账号、线上直播事件、双屏键鼠覆盖、OBS 浏览器源和长时间运行仍需真机验收。
