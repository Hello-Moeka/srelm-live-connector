# AI Agent 插件开发执行手册（Playbook）

本手册专为 **AI Coding Agent** 编写：提供高密度、确定性、零歧义的协议速查、防幻觉边界、不可违背的编码红线以及端到端交付流水线。

开始编写任何插件代码前，必须完整核对本手册与 [PLUGIN-DEVELOPMENT-SPEC.md](./PLUGIN-DEVELOPMENT-SPEC.md)。

---

## 1. 协议与契约单页速查卡

### 1.1 `plugin.json` 完整参照模板

> **注意**：底座对 `plugin.json` 开启 `DisallowUnknownFields()`，任何未列出字段（包括 `sourceDir` 等历史字段）均会导致拒绝加载。

```json
{
  "name": "my-plugin",
  "displayName": "我的互动插件",
  "version": "1.0.0",
  "pluginApiVersion": 1,
  "eventSchemaVersion": 1,
  "minBaseVersion": "1.3.0",
  "entry": {
    "command": ["my-plugin.exe"],
    "workdir": ""
  },
  "subscribe": ["danmu", "gift", "guard", "superchat", "interact"],
  "permissions": {
    "keyboardMouse": false,
    "overlay": false,
    "network": true
  },
  "configSchema": {
    "type": "object",
    "required": ["browserPort"],
    "properties": {
      "browserPort": {
        "type": "string",
        "title": "浏览器源端口",
        "x-order": 10,
        "x-copyTitle": "OBS 浏览器源",
        "x-copyUrlTemplate": "http://127.0.0.1:{browserPort}/?token={browserToken}",
        "default": "17910",
        "pattern": "^[0-9]{1,5}$"
      }
    }
  },
  "configReloadCommand": "reload-config",
  "actions": [
    { "id": "reset", "label": "重置状态", "confirm": true },
    {
      "id": "set-num",
      "label": "设置数值",
      "input": { "type": "integer", "label": "目标值", "min": 0, "max": 10000 }
    }
  ],
  "status": {
    "fields": [
      { "key": "count", "label": "当前数值" },
      { "key": "browserSourceUrl", "label": "浏览器源地址" }
    ]
  },
  "editableFiles": [
    { "path": "custom.json", "label": "自定义数据", "reloadCommand": "reload-custom" }
  ],
  "eventRules": {
    "schemaVersion": 1,
    "path": "rules.json",
    "reloadCommand": "reload-rules",
    "testCommand": "test-rules",
    "resultTitle": "当前计数",
    "resultUnit": "次",
    "defaultValue": 0,
    "defaultRules": []
  },
  "lifecycle": {
    "uninstallCleanup": []
  }
}
```

- 若插件不依赖 `1.2.9+` 的 `user.face`、`1.2.10+` 的 `onboarding.json` 或 `1.3.0+` 特性，**建议省略 `minBaseVersion`** 以兼容所有 `API 1` 底座。
- `subscribe` 只能包含实际消费的类型（从 `danmu`、`gift`、`guard`、`superchat`、`interact`、`system` 中选取）。

### 1.2 `configSchema` 全部 8 个受支持的 `x-*` UI 扩展

| 键 | 宿主处理位置 | 精确语法 |
| --- | --- | --- |
| `x-order` | `App.tsx` | 数字，越小越靠前（缺省 `1_000_000`） |
| `x-enumLabels` | `App.tsx` | `{"enumVal": "显示名称"}` |
| `x-secret` | `config_schema.go` & `App.tsx` | `true`：界面掩码为 `********`（提交保留原值；磁盘明文） |
| `x-keyCapture` | `App.tsx` | `true`：渲染单按键捕获输入框 |
| `x-optionsCommand` | `plugin_actions.go` & `App.tsx` | 字符串命令名：触发扫描，8s 内返回 `{"options":{"<field>":["A","B"]}}` |
| `x-showWhen` | `App.tsx` | `{"otherField":"v"}` 或 `{"otherField":["v1","v2"]}` |
| `x-copyUrlTemplate` | `App.tsx` | 含 `{fieldName}` 的模板串（自动 URL 编码；状态 `browserSourceUrl` 优先） |
| `x-copyTitle` | `App.tsx` | 字符串，配合 `x-copyUrlTemplate` 显示卡片标题（缺省 `"浏览器源"`） |

### 1.3 `onboarding.json` 合法 `targetId`（`data-tour-id`）完整清单

- 通用详情页：`plugin-detail-tabs`、`plugin-status-panel`、`plugin-stats-panel`、`plugin-actions-panel`、`config-save-footer`
- 配置字段：`config-field-<fieldKey>`（将 `<fieldKey>` 替换为 `configSchema.properties` 中的实际属性名）
- 事件规则页：`er-header-panel`、`er-tabs-bar`、`er-rules-list`
- 合法 `tab`：`""` | `"overview"` | `"config"` | `"rules"` | `"files"`
- 合法 `preferredSide`：`""` | `"top"` | `"bottom"` | `"left"` | `"right"`（缺省 `"bottom"`）

