# Phase 3: 真实直播接入与联调 - Research

**Researched:** 2026-11-03
**Domain:** B 站网页二维码登录、直播 WebSocket 和插件事件分发
**Confidence:** MEDIUM

<user_constraints>
## User Constraints

### Locked Decisions

- B 站登录、Cookie 和连接属于底座，插件只接收归一化事件。
- 登录使用网页二维码扫码，不在应用中处理 B 站密码。
- Cookie 使用 Windows DPAPI 按当前用户加密，不进入仓库、日志、插件目录或明文配置。
- 真实联调必须覆盖 B 站事件到插件和锁链效果的完整链路。
- 实际扫码、真实直播间、断网恢复和游戏内效果由用户验收。

### Deferred Ideas

- 密码、短信、APP 或 TV 登录。
- 多直播间、平台写操作、礼物全量估值和 Cookie 跨设备同步。

</user_constraints>

<architectural_responsibility_map>
## Architectural Responsibility Map

| Capability | Primary Tier | Secondary Tier | Rationale |
|------------|--------------|----------------|-----------|
| 二维码登录和 Cookie 保存 | Go 底座服务 | Wails UI | 凭据不能进入前端持久化或插件 |
| 房间解析、Wbi、WSS | Go 直播适配器 | 无 | 平台协议只存在于底座内部 |
| 事件归一化 | `internal/events`/`internal/live` | 无 | 保持六类插件契约 |
| 插件分发 | Wails App | stdio 插件进程 | 复用现有生命周期和订阅过滤 |
| 覆盖层和规则 | 插件子页/插件进程 | 底座只透传状态 | 保持业务边界 |

</architectural_responsibility_map>

<research_summary>
## Summary

B 站网页二维码登录使用 `passport.bilibili.com` 的生成和轮询接口。成功轮询同时返回 Cookie 和 refresh token；Cookie 需要交给 `net/http/cookiejar`，随后用 `nav` 验证登录并取得账号信息与 Wbi 素材。二维码 URL 和 `qrcode_key` 只应保留在内存中。

真实直播连接需要先通过公开的 `room_init` 解析真实房号，再使用 Cookie、Wbi 签名请求 `getDanmuInfo` 取得 host 列表和 token。WSS 首包为 `op=7`，认证成功由 `op=8` 表示；连接每 30 秒发送 `op=2`，业务包为 `op=5`。服务端可能返回明文、zlib 或 Brotli 压缩包。

真实事件最终必须映射到现有六类事件。锁链规则依赖 `giftName`、`price` 和 `Text`，因此协议层仅“收到 cmd”不够，必须用录制包验证字段单位和形状。第三方资料对 `protover` 3/4 的映射存在差异，执行时必须保留协议版本诊断并用真实录制包确认。

**Primary recommendation:** 使用 `net/http` 加 Cookie Jar、`gorilla/websocket`、`andybalholm/brotli`，把登录、WSS 和归一化分别封装在底座内部，并用本地假服务覆盖所有自动化测试。

</research_summary>

<standard_stack>
## Standard Stack

### Core

| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| `github.com/gorilla/websocket` | `v1.5.3` | WSS 客户端 | 成熟、MIT、支持自定义 dialer、读写控制 |
| `github.com/andybalholm/brotli` | `v1.2.7` | Brotli 解码 | 纯 Go、参考实现正在使用、无 native 依赖 |
| `github.com/skip2/go-qrcode` | `v0.0.0-20200617195104-da1b6568686e` | 后端生成二维码 PNG | 避免前端接触登录 URL，保持轮询会话在底座 |
| `golang.org/x/sys/windows` | 现有 `v0.49.0` | DPAPI 和 Win32 调用 | 已在仓库依赖内，适合 Windows 专用应用 |

### Supporting

| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| `net/http/cookiejar` | Go 标准库 | Cookie 保存和重定向处理 | 所有 passport、API 请求 |
| `compress/zlib` | Go 标准库 | zlib 解压 | `ver=2` 业务包 |
| `net/http/httptest` | Go 标准库 | 登录和 HTTP API 假服务 | 单元测试 |
| `github.com/gorilla/websocket/httptest` | 由 websocket 模块提供 | 本地 WSS 假服务 | 握手、心跳和重连测试 |

### Alternatives Considered

| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| `gorilla/websocket` | `coder/websocket` | 新 API 更现代，但仓库已有 Gorilla 缓存，首版选择成熟最小变更 |
| 后端二维码 PNG | 前端二维码组件 | 前端会拿到登录 URL，增加泄露面和前端依赖 |
| 直接调用 DPAPI | 第三方 secret store | 当前项目只支持 Windows，直接调用可减少依赖和额外存储抽象 |

</standard_stack>

<architecture_patterns>
## Architecture Patterns

### System Architecture Diagram

```text
GUI 直播连接页
  -> 底座登录控制器
      -> passport 二维码生成/轮询
      -> DPAPI 会话存储
      -> nav 账号校验和 Wbi key
  -> 底座直播会话
      -> room_init
      -> getDanmuInfo
      -> WSS op=7/op=2/op=5/op=8
      -> packet decode (plain/zlib/brotli)
      -> event normalize (danmu/gift/guard/superchat/interact/system)
      -> running plugin SendEvent
  -> 锁链插件
      -> rules.Apply
      -> counter/overlay
```

### Recommended Project Structure

```text
internal/
  live/
    auth.go
    session_store_windows.go
    room.go
    client.go
    packet.go
    dispatch.go
  events/
    events.go
cmd/gui-wails/
  live_auth.go
  live_connection.go
  live_dispatch.go
  frontend/src/
    App.tsx
    App.css
```

### Pattern 1: Credential owner stays in backend

**What:** Frontend only receives QR image data and sanitized account/connection state. Polling key and cookies never cross the Wails binding.

**When to use:** Every login and connection method.

**Verification:** Grep bindings and log paths for forbidden fields.

### Pattern 2: Event source adapter

**What:** WebSocket client emits `events.Event`; plugin lifecycle and subscription filtering remain outside the protocol client.

**When to use:** Every `op=5` business payload and simulated event.

**Verification:** Local fake WSS sends recorded packets, and plugin process receives valid JSON Lines.

### Pattern 3: Cancellable live supervisor

**What:** A single supervisor owns one current connection generation. Stop, switch room or reconnect cancels the old generation before starting another.

**When to use:** User disconnect, room change, session logout, auth failure and network recovery.

**Verification:** Test a deliberate disconnect and assert only the newest generation dispatches events.

### Anti-Patterns to Avoid

- Parsing Cookie out of formatted logs or UI state.
- Giving `Running` or plugins a raw HTTP client with cookies.
- Treating TCP connection success as authenticated.
- Ignoring `op=8` or heartbeat failures.
- Decompressing unbounded payloads.
- Dispatching duplicate events from overlapping reconnect attempts.

</architecture_patterns>

<dont_hand_roll>
## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| WebSocket framing | Custom TCP/HTTP upgrade | `gorilla/websocket` | Masking, control frames, close handling |
| Brotli decode | Custom decompressor | `andybalholm/brotli` | Format is complex and already used by reference |
| Cookie handling | Manual `Cookie` string parsing | `net/http/cookiejar` | Redirect, domain and expiry behavior |
| QR matrix rendering | Custom QR encoder | `skip2/go-qrcode` | Error correction and version selection |
| Secret encryption | XOR or base64 | DPAPI | Base64 is not encryption and static keys leak |
| Event matching | Live-specific plugin logic | Existing `events.Event` contract | Avoid coupling plugins to B 站 fields |

</dont_hand_roll>

<common_pitfalls>
## Common Pitfalls

### Pitfall 1: QR and Cookie leakage

**What goes wrong:** Login URL, polling key or Cookie appears in logs, UI state or persisted frontend storage.
**Why it happens:** Treating the full HTTP response as display state.
**How to avoid:** Define narrow DTOs, redact errors, store only encrypted Cookie data, clear old polling sessions.
**Warning signs:** Logs contain `SESSDATA`, `qrcode_key`, `bili_jct`, `DedeUserID`, `refresh_token` or full passport URLs.

### Pitfall 2: WSS connected but not authenticated

**What goes wrong:** UI reports connected before `op=8`, while the server drops the connection after a few seconds.
**Why it happens:** Counting Dial success as success.
**How to avoid:** State machine with `connecting`, `authenticated`, `closed` and `error`; only `op=8` maps to authenticated.
**Warning signs:** Repeated reconnect loops with no `getDanmuInfo` error.

### Pitfall 3: Compressed payload ambiguity

