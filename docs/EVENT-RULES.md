# 可视化事件规则手册

Srelm 底座内置了一套声明式的**可视化事件规则编辑器**（源码：`internal/eventrules/` 与 `cmd/gui-wails/event_rules.go`）。插件只需在 `plugin.json` 声明 `eventRules` 并处理两条指令，即可零前端代码获得条件编辑、UID 过滤、冲突预警、未保存提示、失败自动回滚与单条模拟测试能力。

底座只负责配置存储、规则文件管理与测试 UI；**真实直播事件触发时的规则匹配与数值计算由插件自身执行**（也可参考或复用本规范描述的精确求值语义）。

---

## 1. 清单声明规范（`plugin.json`）

```json
{
  "eventRules": {
    "schemaVersion": 1,
    "path": "rules.json",
    "reloadCommand": "reload-rules",
    "testCommand": "test-rules",
    "resultTitle": "剩余次数",
    "resultUnit": "次",
    "defaultValue": 10,
    "defaultRules": []
  }
}
```

| 字段 | 必填 | 类型 | 说明 |
| --- | --- | --- | --- |
| `schemaVersion` | 是 | integer | 固定为 `1` |
| `path` | 是 | string | 规则文件在 `SRELM_PLUGIN_DATA_DIR` 内的安全相对路径（如 `rules.json`），禁止绝对路径或目录穿越 |
| `resultTitle` | 是 | string | 测试结果与计数标题，例如 `"剩余次数"` |
| `reloadCommand` | 建议 | string | 规则保存后发送给插件的命令名（若为空，修改规则不会通知插件重载） |
| `testCommand` | 建议 | string | 单条规则测试命令名（若为空，规则测试按钮不可用） |
| `resultUnit` | 否 | string | 结果单位，例如 `"次"` |
| `defaultValue` | 否 | integer | 规则测试页“当前值”的默认输入值，**不代表插件真实初始计数** |
| `defaultRules` | 否 | array | 首次无规则文件时初始化使用的默认规则数组，加载 `plugin.json` 时即执行 `ValidateDocument` 校验 |

> 清单中 `eventRules` 启用了严格校验，拼写错误或未知字段会在加载插件时直接报错拒绝。

---

## 2. 持久化文件与未保存保护/备份机制

均位于 `<SRELM_PLUGIN_DATA_DIR>/` 下：

| 文件名 | 作用 |
| --- | --- |
| `<eventRules.path>`（通常为 `rules.json`） | 当前生效规则文档（唯一合法对象格式，`schemaVersion: 1`） |
| `<eventRules.path>.bak`（如 `rules.json.bak`） | 每次覆盖既有规则文件前写入的上一版备份；当 `reloadCommand` 失败或超时时，宿主自动用 `.bak` 回滚恢复并重新通知插件 |

底座已移除 `event-rules.draft.json` 磁盘草稿模式（应用规则成功后自动清理旧残留草稿文件）。编辑区改为纯内存脏状态对比：存在未应用改动时，「礼物与弹幕规则」（原「事件规则」）页签显示橙点指示；切换页签、离开插件或关闭窗口时弹出三选一确认框（「保存并离开 / 放弃修改并离开 / 继续编辑」）。旧数组格式、其他 `schemaVersion` 或未知结构不会被自动迁移，加载时会校验失败。

---

## 3. 规则文档结构与字段约束（`schemaVersion: 1`）

```json
{
  "schemaVersion": 1,
  "rules": [
    {
      "id": "gift-ticket-1",
      "title": "人气票加 10",
      "enabled": true,
      "event": "gift",
      "userFilter": {
        "enabled": true,
        "uids": [10450385]
      },
      "match": {
        "giftName": "人气票",
        "minQuantity": 1
      },
      "action": {
        "type": "add",
        "value": 10,
        "allowNegative": false
      }
    }
  ]
}
```

### 字段校验规则（对照 `internal/eventrules/validate.go`）

