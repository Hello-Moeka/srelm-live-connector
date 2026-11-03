# SrelmB站玩法连接器

Wails + WebView2 桌面底座加独立插件进程。底座只负责 B 站接入边界、插件发现与生命周期、插件互联、开发模拟器和日志；插件业务状态、配置和文件操作只在插件启动后的独立子页中出现。

## 当前能力

底座 GUI 有四个页面：

- 直播连接：二维码登录、保存直播间、解析真实房号并建立 B站 WebSocket；真实直播间联调仍由用户验收。
- 插件：扫描、导入、启用、启动、停止插件；双击运行中的插件或点击“进入插件”打开独立子页。
- 模拟器：向已启动且订阅对应事件的插件发送 `schemaVersion=1` 的弹幕、礼物、上舰、醒目留言和互动事件。
- 日志：显示底座和插件运行日志。

插件子页由 `plugin.json` 动态生成：

- 概览：插件上报的状态和清单声明的操作。
- 配置：按 `configSchema` 渲染表单，保存后发送 `configReloadCommand`。
- 文件：只允许编辑清单声明的 `editableFiles`，路径被限制在插件目录内。

## 运行

```powershell
go test -count=1 ./...
go vet ./...
Set-Location cmd/gui-wails
wails dev
```

构建可分发的 GUI 和锁链插件：

```powershell
Set-Location cmd/gui-wails
wails build -clean -trimpath
Set-Location ../..
Copy-Item "cmd/gui-wails/build/bin/SrelmB站玩法连接器.exe" "dist/SrelmB站玩法连接器.exe" -Force
Copy-Item "cmd/gui-wails/build/bin/SrelmB站玩法连接器.exe" "dist/gui.exe" -Force
go build -trimpath -o plugins/chain/chain.exe ./plugins/chain
Copy-Item plugins/chain/chain.exe dist/plugins/chain/chain.exe -Force
Copy-Item plugins/chain/plugin.json dist/plugins/chain/plugin.json -Force
```

双击 `dist/SrelmB站玩法连接器.exe`。`dist/gui.exe` 作为旧快捷方式的兼容入口保留。底座默认扫描 `dist/plugins`，插件实际命令、配置和文件都来自对应插件目录。

应用图标位于 `cmd/gui-wails/build/appicon.png`。删除 `build/windows/icon.ico` 后重新执行 `wails build`，Wails 会从该 PNG 重新生成 Windows 图标资源。

开发桌面覆盖层时可以先关闭原生键鼠钩子，避免误操作：

```powershell
$env:CHAIN_NATIVE = "0"
.\dist\SrelmB站玩法连接器.exe
```

## 锁链插件

1. 在“插件”页勾选并启动 `chain`。
2. 点击“进入插件”打开独立子页。
3. 在“配置”页选择 `fullscreen`、`window` 或 `browser`，按需扫描目标窗口。
4. 在“文件”页打开“次数规则”编辑 JSON，保存后插件会热重载规则。
5. 回到底座“模拟器”页发送礼物，验证次数和覆盖层。

`fullscreen` 的原生窗口在创建时就带 topmost 样式，并由窗口自身消息线程每 32ms 校验、重设置顶后接管键盘和鼠标。`window` 只在目标窗口处于前台时显示并跟随其矩形，目标切走或最小化后立即隐藏；移动/缩放时完整重绘，稳定跟随时只重设置顶以避免旧像素残留。普通键鼠输入直通，只拦截解锁键与紧急键。`browser` 只提供直播软件采集页面，同样只拦截这两个按键。两种覆盖层按键都会同时吞掉按下和抬起事件。

插件概览会显示“输入钩子”诊断。正常值应为 `keyboard and mouse hooks installed`；若显示安装失败，按键拦截不会生效，需要先排查系统钩子权限或安全软件拦截。

浏览器源地址：

```text
http://127.0.0.1:17880/overlay?token=chain
```

端口和令牌可在插件子页修改。端口变更需要重启插件。

## 插件开发

- 插件目录至少包含 `plugin.json` 和启动命令指向的入口文件。
- 进程协议为 stdio JSON Lines v1，见 `contracts/protocol.md`。
- 事件类型为 `danmu`、`gift`、`guard`、`superchat`、`interact`、`system`。
- 插件事件协议为 `schemaVersion=1`。顶层只放信封字段和标准 `user`，业务字段只放 `data`：弹幕原文；礼物名称、批次数量、单价和可选盲盒名；舰长等级、数量；SC 原文和金额；互动类型（进入 1、关注 2、分享 3、特别关注 4、互相关注 5、点赞 6）；未知系统命令。有发送者时统一附带 `user.uid` 和 `user.uname`，可判断特定用户行为。批量礼物不会重复转发 `COMBO_SEND`；头像、Cookie、认证 token 和完整 raw 包不进入插件。
- 完整 B 站命令映射、字段、去重和忽略规则见 `docs/EVENT-MAPPING.md`。
- 插件清单格式见 `contracts/plugin.schema.json`。
- 锁链插件自己的规则实现和规则 schema 位于 `plugins/chain/rules` 与 `plugins/chain/rules.schema.json`，不属于底座。
- `plugins/chain/app.manifest` 声明 Per-Monitor V2 DPI 感知；修改后重新生成 `plugins/chain/rsrc.syso`，否则窗口跟随坐标可能发生缩放偏差。

```powershell
$env:GOSUMDB = "off"
go run github.com/akavel/rsrc@v0.10.2 -manifest plugins/chain/app.manifest -o plugins/chain/rsrc.syso -arch amd64
```

## B站接入边界

真实连接现会执行短号解析、Wbi 签名、`getDanmuInfo`、TLS WSS 认证、压缩包解码和心跳。自动化使用本地假服务验证，真实直播间、断网恢复和长时间运行仍需用户验收。认证材料留在底座进程，不写入 `config.json`、日志、插件清单或插件事件。
