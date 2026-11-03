---
status: resolved
trigger: GUI 页面会闪烁；全屏 overlay 丢失置顶；窗口 overlay 覆盖异常；窗口模式解锁键没有被捕获。
created: 2026-11-03
updated: 2026-11-04
---

# GUI Flicker And Window Overlay

## Symptoms

- Expected: GUI 切换页面和更新状态时保持稳定，不出现明显闪烁。
- Expected: 全屏 overlay 在锁定期间持续保持最顶层。
- Expected: 窗口模式只显示跟随前台目标的 overlay，普通键盘和鼠标直通，解锁键与紧急键可靠拦截。
- Actual: GUI 页面会闪烁。
- Actual: Walk 插件页仍出现整表空白闪烁，用户明确要求更换技术栈。
- Actual: 全屏 overlay 在部分前台窗口出现后丢失顶层。
- Actual: 窗口 overlay 可能覆盖无关窗口；解锁键没有稳定触发。
- Errors: 用户未提供错误弹窗或日志。
- Timeline: Walk 双缓冲和局部表格刷新后仍可复现；Wails 迁移后继续暴露 overlay 与按键问题。
- Reproduction:
  1. 打开 GUI 并切换页面或观察状态更新。
  2. 将锁链形态设为 `window`，选择目标窗口并保存。
  3. 从模拟器发送礼物，使插件进入锁定状态。
  4. 切换目标窗口前台状态，并按配置的解锁键。

## Current Focus

hypothesis: the first Wails migration left the overlay at the normal Z-order band because `WS_EX_TOPMOST` was absent at window creation, and every 32ms refresh was issued from a separate goroutine instead of the overlay's owning window thread. Periodic `SetWindowPos(HWND_TOPMOST)` alone did not produce the requested result.
test: create the overlay with `WS_EX_TOPMOST`, drive refresh from `WM_TIMER` on the overlay thread, verify the actual extended style after every placement, then have the user retest fullscreen and window modes.
expecting: both modes expose a real topmost overlay; window mode remains clipped to the foreground target and follows its rectangle.
next_action: none; user completed real-machine acceptance on 2026-11-04.

## Evidence

- timestamp: 2026-11-03 10:51
  note: Latest chain process logged `overlay: created hidden`, proving native window class creation and layered attributes succeed.
- timestamp: 2026-11-03 10:57
  note: `chain.exe` manifest resource contains `PerMonitorV2`, removing process DPI virtualization as a window-follow risk.
- timestamp: 2026-11-03 10:58
  note: `go test -count=1 ./...` and `go vet ./...` pass; GUI and chain binaries rebuild successfully.
- timestamp: 2026-11-03 10:58
  note: Process probe reports chain alive, overlay diagnostic `idle`, GUI alive with title `锁链整蛊 · 直播插件底座`.
- timestamp: 2026-11-03 11:12
  note: User clarified that the severe flicker is in the main window's second tab, "插件", not the plugin subpage.
- timestamp: 2026-11-03 11:16
  note: User screenshot of the "插件" tab shows the plugin table transiently blank while header and action text have different states, matching a full-model reset/paint interval.
- timestamp: 2026-11-03 11:17
  note: Win32 inspection on the live GUI: main style `0x14CF0000`, main exstyle `0x02010100`; `WS_EX_COMPOSITED` is present. Walk does not set `WS_CLIPCHILDREN` on parent containers.
- timestamp: 2026-11-03 11:21
  note: Full discovery is now limited to startup, explicit "刷新列表", and import. Runtime enable/start/stop/exit paths update only changed table rows and publish one row-range redraw.
- timestamp: 2026-11-03 11:21
  note: Walk main/dialog container trees now receive `WS_CLIPCHILDREN` after creation; the plugin table paper container also enables its own buffering.
- timestamp: 2026-11-03 11:21
  note: `go test -count=1 ./...` and `go vet ./...` pass; `dist/gui.exe` rebuilt.
- timestamp: 2026-11-03 11:27
  note: User confirmed Walk still flashed and requested a technology-stack replacement.
- timestamp: 2026-11-03 11:48
  note: Wails + React + TypeScript + Vite GUI is active under `cmd/gui-wails`; startup reads Snapshot once and later updates arrive through Wails Events.
- timestamp: 2026-11-03 11:50
  note: Original generated app icon replaced the Wails template image. Wails regenerated a Windows ICO from the 1024px transparent PNG.
- timestamp: 2026-11-03 11:51
  note: Full Go tests, `go vet`, frontend build, Wails production build, and chain build pass.
