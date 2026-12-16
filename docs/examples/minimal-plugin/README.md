# 最小 Srelm 插件（`minimal-plugin`）

这是一个零第三方依赖的 Go 插件最小可运行示例，演示如何接入 **Srelm 直播底座（`v1.2.14`）**：

- `plugin.json` 清单定义与 `configSchema` / `actions` / `status.fields`；
- `ready`、`hello`、`event`、`command`、`ping/pong`、`shutdown` 与 `log` 协议闭环；
- 消费端宽容读取（Tolerant Reader）及未来底座未知字段夹具单元测试；
- `SRELM_PLUGIN_DATA_DIR` 读取、配置热重载（`reload-config`）与动态选项扫描响应（`scan-targets`）。

---

## 构建与自测

在 `docs\examples\minimal-plugin` 目录运行：

```powershell
go test -count=1 ./...
go vet ./...
go build -trimpath -ldflags="-s -w" -o ".\minimal-plugin.exe" .
```

---

## 本地协议演练（`cmd/base -sim`）

在仓库根目录执行：

```powershell
$repo = (Get-Location).Path
$root = Join-Path $env:TEMP "srelm-minimal-test"
$plugin = Join-Path $root "plugins\minimal-plugin"

New-Item -ItemType Directory -Force $plugin | Out-Null
Copy-Item -Recurse -Force ".\docs\examples\minimal-plugin\*" $plugin

Set-Location $plugin
go build -trimpath -o ".\minimal-plugin.exe" .

Set-Location $repo
go run .\cmd\base -dir $root -sim
```

> **提示**：桌面端与 `cmd/base`（`v1.2.14+`）启动插件时均会自动创建并注入 `SRELM_PLUGIN_DATA_DIR`（位于 `$root\plugin-data\minimal-plugin`）；若直接脱离底座单独运行 `minimal-plugin.exe`（该变量为空），示例会安全回退到内存默认配置。

---

## 打包为可导入 ZIP

将 `plugin.json` 和 `minimal-plugin.exe` 放入 ZIP 的同一个插件根目录中（确保 ZIP 内只有一个 `plugin.json`，且不包含测试配置、日志或秘密文件）。

更多文档：
- 人类开发者实战指南：[插件开发指南](../../PLUGIN-DEVELOPMENT-GUIDE.md)
- AI Agent 速查手册：[AI Agent 插件执行手册](../../PLUGIN-AGENT-PLAYBOOK.md)
- 权威硬规范：[插件开发规范](../../PLUGIN-DEVELOPMENT-SPEC.md)
