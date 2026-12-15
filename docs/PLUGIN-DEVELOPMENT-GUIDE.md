<!-- generated-by: gsd-doc-writer -->
# Srelm 插件开发指南

这份指南把插件从空目录带到可导入、可运行、可验收的安装包。规范中的硬约束以[插件开发规范](./PLUGIN-DEVELOPMENT-SPEC.md)为准。

## 1. 准备环境

开发 Srelm 插件建议使用：

- Windows 10/11 x64。
- Go `1.26.5` 或项目当前 `go.mod` 要求的版本。
- 能运行 `go`、`go test` 和 `go vet` 的终端。

如果只做插件联调，不需要构建桌面前端。如果需要使用本仓库的 `cmd/base` 做本地协议演练，直接在仓库根目录执行命令即可。

## 2. 选择实现方式

当前宿主没有独立的公开 SDK。`internal/ipc` 只供本仓库内部包使用，外部插件不应依赖它。

可选方案：

- **Go**：推荐，能直接编译为 Windows 单文件，示例和现有 `_echo-go` 都可用。
- **C/C++、Rust、C# 等**：同样只需实现 stdio JSON Lines 协议。
- **解释型语言**：必须先提供插件目录内的本机启动器或打包运行时。`entry.command[0]` 不会从 `PATH` 查找 `python`、`node` 或其他系统命令。

## 3. 从最小示例开始

复制[最小可运行示例](./examples/minimal-plugin/README.md)到临时工作目录：

```powershell
$work = Join-Path $env:TEMP "srelm-plugin-work"
$plugin = Join-Path $work "plugins\minimal-plugin"

New-Item -ItemType Directory -Force $plugin | Out-Null
Copy-Item -Recurse -Force ".\docs\examples\minimal-plugin\*" $plugin
```

示例目录包含：

```text
minimal-plugin/
  plugin.json
  go.mod
  main.go
  README.md
```

示例的 `plugin.json` 说明了四个最容易出错的地方：

1. `name` 与目录名一致。
2. 两个契约版本都显式写为 `1`。
3. 入口程序是插件目录内的 `minimal-plugin.exe`。
4. 只订阅 `danmu` 和 `gift`。

5. **可选 `minBaseVersion` 与 `onboarding.json`**：如果插件依赖某个底座新增能力（例如 `v1.2.9+` 的 `user.face` 头像透传或 `v1.2.10+` 的 `onboarding.json` 新手引导），可在 `plugin.json` 中声明 `"minBaseVersion": "x.y.z"`；若省略则兼容所有 `pluginApiVersion=1` / `eventSchemaVersion=1` 的底座。若提供 `onboarding.json`，请对照 `contracts/onboarding.schema.json` 校验字段。

## 4. 实现最小协议循环

一个插件至少需要完成以下动作（**解析底座消息与事件时务必使用宽容读取，禁止 `DisallowUnknownFields()`**）：

```text
启动
  -> 发送 ready
  -> 读取 stdin
      -> event: 处理并上报状态
      -> ping: 返回相同 id 的 pong
      -> command: 执行命令并返回 action
      -> shutdown: 退出
```

伪代码：

```go
sendReady()
for scanner.Scan() {
    msg := decodeJSONLine(scanner.Bytes())
    switch msg.Type {
    case "hello":
        // 不需要回复；现在可以接收事件
    case "event":
        handleEvent(msg)
    case "command":
        handleCommand(msg)
    case "ping":
        sendPong(msg.ID)
    case "shutdown":
        return
    }
}
```

示例代码使用标准库实现协议，不依赖仓库内部包：

- [main.go](./examples/minimal-plugin/main.go)
- [plugin.json](./examples/minimal-plugin/plugin.json)

## 5. 构建和本地联调

在示例目录中构建：

```powershell
Set-Location $plugin

go mod tidy
go vet ./...
go build -trimpath -ldflags="-s -w" -o ".\minimal-plugin.exe" .
```

构建完成后，入口文件应当存在：

```powershell
Get-Item .\minimal-plugin.exe
```

使用 `cmd/base -sim` 发送 10 条混合事件：

```powershell
$repo = (Get-Location).Path # run this from the repository root
Set-Location $repo
go run .\cmd\base -dir $work -sim
```

预期至少看到：

```text
发现插件 1 个
插件 minimal-plugin 已就绪
模拟触发：发送 10 条混合事件
```

说明：

- `cmd/base` 使用 `$work\plugins` 作为插件目录。
- 没有 `$work\config.json` 时使用默认配置，示例插件会按 `enabled` 缺省逻辑启动。
- `cmd/base` 不会注入 `SRELM_PLUGIN_DATA_DIR`，因此示例在空值时使用内存默认配置。
- `cmd/base` 的演练只验证协议和事件处理，不验证桌面端配置页、规则页和导入流程。