1. **文档顶层**：
   - `schemaVersion` 必须为 `1`。
   - `rules` 中每条规则的 `id` 非空且文档内唯一。
   - **自动标题说明（`v1.4.6+`）**：桌面端编辑器取消手动输入规则标题，改为根据事件条件、用户过滤与结果动作**自动拼接**展示并在新增/复制/编辑/保存应用时写入 `rule.title`；后端与导入校验仍完全兼容历史 `title` 字段。
2. **事件类型 `event`**（仅支持 5 类业务事件，不含 `system`）：
   - `"danmu"` | `"gift"` | `"guard"` | `"superchat"` | `"interact"`
3. **用户过滤 `userFilter`**：
   - `enabled: false`：匹配所有用户；
   - `enabled: true`：`uids` 必须非空、全为正整数（`> 0`）且不能重复；命中列表中任意一个 UID 即通过。
4. **条件匹配 `match`（按 `event` 类型校验）**：
   - `danmu`：`text` 必填非空；`textMode` 为 `"contains"`（默认，子串包含）或 `"exact"`（完全相等）。
   - `gift`：`giftName` 必填非空；`minQuantity >= 0`（为 `0` 时等效最低数量 `1`）。
   - `guard`：`guardLevel` 必须为 `1`（总督）、`2`（提督）或 `3`（舰长）；`minQuantity >= 0`。
   - `superchat`：`minAmount >= 0`（人民币元）。
   - `interact`：`interactType` 必须为 `1..6`（`1` 入场、`2` 关注、`3` 分享、`4` 特别关注、`5` 互相关注、`6` 点赞）。
5. **结果动作 `action`**：
   - `type`：`"add"`（增加）、`"subtract"`（减少）、`"multiply"`（翻倍 / 乘倍）、`"set"`（设为固定值）、`"reset"`（清零）。
   - `add` / `subtract`：`value` 必须 `> 0`。
   - `multiply`：`value` 必须 `>= 2`（整数倍率）。
   - `set`：`value` 必须 `!= 0`（归零必须使用 `reset`）。
   - `allowNegative`：为 `false` 时，单条规则执行后的结果低于 `0` 会被截断为 `0`；为 `true` 时允许负值。

### 规则重叠告警（`Warnings`）

编辑器会检测同事件类型下已启用规则之间是否存在条件重叠（例如同礼物名、同舰长等级、同互动类型、任意两个启用 SC 规则、或包含式弹幕规则与精确/包含规则重叠，且双方 `userFilter` 存在交集），在界面展示提醒但**允许保存**，按规则列表顺序依次执行。

---

## 4. 精确求值语义（对照 `internal/eventrules/evaluate.go`）

1. **顺序求值**：遍历 `rules`，跳过 `enabled == false` 的规则；同一事件可依次命中多条规则（包括盲盒：若一条规则匹配 `giftName`、另一条匹配 `blindGiftName`，会按列表顺序先后触发）。
2. **且（AND）条件**：单条规则内的 `enabled`、事件类型、`userFilter` 与全部 `match` 条件同时满足才算命中。
3. **盲盒礼物匹配**：对于 `gift` 事件，只要 `event.data.giftName == rule.match.giftName` **或** `event.data.blindGiftName == rule.match.giftName` 即视为礼物名称命中。
4. **倍率（`multiplier`）计算**：
   - `danmu`、`interact`：倍率固定为 `1`；
   - `gift`、`guard`：倍率 = 事件 `data.quantity`（下限夹紧为 `0`）；
   - `superchat`：倍率 = 事件 `data.amount`（取整为 `int64`）。
5. **动作计算与防溢出**：
   - `add`：`after = current + value * multiplier`（使用 `safeMul` / `safeAdd` 饱和到 `int64` 上下界，防止整数溢出反转）；
   - `subtract`：`after = current - value * multiplier`（同样做饱和运算）；
   - `multiply`：对于 `gift` 与 `guard` 按 `quantity` 连乘（`after = current × value^quantity`，例如当前 `100`、倍率 `2`、连送 `2` 个即 `100 × 2 × 2 = 400`），对于 `danmu`、`interact`、`superchat` 单次生效（`times = 1`，避免醒目留言按金额指数爆表），全程使用 `safePowMul` 饱和到 `int64` 上下界；
   - `set`：`after = value`；
   - `reset`：`after = 0`；
   - 若 `!allowNegative && after < 0`，则 `after = 0`。

