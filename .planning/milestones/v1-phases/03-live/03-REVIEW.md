# 03 REVIEW：底座与插件完整审计

**审计日期：** 2026-11-03

**审计范围：** 底座 `cmd/base`、`cmd/gui-wails`、`internal/**`、前端、契约、脚本、发布目录；插件 `plugins/srelm-chain/**`、规则、输入钩子、overlay、HTTP 和测试。
**方式：** 两路独立只读审计 + 主会话交叉核验。未修改工作区，未提交。

## 结论

当前代码具备可运行的底座/插件链路，但还不能视为可发布的安全边界。最需要先处理的是：

1. 同用户插件仍可读取并解密 `session.dat`，环境变量过滤不等于凭据隔离。
2. 插件清单允许绝对路径执行程序，导入即执行边界没有收紧。
3. 底座 `Running` 写入队列存在已复现的数据竞争。
4. 插件计数在事件与解锁键并发时会丢更新。
5. 礼物/SC 的“设置固定值”被数量/金额错误倍增。
6. 插件原生钩子/overlay 安装失败仍发送 `ready`，界面会显示运行中但实际不工作。

## 底座审计

### Critical

**B-C1：同用户插件可解密 `session.dat`，凭据隔离不成立**

- `internal/live/session_store_windows.go:27` 使用公开的固定 entropy。
- `internal/live/session_store_windows.go:156-197` 使用 CurrentUser DPAPI。
- 插件以同一 Windows 用户运行，路径可预测；插件可直接读取 `%LOCALAPPDATA%\SrelmB站玩法连接器\session.dat` 并调用 `CryptUnprotectData`。
- `internal/plugin/env.go` 只过滤环境变量，不能阻止文件读取。
- 影响：`SESSDATA`、`bili_jct` 等会话凭据仍可被恶意插件取得，与 README 的“插件看不到 Cookie”承诺不符。

**B-C2：`entry.command/workdir` 允许绝对路径**

- `internal/plugin/process.go:888-912`：绝对路径直接返回。
- `internal/plugin/manifest.go:101-102` 只检查命令非空。
- 影响：导入的 `plugin.json` 可指向系统程序或任意目录，绕过“只启动插件目录内入口”的边界。

### High

**B-H1：CLI 入口绕过兼容性门禁**

- `cmd/base/main.go:80` 只调用 `Discover`，没有调用 `ValidateCompatibility`。
- GUI 在 `cmd/gui-wails/app.go:551-556` 才执行兼容性校验。
- 影响：旧 `pluginApi/eventSchema` 插件可能在 CLI/模拟器中启动，与 GUI 行为不一致。

**B-H2：`cfg.Enabled` 浅拷贝造成并发 map 竞态**

- `cmd/gui-wails/app.go:394-397` 在锁内只复制结构体，`Enabled` map 仍共享。
- 解锁后 `plugin.IsEnabled(manifest, cfg.Enabled)` 与后台 `SetPluginEnabled`/`snapshot` 并发读写同一 map。
- 影响：可能出现 `concurrent map read and map write` 崩溃。

**B-H3：直播事件同步分发阻塞 WebSocket 读循环**

- `cmd/gui-wails/live_dispatch.go:23-56` 逐插件同步 `SendEvent`，单个插件最多等待入队/写入超时。
- `internal/live/client.go:534-538` 在 WS 读循环内同步调用 `OnEvent`。
- 影响：一个卡死插件可阻塞整个直播读循环，导致心跳/pong 延迟和错误断线。

**B-H4：权限声明没有生产执行点**

- `internal/plugin/permissions.go` 提供 `CheckPermissions`，全仓生产代码没有调用。
- 插件是普通同用户原生进程，键鼠、overlay、网络权限实际没有强制执行。

**B-H5：插件文件写入存在 TOCTOU**

- `cmd/gui-wails/plugin_actions.go:851-873` 先 `Lstat`/`EvalSymlinks`，后续再 `WriteFileAtomic`。
- 插件与底座同用户可写数据目录，检查与写入之间可替换为符号链接。
- 影响：底座可能代写数据目录之外的路径。

