# SrelmB站玩法连接器 GUI

Wails v2 + React + TypeScript + Vite 桌面界面。

底座顶层只有直播连接、插件、模拟器和日志四个页面。插件状态、配置、操作和声明文件只在插件启动后进入的子页中显示。

## 开发

```powershell
wails dev
```

前端单独检查：

```powershell
Set-Location frontend
npm run build
```

## 构建

```powershell
wails build -clean -trimpath
```

产物位于 `build/bin/SrelmB站玩法连接器.exe`。Windows 图标由 `build/appicon.png` 生成；需要重新生成 `build/windows/icon.ico` 时，先删除旧 ICO 再构建。
