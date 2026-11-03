# stdio JSON Lines v1

UTF-8，一行一条 JSON，单行上限 1 MiB，必须刷新输出。所有请求和响应都携带 `id`，用于关联操作及其结果。

## 底座 -> 插件

握手：

```json
{"v":1,"type":"hello","id":"hello-1","payload":{"base":"1.0","protocol":1}}
```

事件：

```json
{"v":1,"type":"event","id":"ev-...","payload":{"归一化事件":true}}
```

操作命令：

```json
{"v":1,"type":"command","id":"scan-windows","payload":{"cmd":"scan-windows"}}
```

心跳和退出：

```json
{"v":1,"type":"ping","id":"ping-1"}
{"v":1,"type":"shutdown","id":"bye"}
```

## 插件 -> 底座

就绪：

```json
{"v":1,"type":"ready","id":"r1","payload":{"plugin":"chain","version":"0.1.0"}}
```

状态和普通动作：

```json
{"v":1,"type":"action","id":"state-...","payload":{"count":10,"locked":true,"hidden":false}}
```

带选项的命令响应使用请求的同一个 `id`：

```json
{"v":1,"type":"action","id":"options:chain:targetTitle:...","payload":{"options":{"targetTitle":["窗口 A","窗口 B"]}}}
```

日志和心跳：

```json
{"v":1,"type":"log","id":"log-...","payload":{"level":"info","msg":"rules reloaded"}}
{"v":1,"type":"pong","id":"ping-1"}
```

## 生命周期

- 插件启动后 5 秒内必须发送 `ready`，超时判启动失败。
- 插件崩溃时底座隔离该进程，不退出其他插件。
- 底座发给同一插件的并发消息必须串行写成完整 JSON 行。
- `shutdown` 后 2 秒仍未退出时，底座可以终止插件进程。
