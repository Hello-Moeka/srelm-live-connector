# Phase 1: 能力底座 - Context

**Gathered:** 2026-11-03
**Status:** Ready for planning

## Phase Boundary

Phase-1 只交付能力底座 + 插件框架 + 本地模拟器，能跑通`模拟事件 -> 底座分发 -> 插件收到 -> 回调`全链路，不依赖真实直播间，不做锁链整蛊的具体效果。锁链插件顺延到 Phase-2。

## Implementation Decisions

### 架构总线
- **D-01:** 采用能力底座 + 插件分离，底座负责连接哔哩哔哩直播间事件和插件，锁链只是首个插件 — **Reversibility:** one-way — 改为单体要重写加载和分发契约
- **D-02:** 底座用薄底座，只管 B站事件接入、过滤、分发 + 插件生命周期，渲染和键鼠拦截下沉到插件，另给插件层配可选整蛊效果公共库 — **Reversibility:** costly — 加厚要把渲染和拦截收回底座，动所有插件
- **D-03:** 先底座后插件，Phase-1 跑通底座和框架，Phase-2 再上锁链 — **Reversibility:** reversible

### 分发与插件形态
- **D-04:** 底座打包为可分发 exe，双击即跑；插件形态随意，exe/py/js/文件夹都认，统一靠 `plugins/<name>/plugin.json` 描述，支持解压丢入和导入按钮安装，崩溃隔离只标红不拖垮底座 — **Reversibility:** costly — 单文件单 exe 要改分发和加载契约
- **D-05:** 插件清单用完整集：name/version/entry/subscribe + 权限声明（键鼠/叠加/网络）+ 配置页 schema + 卸载清理规则 — **Reversibility:** costly — 精简会丢权限管控
- **D-06:** 底座与插件走 stdio JSON lines，一行一条事件和动作，跨语言，好调试，避开端口和防火墙 — **Reversibility:** costly — 换 HTTP/命名管道要改所有插件 IO

### 事件与调试
- **D-07:** 事件做归一化六类：danmu=弹幕、gift=礼物、guard=舰长/守护（含提督/总督）、superchat=醒目留言SC、interact=互动（进场/关注/分享/点赞）、system=系统（开播/下播/禁言/PK/抽奖/红包/人气心跳），B站变了只改底座适配器 — **Reversibility:** one-way — 已发布事件结构一改就破坏所有插件契约
- **D-08:** 底座自带模拟器，按钮发模拟弹幕/礼物/倒计时，Phase-1 不依赖真实直播间 — **Reversibility:** reversible
- **D-09:** B站事件源以 `E:\OpenCode\B站API整理` 为准，首版只用短号转真实号、房间信息、getDanmuInfo 拿 host_list+token、wss /sub、op=7 认证、30秒 op=2 心跳、op=5 按 cmd 分发；Cookie/SESSDATA/bili_jct/buvid 只放本地配置，不进仓库和日志 — **Reversibility:** reversible

### the agent`s Discretion
- stdio 行协议的版本号、错误码、日志级别由实现时定
- 模拟器按钮文案和预设事件包由实现时定

## Canonical References

**Downstream agents MUST read these before planning or implementing.**

### 视频玩法（本次需求来源）
- `C:/Users/Moeka/Downloads/Video/42974251060-1-192.mp4` — 锁链整蛊 35秒演示，真实拦截键鼠、只有解锁键可动、画面冻结、紧急解锁、只锁直播画面
- `C:\Users\Moeka\.codex\visualizations\2026\11\02\01a19e5c-b48d-7141-a19c-15a9c12d5868\transcript.json` — 音频转写 8 段，含触发/解锁/窗口模式/导入口播
- `C:\Users\Moeka\.codex\visualizations\2026\11\02\01a19e5c-b48d-7141-a19c-15a9c12d5868\sheet1.jpg` — 前 18 秒关键帧拼图
- `C:\Users\Moeka\.codex\visualizations\2026\11\02\01a19e5c-b48d-7141-a19c-15a9c12d5868\sheet2.jpg` — 后 17 秒关键帧拼图

### B站事件源（只读引用，不复制凭据）
- `E:\OpenCode\B站API整理\B站API文档.md` §十八 — 直播 WebSocket 弹幕协议，op=7/2/5、心跳30秒、cmd 分发
- `E:\OpenCode\B站API整理\B站API文档.md` §一 — 鉴权和域名，Cookie/buvid/Wbi 边界
- `E:\OpenCode\B站API整理\bili-api.json` — 379 端点索引，底座只用直播房间和弹幕相关子集

## Existing Code Insights

### Reusable Assets
- 无，`E:\OpenCode\锁链整蛊`当前为空目录，无可复用组件

### Established Patterns
- 无既有模式，Phase-1 新立 stdio 插件契约和归一化事件结构

### Integration Points
- Phase-2 锁链插件将作为首个 stdio 插件接入，验证冻结帧、链条叠加、键鼠拦截、倒计时和紧急解锁
- 未来直播联调时接入真实 B站 WS，模拟器保留做离线回归

## Specific Ideas

- 视频卖点要保留到 Phase-2：`怎么敲画面就是不动、只有解锁键能操作、有紧急解锁、不想锁全屏可选窗口、只锁直播画面其他正常操作、直播软件直接导入、10秒配好`
- 中央大数字 `136/133/10` 在视频里疑似倒计时，Phase-2 再定是秒数还是阈值

## Deferred Ideas

- 锁链具体表现：紫链/银链美术、计时牌样式、音效、在线观众特效 — Phase-2
- 触发规则：手动/弹幕/礼物/碰多多事件、时长谁定 — Phase-2
- OBS 通用源兼容、Valorant 全屏/无边框兼容 — Phase-2 联调
- 单文件单 exe 分发、插件市场/签名 — 未来 Phase
- 弹幕抽奖、礼物排行、多人连麦锁 — 新能力，各自成 Phase

---

*Phase: 1-能力底座*
*Context gathered: 2026-11-03*
