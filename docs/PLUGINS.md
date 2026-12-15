<!-- generated-by: gsd-doc-writer -->
# Srelm 插件开发文档

这套文档面向需要为 Srelm 直播底座开发、测试、审核或发布插件的开发者。当前文档对应底座 `1.2.13`、插件 API `1`、事件 schema `1` 和传输协议 `1`。

## 阅读顺序

| 文档 | 用途 |
|---|---|
| [底座架构与更新规范](./BASE-ARCHITECTURE.md) | 理解底座与插件解耦边界、独立更新及 `minBaseVersion` 机制 |
| [插件开发规范](./PLUGIN-DEVELOPMENT-SPEC.md) | 规定清单、协议、事件宽容解析、安全边界和兼容性要求 |
| [插件开发指南](./PLUGIN-DEVELOPMENT-GUIDE.md) | 从最小插件开始，完成构建、联调、配置、打包和排错 |
| [最小可运行示例](./examples/minimal-plugin/README.md) | 一个不依赖第三方库的完整 Go 插件 |
| [插件验收清单](./PLUGIN-ACCEPTANCE-CHECKLIST.md) | 发布前逐项检查接口、运行、安全和交付物 |

底层契约和机器可读定义优先于说明文档：

- [stdio JSON Lines 协议](../contracts/protocol.md)
- [插件清单 Schema](../contracts/plugin.schema.json)
- [新手引导 Schema](../contracts/onboarding.schema.json)
- [事件 Schema](../contracts/event.schema.json)
- [B 站事件映射](./EVENT-MAPPING.md)
- [可视化事件规则](./EVENT-RULES.md)

官方插件独立文档：

- [Srelm锁链整蛊](../plugins/srelm-chain/README.md)
- [直播间大富翁](../plugins/srelm-monopoly/README.md)
- [捡叶子模拟器](../plugins/srelm-leaf/README.md)

如果本套文档与当前 `contracts/`、宿主实现或测试结果不一致，以能够由代码和测试验证的行为为准，并应修正文档。

## 插件是什么

一个插件由三部分组成：

1. 插件目录中的 `plugin.json` 清单。
2. 清单声明的本地入口程序。
3. 入口程序通过标准输入和标准输出实现的长连接协议。

底座负责：

- 连接 B 站直播并归一化事件。
- 扫描、导入、启用、启动、停止、更新和卸载插件。
- 为每个插件维护独立写入队列、事件分发、心跳和进程树回收。
- 提供插件详情页、配置编辑、状态展示、操作按钮和可视化事件规则。

插件负责：

- 快速启动并发送 `ready`。
- 只处理自己订阅的事件和声明的命令。
- 在收到 `ping` 时返回相同 `id` 的 `pong`。
- 将业务状态、日志、配置和用户数据写入约定位置。
- 在收到 `shutdown` 后及时退出，不遗留子进程。

## 最短上手路径

1. 阅读[插件开发规范](./PLUGIN-DEVELOPMENT-SPEC.md)中的兼容性和路径硬约束。
2. 复制[最小可运行示例](./examples/minimal-plugin/README.md)到临时测试目录。
3. 按[插件开发指南](./PLUGIN-DEVELOPMENT-GUIDE.md)构建并用 `cmd/base -sim` 联调。
4. 在桌面应用中完成配置、规则、导入和异常恢复验证。
5. 使用[插件验收清单](./PLUGIN-ACCEPTANCE-CHECKLIST.md)检查发布包。

## 必须先知道的边界

- `entry.command[0]` 是插件目录内的相对文件路径，不是 `PATH` 查找命令。写成 `python`、`node` 或系统绝对路径都会被拒绝。
- `pluginApiVersion` 和 `eventSchemaVersion` 必须显式写为当前值 `1`，不能依赖默认值。
- `plugin.json` 顶层不允许未知字段。插件自定义配置应放进 `configSchema`，不要自行扩展清单字段。
- 标准输出只能输出 UTF-8、单行 JSON；日志必须使用协议中的 `log` 消息，不能直接打印到标准输出。
- 插件和底座运行在同一个 Windows 用户下。权限声明是启动门禁，不是文件系统或网络沙箱。
- 正式运行时插件应把可变数据写入 `SRELM_PLUGIN_DATA_DIR`，不得写入安装目录。
- 卸载会删除插件目录及其数据目录。需要保留的用户规则、配置或作品必须先导出或备份。

## 当前兼容基线

| 项目 | 当前值 |
|---|---|
| 目标平台 | Windows 10/11 x64 |
| 底座版本 | `1.2.13` |
| 传输协议 | `1` |
| 插件 API | `1` |
| 事件 schema | `1` |
| 进程通信 | UTF-8 stdio，单行 JSON，最大 `1 MiB` |
| 启动就绪上限 | `5s` |
| 心跳周期 / 失联上限 | `10s` / `30s` |
| 单插件写入队列 | `128` 条，入队等待上限 `5s` |
| 关闭宽限 | `2s` |

版本号和超时值属于当前实现基线；发布前应以代码、协议文档和验收结果重新核对。
