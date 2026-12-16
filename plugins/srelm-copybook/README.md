# 鼠标写字帖 (`srelm-copybook`)

`鼠标写字帖` 是面向 `SrelmB站玩法连接器` 的互动写字插件。观众送出匹配规则的礼物、上舰或醒目留言（SC）后，系统自动为该观众建立字帖并定向采集其后续发送的弹幕拼接成文；主播在独立原生桌面写字窗口中用鼠标描红完成书写，并通过本地 WebSocket 实时投射到 OBS 浏览器源。

当前版本：`v1.0.0` · 稳定 ID (`name`)：`srelm-copybook`

> **构建归属说明**：本插件已纳入工作区统一全量测试（`scripts/test-all.ps1`）、全量构建打包（`scripts/build-all.ps1 -Package` / `Setup` / `bundle`）与发布清单，也可通过 `plugins/srelm-copybook/scripts/build-plugin.ps1` 单独构建。

---

## 运行与兼容要求

| 项目 | 要求 / 基线 |
| --- | --- |
| 运行平台 | Windows 10 / 11 x64（独立写字窗使用 WebView2 Runtime） |
| 契约基线 | `pluginApiVersion: 1` · `eventSchemaVersion: 1`（未声明 `minBaseVersion`，兼容同契约版本底座；搭配底座 `v1.2.10+` 展示 6 步新手引导） |
| 订阅事件 | `gift`、`danmu`、`guard`、`superchat`、`interact` |
| 权限声明 | `network` |
| 技术栈 | Go `1.26` + Wails `v2.10.1` + `gorilla/websocket`（`plugins/srelm-copybook/plugin/go.mod`） + React `19` / TypeScript `5.7` / Vite `6.1` / `hanzi-writer-data` / `jszip` |

---

## 核心特性

1. **礼后弹幕定向采集**：
   - 按底座 `eventRules` 规则为送礼/上舰/SC 观众创建字帖并分配目标字数；
   - 支持同人多条弹幕自动拼接、未封单前续礼自动叠加目标字数；
   - 送礼后尚未发送弹幕的空卡片自动排队不卡单（优先补位后续已有待写字的卡片）。
2. **智能字符清洗与笔画过滤（`filter.go`）**：
   - 自动剔除 B 站 `[表情]`、空白符、控制字符及 Emoji；
   - 保留常用汉字（可配置最大笔画上限 `10..30` 画，默认 `18` 画，超限生僻字剔除且不计入目标字数）、全/半角规范化后的英文字母 `A-Za-z` 与数字 `0-9`；
   - 保留中英文常见标点用于排版展示（连续标点最多保留 2 个防止刷屏），标点不计入目标字数且无需手写。
3. **严格按笔顺描红**：
   - 构建时打包离线 MakeMeAHanzi 9,574 汉字笔顺库（`strokedata/strokes.zip` 与 `stroke-counts.json`），提供绿点起笔与高亮虚影引导，并针对横折钩/竖弯钩优化了方向判定；英文字母/数字自动降级为轮廓描红。
4. **独立原生桌面写字窗 + 实时 OBS 横竖屏同步**：
   - 进程内拉起 Wails v2 WebView2 原生写字窗（关闭窗口仅隐藏，不中断后台采集）；
   - 支持窗口置顶切换、速度笔锋（快细慢粗）、自定义字体上传、历史作品回看与高清宣纸长图 PNG 导出；
   - OBS 浏览器源（`http://127.0.0.1:<端口>/?mode=overlay`）通过本地 WebSocket 实时同步笔顺底图与鼠标书写轨迹，支持**横屏完整版（推荐 `840×380`）**、**竖屏完整版（推荐 `400×680`）**与**紧凑单格版（推荐 `340×380`）**，以及透明背景 / 宣纸练字本双主题。

---

## 宿主控制面与新手引导

- **配置项（`configSchema`）**：
  - `browserPort`：OBS 浏览器源端口（默认 `17892`，支持 `1024-65535`，修改保存后重启插件生效；端口冲突时自动顺延并原子回写 `config.json`）；
  - `autoOpenWindow`：启动插件时是否自动弹出写字窗口（默认 `true`）。
- **快捷操作（`actions`）**：
  - **打开写字窗口（`open-window`）**、**切换窗口置顶（`toggle-topmost`）**、**清空当前队列（`clear-queue`，需确认，保留历史作品与规则配置）**。
- **实时状态看板（9 项字段）**：`browserSourceUrl`、`windowVisible`（已显示/已隐藏）、`judgeMode`（按笔顺描红/按轮廓描红）、`queueCount`、`collectingCount`、`pendingChars`、`completedChars`、`clients`、`events`。
- **可视化事件规则与引导**：接入底座 `eventRules`（`rules.json`），并与写字窗内的规则弹窗双向同步；内置 6 步聚光灯新手引导（`onboarding.json`）。

---

## 数据目录与持久化机制

运行时数据全部写入 `SRELM_PLUGIN_DATA_DIR`（`plugin-data/srelm-copybook/`）：

| 文件 | 作用 |
| --- | --- |
| `config.json` | 端口与自动开窗配置（端口冲突自动顺延后原子回写） |
| `rules.json` | 事件规则文档（与底座「事件规则」页及写字窗内规则面板双向互通） |
| `copybook-state.json` | 排队卡片、当前字帖、历史已完成作品与画笔/OBS 外观设置 |
| `custom-font.bin` / `custom-font.json` | 自定义上传字体文件及元信息 |

---

## 本地开发、测试与构建

```powershell
# 1. 安装前端依赖、生成离线汉字笔顺资源、类型检查与构建（在 plugins\srelm-copybook\web 目录）
Set-Location plugins\srelm-copybook\web
npm install
npm run typecheck
npm run build

# 2. Go 后端测试与双构建标签静态检查（在 plugins\srelm-copybook\plugin 目录）
Set-Location ..\plugin
go test -race -count=1 ./...
go vet ./...
go vet -tags desktop ./...

# 3. 在仓库根目录一键构建生产版单文件 EXE 与可导入插件 ZIP
Set-Location ..\..\..
powershell -ExecutionPolicy Bypass -File .\plugins\srelm-copybook\scripts\build-plugin.ps1
```

产物输出至 `plugins\srelm-copybook\dist\srelm-copybook\` 与 `plugins\srelm-copybook\dist\srelm-copybook-v1.0.0-plugin.zip`。

---

## 许可证与相关文档

- 许可证：遵循仓库根目录 [`LICENSE`](../../LICENSE)（`AGPL-3.0-only`）。
- 协议与规范：[stdio JSON Lines 协议](../../contracts/protocol.md) · [插件开发规范](../../docs/PLUGIN-DEVELOPMENT-SPEC.md) · [可视化事件规则手册](../../docs/EVENT-RULES.md)
