# 我爱捡叶子 (`捡叶子模拟器`)

`我爱捡叶子` 是面向 `SrelmB站玩法连接器` 的交互式挂机掉落玩法插件（规格详情见 [REA_SPEC.md](./docs/REA_SPEC.md)），将直播间的礼物、上舰与醒目留言（SC）实时转化为游戏内叶片掉落、4 类特殊叶连锁、25 节点技能树升级、扎袋 QTE 结算与自定义礼物图鉴掉落，并通过本地浏览器源与 OBS 呈现。

当前版本：`v1.0.16` · 稳定 ID (`name`)：`捡叶子模拟器`

> [!TIP]
> **新手主播零基础入门**：请先阅读 [我爱捡叶子 · 新手图文手册](../../docs/manuals/03-我爱捡叶子-新手图文手册.md)（含 **OBS Studio** 与 **哔哩哔哩直播姬【高级设置】填写 `1920×1080`** 实机图解，注意只有付费礼物、上舰和 SC 会掉叶）。

---

## 运行与兼容要求

| 项目 | 要求 / 基线 |
| --- | --- |
| 运行平台 | Windows 10 / 11 x64 |
| 契约基线 | `pluginApiVersion: 1` · `eventSchemaVersion: 1`（未声明 `minBaseVersion`，兼容同契约版本全部底座；搭配底座 `v1.2.10+` 展示 4 步新手引导） |
| 订阅事件 | `gift`、`guard`、`superchat` |
| 权限声明 | `network` |
| 技术栈 | Go `1.26`（`plugins/srelm-leaf/go.mod`） + Vue `3.5` / PixiJS `8.9` / `break_eternity.js` / TypeScript `5.8` / Vite `6.2`（内嵌 `embed.FS` 单文件交付） |

---

## 安装与访问入口

- **在线安装 / 热更新**：在底座「插件」页直接点击「在线安装」或「热更新」。
- **离线导入 / 覆盖更新**：在底座「插件」页导入或更新统一发布包 `srelm-leaf-simulator-v1.0.16-plugin.zip`（独立脚本产物为 `捡叶子模拟器_v1.0.16.zip`）。
- **常用页面地址**（默认端口 `17882`，仅监听 `127.0.0.1`，URL 自动附带本地持久化固定 Token）：
  - **OBS 浏览器源**：`http://127.0.0.1:<端口>/?token=<browserToken>`（可在底座详情页点击「复制直播画面地址（OBS / 直播姬）」；保持 100% 透明背景与零多余悬浮条）；
  - **浏览器操控页**：`http://127.0.0.1:<端口>/?mode=control&token=<browserToken>`（可在底座详情页点击「打开游戏操作网页」直接启动；附带深色/透明格背景切换、调整 HUD、本页静音与实时同步 OBS）；
  - **浏览器调试模式**：`http://127.0.0.1:<端口>/?debug=1&token=<browserToken>`（可在详情页点击「复制试玩测试地址」）；
  - **跳过游戏内新手教程**：`http://127.0.0.1:<端口>/?tutorial=off&token=<browserToken>`。

> 端口被本机其他进程占用时，插件会自动向上顺延可用端口，并将实际端口原子回写至 `SRELM_PLUGIN_DATA_DIR/config.json`，同时在状态栏上报最新 `browserSourceUrl`。

---

## 核心特性与近期优化（至 `v1.0.16`）

- **零基础文案与图文引导升级（v1.0.16）**：全面重构用户端配置项、设置面板与新手教程文案，补充 OBS Studio 与哔哩哔哩直播姬【高级设置】宽高（`1920×1080`）指引及零基础图文手册。

- **浏览器操控栏移至顶部居中（v1.0.15）**：将 `?mode=control` 操控页面的快捷操控栏从底部居中移至顶部居中，避免遮挡底部堆积树叶、袋子与抛袋 QTE 区域；进入「调整 HUD」编辑态时自动隐藏操控栏以防与顶部编辑工具条重叠，收起态缩减内边距并降低不透明度（悬停恢复）。

- **近 10 分钟平均速度与预计完成时间（v1.0.14）**：在左侧采录进度卡片底部新增「近10分均速」与「预计完成」实时行（按 600 秒滚动窗口统计真实扣减的树叶数量，前 10 分钟按实际活跃时长计算避免热身期失真，跟随 HUD 字体缩放等比适配）；左下角原有 1 秒瞬时速率指示器保持不变；`SaveDataV3` 新增可选字段 `paceWindow` 与 `remainingLeaves` 用于重启恢复及跨端同步，后端同步解析并在底座插件状态看板实时上报 `avgSpeed` 与 `eta`。

