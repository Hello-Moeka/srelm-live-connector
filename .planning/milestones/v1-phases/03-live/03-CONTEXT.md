# Phase 3: 真实直播接入与联调 - Context

**Gathered:** 2026-11-03
**Status:** Ready for planning

<domain>
## Phase Boundary

Phase 03 只补齐真实 B 站直播只读链路：二维码登录、会话恢复、房间解析、WebSocket 连接、协议解码、事件归一化、插件分发、断线重连和真实直播间验收。不实现密码登录、平台写操作、礼物全量计价表或插件侧平台认证。

</domain>

<decisions>
## Implementation Decisions

### 登录与会话

- **D-01:** B 站登录入口、Cookie 和会话状态属于底座，插件不得读取或接收任何平台凭据。Reversibility: one-way.
- **D-02:** 登录使用网页二维码。界面只显示二维码图像和登录状态，不显示 `qrcode_key`、Cookie、token 或完整登录 URL。Reversibility: reversible.
- **D-03:** 登录成功后，界面显示昵称和 UID，不显示 Cookie 值。应用重启后恢复有效会话，并提供退出登录。Reversibility: reversible.
- **D-04:** Cookie 使用 Windows DPAPI 按当前用户加密，存放在 `%LOCALAPPDATA%\SrelmB站玩法连接器\session.dat`，不进入项目目录、`dist`、插件目录或日志。Reversibility: costly.
- **D-05:** `url` 和 `qrcode_key` 只保留在内存，二维码过期、重新生成、登录成功或退出登录时旧轮询会话立即失效。Reversibility: reversible.
- **D-06:** 环境变量 `BILI_SESSDATA` 只作为只读开发兜底，不回写 Cookie 文件；应用内二维码登录是正式登录路径。Reversibility: reversible.

### 连接与协议

- **D-07:** 保存直播间不等于已连接。界面必须区分未配置、登录未完成、连接中、已认证、已断开、重连中和错误。Reversibility: reversible.
- **D-08:** 连接流程固定为短号转真实房号、`nav` 获取账号信息和 Wbi key、签名请求 `getDanmuInfo`、从 `host_list` 选择 WSS 地址、发送 `op=7` 认证包并等待 `op=8`。Reversibility: reversible.
- **D-09:** 协议解码支持明文、zlib 和 Brotli。版本映射以录制包验证为准，初步按 `ver=2` 为 zlib、`ver=3/4` 为 Brotli，`op=3` 保留人气值分支。Reversibility: reversible.
- **D-10:** 连接期间每 30 秒发送 `op=2` 心跳，收到 `op=5` 时只处理业务消息；未知 `cmd` 进入 `system` 并只保留基础命令名，不向插件转发原始 JSON。Reversibility: reversible.
- **D-11:** 断线重连采用有上限的指数退避，并在主机之间轮换；取消连接、切换直播间或退出登录必须停止旧连接，旧连接不得继续向插件分发事件。Reversibility: reversible.

### 事件与联调

- **D-12:** 插件事件冻结为 `schemaVersion=1`：顶层只放信封字段和 `user`，业务字段只放 `data`。礼物使用 `data.giftName`、`data.quantity`、`data.unitPrice`，盲盒额外使用 `data.blindGiftName`；SC 使用 `data.text` 和 `data.amount`；上舰和互动使用 camelCase 字段。Reversibility: one-way.
- **D-13:** 自动测试只使用本地 WSS/HTTP 假服务和固定录制包；真实扫码、真实直播间、断网恢复、OBS 或游戏内视觉和键鼠效果由用户验收。Reversibility: reversible.

### the agent's Discretion

- WSS 客户端库、二维码图像生成库和 DPAPI 封装方式由执行者在计划约束内选择。
- 重连退避的具体基数和上限由执行者按低噪声、可恢复原则确定。
- 事件日志的展示格式由执行者确定，但必须脱敏。

</decisions>

<specifics>
## Specific Ideas

