# 直播间大富翁 — Srelm 直播底座插件完整设计方案

## 1. Srelm 底座能力核查与观众头像方案

### 1.1 底座事件契约核查结论（基于 Srelm v1.2.8）
经核查 Srelm 上游底座规范（`docs/EVENT-MAPPING.md` 与 `docs/PLUGIN-DEVELOPMENT-SPEC.md`）：
- **当前 Srelm 底座不提供观众头像字段**。规范第 3 行明确规定：“底座只向插件发送执行玩法所需的归一化字段，不发送 Cookie、认证 token、二维码凭证、头像或完整原始 WebSocket 包”。
- 归一化事件信封中的 `user` 对象仅包含：
  - `user.uid`（整数）：观众 B 站 UID
  - `user.uname`（字符串）：观众昵称
- 礼物事件（`kind: "gift"`）会额外在 `data` 中提供 `giftName`（爆出礼物名）、`blindGiftName`（盲盒名称，例如 `心动盲盒`）、`quantity`（数量）与 `unitPrice`（单价）。

### 1.2 三层头像获取与零破图方案
为了在不修改封闭的 Srelm 底座前提下，稳定把观众头像作为棋子渲染在棋盘格上，本方案采用**三层递进 + 零破图兜底**架构：

| 层级 | 来源 | 处理方式 | 优点与边界 |
|---|---|---|---|
| **第 1 层（优先）** | 主播自定义绑定头像 | 主播在 GUI 玩家面板中为指定 `uid` 绑定本地图片或自定义图片 URL，持久化到 `SRELM_PLUGIN_DATA_DIR/avatars-custom.json` | 100% 可控，适合房管/高粘性老粉定制形象 |
| **第 2 层（默认自动）** | Go 插件本地头像代理 `/api/avatar/{uid}` | 1. 声明 `permissions.network: true`<br>2. 优先命中 `SRELM_PLUGIN_DATA_DIR/avatar-cache/{uid}.webp`（TTL 24 小时）<br>3. 未命中时经单飞限流队列请求 B 站公开名片接口 `https://api.bilibili.com/x/web-interface/card?mid={uid}` 获取 `data.card.face`，后端拉取图片流后以同源方式返回前端 | 无需 Cookie/登录态，由 Go 后端同源代理彻底规避浏览器 CORS 与 B 站 Referer 防盗链限制 |
| **第 3 层（兜底）** | 液态玻璃首字徽章 | 前端 `<img>` 加载失败、网络受限、接口限流或处于本地模拟（`source: "sim"`）时，根据 `uid` 确定性映射双色渐变背景 + 昵称首字圆形棋子 | 保证直播画面永远不会出现浏览器破图图标 |

> **底座演进建议**：若未来允许扩展 Srelm 底座事件契约，可在 `user` 对象中增加可选字段 `avatar?: string`（由底座在解析 `DANMU_MSG`/`SEND_GIFT_V2`/`SUPER_CHAT_MESSAGE` 时透传原始 `face` URL），插件侧优先读取该字段，未提供时无缝退回上述代理与兜底链路。

---

## 2. 系统总体架构

正式插件遵循 Srelm `pluginApiVersion: 1`、`eventSchemaVersion: 1` 与同级插件（`捡叶子2`）架构，将插件主程序打包为原生单 EXE，前后端合一：

```text
+-------------------------------------------------------------------+
| Srelm 直播底座 (v1.2.8)                                            |
|   B 站直播间 WSS -> 归一化事件信封 (uid, uname, giftName, ...)      |
+---------------------------------+---------------------------------+
                                  | stdin/stdout (UTF-8 JSON Lines v1)
                                  v
+-------------------------------------------------------------------+
| srelm-monopoly.exe (Go 插件主进程, 仅监听 127.0.0.1:<port>)        |
|  +- IPC 协议引擎: ready / ping-pong / shutdown / action / log     |
|  +- 事件去重与规则引擎: 盲盒/礼物匹配 -> 玩家建档 & 累加摇骰次数   |
|  +- 棋盘状态机: 格子列表、玩家坐标、圈数、连锁结算、战报日志        |
|  +- 持久化存储: SRELM_PLUGIN_DATA_DIR (state.json / rules.json)   |
|  +- 头像代理: GET /api/avatar/{uid} (限流 + 磁盘缓存)              |
|  +- HTTP + SSE/WS 服务: 托管内置 Web 静态资源 & 实时状态广播       |
+-----------------+-------------------------------+-----------------+
                  | HTTP + WebSocket / SSE        | HTTP + WebSocket / SSE
                  v                               v
+---------------------------------+ +-------------------------------+
| 主播操作 GUI 窗口 (浏览器/WebView) | | OBS 半透明浏览器源             |
| http://127.0.0.1:17890/         | | http://127.0.0.1:17890/?mode=overlay |
| - 实时棋盘预览 & 点击编辑格子     | | - 纯透明背景抠底               |
| - 选择玩家手动摇骰 & 指令触发     | | - 透明度 0%-100% 实时可调     |
| - 礼物规则配置 & 事件模拟器       | | - 同步播放骰子旋转与棋子跳步   |
| - 透明度 / 主题 / 折射性能设置    | | - 可选悬浮观众剩余次数面板     |
+---------------------------------+ +-------------------------------+
```

