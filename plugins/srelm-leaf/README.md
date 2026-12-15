# 捡叶子模拟器 (`捡叶子模拟器`)

`捡叶子模拟器` 是基于 REA 规格复刻的 Srelm 直播底座互动插件，将直播间的礼物、上舰与醒目留言（SC）实时转化为游戏内叶片掉落、25 节点技能树升级、特殊叶连锁与自定义礼物图鉴掉落，并通过本地浏览器源与 OBS 呈现。

当前版本：`v1.0.2`

## 运行与兼容要求

- 运行平台：Windows 10/11 x64
- 契约基线：`pluginApiVersion: 1`、`eventSchemaVersion: 1`（未额外声明 `minBaseVersion`，兼容同契约版本的所有底座；配合底座 `v1.2.10+` 可显示详情页 4 步引导）
- 订阅事件：`gift`、`guard`、`superchat`
- 权限声明：`network`

## 安装与在线热更新

- **在线安装 / 热更新**：在底座「插件」页直接点击「在线安装」或「热更新」。
- **离线导入 / 覆盖更新**：在底座「插件」页导入或更新 `srelm-leaf-simulator-v1.0.2-plugin.zip`。
- **常用页面地址**（默认端口 `17882`，端口冲突时自动顺延并上报 `browserSourceUrl`）：
  - OBS 浏览器源：`http://127.0.0.1:<端口>/`（可在插件详情页点击「复制 OBS 地址」）
  - 浏览器调试模式：`http://127.0.0.1:<端口>/?debug=1`（可在详情页点击「复制调试地址」）
  - 跳过游戏内新手教程：`http://127.0.0.1:<端口>/?tutorial=off`
- **可靠性说明**：`/api/events` 支持 SSE `id: <seq>` 与 5 分钟 / 256 条环形缓冲及 `Last-Event-ID` 补发，OBS 刷新或短时重连不漏礼物；`plugin` 模式下自动关闭 `POST /api/debug/event`。

## 配置项与运行数据目录

- 配置项（`configSchema`）：
  - `browserPort`：本地浏览器源端口（默认 `17882`，支持 `1024-65535`，修改保存后重启插件生效）。
- 运行时数据目录（`SRELM_PLUGIN_DATA_DIR`，即 `plugin-data/捡叶子模拟器/`）：
  - `config.json`：插件端口配置。
  - `game-state.json`：游戏进度存档、音频/白名单/着色器设置及自定义掉落规则元数据（启动时自动兼容迁移旧版浏览器 `localStorage` 数据，改端口或切换 OBS 不丢档）。
  - `drops/`：自定义礼物掉落图片资源（启动时自动同步与缓存迁移）。

## 本地开发、测试与构建

```powershell
# 1. 前端检查、单测与构建
Set-Location plugins\srelm-leaf\web
npm ci
npm run typecheck
npm test
npm run build

# 2. Go 后端测试与静态检查
Set-Location ..
go test -count=1 ./...
go vet ./...

# 3. 独立调试运行（不连接底座，可选指定数据目录）
go run ./cmd/srelm-leaf2 --standalone --port 17882 --data-dir .\local-data

# 4. 一键构建前端、Go 单文件与插件 ZIP
Set-Location ..\..
powershell -ExecutionPolicy Bypass -File plugins\srelm-leaf\scripts\build.ps1
```

产物输出至 `plugins/srelm-leaf/dist/捡叶子模拟器/` 与 `plugins/srelm-leaf/dist/捡叶子模拟器_v1.0.2.zip`。
