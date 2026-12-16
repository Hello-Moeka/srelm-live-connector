# Srelm 插件开发指南（人类开发者实战手册）

本指南带你在 Windows 10/11 x64 环境下，从最小示例出发完成一个生产级 Srelm 插件的开发、配置表单、事件规则、新手引导、本地 Web/OBS 服务集成、联调与打包发布。

所有硬性约束与边界以 [插件开发规范](./PLUGIN-DEVELOPMENT-SPEC.md) 和 [contracts/protocol.md](../contracts/protocol.md) 为准。

---

## 1. 环境准备与技术路线选择

### 1.1 推荐环境

- Windows 10 或 Windows 11 x64
- Go `1.26.5`（对应本仓库 `go.mod`）
- PowerShell 5.1 终端（如需构建内嵌 Web 前端，额外需要 Node.js）

### 1.2 实现方案选型

底座与插件完全通过 `stdin/stdout` JSON Lines 通信，**不提供也不允许反向引入底座内部包 `lockchain-base/internal/*`**。插件应建立自己独立的 `go.mod`：

- **纯后端原生交互插件（Go）**：如 `Srelm锁链整蛊`，单文件 `.exe` 交付，适合原生键鼠钩子、Win32 覆盖层、系统自动化。
- **Go + 内嵌前端（OBS 浏览器源 / 控制台网页）**：如 `直播间大富翁`、`捡叶子模拟器`，使用 Go `embed.FS` 将 React/Vue 编译产物打进单个 `.exe`，通过 `http://127.0.0.1:<port>` 提供浏览器源与交互界面。
- **Go + Wails 独立桌面窗 + OBS 同步**：如 `鼠标写字帖`，在插件自身进程内拉起独立 WebView2 桌面窗，同时通过本地 WebSocket 向 OBS 浏览器源同步画面。
- **其他语言（Rust / C# / C++ / Python / Node）**：需编译为原生可执行文件，或将自包含运行时与启动器一并打包在插件目录内。

---

## 2. 从最小可运行示例快速起步

工作区提供了零第三方依赖的 [minimal-plugin](./examples/minimal-plugin/README.md)，包含完整的 `plugin.json`、`go.mod`、`main.go` 和单元测试 `main_test.go`。

### 2.1 复制到独立测试目录并构建

```powershell
$repo = (Get-Location).Path
$work = Join-Path $env:TEMP "srelm-plugin-work"
$plugin = Join-Path $work "plugins\minimal-plugin"

New-Item -ItemType Directory -Force $plugin | Out-Null
Copy-Item -Recurse -Force ".\docs\examples\minimal-plugin\*" $plugin

Set-Location $plugin
go test -count=1 ./...
go vet ./...
go build -trimpath -ldflags="-s -w" -o ".\minimal-plugin.exe" .
```

### 2.2 使用 CLI 底座本地协议演练（`cmd/base -sim`）

```powershell
Set-Location $repo
go run .\cmd\base -dir $work -sim
```

预期输出：

```text
发现插件 1 个
插件 minimal-plugin 已就绪
模拟触发：发送 10 条混合事件
```

> **提示**：`cmd/base` 自 `v1.2.14` 起会与桌面端一致创建 `$work\plugin-data\minimal-plugin` 并注入 `SRELM_PLUGIN_DATA_DIR`，同时执行 `pluginApiVersion`、`eventSchemaVersion` 与 `minBaseVersion` 门禁校验。只有在完全脱离 `cmd/base` 和桌面端直接运行 `.exe` 时 `SRELM_PLUGIN_DATA_DIR` 才可能为空，插件代码应优雅回退到当前工作目录或内存默认值。

---

## 3. 核心协议骨架（Go 单写者 + Tolerant Reader）

一个健壮的插件主循环必须满足四个要点：
1. **单写者线程安全发送**：使用 `sync.Mutex` 或专用发送 channel 串行写入 `os.Stdout`，每次写完 `\n` 立即刷新；
2. **禁止在 `stdout` 打印杂项文本**：任何诊断信息走 `{"v":1,"type":"log",...}`；
3. **快速响应 `ping`**：收到 `ping` 立即回同 `id` 的 `pong`，绝不阻塞在业务处理之后；
4. **宽容读取（Tolerant Reader）**：解析 `event` / `user` / `data` 时**严禁调用 `DisallowUnknownFields()`**，确保底座新增可选字段（如 `user.face` 或未来扩展字段）时业务零丢弃。

最小核心循环示例：

```go
type ipcMessage struct {
	V       int             `json:"v"`
	Type    string          `json:"type"`
	ID      string          `json:"id,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

