<!-- generated-by: gsd-doc-writer -->
# 最小 Srelm 插件

这是一个不依赖第三方库的 Go 插件示例，演示：

- `plugin.json` 清单。
- `ready`、`event`、`command`、`ping/pong` 和 `shutdown`。
- 配置读取与 `reload-config`。
- 操作按钮、状态上报和动态选项响应。

## 构建

```powershell
go mod tidy
go vet ./...
go build -trimpath -ldflags="-s -w" -o ".\minimal-plugin.exe" .
```

## 本地协议演练

```powershell
$root = Join-Path $env:TEMP "srelm-minimal-test"
$plugin = Join-Path $root "plugins\minimal-plugin"

New-Item -ItemType Directory -Force $plugin | Out-Null
Copy-Item -Recurse -Force ".\*" $plugin

Set-Location $plugin
go build -trimpath -o ".\minimal-plugin.exe" .

$repo = (Get-Location).Path # run this from the repository root
Set-Location $repo
go run .\cmd\base -dir $root -sim
```

正式桌面端会注入 `SRELM_PLUGIN_DATA_DIR`。本地 `cmd/base` 不注入该变量，示例会使用内存默认值。

## 安装包

将 `plugin.json` 和 `minimal-plugin.exe` 放入 ZIP 的同一个插件根目录中。ZIP 必须只有一个 `plugin.json`，并确保没有测试配置、日志、缓存或秘密。

完整说明见[插件开发指南](../../PLUGIN-DEVELOPMENT-GUIDE.md)和[插件开发规范](../../PLUGIN-DEVELOPMENT-SPEC.md)。