### 1.4 双向 IPC 消息样本（stdio UTF-8 单行 JSON）

**底座 → 插件**：

```json
{"v":1,"type":"hello","id":"hello-1","payload":{"base":"1.3.1","protocol":1}}
{"v":1,"type":"ping","id":"ping-42"}
{"v":1,"type":"command","id":"reset","payload":{"cmd":"reset"}}
{"v":1,"type":"command","id":"action:my-plugin:set-num:1734320000:1","payload":{"cmd":"set-num","value":12}}
{"v":1,"type":"command","id":"options:my-plugin:target:1734320001:2","payload":{"cmd":"scan-targets"}}
{"v":1,"type":"command","id":"event-rules:my-plugin:1734320002:3","payload":{"cmd":"reload-rules"}}
{"v":1,"type":"command","id":"event-rules:my-plugin:1734320003:4","payload":{"cmd":"test-rules","rule":{},"input":{}}}
{"v":1,"type":"shutdown","id":"bye"}
```

**插件 → 底座**：

```json
{"v":1,"type":"ready","id":"r1","payload":{"plugin":"my-plugin","version":"1.0.0"}}
{"v":1,"type":"pong","id":"ping-42"}
{"v":1,"type":"log","id":"log-1","payload":{"level":"info","msg":"started"}}
{"v":1,"type":"action","id":"state-1","payload":{"count":10,"browserSourceUrl":"http://127.0.0.1:17910/"}}
{"v":1,"type":"action","id":"options:my-plugin:target:1734320001:2","payload":{"options":{"target":["A","B"]}}}
{"v":1,"type":"action","id":"event-rules:my-plugin:1734320002:3","payload":{"eventRules":{"ok":true}}}
{"v":1,"type":"action","id":"event-rules:my-plugin:1734320003:4","payload":{"result":{"matched":true,"conditions":[],"valueBefore":0,"valueAfter":10,"delta":10,"multiplier":1}}}
```