## 6. 用桌面端验证完整流程

1. 在插件目录外准备 ZIP。
2. 打开桌面端的“插件”页。
3. 使用“导入 ZIP”或“导入文件夹”。
4. 导入后插件默认停用。
5. 启用并启动插件。
6. 点击“进入插件”，检查概览、配置、操作和文件页。
7. 使用“模拟触发”发送插件订阅的事件。
8. 停止插件，再启动一次，确认状态重建正常。
9. 选中已安装插件后使用“更新 ZIP”，确认包内 `name` 相同且目标版本是更高的 `x.y.z`；更新后保持停止，手动重新启动。
10. 在测试目录中执行卸载，确认插件目录和 `plugin-data/<name>` 都被清理。

打包示例：

```powershell
$packageRoot = Join-Path $env:TEMP "srelm-plugin-package\minimal-plugin"
New-Item -ItemType Directory -Force $packageRoot | Out-Null

Copy-Item ".\docs\examples\minimal-plugin\plugin.json" $packageRoot
Copy-Item $plugin\minimal-plugin.exe $packageRoot

Compress-Archive `
  -Path (Join-Path $env:TEMP "srelm-plugin-package\minimal-plugin") `
  -DestinationPath (Join-Path $env:TEMP "minimal-plugin-v0.1.0-plugin.zip") `
  -Force
```

ZIP 必须只包含一个插件根目录；所有文件都位于该根目录内，可以继续使用 `bin/`、`assets/` 等子目录。也可以让 `plugin.json` 直接位于 ZIP 根目录，但同样只能存在一个插件根目录。不要同时放入两个插件根目录。

## 7. 添加配置表单

配置放在清单的 `configSchema` 中，不要把自定义字段加到清单顶层。

示例：

```json
{
  "configSchema": {
    "type": "object",
    "required": ["step"],
    "properties": {
      "step": {
        "type": "integer",
        "title": "每次增加",
        "default": 1,
        "minimum": 1,
        "maximum": 100,
        "x-order": 10
      },
      "announce": {
        "type": "boolean",
        "title": "输出事件日志",
        "default": true,
        "x-order": 20
      }
    }
  },
  "configReloadCommand": "reload-config"
}
```

插件启动时应读取：

```text
<SRELM_PLUGIN_DATA_DIR>/config.json
```

如果文件不存在，使用默认值。收到 `reload-config` 后重新读取，并校验新配置：

```go
case "reload-config":
    if err := loadConfig(); err != nil {
        sendLog("error", err.Error())
        return sendAction(msg.ID, map[string]any{"applied": false})
    }
    return sendAction(msg.ID, map[string]any{"applied": true})
