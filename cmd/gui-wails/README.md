# SrelmB站玩法连接器 GUI

Wails v2 + React + TypeScript + Vite 桌面界面。

主界面包含直播连接、插件、事件演练和运行日志四个页面。插件状态、配置、操作和可编辑文件只在插件启动后进入的页面中显示。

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
powershell -ExecutionPolicy Bypass -File scripts/build-app.ps1 -Version 1.2.4
```

构建脚本会先生成 Windows 版本资源，再调用 Wails 构建。产物位于 `build/bin/SrelmB站玩法连接器.exe`，文件属性页会显示版本 `1.2.4`。Windows 图标由 `build/appicon.png` 生成；需要重新生成 `build/windows/icon.ico` 时，先删除旧 ICO 再构建。