若插件在 `plugin.json` 中声明 `license.required: true`，还需按请求 `id` 响应声明式授权命令（普通免费插件无需处理；完整字段约定见 [contracts/protocol.md#14-控制命令command](../contracts/protocol.md#14-控制命令command)）：

```json
// 底座 -> 插件
{"v":1,"type":"command","id":"license:my-plugin:status:1","payload":{"cmd":"license-status"}}
{"v":1,"type":"command","id":"license:my-plugin:activate:2","payload":{"cmd":"license-activate","key":"<license-key>"}}
{"v":1,"type":"command","id":"license:my-plugin:unbind:3","payload":{"cmd":"license-unbind"}}

// 插件 -> 底座（复用请求 id，严禁返回明文卡密）
{"v":1,"type":"action","id":"license:my-plugin:status:1","payload":{"license":{"state":"active","maskedKey":"XXXX-****-****-ABCD","message":"授权有效"}}}
```

### 1.5 六类 `event` 完整样本

```json
{"v":1,"type":"event","id":"ev-1","payload":{"schemaVersion":1,"id":"bili-1","kind":"danmu","source":"bilibili","ts":"2026-12-16T05:00:00Z","room":"23617630","user":{"uid":1001,"uname":"观众A","face":"https://i0.hdslb.com/bfs/face/a.jpg"},"data":{"text":"你好"}}}
{"v":1,"type":"event","id":"ev-2","payload":{"schemaVersion":1,"id":"bili-2","kind":"gift","source":"bilibili","ts":"2026-12-16T05:00:01Z","room":"23617630","user":{"uid":1001,"uname":"观众A"},"data":{"giftName":"爱心抱枕","blindGiftName":"心动盲盒","quantity":2,"unitPrice":1}}}
{"v":1,"type":"event","id":"ev-3","payload":{"schemaVersion":1,"id":"bili-3","kind":"guard","source":"bilibili","ts":"2026-12-16T05:00:02Z","room":"23617630","user":{"uid":1001,"uname":"观众A"},"data":{"guardLevel":3,"quantity":1}}}
{"v":1,"type":"event","id":"ev-4","payload":{"schemaVersion":1,"id":"ev-4","kind":"superchat","source":"bilibili","ts":"2026-12-16T05:00:03Z","room":"23617630","user":{"uid":1001,"uname":"观众A"},"data":{"text":"加油","amount":30}}}
{"v":1,"type":"event","id":"ev-5","payload":{"schemaVersion":1,"id":"bili-5","kind":"interact","source":"bilibili","ts":"2026-12-16T05:00:04Z","room":"23617630","user":{"uid":1001,"uname":"观众A"},"data":{"msgType":2}}}
{"v":1,"type":"event","id":"ev-6","payload":{"schemaVersion":1,"id":"bili-6","kind":"system","source":"bilibili","ts":"2026-12-16T05:00:05Z","room":"23617630","data":{"command":"ONLINE_RANK_COUNT","unknown":true}}}
```

---

## 2. 防幻觉数据边界清单

| 底座明确提供 | 底座绝对不提供（禁止编写相关逻辑或假定字段） |
| --- | --- |
| 6 类归一化事件及 `schemaVersion`、`id`、`kind`、`source`、`ts`、可选 `room`、可选 `user.{uid,uname,face}` | ❌ B 站 Cookie、`SESSDATA`、弹幕 Token、`session.dat` |
| `gift` 的 `giftName`、`blindGiftName`、`quantity`、`unitPrice` | ❌ 粉丝牌名称/等级、是否房管、非上舰事件中的大航海等级 |
| `guard` 的 `guardLevel` (0..3)、`quantity` | ❌ 礼物 `giftId`、货币原始名称 `coin_type`、弹幕颜色/表情 URL |
| `superchat` 的 `text`、`amount`；`interact` 的 `msgType` (1..6) | ❌ 房间实时人气值、开播/下播事件、主播信息推送 |
| 环境变量 `SRELM_PLUGIN_DATA_DIR` 与 `config.json` / `rules.json` / `editableFiles` 原子落盘 | ❌ 代发弹幕、禁言、改标题等 B 站写操作 RPC |

> 注意：`user.face` 仅在 `danmu`、`gift`、`guard`、`superchat` 缺失时触发 800ms 公开名片接口补全；`interact` 仅透传原始包自带头像，不保证一定有 `face`。插件展示头像时必须妥善处理 `face == ""` 的回退默认头像。

---

## 3. 10 条不可违背的编码红线

1. **模块完全解耦**：插件目录下建立独立 `go.mod`，严禁 `import "lockchain-base/internal/..."`；不修改底座代码来适配单个插件业务。
2. **消费端 Tolerant Reader**：解析 `ipc.Message`、`Event`、`User`、`Data`、`Command` **绝对禁止调用 `DisallowUnknownFields()`**，也**不得调用底座 `events.Validate`**。
3. **入口路径规则**：`entry.command[0]` 必须是插件目录内真实存在的相对路径文件（如 `["my-plugin.exe"]`），绝不可依赖 `PATH` 命令名或绝对路径。
4. **stdout 纯净与单写者 Flush**：所有 stdout 写入必须经同一把互斥锁或专用写 goroutine 串行输出单行 JSON（`<= 1 MiB`）并立即 `Flush()`；日志只走 `type: "log"`。
5. **5s 就绪 + 快速心跳**：进程启动后立即初始化协议循环并在 `5s` 内发出 `ready`；`ping` 必须在读取线程立即回同 `id` 的 `pong`，绝不等待慢锁或网络 IO。
6. **2s 优雅退场**：收到 `shutdown` 或 `stdin` EOF 时触发 `flush` 落盘、关闭本地 HTTP 服务器（超时 `<= 800ms`），在 `2s` 宽限内退出，不泄漏子进程。
7. **命令 ID 原样复用**：凡是 `x-optionsCommand`、`eventRules.reloadCommand`、`eventRules.testCommand` 或需确认的命令，响应 `action.id` 必须与请求 `command.id` 完全一致。
8. **事件幂等去重与 `testCommand` 零副作用**：按 `event.id` 做有界去重；处理 `testCommand` 时只返回计算结果，绝对不能修改运行计数、状态文件、覆盖层或键鼠状态。
9. **原子落盘与损坏隔离**：写入配置或持久化状态必须“临时文件 + `Sync` + `Rename`”；JSON 解析失败或版本不匹配时必须先重命名为 `.corrupt-<ts>.bak` 并上报 `log`，绝不静默丢弃或直接覆写。
10. **端口冲突顺延自动持久化**：内置 HTTP 服务遇到端口占用顺延监听新端口时，必须仅绑定 `127.0.0.1`，将新端口原子写回 `SRELM_PLUGIN_DATA_DIR/config.json`，并通过 `action` 上报更新后的 `browserSourceUrl`。

---

## 4. AI Agent 标准交付流水线（6 阶段）

### 阶段 1：清单与协议建模

- 确定唯一稳定 `name`（纯目录安全名），设定 `subscribe` 最小集合与 `permissions`。
- 设计 `configSchema`（使用 8 个标准 `x-*` 扩展）、`actions`、`status.fields`（`<= 64` 键）、可选 `eventRules` 与 `onboarding.json`（严格对照 `data-tour-id` 列表）。

### 阶段 2：实现独立协议内核

- 实现带行界限制的读取器（防超长行截断卡死）+ 单写者发送器 + `ready`/`ping`/`shutdown` 生命周期 + 宽容事件解析器。
- 从 `os.Getenv("SRELM_PLUGIN_DATA_DIR")` 定位可写数据目录（空值回退本地临时/工作目录，方便脱离底座直接测试）。

### 阶段 3：实现业务逻辑与持久化

- 实现事件幂等去重、配置热重载、状态节流上报（建议 `200ms` 合并）、原子持久化与损坏备份。
- 若含本地 Web 服务：实现端口顺延 + `config.json` 回写 + `127.0.0.1` 绑定 + `browserSourceUrl` 上报。

### 阶段 4：编写必备自动化测试套件

每个新插件的 Go 测试必须包含以下 6 类用例：
1. **清单与引导合法性校验测试**：使用 JSON 解码校验 `plugin.json`（含 `DisallowUnknownFields` 语义模拟或通过工作区底座测试）及 `onboarding.json` 无重复步骤 ID。
2. **协议生命周期测试**：验证 5s 内输出 `ready`、`ping` 秒回同 `id` `pong`、`shutdown` 与 `stdin` EOF 优雅退出、超长行/坏 JSON 恢复不崩。
3. **未来底座未知字段夹具测试（必备）**：构造含顶层未知键、`"user":{"uid":1,"uname":"u","face":"https://...","futureUserField":123}`、`data` 含 `"futureDataField":"abc"` 的事件，断言业务**100% 正常触发、零丢弃**。
4. **业务边界与幂等测试**：重复 `event.id` 去重、缺失 `room`/`user`/`face` 安全处理、`testCommand` 零副作用断言。
5. **持久化与损坏恢复测试**：原子写盘、损坏文件生成 `.corrupt-*.bak` 回退默认态、端口顺延回写 `config.json` 保留其他配置字段。
6. **状态大小限制自检**：确保上报的状态键数 `<= 64` 且 JSON 体积远低于 `64 KiB`。

### 阶段 5：本地编译与 `cmd/base -sim` 实测

```powershell
# 在插件目录
go test -race -count=1 ./...
go vet ./...
go build -trimpath -ldflags="-s -w" -o ".\<name>.exe" .

# 在仓库根目录搭建临时底座环境实测
$work = Join-Path $env:TEMP "srelm-agent-verify"
$pdir = Join-Path $work "plugins\<name>"
New-Item -ItemType Directory -Force $pdir | Out-Null
Copy-Item ".\plugins\<dir>\plugin.json", ".\plugins\<dir>\<name>.exe" $pdir
go run .\cmd\base -dir $work -sim
```

### 阶段 6：工作区回归与发布规范检查

- 若插件属于本开源仓库，更新对应构建/测试/打包脚本后执行 `.\scripts\test-all.ps1` 并确保全绿；
- 按 [AGENTS.md](../AGENTS.md) 强制规则停止并向用户报告验收结果，**主动询问**是否提交推送至公开 GitHub（`Hello-Moeka/srelm-live-connector`）以及是否打包发布至上海阿里云（`https://update.srelm.cn`，发布后官网 `https://app.srelm.cn` 自动同步），**禁止擅自 `git push` 或远端发布**。
- 若开发的是商业闭源插件，请转至私有工作区 `e:\OpenCode\Srelm商业化平台`，遵循「测试与混淆打包 → 询问是否自动注册 `CEK`（或手动登记）→ 询问推送私有 GitHub 与发布阿里云」流程。

---

## 5. AI 常见失误自检表

- [ ] 是否错用了 `json.NewDecoder(...).DisallowUnknownFields()` 解析入站事件或 IPC 消息？→ **必须删除**。
- [ ] 是否从插件代码中 `import` 了 `lockchain-base/internal/*`？→ **必须移除，独立实现**。
- [ ] 是否在 `entry.command[0]` 写了 `"python"`、`"cmd"` 或绝对路径？→ **必须改为插件目录内相对可执行文件名**。
- [ ] 是否在事件 `data` 中读取 `uid`/`uname` 或废弃键 `num`/`price`/`guard_level`/`msg_type`？→ **必须改为从顶层 `user` 与规范 `data` 键读取**。
- [ ] 是否在 `stdout` 使用了 `fmt.Println` / `log.Println`？→ **必须改用 `os.Stderr` 或协议 `type: "log"`**。
- [ ] 是否在 `onboarding.json` 中编造了不存在的 `targetId`？→ **必须核对 1.3 节锚点清单**。
- [ ] 本地 HTTP 端口顺延后是否忘记回写 `config.json` 与上报 `browserSourceUrl`？→ **必须补齐**。
- [ ] 单元测试是否缺少“未来底座未知字段夹具”用例？→ **必须补齐**。
