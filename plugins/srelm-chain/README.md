# Srelm锁链整蛊

`Srelm锁链整蛊` 是 `SrelmB站玩法连接器` 的官方独立插件，将直播间的弹幕、礼物、上舰、醒目留言与互动事件转换为可编排的计数规则，并通过全屏覆盖、窗口跟随或 OBS 浏览器源呈现锁链计数效果。

当前版本：`v1.1.10`

## 运行与兼容要求

- 运行平台：Windows 10/11 x64
- 契约基线：`pluginApiVersion: 1`、`eventSchemaVersion: 1`（未额外声明 `minBaseVersion`，兼容同契约版本的所有底座；配合底座 `v1.2.10+` 可显示 9 步新手引导）
- 权限声明：`keyboardMouse`、`overlay`、`network`

## 安装与在线热更新

- **在线安装 / 热更新**：在底座「插件」页直接点击「在线安装」或「热更新」（底座可在不断开 B 站直播连接的前提下秒级切换插件目录并恢复运行）。
- **离线导入 / 覆盖更新**：在底座「插件」页选择「导入 ZIP」或「更新 ZIP」，导入 `srelm-chain-prank-v1.1.10-plugin.zip`。更新会保留启用状态及 `plugin-data/Srelm锁链整蛊/` 下的规则、配置与运行状态。

### 三种锁定形态与操作

- `全屏覆盖`：每台显示器独立透明覆盖层；锁定期间接管键鼠，减数键（默认 `Space`）和急停键（默认 `F12`）有效。
- `窗口跟随`：仅当选定目标窗口及其子窗口位于前台时显示覆盖层并响应按键，其余时间普通键鼠直通。
- `仅浏览器源`：通过 `http://127.0.0.1:<端口>/overlay?token=<token>` 输出到 OBS 浏览器源，不接管全局键鼠。
- **继续本轮 / 设数 / 结束**：急停保留剩余次数并隐藏；点击「继续本轮」先倒计时 10 秒再恢复锁定；「手动设置数量」支持直接输入非负整数。

## 配置项与运行数据目录

运行时数据全部写入底座传入的 `SRELM_PLUGIN_DATA_DIR`（`plugin-data/Srelm锁链整蛊/`）：

- `config.json`：锁定形态、减数键/急停键、目标窗口及浏览器源端口（默认 `17880`，端口被占用时自动向上顺延并上报 `browserSourceUrl`）。
- `rules.json`：可视化事件规则文件（发布版默认空规则，支持盲盒名称/爆出物双匹配、UID 过滤、单条测试与备份）。
- `runtime-state.json`：剩余次数与事件去重快照（运行期合并写盘，收到 `shutdown` 时优先刷盘并退出）。

> 更新插件不会删除上述数据目录；**卸载插件会删除整个数据目录**，卸载前请先导出或备份规则。

## 本地开发、测试与构建

本插件为完全独立的 Go Module（`plugins/srelm-chain/go.mod`），不依赖底座内部包：

```powershell
Set-Location plugins\srelm-chain
go test -count=1 ./...
go vet ./...

# 构建带 Windows 版本资源的插件可执行文件
Set-Location ..\..
powershell -ExecutionPolicy Bypass -File plugins\srelm-chain\scripts\build.ps1
```

## 许可证

遵循仓库根目录 [`LICENSE`](../../LICENSE)（`AGPL-3.0-only`）。
