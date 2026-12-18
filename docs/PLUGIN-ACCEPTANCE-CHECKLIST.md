# Srelm 插件验收清单

本清单用于插件发布、在线更新上线及 AI/人工代码审查。每项应记录「通过 / 不通过 / 不适用」及实测证据，严禁以“看起来可用”代替实际验证。

## 1. 基本信息

| 项目 | 内容 |
| --- | --- |
| 插件名称 / 稳定 ID (`name`) |  |
| 插件版本 |  |
| 目标底座版本 | `1.3.1` |
| 插件 API / 事件 Schema / 协议 | `1` / `1` / `1` |
| 测试平台 | Windows 10/11 x64 |
| 审查人（人类 / AI Agent） |  |
| 验收日期 |  |

---

## 2. 模块解耦、清单与目录

- [ ] **彻底解耦**：插件拥有独立 `go.mod`（或独立运行目录），未引入 `lockchain-base/internal/*`。
- [ ] 插件目录名与 `plugin.json` 的 `name` 完全一致。
- [ ] `name` 合法（非 `.`/`..`、无 `/`/`\`/`:`/首尾空白/尾随句点、无 `.plugin-` 前缀、非 `plugin-data` 或 Windows 保留设备名）。
- [ ] `version` 非空且符合 `x.y.z` SemVer，升级版本高于旧版。
- [ ] `pluginApiVersion: 1` 与 `eventSchemaVersion: 1` 显式声明。
- [ ] 若依赖高版本底座特性，准确声明 `minBaseVersion`（`x.y.z`）；否则省略。
- [ ] 若包含 `onboarding.json`，已通过 [onboarding.schema.json](../contracts/onboarding.schema.json) 校验，步骤 `id` 无重复，且全部 `targetId` 属于合法 `data-tour-id` 列表。
- [ ] `entry.command[0]` 是插件目录内实际存在的常规相对文件，不依赖 `PATH` 查找。
- [ ] `entry.workdir` 为空或指向插件目录内真实子目录。
- [ ] 无 `sourceDir` 等未知顶层字段（通过 `DisallowUnknownFields` 校验）。
- [ ] `subscribe` 只包含实际消费的事件类型（不空转订阅无用高频事件）。
- [ ] `permissions` 只使用 `keyboardMouse`、`overlay`、`network`。
- [ ] 不依赖插件目录之外的固定本机路径，也不存在符号链接或 NTFS 目录联接点。

---

## 3. 发布包（ZIP）

- [ ] ZIP 仅含一个 `plugin.json` 且仅有一个插件根目录（根目录包裹或直接根放）。
- [ ] ZIP 无路径穿越、绝对路径、盘符路径、符号链接或非常规文件。
- [ ] 文件总数 `<= 2048`，解压后总大小 `<= 256 MiB`。
- [ ] 包含全部运行时依赖及 `README.md` / `LICENSE`（按需要）。
- [ ] 严禁包含 `config.json`、`rules.json*`、`event-rules.draft.json`、`state.json`、`plugin-data/`、`logs/`、`*.corrupt-*`、Cookie 或私钥。
- [ ] 更新包 `name` 与目标插件完全一致，并记录了 ZIP 的 `SHA-256`。

---

## 4. 启动、静默运行与退出

- [ ] 桌面端启动无黑框弹出/闪烁。
- [ ] 进程启动后 `5s` 内在 `stdout` 输出单行 UTF-8 JSON `ready`。
- [ ] `stdout` 无横幅、普通打印、ANSI 字符或多行 JSON；所有诊断日志均走 `type: "log"`。
- [ ] 收到 `shutdown` 或 `stdin` EOF 后立即刷盘并在 `2s` 内退出，无任何残留子进程。
- [ ] 正常业务过程中不主动退出（不会以退出码 `0` 自杀）。

---

## 5. 协议与健康检查

- [ ] 每条发送/接收消息为单行 JSON，包含 `v: 1` 与合法 `type`，单行 `<= 1 MiB`，写入后立即 `Flush()`。
- [ ] 主循环快速通道收到 `ping` 秒回同 `id` 的 `pong`，连续运行 `>= 60s` 无心跳失败或失联隔离。
- [ ] 坏 JSON 行、超长行、未知消息类型能被安全跳过或记录，不崩溃、不卡死流。
- [ ] `x-optionsCommand`、`eventRules` 等命令响应原样复用请求 `id` 且在 `8s` 内返回。
- [ ] `log` 消息精简（`<= 4000` runes）且不含 Cookie、Token 或完整密钥。

---

## 6. 事件消费与 Tolerant Reader

- [ ] 入站反序列化**未启用** `DisallowUnknownFields()`，也**未调用**底座出站 `events.Validate`。
- [ ] **未来底座夹具自动化测试通过**：`event` 顶层、`user`（含 `face` 及未知字段）、`data`（含未知字段）扩展时，业务零丢弃且正常触发。
- [ ] 正确处理缺失 `room`、缺失 `user` 及 `user.face == ""` 的回退展示（已知 `interact` 不触发远程头像补全）。
- [ ] 正确区分礼物 `giftName` 与 `blindGiftName`、`quantity`（批次数量）与 `unitPrice`（单价）、SC `amount`。
- [ ] 未读取废弃字段（`data.num`、`data.price`、`data.guard_level`、`data.msg_type`、顶层 `text`）。
- [ ] 已实现基于 `event.id` 的幂等去重，且事件处理无阻塞主读循环的长耗时 IO。

---

## 7. 配置、持久化与本地 Web（如适用）

- [ ] 从 `SRELM_PLUGIN_DATA_DIR` 读取数据目录（脱离底座独立单测/运行空值时能安全回退）。
- [ ] `config.json` 缺失时回退明确默认值；声明 `configReloadCommand` 时保存配置能即时热重载。
- [ ] `configSchema` 仅使用受支持类型及 8 个标准 `x-*` 扩展（`x-order`、`x-enumLabels`、`x-secret`、`x-keyCapture`、`x-optionsCommand`、`x-showWhen`、`x-copyUrlTemplate`、`x-copyTitle`）。
- [ ] 持久化文件统一使用「写临时文件 + `Sync` + `Rename`」原子落盘，`shutdown` 与 `defer` 均执行刷盘。
- [ ] 持久化 JSON 损坏或 schema 不兼容时，先备份 `.corrupt-<ts>.bak` 并上报 `log`，再回退安全默认值。
- [ ] **本地 HTTP / OBS 插件**：仅绑定 `127.0.0.1` 并校验回环 `Host`/`Origin`；首次随机生成并原子持久化固定 URL Token（重启不变），未带/错 Token 返回 `401`（写操作强制显式 `X-Srelm-Token`），首次访问写入 30 天 HttpOnly Cookie；发生端口冲突顺延后，将新端口原子回写至 `config.json`（保留原 Token）并通过状态上报带 Token 的 `browserSourceUrl`。

---

## 8. 宿主 UI 集成与安全

- [ ] `status.fields` 展示正常；上报状态不超过 `64` 键且总 JSON `< 64 KiB`；高频场景做了合适节流。
- [ ] `actions` 按钮、`confirm: true` 危险确认、整数 `input` 校验与提示符合预期。
- [ ] `editableFiles` 限制在数据目录内（`<= 2 MiB`）且保存后可触发 `reloadCommand`。
- [ ] 若声明 `eventRules`：`reloadCommand` 失败能正确触发 `.bak` 回滚；`testCommand` **绝不修改**真实计数、覆盖层、键鼠或持久状态。
- [ ] 若含 `keyboardMouse`/`overlay`，具备明确的急停键与自动释放路径。
- [ ] 所有来自弹幕/用户名/外部配置的字符串按不可信输入处理，无命令注入或 XSS 风险。

---

## 9. 实测命令与验收结论

- [ ] 独立模块测试（`go test -race -count=1 ./...`、`go vet ./...`，如有前端含前端单测与构建）全部通过。
- [ ] `go run .\cmd\base -dir <temp> -sim` 协议演练通过。
- [ ] 桌面端导入、`onboarding.json` 引导、配置保存、模拟触发、覆盖更新（数据保留）及卸载清理全部实测通过。
- [ ] 若在工作区仓库维护，已执行 `.\scripts\test-all.ps1` 全部通过（或独立插件已运行其独立前后端检查脚本）。
- [ ] 发布说明中已明确区分「本地模拟联调」与「真实直播间长连接验收」。

**验收结论**：`[ ] 通过，可以发布` / `[ ] 有条件通过` / `[ ] 不通过`
