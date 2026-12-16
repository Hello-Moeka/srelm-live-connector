# 直播间大富翁 (`srelm-monopoly`)

`直播间大富翁` 是基于 Srelm 直播底座设计的双窗口棋盘互动插件，支持观众送礼自动投骰步进、5 套造型风格与 6 套配色预设、自由自定义棋盘格、观众头像本地代理缓存与 OBS 透明浏览器源同步。

当前版本：`v1.0.3`

## 运行与兼容要求

- 运行平台：Windows 10/11 x64
- 契约基线：`pluginApiVersion: 1`、`eventSchemaVersion: 1`（未额外声明 `minBaseVersion`，兼容同契约版本的所有底座；推荐配合底座 `v1.2.9+` 获取完整 `user.face` 头像透传、`v1.2.10+` 展示详情页新手引导）
- 权限声明：`network`

## 安装与在线热更新

- **在线安装 / 热更新**：在底座「插件」页直接点击「在线安装」或「热更新」，支持不中断直播连接完成升级。
- **离线导入 / 覆盖更新**：在底座「插件」页导入或更新 `srelm-monopoly-v1.0.3-plugin.zip`。
- **双窗口入口**：
  - 主播操作控制台：`http://127.0.0.1:<端口>/`（可在底座详情页点击「打开主播控制台」）
  - OBS 透明浏览器源：`http://127.0.0.1:<端口>/?mode=overlay`（端口被占用时自动顺延并在状态栏上报最新 `browserSourceUrl`）

## 配置项与运行数据目录

- 配置项（`configSchema`）：
  - `browserPort`：本地 HTTP / SSE 服务端口（默认 `17890`，修改保存后重启插件生效）。
  - `autoOpenControl`：启动插件时是否自动打开浏览器控制台（默认 `true`）。
- 运行时数据目录（`SRELM_PLUGIN_DATA_DIR`，即 `plugin-data/srelm-monopoly/`）：
  - `monopoly-config.json`：棋盘格子、礼物规则与外观配置（带 `schemaVersion` 与 `revision` 乐观锁）。
  - `monopoly-session.json`：当前对局玩家位置、剩余次数、日志、摇骰记录及事件去重窗口。
  - `custom-font.bin` / `custom-font.json`：控制台上传的自定义字体及元信息。
  - 兼容升级：首次检测到旧版 `monopoly-state.json` 会自动拆分为上述双文件并备份为 `monopoly-state.json.migrated.bak`；单文件损坏时会自动备份 `.corrupt-*.bak` 且隔离恢复，覆盖更新插件不丢档。

## 本地开发、测试与构建

```powershell
# 1. 前端开发与检查
Set-Location plugins\srelm-monopoly\web
npm ci
npm run typecheck
npm run build

# 2. Go 后端测试与静态检查
Set-Location ..\plugin
go test -count=1 ./...
go vet ./...

# 3. 一键构建前端、后端 EXE 与插件发布 ZIP
Set-Location ..\..\..
powershell -ExecutionPolicy Bypass -File plugins\srelm-monopoly\scripts\build-plugin.ps1
```

产物输出至 `plugins/srelm-monopoly/dist/srelm-monopoly/` 与 `plugins/srelm-monopoly/dist/srelm-monopoly-v1.0.3-plugin.zip`。
