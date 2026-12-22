# 数字炸弹 (`数字炸弹`)

> 面向 `SrelmB站玩法连接器` 的纯网页互动数字炸弹插件：支持主播鼠标点选 + 观众弹幕自动报名与猜数、7 种消除模式、6 套主题与自定义配色、透明 OBS 浏览器源，以及通过 **`https://bomb.app.srelm.cn`** 直接分享链接加入的多主播联机大厅。

当前版本：`v1.0.5`（测试版）· 稳定 ID (`name`)：`数字炸弹`

> [!TIP]
> **新手主播零基础入门**：请先阅读 [数字炸弹 · 新手图文手册](../../docs/manuals/04-数字炸弹-新手图文手册.md)（含 **OBS Studio** 与 **哔哩哔哩直播姬【高级设置】填写竖版 `380×560` / 小横 `480×360` / 挂件 `540×310`** 实机图解）。

## 技术栈

| 领域 | 技术选型 |
| --- | --- |
| 插件协议与本地服务 | Go `1.26`（独立 `go.mod`，纯标准库 + `gorilla/websocket` + `golang.org/x/sys`，零反向依赖底座内部包） |
| 网页控制台 / 联机大厅 / OBS 源 | React `18.2` + TypeScript `5.8` + Vite `6.4` + Lucide（`embed.FS` 内嵌单文件，同时供本地插件与云端服务端复用） |
| 云端联机房间服务端 | `cmd/srelm-bomb-server`（宝塔「网站 → Go项目」`srelm_bomb` + Nginx WSS 反代，托管 `https://bomb.app.srelm.cn`） |

## 核心功能

- **零基础文案与图文引导升级（v1.0.5）**：全面重构用户端配置项、控制台、联机大厅与交互式新手向导文案，补充 OBS Studio 与哔哩哔哩直播姬【高级设置】宽高指引（竖版 `380×560` / 小横 `480×360` / 挂件 `540×310`）及零基础图文手册。
- **双端新手向导**：网页控制台首次打开自动弹出 **6 步交互式聚光灯新手向导**（点击顶栏 `?` 按钮可随时重播，支持键盘 `Esc` / 左右键切换）；云端联机大厅内置 **30 秒快速上手** 速览弹层；底座详情页集成 5 步 `onboarding.json` 使用引导（OBS 透明源绝不弹出向导）。
- **纯网页架构，一键分享加入**：去掉厚重桌面 GUI，改用同一套 React 网页端。其他主播无需安装插件或底座，打开房主分享的 **`https://bomb.app.srelm.cn/?room=<房间码>`** 即可加入同局；已安装底座的主播在本地控制台连入同一房间，即可将自己直播间的观众弹幕无缝同步进同一局。
- **主播控场报名 + 弹幕自动点选**：报名开启与停止完全由主播手动控制（无倒计时）；观众发送口令（默认 `加入`、`参加`、`1`，可热重载自定义）自动入列；主播用鼠标点击棋盘格，轮到观众时发送数字弹幕（支持全角数字与 `选 50` / `#50` 等常见前缀）自动落子。
- **7 种消除模式 + 可叠加修饰**：
  - `standard`（标准正序）、`diagonal`（斜向消除 `/`、`\`、`轮流交替`，每次收敛削去紧贴切线的安全斜带）、`cross`（十字象限，每次随机清空 1 个安全象限或安全射线）、`line`（整行整列，无雷时仅清空其中 1 条安全行/列）、`spiral`（螺旋路径）、`snake`（蛇形路径）、`radar`（冷热雷达，仅消除点击格本身，并用红/橙/蓝/灰四档纯色提示大致冷热，不泄漏精确距离数字）。
  - 支持**乱序数字排布**、**1~5 颗多雷**与**踩中一颗后继续对局**。
- **双套可切换 UI + 紧凑小卡片布局**：默认内置两套实时同步（浏览器控制台与 OBS 源联动）的视觉风格：
  - **`glass`（精致桌游毛玻璃）**：薄荷海盐瓷感圆角卡片 + 实体 3D 键帽（含凹陷消除与紧张度进度条），耐看不刺眼；
  - **`minimal`（悬浮极简视窗）**：去底框透出直播画面，已消除格自动隐形、大号范围数字高对比显示，最小遮挡直播画面。
- **6 主题预设 + 自定义配色 + 紧凑 OBS 源**：支持 `薄荷海盐` / `樱桃糖霜` / `瑞士墨白` / `复古街机` / `深海星夜` / `赛博葡萄` 与全色槽自定义 + 底板不透明度；浏览器控制台采用居中紧凑竖版卡片 + 可收起侧抽屉，OBS 透明浏览器源提供竖版 `3:4`（推荐 `380×560`）、小横 `4:3`（`480×360`）、挂件 `16:9`（`540×310`），均锁定正方形棋盘不拉伸变形，且云端提供只读旁观源 **`https://bomb.app.srelm.cn/overlay?room=<房间码>&layout=portrait|landscape|compact&style=glass|minimal`**（不占玩家席位）。
- **本地安全与健壮性**：仅监听 `127.0.0.1`（默认端口 `17884`，冲突自动顺延并回写 `config.json`）、持久化高熵 `browserToken` + 按端口隔离的只读 HttpOnly 会话 Cookie、写操作强制显式 `X-Srelm-Token`、SSE `Last-Event-ID` 补发；`config.json` / `settings.json` 原子落盘并隔离损坏文件为 `.corrupt-*.bak`。

