---
status: complete
phase: 03-live
source: [03-01-SUMMARY.md, 03-02-SUMMARY.md, 03-03-SUMMARY.md, 03-04-SUMMARY.md]
started: 2026-11-04T03:00:00+08:00
updated: 2026-11-03T18:58:05.835Z
---

## Current Test

[testing complete]

## Tests

### 1. QR 登录状态
expected: 扫码流程显示待确认、成功、过期和失败状态，成功后显示脱敏昵称与 UID。
result: pass

### 2. 会话恢复与退出
expected: 重启后可恢复有效会话；退出登录会停止连接、清空账号状态并删除本地会话。
result: pass

### 3. 凭据边界
expected: GUI、日志、配置、插件目录和验收记录不出现 Cookie、二维码凭证、token 或认证 key。
result: pass

### 4. 真实房间认证
expected: 保存直播间后完成短号解析与认证，界面从连接中进入已认证。
result: pass

### 5. 压缩包与心跳
expected: zlib、Brotli、心跳和连接生命周期稳定运行，状态与错误信息脱敏。
result: pass

### 6. 事件归一化
expected: 弹幕、礼物、上舰、SC 和互动事件按 v1 契约进入订阅插件。
result: pass

### 7. 真实礼物驱动锁链
expected: 真实礼物增加链次数，overlay 显示，减数键和急停键按配置生效。
result: pass

### 8. 断线恢复
expected: 临断网后界面进入重连并恢复认证，旧连接不重复分发事件。
result: pass

### 9. OBS 与窗口形态
expected: 浏览器源在直播软件中正常显示；窗口跟随和全屏输入行为符合配置。
result: pass

### 10. 端到端验收
expected: 真实直播事件、插件状态和游戏内锁链效果一一对应，退出后无残留会话或进程。
result: pass

## Summary

total: 10
passed: 10
issues: 0
pending: 0
skipped: 0
blocked: 0

## Gaps

[]
