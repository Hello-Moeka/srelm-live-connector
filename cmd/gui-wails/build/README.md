# Build Directory

此目录保存 Windows 便携版构建所需的资源和产物：

- `bin/`：构建后的 EXE 输出目录。
- `windows/icon.ico`：应用图标。
- `windows/wails.exe.manifest`：Windows 应用清单。
- `appicon.png`：生成图标时使用的源图。

正式发布请从仓库根目录执行：

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\build-app.ps1 -Version 1.3.0
powershell -ExecutionPolicy Bypass -File .\scripts\package-release.ps1 -Version 1.3.0
```

不要直接运行裸 `wails build` 作为发布构建，否则可能跳过 Windows 文件版本资源生成和发布包校验。
