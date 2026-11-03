# Phase 2: 锁链插件 - Plan

**Context:** `02-CONTEXT.md`
**Status:** Draft for execution
**Scope:** 桌面 GUI 前置 + 锁链三形态 + 钩子双键 + 次数规则 + 浏览器源页。不碰底座 stdio 协议。

## 技术选型（已锁定）

- 底座和锁链插件都用 Go，单 exe 分发
- 操作界面：Wails v2 + React + TypeScript + Vite，运行依赖系统 WebView2
- 锁链 overlay：全屏和窗口用分层窗口，直播路用本机 HTTP 透明页给浏览器源
- 输入：WH_KEYBOARD_LL 和 WH_MOUSE_LL 吞掉，不碰游戏内存

## Task 1: 桌面 GUI 壳

**做：**
- 加 walk 依赖，`cmd/gui` 入口，`go build` 照常出单 exe
- 页签：连接、插件、规则、模拟器、设置
- 插件页：列表、导入 zip 或文件夹、启停、卸载
- 配置表单按清单 configSchema 自动渲染，规则页做表格增删改
- 模拟器按钮和手动结束本轮按钮，CLI 保留

**验收：**
- 无 Go 环境 Win11 双击打开，5 页可点
- 导入 _echo 插件并启停成功
- 规则改完落盘，下次打开还在

## Task 2: 三形态 overlay

**做：**
- `plugins/chain` 新插件进程，清单声明 overlay 和 keyboardMouse 权限
- 全屏：全屏透明置顶分层窗口，链条交叉加中央次数牌
- 窗口：定时跟随目标窗口矩形，最小化时隐藏
- 直播：本机 HTTP 透明页，端口 token 进配置，页内轮询拉状态

**验收：**
- 三形态三选一切换正常
- 浏览器源 URL 贴进直播软件能出链条和数字
- 窗口移动后 overlay 跟上，最小化不残留

## Task 3: 钩子双键

**做：**
- 低层键盘鼠标钩子吞输入，解锁键默认空格，紧急键默认独立，两者配置页可改
- 解锁键按一下次数减1，紧急键输入放行加三路隐藏加次数冻结
- 恢复只走插件页面开启按钮，紧急键不管清零

**验收：**
- 锁定时游戏收不到输入，空格减数正常
- 紧急键任何状态生效，观众页同步变透明
- 改键后立即生效，不断插件进程

## Task 4: 次数规则引擎

**做：**
- 规则数组：匹配条件加 delta，条件含 kind、礼物名或单价下限、弹幕关键词
- 默认：单价1元礼物加10次，舰长和 SC 另给大额档，弹幕默认不加减
- 状态机：待命、锁定中、紧急隐藏三态，到0自动解，手动结束按钮
- 记账放插件自记，底座只透传事件

**验收：**
- 模拟送1元礼物加10，按空格10次自动解
- 多次礼物累加不覆盖，规则改完即时生效

## Task 5: 联调与交付

**做：**
- 底座加锁链端到端：模拟礼物进，次数涨，解锁减，紧急藏，页面恢复
- 打包：底座 exe 加 chain 插件目录，README 补浏览器源和按键说明

**验收：**
- `go test ./...` 全过
- Win11 裸机烟测：装插件、选形态、三锁三解、紧急藏恢复全通

## 验证总线

- `go test ./...`
- `go run ./cmd/base --sim`
- GUI 手工走一遍 5 页
- 浏览器源 URL 在直播软件里出图

## Verification 2026-11-03 (user on real machine)
sim gift -> fullscreen overlay + kb/mouse lock + topmost OK
F12 hide + Space decrement OK
pending: window-follow, browser source in OBS, real live wiring
window scan dropdown done, endpoint verified headless

## GUI Refactor 2026-11-03

- Base top-level pages are limited to live connection, plugins, simulator, and logs.
- Plugin pages are available only while the plugin process is running.
- `plugin.json` drives status rows, action buttons, schema-based settings, and declared editable files.
- Configuration forms support required fields, enum checks, numeric range checks, string patterns, long descriptions, and explicit save/reload feedback.
- Window-title scanning uses the command request ID and an 8 second timeout.
- Chain rules moved from `internal/rules` to `plugins/chain/rules`; the chain schema moved to `plugins/chain/rules.schema.json`.
- Concurrent stdio writes to one plugin are serialized before JSON line encoding.
- Verification: `go test -count=1 ./...` and `go vet ./...` pass.

## GUI Smoke 2026-11-03

