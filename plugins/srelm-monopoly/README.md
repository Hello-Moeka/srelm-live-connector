# 直播活动大富翁 (`srelm-monopoly`)

`直播活动大富翁` 是面向 `SrelmB站玩法连接器` 的双窗口棋盘互动插件，支持观众送礼/弹幕自动累加摇骰次数、5 套造型风格与 6 套配色预设、最高 60 格单/双圈螺旋棋盘自定义、观众头像三层本地代理缓存以及 OBS 透明浏览器源同步。

当前版本：`v1.0.6` · 稳定 ID (`name`)：`srelm-monopoly`

---

## 运行与兼容要求

| 项目 | 要求 / 基线 |
| --- | --- |
| 运行平台 | Windows 10 / 11 x64 |
| 契约基线 | `pluginApiVersion: 1` · `eventSchemaVersion: 1`（未声明 `minBaseVersion`，兼容同契约版本全部底座；推荐搭配底座 `v1.2.9+` 获取完整 `user.face` 头像透传、`v1.2.10+` 展示 4 步新手引导） |
| 订阅事件 | `gift`、`danmu` |
| 权限声明 | `network` |
| 技术栈 | Go `1.24`（`plugins/srelm-monopoly/plugin/go.mod`） + React `19` / TypeScript `5.7` / Vite `6.1`（内嵌 `embed.FS` 单文件交付） |

---

## 安装与双窗口入口

- **在线安装 / 热更新**：在底座「插件」页直接点击「在线安装」或「热更新」，支持不中断直播连接完成升级。
- **离线导入 / 覆盖更新**：在底座「插件」页导入或更新 `srelm-monopoly-v1.0.6-plugin.zip`（与 `Setup` / `bundle` 预装同源）。
- **双窗口访问地址**（默认端口 `17890`，仅监听 `127.0.0.1`）：
  - **主播操作控制台**：`http://127.0.0.1:<端口>/`（可在底座详情页点击「打开主播控制台」，或启用 `autoOpenControl` 自动弹出）；
  - **OBS 透明浏览器源**：`http://127.0.0.1:<端口>/?mode=overlay`（端口冲突时自动顺延，并将实际端口原子回写 `config.json` 同时在状态栏上报最新 `browserSourceUrl`）。

---

## 核心特性与宿主控制面

- **双窗口实时同步与棋盘算法**：主播控制台支持格子编辑、礼物/盲盒规则设置、手动摇骰或弹幕指令触发、外观切换与自定义字体上传；支持 `4~60` 格单/双圈螺旋自适应布局与二分撑满字号排版。
- **三层观众头像零破图链路**：优先读取底座透传 `user.face`（或主播自定义绑定头像），经插件本地同源代理 `/api/avatar/{uid}` 限流与磁盘缓存避免浏览器防盗链与跨域问题，加载失败自动兜底渐变首字徽章。
- **配置项与快捷操作**：
  - `browserPort`：本地 HTTP / SSE 服务端口（默认 `17890`，支持 `1024-65535`，修改保存后重启插件生效；发生顺延时自动回写持久化）；
  - `autoOpenControl`：启动插件时是否自动打开浏览器控制台（默认 `true`）；
  - 快捷操作：**打开主播控制台（`open-control-gui`）**、**清空当前对局进度（`reset-game`，需确认，保留棋盘与礼物规则）**；
  - 内置 4 步聚光灯新手引导（`onboarding.json`）。

---

## 数据目录与持久化机制

运行时数据全部写入 `SRELM_PLUGIN_DATA_DIR`（`plugin-data/srelm-monopoly/`）：

| 文件 | 作用与健壮性保障 |
| --- | --- |
| `config.json` | 插件端口与自动开窗配置（端口冲突自动顺延后原子回写，保留其余配置字段） |
| `monopoly-config.json` | 棋盘格子、礼物规则与外观配置（带 `schemaVersion` 与 `revision` 乐观锁，与对局进度拆分避免并发覆盖） |
| `monopoly-session.json` | 当前玩家位置、剩余摇骰次数、日志、摇骰记录及持久化 `seenEventIDs` 去重窗口 |
| `custom-font.bin` / `custom-font.json` | 控制台上传的自定义字体及元信息 |

- **原子写盘与损坏隔离**：所有持久化写入统一采用「临时文件 + `Sync` + `Rename`」；单文件损坏时自动备份为 `.corrupt-*.bak` 并上报日志后仅重置损坏部分；首次检测到旧版 `monopoly-state.json` 会自动拆分为双文件并备份为 `monopoly-state.json.migrated.bak`。

---

## 本地开发、测试与构建

```powershell
# 1. 前端类型检查与单元测试（在 plugins\srelm-monopoly\web 目录）
Set-Location plugins\srelm-monopoly\web
npm ci
npm run typecheck
npm test
npm run build

# 2. Go 后端测试与静态检查（在 plugins\srelm-monopoly\plugin 目录）
Set-Location ..\plugin
go test -count=1 ./...
go vet ./...

# 3. 在仓库根目录一键构建前端、单文件 EXE 与插件 ZIP
Set-Location ..\..\..
powershell -ExecutionPolicy Bypass -File .\plugins\srelm-monopoly\scripts\build-plugin.ps1
```

独立构建产物输出至 `plugins\srelm-monopoly\dist\srelm-monopoly\` 与 `plugins\srelm-monopoly\dist\srelm-monopoly-v1.0.6-plugin.zip`，并已纳入仓库根 `.\scripts\test-all.ps1`、`.\scripts\build-all.ps1` 与 `.\scripts\package-release.ps1`。

---

## 许可证与相关文档

- 许可证：遵循仓库根目录 [`LICENSE`](../../LICENSE)（`AGPL-3.0-only`）。
- 架构设计参考：[大富翁设计方案](./docs/DESIGN.md) · [插件开发规范](../../docs/PLUGIN-DEVELOPMENT-SPEC.md)