```

配置保存是宿主的写文件动作，`configReloadCommand` 是通知插件的动作。没有声明重载命令时，插件必须自行决定是否监听文件变化，或明确要求用户重启。

### 7.1 常用 UI 扩展

| 需求 | Schema 扩展 |
|---|---|
| 调整字段顺序 | `x-order` |
| 显示枚举值中文名 | `x-enumLabels` |
| 密钥输入框 | `x-secret` |
| 录制单个按键 | `x-keyCapture` |
| 扫描窗口或设备 | `x-optionsCommand` |
| 条件显示字段 | `x-showWhen` |
| 展示浏览器源链接 | `x-copyUrlTemplate` |

`x-secret` 只是读取时掩码。配置文件仍是当前用户可访问的明文 JSON，不能替代 Windows DPAPI 或专用凭据存储。

### 7.2 扫描动态选项

清单：

```json
{
  "target": {
    "type": "string",
    "title": "目标窗口",
    "x-optionsCommand": "scan-targets"
  }
}
```

插件收到 `scan-targets` 后返回：

```json
{
  "v": 1,
  "type": "action",
  "id": "options:example:target:...",
  "payload": {
    "options": {
      "target": ["窗口 A", "窗口 B"]
    }
  }
}
```

`id` 必须复用宿主请求的 `id`，否则配置页会等待到 `8s` 超时。

## 8. 添加操作和状态

清单：

```json
{
  "actions": [
    {
      "id": "reset",
      "label": "清零",
      "description": "把当前计数恢复为 0",
      "confirm": true
    }
  ],
  "status": {
    "fields": [
      {"key": "count", "label": "当前计数"}
    ]
  }
}
```

无参数动作的请求消息 ID 通常与动作 ID 相同：

```json
{"v":1,"type":"command","id":"reset","payload":{"cmd":"reset"}}
```

处理后返回：

```json
{"v":1,"type":"action","id":"reset","payload":{"count":0}}
```

带参数动作使用 `action:<插件名>:<动作ID>:<UnixNano>` 形式的请求 ID；需要响应时，插件必须原样复用该请求 ID。

状态 payload 会被桌面端合并。不要发送持续增长、嵌套过深或包含敏感信息的对象。当前桌面端限制最多 `64` 个键和 `64 KiB` 状态数据。

## 9. 添加可编辑文件

如果插件需要让用户在桌面端编辑规则、映射或文本配置，应使用 `editableFiles`：

```json
{
  "editableFiles": [
    {
      "path": "mapping.json",
      "label": "映射表",
      "description": "保存后重新加载事件映射",
      "reloadCommand": "reload-mapping"
    }
  ]
}
```

文件路径相对于插件数据目录。不要指向安装目录、系统目录、符号链接或插件目录外的位置。保存 `.json` 文件时，宿主会先检查 JSON 语法。

插件收到 `reload-mapping` 后应重新读取文件。保存成功但重载失败时，必须通过日志或状态让用户看到差异，不得静默使用不完整数据。

## 10. 接入事件规则

如果需要规则编辑器，按规范声明 `eventRules`，并实现两个命令：

- `reload-rules`：重新读取 `<data>/rules.json`。
- `test-rules`：只计算结果，不改变真实状态。

成功响应示例：

```json
{
  "v": 1,
  "type": "action",
  "id": "event-rules:example:123",
  "payload": {
    "eventRules": {"ok": true}
  }
}
```

测试响应示例：

```json
{
  "v": 1,
  "type": "action",
  "id": "event-rules:example:456",
  "payload": {
    "result": {
      "matched": true,
      "conditions": [],
      "valueBefore": 10,
      "valueAfter": 13,
      "delta": 3,
      "multiplier": 3
    }
  }
}
```

完整规则语义见 [EVENT-RULES.md](./EVENT-RULES.md)。事件规则测试不能调用真实计分、覆盖层或键鼠操作，否则模拟会影响直播状态。

## 11. 日志与排错

推荐日志：

```json
{"v":1,"type":"log","id":"log-1","payload":{"level":"info","msg":"config reloaded"}}
```

日志级别建议使用 `debug`、`info`、`warn`、`error`。不要直接向标准输出打印普通文本，否则会被当成坏协议行。

### 常见问题

| 现象 | 优先检查 |
|---|---|
| 插件不出现 | 目录名是否等于 `name`；是否有 `plugin.json`；是否被停用 |
| 清单加载失败 | 是否有未知字段；两个契约版本是否显式为 `1` |
| 入口可执行文件不存在 | `entry.command[0]` 是否指向插件目录内实际存在的文件 |
| `python`/`node` 无法启动 | 是否错误依赖 `PATH`；应打包本地启动器 |
| 启动握手超时 | 是否在 `5s` 内发送 `ready`；标准输出是否被日志污染 |
| 心跳失联 | 是否对每次 `ping` 返回相同 `id` 的 `pong` |
| 队列增长或事件丢失 | 是否在事件处理函数中执行了慢 IO、网络或人工等待 |
| 配置保存但没有生效 | 是否声明并正确处理 `configReloadCommand` |
| 动态扫描超时 | `action.id` 是否与命令请求一致；是否在 `8s` 内返回 |
| 规则应用失败 | 是否返回相同 `id`；是否检查 `eventRules.ok` 和错误信息 |
| 卸载后数据丢失 | 是否理解卸载会删除插件目录和插件数据目录；是否先导出 |

## 12. 发布前验证

至少执行：

```powershell
go test -count=1 ./...
go vet ./...
```

对于仓库示例或插件子模块，在插件自己的模块目录执行对应测试。然后完成：

1. `cmd/base -sim` 协议演练。
2. 编写“未来底座夹具”单元测试（顶层、`user` 含 `face` 及额外键、`data` 含额外键时，事件必须正常触发业务且零丢弃）。
3. 桌面端导入、启用、启动、配置、操作和模拟触发（若声明了 `minBaseVersion`，额外验证低版本底座拒绝加载/引导升级）。
4. `ready` 超时、缺失 `pong`、坏 JSON、队列满和写入超时等故障注入。
5. ZIP 结构、大小、更新和卸载验证。
6. 对清单、配置、日志、状态和 ZIP 做秘密扫描。
7. 使用[插件验收清单](./PLUGIN-ACCEPTANCE-CHECKLIST.md)记录结果。

模拟环境、本地测试、桌面端联调和真实直播环境是不同证据等级，发布说明不得互相替代。