---

## 4.1 规则导入导出（编辑器内置能力）

事件规则编辑器顶部内置「导入规则」与「导出规则」功能（基于 `cmd/gui-wails/event_rules.go` 与 `EventRulesEditor.tsx`）：

- **导出规则**：支持自由勾选 5 类事件分类（提供「全选」「仅当前分页」「仅选有规则分类」快捷预设），导出为标准 `schemaVersion: 1` JSON 文件（`ExportEventRulesFile`）或一键复制到剪贴板。
- **导入规则**：支持选择 `.json` 文件（`PickEventRulesImportFile`）、读取剪贴板或直接粘贴修改 JSON 文本；实时校验格式与规则约束后，提供「追加合并」「仅覆盖涉及分类」「覆盖全部规则」三种模式（冲突 ID 自动重命名），先导入到当前内存编辑区预览（不直接落盘），由用户确认后再点击「保存并应用规则」正式生效。

---

## 5. IPC 命令协议（应用重载 & 单条测试）

宿主发送命令后会等待最多 **`8s`**，插件必须**原样复用请求 `id`** 返回 `type: "action"` 响应。

### 5.1 应用并重载规则（`reloadCommand`）

宿主先原子写入规则文件（并写好 `.bak` 备份），随后发送：

```json
{"v":1,"type":"command","id":"event-rules:my-plugin:1734320000:1","payload":{"cmd":"reload-rules"}}
```

插件读取 `<SRELM_PLUGIN_DATA_DIR>/<eventRules.path>` 并校验，返回：

- 成功：

  ```json
  {"v":1,"type":"action","id":"event-rules:my-plugin:1734320000:1","payload":{"eventRules":{"ok":true}}}
  ```

- 失败（宿主收到 `ok: false`、顶层 `error` 或超时时，会自动用 `.bak` 恢复旧规则并再次发送 `reloadCommand`）：

  ```json
  {"v":1,"type":"action","id":"event-rules:my-plugin:1734320000:1","payload":{"eventRules":{"ok":false,"error":"invalid rule json"}}}
  ```

### 5.2 单条规则测试（`testCommand`，必须零副作用）

宿主发送（`rule` 与 `input` 结构对应 `internal/eventrules.Rule` 与 `TestInput`）：

```json
{
  "v": 1,
  "type": "command",
  "id": "event-rules:my-plugin:1734320001:2",
  "payload": {
    "cmd": "test-rules",
    "rule": {
      "id": "gift-1",
      "title": "人气票",
      "enabled": true,
      "event": "gift",
      "userFilter": {"enabled": false},
      "match": {"giftName": "人气票", "minQuantity": 1},
      "action": {"type": "add", "value": 10, "allowNegative": false}
    },
    "input": {
      "uid": 10001,
      "uname": "测试用户",
      "giftName": "人气票",
      "blindGiftName": "",
      "quantity": 3,
      "current": 5
    }
  }
}
```

插件**只能做纯计算，严禁修改真实计数、覆盖层、键鼠或持久化文件**，返回 `payload.result`（对应 `internal/eventrules.TestResult`）：

```json
{
  "v": 1,
  "type": "action",
  "id": "event-rules:my-plugin:1734320001:2",
  "payload": {
    "result": {
      "matched": true,
      "conditions": [
        {"label": "规则已启用", "passed": true, "detail": "已启用"},
        {"label": "事件类型", "passed": true, "detail": "需要 gift，收到 gift"},
        {"label": "用户范围", "passed": true, "detail": "所有用户"},
        {"label": "礼物名称", "passed": true, "detail": "需要 人气票，收到礼物 人气票 / 盲盒 "},
        {"label": "最低数量", "passed": true, "detail": "需要至少 1，收到 3"}
      ],
      "valueBefore": 5,
      "valueAfter": 35,
      "delta": 30,
      "multiplier": 3
    }
  }
}
```