**B-H6：ZIP 解压大小限制只看头字段**

- `internal/plugin/importer.go:146-157` 使用无上限的 `io.Copy`。
- `internal/plugin/importer.go:175-179` 只校验 ZIP 声明的 `UncompressedSize64`。
- 影响：伪造头字段或实际流量超出声明时，可绕过 256 MB 上限写满磁盘。

### Medium

- **B-M1：** `event_rules.go` 与插件 `config.json` 读取不支持 UTF-8 BOM；Windows 记事本保存后可能无法解析。`internal/config` 和 `internal/plugin/manifest` 已处理 BOM，策略不一致。
- **B-M2：** `cmd/gui-wails/event_rules.go:113-135` 回滚规则文件后第二次 `reload` 错误被忽略，可能造成文件和插件内存不一致。
- **B-M3：** 插件上送 `state/log` 无 key/大小上限，恶意插件可放大底座内存和前端快照。
- **B-M4：** `internal/eventrules/evaluate.go:95-103` 乘法无溢出检查，`set` 也被数量/金额缩放。
- **B-M5：** `pluginsDir` 绝对路径没有约束；GUI 的 `applicationDir` 还会从当前目录向上搜索 `config.json`，可能加载非预期插件目录。
- **B-M6：** `ScanPluginOptions` 遍历 map 取首个非空值，结果顺序不稳定。
- **B-M7：** `x-secret` 配置仍以明文写入插件数据目录和旧版安装目录；Windows 上 `0600` 不等于 ACL 隔离。
- **B-M8：** `session.dat` 损坏时直接删除，未像配置文件一样隔离取证。
- **B-M9：** 发布清单包含开发用 `sourceDir`，`Discover` 接受目录名与 `name` 不一致的清单；发布包应移除该字段，或只在开发构建中启用。

### Low

- `dist/config.json` 顶层残留个人直播间号 `2930350`，与 README 的发布隐私声明冲突。
- `dist` 顶层旧 EXE 无 Windows 版本字段；正式包应只使用 `scripts/build-app.ps1` 产物。
- 当前 `dist\SrelmB站玩法连接器-v1.2.1.zip` 早于最近一次移除迁移逻辑的底座构建，不能作为本次审计后的发布包；修复项确定后需重新打包。
- 更新插件没有确认步骤，卸载有确认；存在误触更新风险。
- `SHA256SUMS.txt` 由 Windows PowerShell 写为带 BOM，跨平台 `sha256sum -c` 可能首行失败。
- QR 轮询没有总次数/退避上限。
- `QuarantineCorruptFile` 在极端候选耗尽后没有明确失败保护。

## 插件审计

### Critical

**P-C1：多屏全屏覆盖层只画主屏，键鼠却全屏吞掉**

- `plugins/srelm-chain/overlay.go:657-660` 使用 `SM_CXSCREEN/SM_CYSCREEN`，只代表主屏。
- `plugins/srelm-chain/overlay.go:777-790` 全屏 overlay 按主屏尺寸放置。
- `plugins/srelm-chain/hook.go:173-183` 全屏模式吞掉全部键鼠。
- 影响：游戏在副屏时用户看不到计数和覆盖层，但仍被锁键鼠。

**P-C2：事件计数与减数键是非原子读-改-写**

- `plugins/srelm-chain/main.go:361-365` 先 `Snapshot`，再 `ApplyRules`，再 `SetCount`。
- `plugins/srelm-chain/controller.go:141-150` 钩子线程调用 `PressUnlock`。
- `plugins/srelm-chain/state.go:80-84` 只保证单个方法加锁，跨方法组合没有原子性。
- 影响：礼物加次与用户按减数键并发时，后写者覆盖前者，计数丢失。

**P-C3：单条坏 IPC 行会让插件主循环直接结束**

- `internal/ipc/protocol.go` 的 `ScanLines` 遇到 `DecodeLine` 错误直接返回。
- `plugins/srelm-chain/main.go:350-449` 忽略返回错误，随后 `main` 返回并退出。
- 影响：一行超长/错版本/非 JSON 消息即可让钩子、overlay、HTTP 全部下线。

