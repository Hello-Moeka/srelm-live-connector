# Changelog

## v1.2.4 - 2026-11-04

首次公开发布。

### 发布组成

- 底座 `SrelmB站玩法连接器 v1.2.4`
- 官方插件 `Srelm锁链整蛊 v1.1.2`
- 插件 API `1`
- 事件协议 `schemaVersion=1`
- `srelm-live-connector-v1.2.4-base.zip`
- `srelm-chain-prank-v1.1.2-plugin.zip`
- `srelm-live-connector-v1.2.4-bundle.zip`

### 主要变更

- 完成 B 站扫码登录、直播间连接、归一化事件分发与断线重连。
- 支持弹幕、礼物、上舰、醒目留言和互动事件。
- 提供插件扫描、导入、启停、更新、卸载、配置、状态、日志和事件规则编辑。
- 加入独立插件写入队列、心跳、失联隔离和 Windows Job Object 进程树回收。
- 锁链插件支持全屏多显示器覆盖、窗口跟随、OBS 浏览器源和按键录制。
- 发布包拆分为 `base`、`plugin`、`bundle` 三种形态。
- 增加 AGPL-3.0-only 许可证、发布说明和 GitHub README。

### 验证

- `go test -count=1 ./...`
- `go vet ./...`
- `go test -race ./internal/... ./cmd/base ./cmd/gui-wails ./plugins/srelm-chain/...`
- `npm run build`
- Wails production build
- 三版本 ZIP 内容、版本与 SHA-256 校验

### 已知边界

- 插件与底座运行在同一 Windows 用户下，不是文件系统安全沙箱。
- 真实 B 站账号、线上直播事件、双屏键鼠覆盖、OBS 浏览器源和长时间运行仍需真机验收。