- **自定义游戏指针置顶修复（v1.0.13）**：将游戏内白色圆点指针 `CursorFX` 从 PixiJS `<canvas>`（`z-index: 0`）迁移为高层级 DOM 覆层（`.leaf-cursor-dot`，`z-index: 50`），确保经过 HUD 卡片区域时指针始终显示在 HUD 上方；悬停在可交互 DOM 控件（如「图鉴升级」按钮、`⋮⋮` 拖动手柄、操控栏等）时自动隐藏圆点，避免双指针重叠。

- **HUD 可移动与字体缩放 + 浏览器操控页 + 底座重置所有数据（v1.0.12）**：
  - **HUD 自由拖拽定位**：采录进度栏、金币/操作栏、拾取速率卡片均支持拖动定位（平时可按住卡片右上/侧边 `⋮⋮` 把手直接拖动，也可在「馆藏设置 → HUD 布局与字体设置」点击「拖拽调整 HUD 位置」进入可视化编辑态）；支持「锁定 HUD 位置」与「重置 HUD 位置」，坐标按归一化比例持久化并实时同步至 OBS；
  - **HUD 字体大小调节**：设置页与编辑工具条支持 `70%–180%` 连续缩放与 `85% / 100% / 125% / 150%` 快捷预设，全量 HUD 元素等比缩放；
  - **浏览器操控模式（`?mode=control`）**：底座新增「在浏览器中打开」快捷操作与 `controlUrl` 状态字段，在系统默认浏览器中直接拾取树叶、结算、升级与调整 HUD，无需打开 OBS「交互」窗口；操控页附带可收起快捷栏（深色草本底/透明棋盘格切换、调整 HUD、本页静音），操作进度实时防抖同步至 OBS；
  - **底座「重置所有数据」**：底座新增需二次确认的「重置所有数据」操作，原子清空存档、技能等级、贡献榜、设置偏好、HUD 布局、待补发队列、`drops/` 自定义掉落图片及 `.prev.bak` 备份，单调递增 `resetRevision` 并通过 SSE 广播通知在线与离线重启客户端同步清空（防旧数据回传复活），同时保留 `config.json` 端口与访问链接不变。

- **计费事件精确过滤与持久化恢复升级（v1.0.11）**：修复点赞/弹幕/互动/系统及 0 元免费礼物误计入状态看板事件数的问题，仅由有效计费的 `gift`（总价 `> 0`）、`superchat`（金额 `> 0`）与 `guard`（金额 `> 0`）触发掉落；新增 `pending-events.json` 持久化补发队列与 `game-state.json` `.prev.bak` 损坏回写恢复，设置面板顶部增加 4 态同步徽标与未添加标签草稿提醒。

- **全量审计安全与多端协同加固（v1.0.10）**：新增单写主控交互租约（`30s` TTL）与 `SaveDataV3.seenEventIds` 持久化去重水位，防止浏览器与 OBS 同开时相互覆盖与重连重复计分；会话 Cookie 按端口隔离并改为 HMAC-SHA256 派生只读值（不直接存放 `writeToken`），`/api/*` 阻断跨端口 `same-site` 与端口不符 `Origin`，放行外部链接携带 `?token=` 的顶层导航；SSE `id` 加入进程 `bootID` 前缀并按实际投递成功数标记 `delivered`；`config.json` 损坏重命名隔离自愈；收敛自定义掉落物图片校验白名单拒绝 `image/x-icon`；修复教程叶跳过 `onScreen` 下溢、缩略图 `ObjectURL` 泄漏与高价值状态 `500ms` 防抖落盘。

- **自定义贴图掉落规则升级与同步修复（v1.0.9）**：新增「与内置树叶的掉落关系」三档切换（默认「命中时替换内置叶」，可选「与内置树叶混掉」「完全关闭内置叶」）；修复上传/删除后未立即刷盘导致的刷新丢配置、`pollDropTextures` 吞版本与跨端 `state_sync` 纹理未就绪退化竞态、Windows 下空 MIME 图片静默忽略与 `<input>` 冒泡、跨端删除后 IndexedDB 残留以及调试面板「投放特殊叶」忽略自定义贴图池的问题；后端支持无 `Content-Type` 时按魔数识别 AVIF。

- **统一本地持久化固定 URL Token（v1.0.8）**：首次启动随机生成高熵 `browserToken` 并原子持久化至 `SRELM_PLUGIN_DATA_DIR/config.json`，重启保持不变；首次访问自动下发 30 天 HttpOnly Session Cookie（v1.0.10 起升级为按端口隔离的 HMAC-SHA256 只读派生会话 Cookie）供静态资源与 SSE 复用，写操作仍强制显式 `X-Srelm-Token` 防 CSRF。

- **品牌展示升级（v1.0.7）**：展示名由「捡叶子模拟器」更新为「我爱捡叶子」（`displayName`、前端标题与新手引导文案同步升级，稳定 ID `name` 与 `plugin-data/捡叶子模拟器/` 保持不变，无缝继承既有存档）。