### High

**P-H1：`set` 动作被数量/金额倍增**

- `internal/eventrules/evaluate.go:59,68,73` 把礼物/上舰数量、SC 金额作为 multiplier。
- `internal/eventrules/evaluate.go:95-103` 对 `ActionSet` 使用 `Value * multiplier`。
- 影响：`set 100` 配 2 件礼物得到 200，不是固定值 100。

**P-H2：解锁键与紧急键允许相同**

- `plugins/srelm-chain/controller.go:54-87` 没有拒绝 `UnlockKey == EmergencyKey`。
- `plugins/srelm-chain/hook.go:113-128` 同键时紧急分支优先，解锁分支不可达。

**P-H3：文档承诺 `MouseLeft`，代码不支持**

- `plugins/srelm-chain/plugin.json:29` 写明可填写 `MouseLeft`。
- `plugins/srelm-chain/keys.go:19-36` 只支持键盘映射。
- 影响：按文档配置会启动失败并以 exit 2 退出。

**P-H4：遗留格式 `plugins/srelm-chain/rules.json` 与当前 Document 格式冲突**

- 源码中的 `rules.json:1-24` 是旧数组格式。
- `rules.schema.json` 和 `rules/rules.go:50-87` 要求 `schemaVersion + rules[]`。
- 影响：若误拷入插件数据目录，插件会加载失败并回退默认规则。

**P-H5：配置文件损坏直接退出插件**

- `plugins/srelm-chain/main.go:309-313` 配置解析失败即 `os.Exit(2)`。
- 影响：直播中一个配置字符错误会让整个整蛊插件下线，没有默认回退。

**P-H6：钩子/overlay 安装失败仍发送 `ready`**

- `hook.go:186-210` 和 `overlay.go:793-830` 失败只写诊断。
- `main.go:344-349` 随后仍发送 `ready`。
- 影响：底座显示运行中，但实际没有键鼠拦截或覆盖层。

**P-H7：盲盒名称 OR 匹配且没有事件 ID 去重**

- `internal/eventrules/evaluate.go:53-59` 同时匹配 `giftName` 和 `blindGiftName`。
- `main.go:357-367` 插件侧不按 `event.ID` 去重。
- 影响：同一条盲盒事件可被盲盒名规则和爆出物规则叠加；重连重发同 ID 会再次加次。

### Medium

- **P-M1：** 规则乘法没有溢出/上限检查，极端 SC 金额或礼物数量可回绕。
- **P-M2：** `allowNegative` 允许大负数，计数可能长期无法回正，overlay 会隐藏。
- **P-M3：** 插件 IPC 入口没有再次 `events.Validate`，畸形字段会静默进入规则。
- **P-M4：** 窗口/浏览器模式下解锁键和紧急键仍是全局吞键，默认 `Space` 会影响其他程序。
- **P-M5：** 窗口模式只认同一个 HWND，子窗口/弹窗出现时 overlay 消失但输入仍可能被锁。
- **P-M6：** 窗口标题缓冲区固定 256 字符，多匹配取最后一个，扫描结果不稳定。
- **P-M7：** GDI+ 通过临时文件加载图片，镜像未释放，临时目录可能残留。
- **P-M8：** 修改 overlay 端口后重载只静默恢复旧端口，界面显示成功但实际监听没有变化。

### Low

- 端口校验允许 1-65535，但文档写 1024-65535。
- overlay token 通过 URL 查询参数传递且为弱默认值。
- HTTP 没有读写超时，除资产外的接口没有方法约束。
- `writeStatus` 写 EXE 目录并吞掉错误，数据目录和诊断目录分裂。
- 控制器使用 `time.Tick` 不释放。
- 原生回调/GDI 对象失败路径缺少空句柄保护。
- 纯黑 colorkey 会把阴影层也变透明。
- 配置/规则错误日志仍是英文内部错误串，缺少用户可操作指引。

## 已执行验证