**What goes wrong:** Version 3/4 packets fail decode because implementations disagree on zlib/Brotli mapping.
**Why it happens:** Reverse-engineered clients differ and B 站 may change behavior.
**How to avoid:** Keep protocol version in diagnostics, treat `ver=2` as zlib and `ver=3/4` as Brotli initially, and validate with a real captured packet.
**Warning signs:** Errors such as `brotli unexpected EOF` or zlib checksum failures concentrated on one version.

### Pitfall 4: Event shape not useful to rules

**What goes wrong:** Events reach the plugin but gift rules never match.
**Why it happens:** `giftName`, `price`, `Text` or user fields are not populated or have wrong units.
**How to avoid:** Golden tests from fixed recorded payloads and an integration assertion through `rules.Apply`.
**Warning signs:** Plugin receives `gift` but `count` remains zero.

### Pitfall 5: Reconnect storm

**What goes wrong:** Invalid login or closed room triggers rapid retries and noisy UI/log churn.
**Why it happens:** Retrying all failures without classification or cancellation.
**How to avoid:** Permanent failures stop with actionable status; transient failures use capped exponential backoff and generation checks.
**Warning signs:** Hundreds of connect attempts in seconds or duplicate event delivery after reconnect.

### Pitfall 6: Credential cleanup incomplete

**What goes wrong:** User logs out but a live session or cached Cookie jar keeps working.
**Why it happens:** Only UI state is cleared.
**How to avoid:** Logout cancels live sessions, clears jar, deletes DPAPI file and zeroes in-memory secrets where feasible.
**Warning signs:** After logout, `nav` still succeeds in the running process.

</common_pitfalls>

<open_questions>
## Open Questions

1. **B 站 `ver=3/4` compression mapping**
   - What we know: References disagree between `ver=3` Brotli and `ver=4` Brotli.
   - What is unclear: Which variants current production endpoints emit.
   - Recommendation: Support both as Brotli initially and record version-specific decode errors without body content.

2. **Gift price unit**
   - What we know: `SEND_GIFT.data.price`, `coin_type`, `total_coin` exist.
   - What is unclear: Whether current rules should compare `price` in gold coin units or RMB-like units for every gift type.
   - Recommendation: Preserve raw fields and verify against a recorded one-yuan gift before treating the mapping as accepted.

3. **DMv2 protobuf content**
   - What we know: Some danmu entries include base64 `dm_v2`.
   - What is unclear: Whether Phase 03 needs protobuf field extraction beyond the existing JSON text.
   - Recommendation: First implement the JSON-compatible path, keep unknown data, and add protobuf decoding only if real sample fails text extraction.

</open_questions>

<sources>
## Sources

### Primary confidence: local project contracts and implementation

- `.planning/phases/01-base/01-CONTEXT.md`
- `.planning/phases/02-chain/02-CONTEXT.md`
- `contracts/protocol.md`
- `internal/events/events.go`
- `internal/live/packet.go`
- `internal/live/dispatch.go`
- `internal/plugin/process.go`
- `plugins/chain/rules/rules.go`

### Secondary confidence: reverse-engineered API documentation and reference clients

- `E:\OpenCode\B站API整理\B站API文档.md`
- `E:\OpenCode\BilibiliDanmuRobot\python_app\src\bilibili_robot\bilibili.py`
- `C:\Users\Moeka\go\pkg\mod\github.com\xbclub\!bilibili!danmu!robot-!core@v1.1.21\blivedm-go`

### Tertiary confidence: package availability

- Local module cache contains `github.com/gorilla/websocket@v1.5.3`, `github.com/andybalholm/brotli@v1.2.7` and `github.com/skip2/go-qrcode@v0.0.0-20200617195104-da1b6568686e`.
- Package licenses and exact checksums must be rechecked before execution when adding dependencies.

</sources>

<metadata>
## Metadata

**Research scope:**
- B 站网页二维码登录和 Cookie 安全
- 直播房间、Wbi、WSS 协议和重连
- 六类事件归一化和插件分发
- 本地假服务与真实用户验收边界

**Confidence breakdown:**
- Standard stack: HIGH
- Architecture: HIGH
- Protocol details: MEDIUM
- Event field units: MEDIUM

**Research date:** 2026-11-03
**Valid until:** 2026-12-03 for architecture; B 站 protocol facts must be revalidated during execution.
</metadata>

---
*Phase: 03-live*
*Research completed: 2026-11-03*
*Ready for planning: yes*