*注：本阶段交付的 UI 示例项目在 `web/` 中通过 `BroadcastChannel` + `localStorage` 实现主播 GUI 窗口与 OBS 透明浏览器源之间的毫秒级跨窗口实时同步，后续接入 Go 后端时仅需将 `syncChannel.ts` 替换为 WebSocket/REST 适配层即可平滑升级。*

---

## 3. 玩法规则与状态机设计

### 3.1 格子类型与额外操作
每个格子支持自定义**标题（主玩法）**、**副文案（详细说明/处罚细节）**、**徽章标签**、**玻璃色调（tint）**，并可附加以下 **6 种操作语义（1 种常规 + 5 种额外操作）**：

| `actionType` | 中文名称 | 执行逻辑 |
|---|---|---|
| `none` | 纯内容格 | 仅触发当前格子的播报与直播互动内容（如“撒娇八连”“含水读弹幕”） |
| `random_teleport` | 随机传送 | 在棋盘所有非当前格中随机抽取一个目标格，将玩家棋子瞬移至该格并记录轨迹 |
| `forward` | 前进 N 步 | 在当前位置基础上沿顺时针继续前进 `actionSteps`（1–12）步，遵守终点越界规则 |
| `backward` | 后退 N 步 | 沿逆时针退回 `actionSteps`（1–12）步，最低退至起点 `0`（不倒扣圈数） |
| `back_to_start` | 回到原点 | 立即将玩家传送回索引 `0`（起点） |
| `goto_finish` | 直达终点 | 立即将玩家传送至索引 `N - 1`（终点） |

### 3.2 越界规则与连锁保护
- **终点越界规则（`overflowRule`）**：
  - `wrap_to_start`（循环走圈，默认，参考附图规则）：步数超出终点后自动从起点继续前进，同时玩家圈数 `laps + 1`。
  - `stop_at_end`（终点停步）：到达终点即停下，剩余步数截断。
  - `bounce`（终点反弹）：到达终点后剩余步数反向弹回。
- **连锁触发保护（`allowChainEffects`）**：
  - 允许开启/关闭连锁（例如前进 2 步后刚好落入“随机传送”格）。
  - 系统内置 `MAX_CHAIN_DEPTH = 3` 上限，避免两个“前进/后退”格互相指向导致死循环。

### 3.3 主播手动摇骰与指令触发协议
- **主播手动控制权**：礼物只会为观众**增加剩余摇骰子次数（`rollsLeft`）**，不会自动擅自乱动棋盘；主播在 GUI 中选中任意拥有次数（或使用强制测试模式）的玩家后，通过点击**「为 TA 摇骰子」**、点击中心 3D 骰子、或输入指令触发旋转。
- **支持的触发指令格式（`parseCommand`）**：
  - `!roll` / `!摇骰子`：为当前选中玩家摇一次骰子（随机点数 `1..diceSides`）。
  - `!roll <玩家名>` / `!摇骰子 <玩家名>`：模糊匹配玩家昵称并为其摇骰子。
  - `!roll <玩家名> <点数>` / `!摇骰子 <玩家名> <点数>`：指定点数进行定向测试或节目效果操控。
- **动画与结算时序**：
  1. 校验目标玩家 `rollsLeft > 0`（若为 `0` 则拦截提示，除非主播启用调试/免费加次）。
  2. 扣除 1 次 `rollsLeft`，生成 `RollAnimationEvent`（包含 `diceValue`、`stepsPath[]`、`effectTrace[]`、`finalPosition`、`lapsDelta`）并同步广播至 OBS 浏览器源。
  3. 中心 3D 液态玻璃骰子旋转 `1100ms` 并定格在对应点数面。
  4. 棋盘逐格播放高光涟漪与头像棋子抛物线跳步（每格 `260ms`）。
  5. 若触发额外操作（如随机传送、前进/后退、回原点、直达终点），弹出液态玻璃特效胶囊提示并执行二次移动。
  6. 最终在中心舞台亮出落点玩法大卡与战报记录。

