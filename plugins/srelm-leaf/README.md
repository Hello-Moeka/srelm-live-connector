# 捡叶子模拟器 v1.0.1

基于 REA 静态逆向工程复刻的 **Srelm 直播底座插件版**，完整保留《捡叶升级：我靠捡树叶逆袭 ver1.2.1》全部玩法、数值、25 节点技能树、特殊叶连锁、新手教程、自定义掉落、排行榜与浏览器调试模式，并移除原版商业未登记拦截。

## 目录结构

- `plugin.json`：Srelm 插件清单（`pluginApiVersion: 1`, `eventSchemaVersion: 1`）
- `cmd/srelm-leaf2/`：Go 主入口（支持 Srelm stdio JSON Lines v1 与 `--standalone` 独立模式）
- `internal/`：配置加载、stdio IPC 协议、事件去重与 Srelm v1 映射、内嵌静态资源与 SSE 服务、Windows 剪贴板
- `web/`：Vue 3 + TypeScript + PixiJS v8 前端游戏源码与 Vitest 单元测试
- `scripts/extract_assets.mjs`：素材提取脚本
- `scripts/build.ps1`：一键构建前端 + 编译 Go 单 EXE + 打包 Srelm 插件 ZIP
- `docs/REA_SPEC.md`：REA 逆向证据与规格说明

## 快速开发与测试

### 前端检查与测试
```powershell
cd web
npm install
npm run typecheck
npm test
npm run build
```

### Go 检查与测试
```powershell
go test -v ./...
```

### 独立调试运行
```powershell
go run ./cmd/srelm-leaf2 --standalone --port 17882
```
打开浏览器访问：
- 游戏页面：`http://127.0.0.1:17882/`
- 调试模式：`http://127.0.0.1:17882/?debug=1`
- 跳过新手教程：`http://127.0.0.1:17882/?tutorial=off`

## 一键打包发布包

```powershell
.\scripts\build.ps1
```
产物输出至 `dist/捡叶子模拟器/` 与 `dist/捡叶子模拟器_v1.0.1.zip`。