## 运行与兼容要求

| 项目 | 要求 / 基线 |
| --- | --- |
| 运行平台 | Windows 10 / 11 x64（无黑框后台子进程 + 默认浏览器打开控制台） |
| 契约基线 | `pluginApiVersion: 1` · `eventSchemaVersion: 1`（未声明 `minBaseVersion`，兼容同契约版本全部底座） |
| 订阅事件 | `danmu` |
| 权限声明 | `network` |

## 访问入口与数据目录

- **在线联机大厅（免安装分享）**：`https://bomb.app.srelm.cn`（邀请链接 `https://bomb.app.srelm.cn/?room=<房间码>`）
- **云端房间 OBS 源（免安装）**：`https://bomb.app.srelm.cn/overlay?room=<房间码>&layout=portrait|landscape|compact&style=glass|minimal`
- **本地网页控制台**：`http://127.0.0.1:<端口>/control?token=<browserToken>`
- **本地 OBS 浏览器源**：`http://127.0.0.1:<端口>/overlay?token=<browserToken>`
- **持久化数据**（`SRELM_PLUGIN_DATA_DIR`，即 `plugin-data/数字炸弹/`）：
  - `config.json`：本地端口与令牌配置（端口顺延自动原子回写）；
  - `settings.json`：模式、主题、配色、口令等规则与外观设置（原子双写保留 `.prev.bak`）；控制台数值/文本/配色输入采用 300ms 防抖与 `beforeunload`/`visibilitychange` `keepalive` 补刷，抽屉顶部展示 4 态同步徽标（保存中 / 已自动保存 / 保存失败·点击重试）；
  - `session.json`：单机对局实时进度与事件去重快照（L1 变更立即落盘 + 15s 失败重试 + 退出刷盘；主文件损坏时自动隔离并从 `.prev.bak` 恢复且回写主路径，重启无缝恢复当前单机局）。

## 本地开发、测试与构建

```powershell
# 1. 前端依赖、类型检查、单元测试与构建（在 plugins\srelm-bomb\web）
Set-Location plugins\srelm-bomb\web
npm ci
npm run typecheck
npm test
npm run build

# 2. Go 静态检查与竞态测试（在 plugins\srelm-bomb）
Set-Location ..
go vet ./...
go test -race -count=1 ./...

# 3. 构建插件与联机服务端产物（在仓库根目录）
powershell -ExecutionPolicy Bypass -File .\plugins\srelm-bomb\scripts\build.ps1
powershell -ExecutionPolicy Bypass -File .\plugins\srelm-bomb\scripts\build-server.ps1
```

## 服务端宝塔部署模板

仓库内置 [deploy/start-baota.sh](./deploy/start-baota.sh)、[deploy/nginx-bomb.app.srelm.cn.conf](./deploy/nginx-bomb.app.srelm.cn.conf) 与可选 [deploy/srelm-bomb-server.service](./deploy/srelm-bomb-server.service)，不包含任何私有服务器 IP 或密钥。服务端支持通过环境变量 `SRELM_BOMB_SERVER_SECRET=`（或 `--room-secret`）开启可选房间共享密钥。

## 安全与许可

- 未引爆炸弹位置绝不出现在公开 `StateSnapshot` 中，仅在引爆后揭晓。
- 独立 `plugin` 模式下自动禁用调试弹幕接口 `/api/debug/danmu`。
- 遵循仓库根目录 [`LICENSE`](../../LICENSE)（`AGPL-3.0-only`）。
