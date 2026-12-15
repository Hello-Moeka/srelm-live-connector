# Srelm 直播底座架构与更新运维规范

本文档面向底座维护者与插件架构审查者，说明 `SrelmB站玩法连接器`（当前底座 `v1.2.13`）的宿主边界、解耦原则、独立更新与版本门禁机制。

## 1. 核心设计目标

1. **底座与插件彻底解耦**：
   - 底座只负责 B 站登录态管理（DPAPI 加密 `session.dat`）、WSS 弹幕/礼物连接、事件归一化、插件生命周期与进程树回收（Windows Job Object）、宿主配置/规则编辑器渲染及在线更新调度。
   - 插件是独立的原生子进程（支持各自独立的 `go.mod` 或其他语言自包含运行目录），不得反向依赖底座 `internal/*` 包；底座代码、UI 交互与打包脚本不得硬编码具体插件 ID 或掺杂插件专属业务。
2. **底座与插件可独立发布与热更新**：
   - 底座升级不绑定插件同发；插件修复或迭代不要求重发底座。
   - **底座原地热重启**：桌面端下载校验底座 ZIP 并暂存后，记录运行中插件列表，停止直播与插件并通过 `.exe.old` 替换与 `--wait-pid` 绕过单实例锁完成秒级重启，新进程自动恢复此前运行的插件。
   - **插件不断播热更新**：在保持 B 站 WSS 连接与其他插件持续运行的前提下，预解压与校验新版本 ZIP 后，仅短暂停止目标插件、原子交换目录并按原运行状态恢复启动。

## 2. 单向向后兼容原则

在 `protocol=1`、`pluginApiVersion=1`、`eventSchemaVersion=1` 生命周期内，底座与插件遵循**单向向后兼容（Unidirectional Backward Compatibility）**：

- **新版底座必须 100% 兼容旧版插件**：底座只做 Additive-Only 演进（只增可选字段与可选能力，不删改既有协议字段语义）。升级底座不得破坏旧版插件或逼迫旧插件同步发版。
- **新插件不要求兼容旧版底座**：当新插件依赖某项底座新增能力时，可通过 `plugin.json` 的可选字段 `minBaseVersion` 显式声明最低底座版本要求；旧底座用户先升级底座即可使用新插件。
- **不依赖新底座能力的插件应省略 `minBaseVersion`**：未声明 `minBaseVersion` 的插件默认兼容同一 `pluginApiVersion=1` / `eventSchemaVersion=1` 下的任意底座版本。

## 3. 生产端严校验 vs 消费端宽容解析（Tolerant Reader）

| 边界 | 负责方 | 校验策略 | 原因 |
| --- | --- | --- | --- |
| `plugin.json` / `onboarding.json` | 底座（加载/导入/打包） | **严格拒绝未知字段**（`DisallowUnknownFields`） | 防止插件清单拼写错误或误用已移除字段静默失效 |
| `event.schema.json` 出站事件 | 底座（发送给插件前） | **严格校验**（`additionalProperties: false`） | 防止底座泄露未定义字段、Cookie 或凭据 |
| 运行期 `ipc` / `event` / `command` 入站解析 | 插件（消费底座消息） | **宽容读取（Tolerant Reader）** | 忽略底座新增可选字段（如 `user.face`），只校验必需字段与合法数值范围，确保新版底座不打断旧插件 |

## 4. `minBaseVersion` 全链路门禁

当插件在 `plugin.json` 声明 `"minBaseVersion": "x.y.z"` 时，底座与发布工具在全部链路执行统一语义检查：

1. **发布清单生成（`srelm-release`）**：优先使用显式 `--min-base-version`；否则自动读取插件 `plugin.json` 中的 `minBaseVersion`；均为空时保持空串（不再强行写入当前最新底座版本，避免误锁死旧底座用户）。
2. **在线更新检查与引导（`updater_actions.go` + 前端 UI）**：当本地底座版本低于 `minBaseVersion` 时，返回 `RequiresBaseUpdate=true`，前端阻止盲目热更新并直接提供「先升级底座 / 重启升级底座」操作入口。
3. **离线导入 / 覆盖更新（`plugin_actions.go`）**：`ImportPluginZip`、`ImportPluginFolder`、`UpdatePluginZip`、`UpdatePluginFolder` 在解压覆盖前拦截不满足 `minBaseVersion` 的安装包。
4. **启动扫描兜底（`app.go`）**：`refreshPluginManifests` 校验 `ValidateContract` 与 `ValidateMinBaseVersion`，防止手动拷入目录绕过门禁。

## 5. 四层标准化文档体系

| 层级 | 定位 | 核心文件 |
| --- | --- | --- |
| Layer 1 · 契约层 | 机器可读 Schema 与进程传输协议（最高优先级） | [`contracts/protocol.md`](../contracts/protocol.md)、[`contracts/plugin.schema.json`](../contracts/plugin.schema.json)、[`contracts/event.schema.json`](../contracts/event.schema.json)、[`contracts/onboarding.schema.json`](../contracts/onboarding.schema.json) |
| Layer 2 · 底座层 | 底座使用、架构边界、事件映射与发布运维 | [`README.md`](../README.md)、本文档、[`docs/EVENT-MAPPING.md`](./EVENT-MAPPING.md)、[`docs/EVENT-RULES.md`](./EVENT-RULES.md) |
| Layer 3 · 插件开发层 | 插件开发总览、硬规范、开发指南、验收清单与最小示例 | [`docs/PLUGINS.md`](./PLUGINS.md)、[`docs/PLUGIN-DEVELOPMENT-SPEC.md`](./PLUGIN-DEVELOPMENT-SPEC.md)、[`docs/PLUGIN-DEVELOPMENT-GUIDE.md`](./PLUGIN-DEVELOPMENT-GUIDE.md)、[`docs/PLUGIN-ACCEPTANCE-CHECKLIST.md`](./PLUGIN-ACCEPTANCE-CHECKLIST.md)、[`docs/examples/minimal-plugin/`](./examples/minimal-plugin/README.md) |
| Layer 4 · 独立插件层 | 各官方插件的独立说明、运行要求与数据目录说明 | [`plugins/srelm-chain/README.md`](../plugins/srelm-chain/README.md)、[`plugins/srelm-monopoly/README.md`](../plugins/srelm-monopoly/README.md)、[`plugins/srelm-leaf/README.md`](../plugins/srelm-leaf/README.md) |
