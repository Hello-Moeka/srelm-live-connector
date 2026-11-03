# Phase 1: 能力底座 - Plan

**Context:** `01-CONTEXT.md`
**Status:** Implemented (Task 1-6 done)
**Scope:** 只做底座 + 插件框架 + 模拟器，不做锁链效果，不连真实直播间做验收（真实 WS 只做骨架和开关）

## 技术选型（已锁定）

- 底座语言：Go，理由：静态单 exe 10MB 级、双击即跑、无运行时、启动快内存小、goroutine 做 WS+多插件分发最顺、杀软误报少；`E:\OpenCode\B站API整理`只做协议对照，不直接复用 Python 代码
- 插件协议：stdio JSON lines，UTF-8，一行一条，`event` 底座->插件，`action/log` 插件->底座，跨语言（Go/Python/JS/exe 通吃）
- 配置：`config.json + plugins/<name>/plugin.json`，Go 侧做 Schema 校验
- 测试：`go test ./...`，模拟器做端到端
- 打包：`go build` 单 exe，单目录先行，单文件 exe 发布

## Task 1: 工程骨架与插件契约

**做：**
- 目录：`cmd/base/`（入口）、`internal/config/`、`internal/plugin/`（清单、安装、启停）、`internal/ipc/`（stdio 行协议）、`internal/sim/`（模拟器）、`contracts/`（plugin.json schema、event.json schema、protocol.md）、`plugins/_echo/`（示例插件 Go 版 + Python 版各一，验跨语言）、`testdata/`
- `plugin.json` 完整集：name/version/entry/command/subscribe/permissions/configSchema/lifecycle（install/enable/disable/uninstall 清理规则）
- stdio 协议 v1：hello/ready/event/ping/action/log/error/shutdown，含 protocolVersion、心跳、超长行截断、崩溃重启退避
- 插件安装：zip 或文件夹导入 -> 校验清单 -> 落 `plugins/<name>/` -> 启停开关

**验收：**
- `go test ./...` 全过
- 示例插件能被发现、启动、hello 握手、停掉再卸载无残留
- 插件崩溃只标红，底座不退出
- Go 版和 Python 版 `_echo` 都能跑通，证明跨语言

## Task 2: 归一化事件模型

**做：**
- 六类：danmu/gift/guard/superchat/interact/system，字段见 `contracts/event.json`
- B站 cmd 映射表骨架：DANMU_MSG->danmu、SEND_GIFT->gift、GUARD_BUY->guard、SUPER_CHAT_MESSAGE->superchat、INTERACT_WORD/WELCOME->interact、PREPARING/LIVE/PK/人气->system，未知 cmd 透传到 system.unknown 保留原包
- 校验失败进死信日志，不丢连接

**验收：**
- `go test ./internal/events/` 全过，六类各至少一例，未知 cmd 不崩

## Task 3: B站适配器骨架（默认关闭真实连接）

**做：**
- 按 `E:\OpenCode\B站API整理\B站API文档.md` §十八实现：roomId 解析 -> getDanmuInfo 取 host_list+token -> wss /sub -> op=7 认证 -> 30秒 op=2 心跳 -> op=5 解压切包按 cmd 分发到归一化层
- Go 侧：WebSocket 长连 + zlib/brotli 解压 + 粘包切分 + 重连退避
- 真实连接藏在 `--live` 开关后，默认走模拟器；Cookie/SESSDATA 只读本地环境和配置，不写仓库和日志
- 文档注明该整理是第三方逆向、B站随时变，适配器单包隔离

**验收：**
- 默认不联网也能跑；`--live` 缺凭据时明确报错不裸奔
- 单元测试用本地录制包覆盖 zlib/brotli 切包和 op=8/3/5 分支，不做线上断言

## Task 4: 插件进程管理

**做：**
- spawn、stdin 写 event、stdout 读 action、stderr 进日志、退出码和重启退避、enable/disable
- 权限门禁：清单声明键鼠/叠加/网络才给对应能力位，示例阶段先只做声明和检查，不实现真拦截
- 导入器：zip/文件夹二选一，含重名覆盖确认和卸载清理

**验收：**
- 同时跑 2 个示例插件互不干扰，杀掉一个底座继续分发
- 导入非法清单有中文报错

## Task 5: 模拟器 + 示例插件端到端

**做：**
- 模拟器：CLI 先行 `base sim send danmu/gift/guard/sc/interact`，后续再补按钮；能按剧本连发
- `_echo` 示例插件：收到什么回什么 action，验证往返
- 端到端剧本：模拟 10 条混合事件，插件全收到且顺序不乱

**验收：**
- `go test ./...` 全过
- 手工：起底座，发模拟礼物，`_echo` 日志出现对应 gift

## Task 6: 打包与交付检查

**做：**
- `go build -o dist/base.exe ./cmd/base`，附 README 说明
- 烟测：exe 双击 -> 模拟器发事件 -> 示例插件响应 -> 关掉重开配置还在

**验收：**
- 无 Go 环境的 Windows 11 能跑通烟测
- 仓库无凭据、无大二进制、无 `.git` 改动（本机不自动建仓，Git 写操作走宿主审批）

## 验证总线

- `go test ./...`
- `go run ./cmd/base --sim --script testdata/script_10_events.jsonl`
- `go run ./cmd/base --help` 有 `--live` 说明且默认关闭

## 风险

- B站 WS 细节和 doc 漂移：只在适配器层修，不动插件契约
- brotli/压缩库选型：优先纯 Go 或常用库，锁 go.mod 版本
- stdio 缓冲死锁：行协议加 flush 和长度上限，测试覆盖大包和连发

## 下一步

- 按 Task 1->5 顺序执行，Task 6 收尾
- Phase-2 再做锁链插件的冻结帧、链条叠加、键鼠拦截、倒计时和紧急解锁