- `go test ./... -count=1`：通过。
- `go vet ./...`：通过。
- `npm run build`：通过。
- `wails build -clean -trimpath -nopackage`：通过。
- `git diff --check`：通过。
- `go test -race ./internal/... ./cmd/gui-wails ./plugins/srelm-chain/...`：
  - 底座 `internal/plugin` 失败，已复现 `Running.ensureWriter` 与 `enqueueAndWait` 的数据竞争。
  - 其余包在本次运行中通过。
- `govulncheck`、`staticcheck`：本机未安装。

## 未覆盖的运行时验收

- 真实 B 站扫码、会话恢复、WSS 认证、断网重连和真实礼物/SC/上舰事件。
- 双屏全屏 overlay、窗口跟随、子窗口/弹窗、不同完整性级别窗口。
- 真实低级键鼠钩、减数键/紧急键、长按和并发计数。
- OBS 浏览器源、端口变更、HTTP 错误 token 和临时文件残留。
- 恶意 ZIP、绝对路径清单、符号链接 TOCTOU、解压炸弹。
- 长时间运行的句柄/内存增长、托盘退出和插件进程树回收。

## 修复状态（2026-11-04）

本次修复版为底座 `v1.2.3`、插件 `v1.1.1`。

### 已修复并有自动验证

- 底座：CLI/GUI 兼容性门禁统一；`Enabled` 深拷贝；直播事件异步分发；插件写入器数据竞争；声明式权限门禁；ZIP 实际字节预算；入口/workdir 越界拒绝；发布清单去 `sourceDir`；配置、会话、日志和插件数据固定保存在程序目录，插件目录固定为程序目录下的 `plugins`；会话损坏隔离和当前用户 ACL；QR 轮询上限与退避；配置隔离路径耗尽保护；更新确认；SHA256 校验文件无 BOM；发布配置无个人直播间号。
- 插件：IPC 坏行/超长行容错且有界读取；事件校验和 1024 条 ID 去重；盲盒名与爆出物规则允许同时触发；多屏虚拟屏 overlay；窗口子窗口前台判断；MouseLeft/Right/Middle；减数键与紧急键同键拒绝；窗口/browser 模式按键捕获门禁；坏配置回退；hook/overlay 就绪门禁；现行 `rules.json` 格式；端口重载明确需重启；HTTP 超时、GET/HEAD 约束、恒定时间 token 比较、强随机 token；GDI+ 内存流加载与释放；身份文案统一。
- 自动验证：`go test ./... -count=1`、`go vet ./...`、`go test -race ./internal/... ./cmd/base ./cmd/gui-wails ./plugins/srelm-chain/...`、`npm run build`、Wails production build、发布打包与版本/哈希核验均通过。

### 架构级残余

- 插件仍是同一 Windows 用户下的原生进程。`session.dat` 使用 DPAPI 和当前用户 ACL，但恶意插件理论上仍可尝试读取并解密该用户的会话文件。真正的同用户凭据隔离需要独立安全主体、AppContainer 或专用凭据代理，不能在保持全局键鼠钩子和 overlay 能力的前提下用简单路径检查解决。
- `x-secret` 当前保证界面遮罩、日志不主动输出、旧安装目录不复制秘密字段，但插件必须能读取自身业务配置，因此配置文件仍是插件可读的本地数据。不要把插件安全边界等同于 OS 沙箱。

### 仍需真机验收

- 真实扫码登录、断网重连、真实礼物/SC/上舰/互动事件。
- 多屏全屏 overlay、窗口跟随、子窗口/弹窗、F12/空格/鼠标键拦截。
- 托盘退出、长时间运行、OBS 浏览器源和端口变更。

## 修复版发布

```text
dist/SrelmB站玩法连接器-v1.2.3/
dist/SrelmB站玩法连接器-v1.2.3.zip
dist/Srelm锁链整蛊-v1.1.1.zip
EXE_SHA256=352d2e51e17e3221d582f813986ccd5920fdad397acaa7fb033bf136ebb0a0a4
ZIP_SHA256=544f67057dbdd7fdfe46abcd2c3bdd163f6c4526e995f222604e92df61896584
PLUGIN_ZIP_SHA256=5842e6073e9a05fb02c2e61b0b981cc02c0b83254aa0eead2900d33e2f491584
```
