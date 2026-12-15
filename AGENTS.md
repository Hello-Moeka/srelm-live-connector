# 工作区行为守则（Srelm 直播底座）

## 版本更新与发布确认（强制执行）

每当在本工作区完成底座或任意插件的功能开发、Bug 修复或版本迭代，并已通过 `.\scripts\test-all.ps1` 全量测试后，**必须先停止并主动向用户询问以下两项**（在获得用户明确答复前，严禁擅自执行 `git push` 或远端更新部署）：

1. **是否提交并推送到 GitHub**：
   - 目标仓库：`Hello-Moeka/srelm-live-connector`（含代码提交、Tag 或 GitHub Release 产物）。
2. **是否打包并发布到自建上海阿里云在线更新服务器**：
   - 更新服务地址：`https://update.srelm.cn`（契约见 `e:\OpenCode\上海Aliyun在线更新服务\docs\PROTOCOL.md`）。
   - 全量构建与发布命令：`.\scripts\build-all.ps1 -Version <新版本> -Package` 后运行 `.\scripts\publish-release.ps1 -Version <新版本>`；
   - 单插件增量热更新发布：`.\scripts\publish-release.ps1 -Version <底座版本> -OnlyPlugin <插件名>`；
   - 仅发布底座：`.\scripts\publish-release.ps1 -Version <新版本> -OnlyBase`。