- Interactive local smoke: started `chain`, entered its child page, switched through overview/config/rules, returned to the simulator, and sent a gift.
- State transition verified through the plugin endpoint: `count=10`, `locked=true`, `mode=window`.
- Re-entered the child page and observed `剩余次数 10`; stopping `chain` closed the child page automatically and disabled `进入插件`.
- Final layout regression: the log page keeps its title/description at full width and the clear button at a fixed top-right size; plugin config/file actions use fixed-width, right-aligned save buttons.
- Boundary audit: production base code contains no chain-specific mode, key, target-window, or rules knowledge; these remain manifest/config-driven under `plugins/chain`.
- Validation: `go test -count=1 ./...`, `go vet ./...`, and both GUI/plugin builds pass after the final layout changes.
- Evidence boundary: this is local GUI/plugin-process smoke only. Real Bilibili WebSocket wiring, OBS/browser-source rendering, and window-follow acceptance remain pending.

## GUI Flicker And Window Overlay Follow-up 2026-11-03

- GUI TabWidget, TabPage, major composites, table, log and editors now enable double buffering; this targets nested erase/repaint flicker without replacing Walk.
- Window and browser modes no longer capture keyboard or mouse. Only `fullscreen` uses the low-level input hooks; other modes only observe the configured emergency key.
- Window overlay is positioned immediately above the target window in Z order instead of requiring a foreground-window match, and only repositions when the target, geometry or count changes.
- Native overlay diagnostics now report class creation, layered-window setup, target matching, positioning and visibility through the plugin log and `overlay` status field.
- The chain plugin embeds a Per-Monitor V2 manifest to keep target-window and overlay coordinates in the same DPI space.
- Automated validation passed: `go test -count=1 ./...`, `go vet ./...`, GUI/plugin builds, process startup, overlay creation and manifest-resource checks.
- Pending user acceptance: visual flicker during page switching, real target-window overlay visibility/following, and confirmation that window-mode keyboard/mouse input passes through.

## Wails Migration And Overlay Recovery 2026-11-03

- Walk flicker remained reproducible in the plugin tab, so the active GUI moved to `cmd/gui-wails` on Wails v2.10.1, React, TypeScript, and Vite. The old `cmd/gui` is retained only as rollback reference.
- The app starts with one Snapshot read and receives incremental Wails events afterward. Full plugin discovery is limited to startup, explicit refresh, and import.
- The display name is `SrelmB站玩法连接器` in the window title, product metadata, page brand, and distribution executable.
- Original generated PNG icon replaced the Wails template icon. Wails regenerated `build/windows/icon.ico`; button icons remain inline Lucide SVG.
- Fullscreen overlay now reasserts `HWND_TOPMOST` every 32ms rather than only when first shown.
- Window overlay now caches the target HWND, follows its rectangle while the target is foreground, and hides when focus, visibility, or minimization changes. This supersedes the prior target-handle Z-order approach.
- Window and browser modes pass ordinary keyboard and mouse input through. The unlock and emergency keys are swallowed on both keydown and keyup, including when their action disables hooks before keyup.
- A native chain probe reported `keyboard and mouse hooks installed`; no chain or GUI process was left running after validation.
- Validation passed: targeted and full `go test -count=1 ./...`, `go vet ./...`, frontend production build, Wails production build, chain build, executable hash comparison, and embedded-icon extraction.
- Pending user acceptance: fullscreen topmost over the real foreground game, smooth window follow without leaking over unrelated windows, keyup non-passthrough in the real game, and visual confirmation of the generated app icon.

## Native Overlay Z-Order Correction 2026-11-03

- User retest found fullscreen was still behind the foreground window and window-mode overlay rendered behind its target; keyboard/mouse capture and keyboard unlock remained functional.
- The prior claim that periodic `SetWindowPos(HWND_TOPMOST)` had fixed layering was withdrawn.
- Overlay creation now requests `WS_EX_TOPMOST` directly, and the 32ms refresh runs on the overlay's own locked message thread through `WM_TIMER` instead of a separate goroutine.
- Every placement now reads back `GWL_EXSTYLE` and requires `WS_EX_TOPMOST`; failure hides the overlay and reports a native diagnostic.
- A hidden-window probe observed exstyle `0x080800A8` on `LockChainOverlay`, covering topmost, layered, transparent, and no-activate flags.
- An offscreen window-mode probe with a foreground target and simulated gift reported `count=10`, `locked=true`, a visible topmost overlay, and Win32 Z-order indices overlay `5` versus target `24`, confirming the overlay was above the target.
- `go test -count=1 ./...`, `go vet ./...`, frontend production build, chain build, and startup/hook probes pass. Real fullscreen visual Z order remains pending user acceptance; window-mode Z order was verified offscreen.
- User reported a displaced dark counter fragment after Z order was fixed. The cause was `WM_PAINT` clearing from `GetWindowRect` screen coordinates rather than the client rectangle.
- Native painting now uses `GetClientRect`; moves discard copied pixels, steady topmost refreshes do not move/resize the window, geometry changes trigger synchronous repaint, and selected GDI pens/fonts are restored before deletion.
- An offscreen target resize from `626x353` to `886x493` was captured before and after. Both frames contain one centered counter box with no stale text or dark rectangle.