func runLoop(r io.Reader) {
	sendReady("r1")
	reader := bufio.NewReaderSize(r, 64*1024)
	for {
		line, err := reader.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			var msg ipcMessage
			if uerr := json.Unmarshal(line, &msg); uerr == nil && msg.V == 1 {
				switch msg.Type {
				case "hello":
					// 可记录 base 版本用于诊断，不要拒载高版本底座
				case "ping":
					sendPong(msg.ID)
				case "event":
					handleEvent(msg.Payload) // 忽略未知字段，幂等处理
				case "command":
					handleCommand(msg.ID, msg.Payload) // 务必复用 msg.ID 回复 action
				case "shutdown":
					flushAllState() // 在 2s 宽限内落盘并退出
					return
				}
			}
		}
		if err != nil {
			flushAllState()
			return
		}
	}
}
```

---

## 4. 按需接入宿主通用 UI 能力

### 4.1 声明配置表单与 8 种 UI 扩展（`configSchema`）

宿主根据 `plugin.json` 的 `configSchema` 自动渲染表单并原子写入 `<SRELM_PLUGIN_DATA_DIR>/config.json`，随后下发 `configReloadCommand`：

```json
{
  "configSchema": {
    "type": "object",
    "required": ["mode", "browserPort"],
    "properties": {
      "mode": {
        "type": "string",
        "title": "展示模式",
        "x-order": 10,
        "enum": ["overlay", "window"],
        "x-enumLabels": { "overlay": "仅浏览器源", "window": "窗口跟随" },
        "default": "overlay"
      },
      "targetTitle": {
        "type": "string",
        "title": "目标窗口",
        "x-order": 20,
        "x-showWhen": { "mode": ["window"] },
        "x-optionsCommand": "scan-windows"
      },
      "hotKey": {
        "type": "string",
        "title": "快捷键",
        "x-order": 30,
        "x-keyCapture": true,
        "default": "F12"
      },
      "browserPort": {
        "type": "string",
        "title": "浏览器源端口",
        "x-order": 40,
        "default": "17900",
        "pattern": "^[0-9]{1,5}$",
        "x-copyTitle": "OBS 透明画布地址",
        "x-copyUrlTemplate": "http://127.0.0.1:{browserPort}/?token={apiToken}"
      },
      "apiToken": {
        "type": "string",
        "title": "本地访问密钥",
        "x-order": 50,
        "x-secret": true,
        "default": ""
      }
    }
  },
  "configReloadCommand": "reload-config"
}
```

### 4.2 响应动态选项扫描（`x-optionsCommand`）

用户在界面点击“扫描”时，宿主发送 `{"v":1,"type":"command","id":"options:...","payload":{"cmd":"scan-windows"}}` 并等待 `8s`。插件必须用相同 `id` 回复：

```json
{
  "v": 1,
  "type": "action",
  "id": "options:...",
  "payload": {
    "options": {
      "targetTitle": ["记事本", "Minecraft 1.21"]
    }
  }
}
```

### 4.3 快捷操作按钮与状态节流上报（`actions` + `status.fields`）

```json
{
  "actions": [
    { "id": "open-panel", "label": "打开控制台" },
    {
      "id": "set-score",
      "label": "设置积分",
      "input": { "type": "integer", "label": "目标积分", "min": 0, "max": 999999 }
    },
    { "id": "reset", "label": "清空进度", "confirm": true }
  ],
  "status": {
    "fields": [
      { "key": "score", "label": "当前积分" },
      { "key": "browserSourceUrl", "label": "OBS 地址" },
      { "key": "state", "label": "运行态", "values": { "ready": "运行中", "paused": "已暂停" } }
    ]
  }
}
```

- 高频事件期间，建议参考 `捡叶子模拟器` 使用 **200ms Leading + Trailing 状态节流**合并上报，避免状态回包挤占通道；
- 单插件状态总计不超过 **64 个键 / 64 KiB**。

### 4.4 接入可视化事件规则（`eventRules`）

只需在 `plugin.json` 声明 `eventRules`（见 [EVENT-RULES.md](./EVENT-RULES.md)），并处理 `reload-rules`（读取 `rules.json` 返回 `{"eventRules":{"ok":true}}`）和 `test-rules`（纯内存调用求值逻辑、返回 `{"result": ...}`，**严禁改动真实状态**）。

### 4.5 接入可编辑文件（`editableFiles`）

用于暴露数据目录内的纯文本或 JSON 词库/配置（限制 `<= 2 MiB`）：

```json
{
  "editableFiles": [
    {
      "path": "words.json",
      "label": "自定义词库",
      "description": "保存后热重载词库",
      "reloadCommand": "reload-words"
    }
  ]
}
```

### 4.6 编写新手引导（`onboarding.json`）

在插件根目录放置 `onboarding.json`，`targetId` 使用底座预置锚点（详情见 [PLUGIN-DEVELOPMENT-SPEC.md](./PLUGIN-DEVELOPMENT-SPEC.md#3-新手引导侧车onboardingjson)）：

```json
{
  "version": 1,
  "badge": "快速上手",
  "title": "3 步开始使用",
  "steps": [
    {
      "id": "status",
      "tab": "overview",
      "targetId": "plugin-status-panel",
      "title": "查看实时状态与地址",
      "content": "在这里确认插件已连接并复制浏览器源地址。",
      "preferredSide": "bottom"
    },
    {
      "id": "port",
      "tab": "config",
      "targetId": "config-field-browserPort",
      "title": "配置监听端口",
      "content": "修改端口后点击保存并重启插件生效。",
      "preferredSide": "top"
    }
  ]
}
```

---

## 5. 本地 Web / OBS 浏览器源与持久化最佳实践

如果插件包含内置 Web 服务或复杂状态持久化，请遵循官方插件沉淀的四条工程模式：

1. **回环监听与端口顺延自动回写**：
   - 仅监听 `127.0.0.1:<port>`；
   - 若端口被占用自动顺延到下一个可用端口，**顺延后立即把新端口原子回写至 `SRELM_PLUGIN_DATA_DIR/config.json`**，同时通过 `action` 状态上报 `browserSourceUrl`（底座的 `x-copyUrlTemplate` 卡片会优先展示状态中的 `browserSourceUrl`）。
2. **SSE 断线补发**：
   - 若前端/OBS 通过 SSE 消费直播事件，建议参考 `srelm-leaf` 携带 `id: <seq>` 并维护短时间环形事件缓冲（如 5 分钟 / 256 条），支持 `Last-Event-ID` 断线重连补发，防止 OBS 刷新丢事件。
3. **原子落盘与损坏隔离**：
   - 使用“写同目录 `.tmp` → `Sync` → `os.Rename`”原子写文件；
   - 主函数增加 `defer flushState()`，防止通道异常关闭丢失防抖窗口内的数据；
   - 解析持久化 JSON 失败或遇到未知主版本时，先重命名为 `<file>.corrupt-<时间戳>.bak` 并通过 `log` 通知用户，再回退干净默认状态。
4. **配置与对局会话分离**：
   - 长期静态配置（棋盘/样式/规则）与高频实时状态（积分/玩家队列/事件去重 ID 窗口）拆分成独立文件，避免控制台保存外观时覆盖直播事件产生的计数并发写入。

---

## 6. 桌面端验证与打包发布

1. **打包 ZIP**：将 `plugin.json`、`onboarding.json`（如有）、`<name>.exe` 及必要资源放入单个根目录打包：

   ```powershell
   $pkgRoot = Join-Path $env:TEMP "srelm-pkg\my-plugin"
   New-Item -ItemType Directory -Force $pkgRoot | Out-Null
   Copy-Item ".\plugin.json", ".\onboarding.json", ".\my-plugin.exe", ".\README.md" $pkgRoot
   Compress-Archive -Path $pkgRoot -DestinationPath (Join-Path $env:TEMP "my-plugin-v1.0.0-plugin.zip") -Force
   ```

2. 打开 `SrelmB站玩法连接器.exe` → **插件** → **导入 ZIP**，逐项验证：
   - 若 `plugin.json` 声明了 `minBaseVersion` 且高于当前底座，应明确拒绝导入；
   - 导入成功默认停用，启用并启动后无黑框弹出；
   - 首次进入详情页自动展示 `onboarding.json` 聚光灯引导；
   - 修改配置并保存、点击操作按钮、使用**模拟触发**发送 5 类事件并确认状态实时更新；
   - 准备更高版本号（如 `1.0.1`）包执行**更新 ZIP**，确认 `plugin-data/<name>` 数据完整保留；
   - 测试卸载功能，确认插件目录与数据目录被安全清理。

---

## 7. 高频排错对照表

| 现象 | 优先排查项 |
| --- | --- |
| 底座插件列表未显示或报错 | 目录名是否与 `plugin.json` 的 `name` 完全一致；是否含未知顶层字段或 `minBaseVersion` 格式非 `x.y.z`；目录或文件是否为 NTFS 联接点/符号链接 |
| 启动报“找不到入口文件” | `entry.command[0]` 是否指向插件目录内存在的常规相对路径文件（严禁写 `python` / `node` / 绝对路径） |
| 启动 5s 超时 | 是否在收到 `hello` 前阻塞等待网络/人工操作；`stdout` 是否被普通 `fmt.Println` 污染 |
| 运行约 30s 后失联被杀 | 主循环是否在事件/IO 上阻塞导致未能及时回复 `ping` 同 `id` 的 `pong` |
| 真实直播间收不到某类事件 | `subscribe` 是否声明了该事件；插件入站反序列化是否误开了 `DisallowUnknownFields()` 导致遇到 `user.face` 丢包 |
| 扫描选项 / 规则保存超时（8s） | `action` 响应是否原样复用了请求信封的 `id` |
| 端口冲突重启后浏览器源地址失效 | 端口顺延后是否将新端口回写到 `config.json` 并上报 `browserSourceUrl` |