- timestamp: 2026-11-03 11:52
  note: Chain startup probe returned `input: keyboard and mouse hooks installed`; probe and all GUI/plugin processes were stopped afterward.
- timestamp: 2026-11-03 11:52
  note: Main executable icon extraction succeeded, and `dist/SrelmB站玩法连接器.exe`, compatibility `dist/gui.exe`, and `dist/plugins/chain/chain.exe` match their fresh build hashes.
- timestamp: 2026-11-03 11:59
  note: User retest overturned the prior verification claim: fullscreen overlay was still not topmost, while window overlay appeared behind the target. Keyboard/mouse lock and keyboard unlock worked.
- timestamp: 2026-11-03 12:04
  note: Overlay creation now requests `WS_EX_TOPMOST`; a 32ms `WM_TIMER` on the overlay's locked message thread replaces the cross-thread ticker; each placement reads back `GWL_EXSTYLE` and fails closed if `WS_EX_TOPMOST` is absent. The window procedure also returns `HTTRANSPARENT` for hit testing.
- timestamp: 2026-11-03 12:05
  note: Full `go test -count=1 ./...`, `go vet ./...`, and the frontend production build pass.
- timestamp: 2026-11-03 12:06
  note: Hidden native probe found the live `LockChainOverlay` window with exstyle `0x080800A8`, confirming `WS_EX_TOPMOST`, `WS_EX_LAYERED`, `WS_EX_TRANSPARENT`, and `WS_EX_NOACTIVATE` are all present. Startup state reported `keyboard and mouse hooks installed`; no chain process remained afterward.
- timestamp: 2026-11-03 12:09
  note: Offscreen window-mode probe created a foreground target, injected a gift, and verified `count=10`, `locked=true`, overlay diagnostic `window following foreground target on window thread`, `IsWindowVisible=true`, `WS_EX_TOPMOST=true`, and Win32 Z-order indices overlay `5` versus target `24`. The overlay was demonstrably above the target. Probe and temporary files were removed.
- timestamp: 2026-11-03 12:14
  note: User screenshot showed the window overlay at the correct Z order, but the old counter box remained as a displaced dark fragment. A screen-off target resize probe reproduced it: the first frame was clean, while the resized frame retained the old counter box and part of the old text.
- timestamp: 2026-11-03 12:15
  note: Root cause was `WM_PAINT` using `GetWindowRect` screen coordinates as if they were client coordinates, so the background clear started at the overlay's desktop position and never covered the full client surface. The handler now uses `GetClientRect`, restores selected GDI objects, suppresses redundant erase, moves with `SWP_NOCOPYBITS`, and only reapplies Z order without moving while geometry is stable.
- timestamp: 2026-11-03 12:15
  note: Repeated offscreen resize from `626x353` to `886x493` produced clean `PrintWindow` frames before and after the resize. Both frames contained exactly one centered `10` counter box with no old text or dark fragments.
- timestamp: 2026-11-04
  note: User confirmed that all real-machine GUI, fullscreen overlay, window-follow, browser-source, and input acceptance checks passed. Session archived as resolved.

## Resolution

root_cause: Walk 的插件页重绘闪烁通过迁移 Wails/React 解决；覆盖层 Z 序问题来自创建样式缺少 `WS_EX_TOPMOST` 且刷新线程不属于窗口；窗口模式残影来自 `WM_PAINT` 把 `GetWindowRect` 的屏幕坐标直接当成客户区坐标清屏，窗口移动或缩放后旧计数牌像素无法被覆盖。
fix: 覆盖层创建样式直接包含 `WS_EX_TOPMOST`；跟进逻辑由窗口线程的 `WM_TIMER` 执行并校验实际扩展样式；绘制改用 `GetClientRect` 完整清屏；移动时使用 `SWP_NOCOPYBITS`，稳定跟随时只重设置顶而不移动；几何或计数变化时同步重绘；GDI 选入对象在删除前恢复原对象。键鼠锁定与 keyup 归属逻辑保持不变。
verification: 全量 Go 测试、`go vet`、前端生产构建和 chain 构建通过；原生探针确认 topmost、layered、transparent、noactivate 样式存在；屏幕外探针确认覆盖层 Z 序高于前台目标；窗口从 `626x353` 缩放到 `886x493` 的前后抓图均只有一个居中的计数牌，无旧黑块或旧文字残留。用户于 2026-11-04 确认实机视觉与交互验收通过。
files_changed: plugins/chain/overlay.go, plugins/chain/overlay_test.go, dist/plugins/chain/chain.exe, .planning/debug/gui-flicker-window-overlay.md, .planning/phases/02-chain/02-PLAN.md, .planning/phases/02-chain/02-CONTEXT.md, README.md

