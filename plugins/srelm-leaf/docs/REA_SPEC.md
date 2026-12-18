# REA 逆向工程规格说明（捡叶升级：我靠捡树叶逆袭 ver1.2.1）

本文档记录通过 Reverse Engineer Anything (REA) 对目标安装包进行静态分析得到的观测事实，以及在本项目（`Srelm捡叶子2`）中的复刻设计与 Srelm 底座适配变更。

---

## 1. 目标产物与 REA 证据来源

- **目标文件**：`E:\OpenCode\捡叶子\捡叶升级：我靠捡树叶逆袭_ver1.2.1.ds`
- **SHA-256**：`6e913ff0dfc9a96db5322db7f4f37484d01c7c395050b6bb2e41c0bab0f0b072`
- **容器格式**：ZIP 归档（`1,819,719` 字节，50 个条目：1 个目录 `assets`、49 个文件）
- **REA 证据引用**：
  - `open_binary` + `inspect_artifact`（摘要 Evidence ID：`ev_1ce1bf337e54c888d0ed4e522ac94aacccbad4c0e7617d2e4e738f538dc9ccc7`，父级 `ev_90980ce3eeec3b430bdd6078c4f2af43a647d55b412c0d2eadbbff5d4ade365c`）
  - `extract_artifact` 解包输出
  - `analyze_javascript_application`（摘要父级 Evidence ID：`ev_f650241f0bb81cc82799cf9464146923013f8836b98a4d37b200f3b67a6663a9`，覆盖 6 个 JS 文件、257,692 个 AST 节点）

### 原版技术栈与文件结构（已观测）
- 入口清单：`guide.dimsum.json`（base `/dimsum-leaf-2026-widget/`，推荐画布 `1920×1080`）
- 页面框架：Vue 3 + PixiJS v8（WebGL2）+ `break_eternity.js` 大数库
- 字体声明：`Special Elite`（数字/袋子计数/金币/速率）与 `Noto Sans SC`（中文界面）
- 外部资源：
  - 17 张树叶 PNG（`Birch_A/B`、`Hazel_A/B`、`Lombardy`、`London_Plane_A/B`、`Maple`、`Sessile_Oak_A/B`、`Sweet_Chestnut_A/B`、`Sycamore`、`Tulip_Poplar`、`Willow_A/B`、`Wych_Elm`）
  - 1 张树叶袋 3 态精灵图 `leaf_bag.png`（`768×256`，每帧 `256×256`：空袋 / 满袋 / 扎袋）
  - 10 个树叶拾取 MP3（`Flower_1..10.mp3`）
  - 10 个外部 UI/FX MP3（`Currency`、`Dialogue_Expression`、`Electric`、`Explosion`、`Lock`、`Menu_Open`、`Purchase`、`Sell`、`Unlock`、`Warning`）
- 内联资源（位于 `assets/index-CarS8qLt.js`）：
  - 3 个 Base64 MP3：`Dialogue_Blip.mp3`（`Fs`）、`Highlight.mp3`（`zs`）、`Menu_Close.mp3`（`Vs`）
  - 11 个 Base64 PNG：`mouse_right.png`（`qM`）、4 方向实心与描边箭头（`JM`/`YM`/`XM`/`ZM`/`QM`/`$M`/`eN`/`tN`）、`key_tab.png`（`nN`）、`mouse_middle.png`（`rN`）

---

## 2. 玩法、数值与界面规格（已观测）

### 2.1 树叶产出、网格与拾取
- **产叶公式**：`leaves = Math.max(0, Math.ceil(price * lushMult))`，其中 `lushMult = Math.max(1, val(lush1) * val(lush2))`
- **待生成队列**：按 `{count, pool}` 分段合并，待生成上限 `1,000,000`；同屏叶子上限 `10,000`
- **批次刷叶**：每 `60ms` 尝试生成一批，每批数量 `clamp(Math.round(pending * 60 / 2000), 1, 40)`
- **网格堆叠**：格子尺寸 `24px`，边距 `24px`，抖动幅度 `24 * 0.28`，从底向上逐列落位并在快落地（剩余 `≤300ms`）时向下邻列滑落重定位（最多 2 次）
- **鼠标拾取**：点击/连续拾取半径 `40px`（`d2 <= 1600`），按距离由近及远最多取 `strength` 片，拾取冷却 `1000 / Math.min(agility, 30)` ms
- **树叶 4 种形态**（判定顺序：`charged` → `bomb` → `gold` → `normal`）：
  - 均支持 WebGL2 自定义片段着色器（`?fx=off` 可关闭）及径向辉光/待机粒子
  - **普通叶**：进袋，拾遗触发时额外进袋
  - **金叶**：不进袋，直接按 `goldValue * pure` 换算为金币并飞向右上角金币区；触发「点金 I/II」时按概率将半径内树叶直接炼金
  - **带电叶**：闪电链击中 `chain * volt` 片树叶进袋；若解锁「电爆（`link`）」，连锁触发炸弹叶（深度上限 `14`）；若解锁「危金（`hazard`）」，可触发周边炼金
  - **爆炸叶**：冲击波震落半径 `24 * sqrt(max(1, tnt) / PI)` 内最多 `tnt` 片树叶进袋；同样支持「电爆」与「危金」