- **高频掉落与视觉表现（v1.0.6）**：25 节点技能树、普通/金叶/带电/爆炸 4 类树叶与连锁效果；采用特殊叶合批渲染与快照缓存优化后端与渲染管线。
- **高可靠 SSE 事件补发与防重生（v1.0.5）**：`/api/events` 支持 SSE `id: <seq>` 与 `5 分钟 / 256 条` 环形缓冲及 `Last-Event-ID` 断线补发，OBS 刷新或短时重连不漏礼物；`v1.0.5` 修复状态同步时已结算满袋重新生成的问题；`plugin` 运行模式下自动禁用 `POST /api/debug/event`。
- **宿主集成与引导**：
  - 配置项：`browserPort`（默认 `17882`，支持 `1024-65535`）；
  - 快捷操作：**打开游戏操作网页（`open-browser`）**、**复制直播画面地址（OBS / 直播姬）（`copy-obs-url`）**、**复制试玩测试地址（`copy-debug-url`）**、**清空存档重新开始（`reset-all-data`，二次确认）**；
  - 状态看板：展示事件数、页面连接、游戏实例（已连接/等待页面）、最近事件、丢弃数、近10分均速、预计完成、本机端口、浏览器源地址与浏览器操控地址（内部采用 Leading+Trailing 节流上报）；
  - 内置 4 步聚光灯新手引导（`onboarding.json`）。

---

## 数据目录与持久化机制

运行时数据全部写入 `SRELM_PLUGIN_DATA_DIR`（`plugin-data/捡叶子模拟器/`）：

| 文件 / 目录 | 作用与健壮性保障 |
| --- | --- |
| `config.json` | 浏览器源端口配置（端口顺延时自动原子回写，保留其余字段） |
| `game-state.json` | 游戏进度存档、音频/白名单/着色器设置及自定义掉落规则元数据（原子双写保留 `.prev.bak`；主文件损坏时自动隔离为 `.corrupt-*.bak` 并从 `.prev.bak` 恢复且回写主路径；启动时兼容迁移旧版浏览器 `localStorage` 数据） |
| `pending-events.json` | 待确认的计费事件持久化队列（最多 256 条、24h TTL，L2 防抖 + 15s 重试 + 退出刷盘，支持 `.prev.bak` 恢复与 SSE 重连补发；前端依据 `seenEventIds` 确认清理） |
| `drops/` | 自定义礼物掉落图片资源（启动时自动同步与缓存迁移） |

> **触发事件范围说明**：本插件仅由有效计费的 `gift`（总价 `> 0`）、`superchat`（金额 `> 0`）与 `guard`（金额 `> 0`）事件触发掉落；`danmu`、`interact`（点赞/入场/关注/分享）、`system` 与 0 元免费礼物均静默忽略，不计入状态看板的「事件数」或「丢弃数」。设置面板顶部内置 4 态同步状态徽标（保存中 / 已自动保存 / 保存失败·点击重试），并对未加入标签列表的输入草稿显示提醒。

---

## 本地开发、测试与构建

```powershell
# 1. 前端类型检查、Vitest 单元测试与构建（在 plugins\srelm-leaf\web 目录）
Set-Location plugins\srelm-leaf\web
npm ci
npm run typecheck
npm test
npm run build

# 2. Go 后端测试与静态检查（在 plugins\srelm-leaf 目录）
Set-Location ..
go test -count=1 ./...
go vet ./...

# 3. 独立调试运行（不连接底座，可选指定数据目录）
go run ./cmd/srelm-leaf2 --standalone --port 17882 --data-dir .\local-data

# 4. 在仓库根目录一键构建前端、Go 单文件与独立插件 ZIP
Set-Location ..\..
powershell -ExecutionPolicy Bypass -File .\plugins\srelm-leaf\scripts\build.ps1
```

独立构建产物输出至 `plugins\srelm-leaf\dist\捡叶子模拟器\` 与 `plugins\srelm-leaf\dist\捡叶子模拟器_v1.0.16.zip`，并已纳入仓库根 `.\scripts\test-all.ps1`、`.\scripts\build-all.ps1` 与 `.\scripts\package-release.ps1`（生成统一发布包 `dist\srelm-leaf-simulator-v1.0.16-plugin.zip`）。

---

## 许可证与相关文档

- 代码许可证：遵循仓库根目录 [`LICENSE`](../../LICENSE)（`AGPL-3.0-only`）。
- 资产来源与再分发说明：插件内置美术贴图与音效资产由 `scripts/extract_assets.mjs` 从原参考归档提取并用于本地直播互动演示；向公开仓库或外部渠道再分发打包产物前，请项目维护者核查并确认相应美术与音效素材具备合法再分发授权。
- 规格与规范：[REA 逆向与复刻规格](./docs/REA_SPEC.md) · [插件开发规范](../../docs/PLUGIN-DEVELOPMENT-SPEC.md)