### 3.4 礼物映射规则（支持盲盒与常规礼物）
- 每条规则包含：`matchType`（`blindGiftName` 匹配盲盒名 / `giftName` 匹配礼物名 / `anyName` 双向匹配）、`giftName`、`rollsPerUnit`（每 1 个礼物增加的次数）、`enabled`。
- 收到 Srelm `gift` 事件时，自动读取 `user.uid` 与 `user.uname`：
  - 若玩家尚未入场，自动建档加入玩家列表；
  - 计算 `addedRolls = quantity * rollsPerUnit` 并累加到该玩家的 `rollsLeft`；
  - 实时广播并写入事件日志（示例：`玩家 A 赠送 心动盲盒 ×1 → 摇骰次数 +1`）。

---

## 4. 上限 60 格双圈螺旋与二分撑满几何算法（`boardLayout.ts`）

针对主播自定义最多 **60 格**、任意字数格子的需求，棋盘采用 **「单/双圈自适应切换 + 内容弹性权重 + 二分法撑满字号」** 算法：

1. **单圈 / 双圈自动切换（上限 60 格）**：
   - `4 ~ 24` 格：单圈均衡矩形外框排布，四边格子尺寸匀称协调，长文案格子按权重弹性拉长。
   - `25 ~ 60` 格：自动切换为 **「外圈顺时针 → 左上拐入内圈顺时针」双圈回字螺旋布局**（外圈约占 60%，内圈约占 40%），内圈中心自动留出紧凑型 3D 骰子舞台。
2. **二分法撑满框体字号求解（两行大字放大）**：
   - 对每个格子的最终 `(width, height)` 与视觉字长 `visualChars` 执行 14 轮二分搜索：
     - 短文案（`<= 3.6` 字，如“起点”“真心话”）单行最大化居中放大（最高 `35px`）；
     - 中长文案（`4 ~ 13.5` 字，如“指定更换直播间头像一天”）优先求解 **2 行大字** 配合 `text-wrap: balance` 居中撑满格子正文区域，大幅提升直播间远观可读性。
3. **同格多棋子防遮挡簇排**：
   - 1 人居中大头像；2–3 人紧凑叠排；超过 3 人展示 `+N` 计数徽章。

---

## 5. 多 UI 风格、自定义配色与 OBS 同步设计

- **造型风格与配色方案正交解耦（`themeEngine.ts`）**：
  - **5 套 UI 造型风格**：`candy-pop`（糖果波点）、`comic-pop`（波普漫画）、`arcade-neon`（电玩霓虹）、`kawaii-scrapbook`（手账贴纸）、`frosted-sleek`（柔雾轻享）。
  - **6 套配色预设 + 6 通道自由自定义**：内置草莓奶昔、电玩幻紫、海盐西柚、抹茶布丁、黑金殿堂、香芋梦境；并开放 `accent`、`accentSecondary`、`cardBg`、`frameBg`、`textMain`、`arrowColor` 六项取色器与 HEX 自定义，由 `buildSurfaceCssVars` 按亮度自动推导抗干扰文字描边与 3D 骰子质感。
  - **全量同步至 OBS 源**：控制台对 UI 风格、预设、自定义取色、多彩格开关及透明度的任何改动均经 `CrossWindowSync` 实时同步至 `?mode=overlay`（并支持查询参数 `?style=`、`?preset=`、`?opacity=`、`?showList=`、`?showRules=`、`?showArrows=`）。

---

## 6. REST / WebSocket 接口规划（供后续 Go 后端对接）

| 通道 / 端点 | 方向 | 说明 |
|---|---|---|
| `GET /api/state` | Browser → Go | 获取当前棋盘格子、玩家队列、礼物规则与外观设置快照 |
| `POST /api/roll` | GUI → Go | 传入 `{ playerId, forcedDiceValue?, command? }` 触发一次摇骰并广播 |
| `PUT /api/board` / `PUT /api/rules` / `PUT /api/appearance` | GUI → Go | 保存格子、礼物规则与外观配置并持久化至 `SRELM_PLUGIN_DATA_DIR` |
| `POST /api/players/:id/rolls` | GUI → Go | 手动增减指定玩家次数、或绑定自定义头像 |
| `GET /api/avatar/{uid}` | Browser → Go | 头像缓存代理接口（优先自定义头像 → 本地缓存 → B站公开名片接口） |
| `GET /api/events` (SSE / WS) | Go → Browser | 实时推送 `STATE_SYNC`、`ROLL_TRIGGER`、`GIFT_RECEIVED` 事件 |