### 2.2 树叶袋、抛出、QTE 与降解
- **容量档位（`bag`）**：`50 / 100 / 200 / 500 / 1000`
- **装满提示**：未解锁「扎袋（`pack`）」时在袋子右上显示右键提示框；右键点击满袋触发 `consume` 动画并抛出带方向键序列的扎袋
- **扎袋物理**：初速度 `vx ∈ [300, 600]`，`vy ∈ [-700, -500]`，重力 `1500`，支持左键拖拽与甩出
- **方向键 QTE**：序列长度 `seq`（`6 → 5 → 4 → 3 → 2 → 1`），按错立刻重置当前袋进度并闪红；全部按对按 `leafCount * price1 * price2 * price3` 结算金币
- **自动降解（`degrade1` / `degrade2`）**：同时对最多 `degrade2` 个未解决袋子开启倒计时（`12 → 10 → 8 → 6 → 4 → 2` 秒），到期自动回收但仅结算 `50%` 金币

### 2.3 技能树 25 个节点总表（1.0.1 版 24 个 + 1.1.1 版新增「连续」）
- **效率组（上方 `agility` 分支）**：`agility`（Lv50）、`repeat`（Lv1）、`strength`（Lv25）、`charged`（Lv5）、`chain`（Lv6）、`volt`（Lv7）、`bomb`（Lv5）、`tnt`（Lv11）、`link`（Lv1）
- **产出组（下方 `lush1` 分支）**：`lush1`（Lv4：10/20/50/100/200 叶/元）、`lush2`（Lv56：×1.145^Lv）、`glean`（Lv20：每级 +5% 概率）
- **金币组（左侧 `price1` 分支）**：`price1`（Lv20：1 + 0.25×Lv）、`price2`（Lv16：1 + 0.3×Lv）、`price3`（Lv16：1.12^Lv）、`goldRate`（Lv5：0.25%×Lv）、`touch1`（Lv4：25%/50%/75%/100%）、`touch2`（Lv8）、`pure`（Lv5：1 + 0.4×Lv）、`hazard`（Lv1）
- **手感组（右侧 `bag` 分支）**：`bag`（Lv4）、`seq`（Lv5）、`degrade1`（Lv5）、`degrade2`（Lv5）、`pack`（Lv1）

### 2.4 面板、设置、排行榜、新手教程与存档
- **升级面板**：`Tab` 或鼠标中键开关，含「技能树」「设置」「排行榜」三个页签
- **设置页 4 小节**：
  1. **仅产生叶子的礼物**（白名单，默认 `*`，支持 `SC`、`大航海`、`航海`、`舰长`、`提督`、`总督`）
  2. **掉落自定义**（IndexedDB 与后端 `drops/` 持久化图片并缩放至 ≤64px，支持按礼物名独立匹配与安全删除，提供「命中时替换内置叶（默认）」「与内置树叶混掉」「完全关闭内置叶」三档掉落关系）
  3. **UI 设置**（进度条显示模式：`none` / `bar` / `count` / `both`）
  4. **新手教程**（重看按钮，不清空当前进度）
- **下播流程**：长按「下播」按钮 3 秒弹出「下播结算」，展示本场金币、累计拾取叶子与观众 TOP 10，确认后清空局内等级、金币、在屏/排队叶子、袋子容量与扎袋状态并保存
- **新手教程**：9 步流程（`pick1` → `pick5` → `bagFull` → `thrown` → `qte` → `gold` → `panel` → `buy` → `done`），支持跳过及 `?tutorial=off`
- **存档（version `3`）**：`localStorage` 持久化进度、等级、解锁历史、统计、观众榜与教程完成态

---

## 3. Srelm 直播底座适配变更（设计选择）

1. **移除「未登记/购买拦截」逻辑**：
   - 原版通过宿主推送 `giftName === "警告"` 触发全屏 `RegisterNotice` 遮罩；本复刻按用户需求完全移除 `RegisterNotice` 与「警告」拦截，所有合法礼物均按白名单与金额正常产叶。
2. **通信通道替换**：
   - 去掉原版对外部 CDN `dimsum-chat@0` 的依赖，改由 Go 插件进程通过 Srelm stdio JSON Lines v1 接收事件，并以同源 SSE（`GET /api/events`）向前端推送 `leaf_event`。
3. **事件价格与盲盒字段适配**：
   - `gift`：`price = unitPrice * quantity`，同时保留 `giftName` 与可选 `blindGiftName`（白名单/自定义掉落均同时匹配两者）。
   - `superchat`：`price = amount`。
   - `guard`：按 B 站大航海固定单价（舰长 198 / 提督 1998 / 总督 19998）乘以 `quantity` 换算人民币价格。
4. **独立调试与模拟增强**：
   - `?debug` / `?debug=1` 调试面板移除「模拟『警告』礼物」按钮，新增「模拟 SC（30元）」与「模拟上舰（舰长/提督/总督）」按钮，同时 Go 主程序提供 `--standalone` 模式与 `POST /api/debug/event` 接口。