- 扫码登录应放在“直播连接”页内，不新增顶层业务页。
- 登录区域应显示二维码、当前阶段、过期刷新和退出登录。
- 直播间区域应提供连接、断开和状态显示，保存配置与建立连接是两个动作。
- 真实事件联调的最终证据是插件状态中的次数变化和 overlay 表现，不是仅显示 WebSocket 已连接。

</specifics>

<canonical_refs>
## Canonical References

### 登录与鉴权

- `E:\OpenCode\B站API整理\B站API文档.md` §1: Cookie、buvid 和错误码边界
- `E:\OpenCode\B站API整理\B站API文档.md` §2: 二维码生成、轮询、成功和过期状态、nav、SPI
- `E:\OpenCode\B站API整理\B站API文档.md` §10: `room_init`、`getDanmuInfo` 和直播间信息
- `E:\OpenCode\BilibiliDanmuRobot\python_app\src\bilibili_robot\bilibili.py`: 二维码、房间解析和 WSS 连接参考

### WebSocket 与事件

- `E:\OpenCode\B站API整理\B站API文档.md` §18: 帧头、op 码、认证、心跳、zlib/Brotli 和业务分发
- `C:\Users\Moeka\go\pkg\mod\github.com\xbclub\!bilibili!danmu!robot-!core@v1.1.21\blivedm-go\packet\packet.go`: 压缩和切包参考
- `C:\Users\Moeka\go\pkg\mod\github.com\xbclub\!bilibili!danmu!robot-!core@v1.1.21\blivedm-go\api\info.go`: nav、Wbi key 和 `getDanmuInfo` 参考
- `C:\Users\Moeka\go\pkg\mod\github.com\xbclub\!bilibili!danmu!robot-!core@v1.1.21\blivedm-go\message\gift.go`: 礼物字段参考
- `C:\Users\Moeka\go\pkg\mod\github.com\xbclub\!bilibili!danmu!robot-!core@v1.1.21\blivedm-go\message\danmu.go`: 弹幕字段参考

### 项目契约

- `.planning/phases/01-base/01-CONTEXT.md`: 底座边界、六类事件和 stdio v1
- `.planning/phases/02-chain/02-CONTEXT.md`: 插件子页、底座与插件业务边界
- `contracts/protocol.md`: 底座到插件的事件消息
- `internal/events/events.go`: 六类事件和 B 站 cmd 骨架
- `internal/live/packet.go`: 当前帧和压缩骨架
- `internal/live/dispatch.go`: 当前 `op=5` 归一化骨架
- `cmd/gui-wails/plugin_actions.go`: 当前插件分发路径
- `plugins/chain/rules/rules.go`: 锁链事件字段消费

</canonical_refs>

<code_context>
## Existing Code Insights

### Reusable Assets

- `internal/plugin.Running.SendEvent`: 已串行化写插件 stdin，可直接复用。
- `cmd/gui-wails` 的 Snapshot/Event 模式: 可扩展登录和连接状态，不需要新增轮询 UI。
- `internal/live.EncodePacket` 和 `DecodeHeader`: 可继续作为协议编码和切包基础。
- `events.Event` 和 `MapBilibiliCmd`: 可保持插件契约不变。

### Established Patterns

- 底座通过 Wails Runtime Events 推送增量状态。
- 长期运行的网络资源使用显式生命周期和取消信号。
- 插件业务配置只从运行中插件的子页修改。

### Integration Points

- `App` 新增登录和连接状态字段，Snapshot 扩展直播视图。
- 登录服务输出账号状态，`LiveSession` 输出归一化事件。
- 底座统一事件分发函数同时服务模拟器和真实连接。
- 插件只接收 `events.Event`，不接触连接对象或认证数据。

</code_context>

<deferred>
## Deferred Ideas

- Cookie 自动续期和跨设备同步。
- 密码、短信、APP 和 TV 登录。
- 发送弹幕、礼物或其他平台写操作。
- 多直播间同时连接和事件聚合。
- 礼物价格表缓存、盲盒估值和特殊礼物规则。

</deferred>

---
*Phase: 03-live*
*Context gathered: 2026-11-03*
