param(
    [string]$Version = "1.2.13",
    [switch]$OnlyBase,
    [string]$OnlyPlugin = "",
    [string]$MinBaseVersion = "",
    [string]$BaseChangelog = "常规功能优化与稳定性修复",
    [string]$PluginChangelog = "插件功能优化与修复",
    [string]$FallbackBase = "",
    [string]$ReleaseTool = "",
    [string]$ServiceRepoDir = "",
    [string]$DataDir = "",
    [string]$KeyPath = "",
    [string]$PubKeyPath = "",
    [string]$PublicUrl = "https://update.srelm.cn",
    [string]$Channel = "stable",
    [string]$Server = "root@101.132.177.207",
    [string]$RemoteDataDir = "/www/wwwroot/update.srelm.cn/data",
    [string]$Owner = "www:www",
    [switch]$Force,
    [switch]$SkipDeploy
)

$ErrorActionPreference = "Stop"

$RootDir = Split-Path -Parent $PSScriptRoot
$DistDir = Join-Path $RootDir "dist"

if ([string]::IsNullOrWhiteSpace($ServiceRepoDir)) {
    $ServiceRepoDir = Join-Path (Split-Path -Parent $RootDir) "上海Aliyun在线更新服务"
}

if ([string]::IsNullOrWhiteSpace($ReleaseTool)) {
    if (-not [string]::IsNullOrWhiteSpace($env:SRELM_RELEASE_BIN)) {
        $ReleaseTool = $env:SRELM_RELEASE_BIN
    } else {
        $candidate = Join-Path $ServiceRepoDir "bin\srelm-release.exe"
        if (Test-Path -LiteralPath $candidate -PathType Leaf) {
            $ReleaseTool = $candidate
        } else {
            $cmd = Get-Command "srelm-release" -ErrorAction SilentlyContinue
            if ($cmd) { $ReleaseTool = $cmd.Source }
        }
    }
}
if ([string]::IsNullOrWhiteSpace($ReleaseTool) -or -not (Test-Path -LiteralPath $ReleaseTool -PathType Leaf)) {
    throw "未找到 srelm-release.exe，请先在 '$ServiceRepoDir' 执行 .\scripts\build.ps1。"
}

if ([string]::IsNullOrWhiteSpace($DataDir)) {
    $DataDir = Join-Path $ServiceRepoDir "local-data"
}
if ([string]::IsNullOrWhiteSpace($KeyPath)) {
    $KeyPath = Join-Path $ServiceRepoDir "keys\srelm-ed25519-2026-01.private.json"
}
if ([string]::IsNullOrWhiteSpace($PubKeyPath) -and ($KeyPath -match '\.private\.json$')) {
    $guess = $KeyPath -replace '\.private\.json$', '.public.json'
    if (Test-Path -LiteralPath $guess -PathType Leaf) {
        $PubKeyPath = $guess
    }
}
if (-not (Test-Path -LiteralPath $KeyPath -PathType Leaf)) {
    throw "未找到私钥文件: $KeyPath"
}

if ([string]::IsNullOrWhiteSpace($FallbackBase)) {
    $FallbackBase = "https://github.com/Hello-Moeka/srelm-live-connector/releases/download/v$Version"
}

$pubArgs = @(
    "publish-srelm",
    "--data-dir", $DataDir,
    "--key", $KeyPath,
    "--public-url", $PublicUrl,
    "--channel", $Channel,
    "--fallback-base", $FallbackBase,
    "--base-changelog", $BaseChangelog,
    "--plugin-changelog", $PluginChangelog
)
if ($Force) {
    $pubArgs += "--force"
}
if (-not [string]::IsNullOrWhiteSpace($MinBaseVersion)) {
    $pubArgs += @("--min-base-version", $MinBaseVersion.Trim())
}

$includeBase = [string]::IsNullOrWhiteSpace($OnlyPlugin)
$includePlugins = -not $OnlyBase

if ($includeBase) {
    $baseZip = Join-Path $DistDir "srelm-live-connector-v$Version-base.zip"
    if (-not (Test-Path -LiteralPath $baseZip -PathType Leaf)) {
        throw "未找到底座包: $baseZip"
    }
    $pubArgs += @("--base-zip", $baseZip, "--base-version", $Version)

    $installerExe = Join-Path $DistDir "SrelmB站玩法连接器-Setup-v$Version.exe"
    if (Test-Path -LiteralPath $installerExe -PathType Leaf) {
        $pubArgs += @("--installer-exe", $installerExe)
    }
}

if ($includePlugins) {
    $pluginZips = Get-ChildItem -LiteralPath $DistDir -Filter "*-plugin.zip" -File | Sort-Object Name
    if (-not [string]::IsNullOrWhiteSpace($OnlyPlugin)) {
        $pluginZips = @($pluginZips | Where-Object { $_.Name -like "*$OnlyPlugin*" })
        if ($pluginZips.Count -gt 1) {
            throw "匹配到多个插件包，请先清理 dist/ 中的旧版本包：$($pluginZips.Name -join ', ')"
        }
    }
    if (-not $pluginZips -or $pluginZips.Count -eq 0) {
        throw "未在 '$DistDir' 找到匹配的插件 ZIP 包"
    }
    foreach ($pz in $pluginZips) {
        $pubArgs += @("--plugin-zip", $pz.FullName)
    }
}

Write-Host "1/3 正在签名并生成 srelm 清单..." -ForegroundColor Cyan
& $ReleaseTool @pubArgs
if ($LASTEXITCODE -ne 0) {
    throw "publish-srelm 失败 (退出码: $LASTEXITCODE)"
}

Write-Host "2/3 正在校验 srelm 签名与资产 SHA-256..." -ForegroundColor Cyan
$verifyArgs = @("verify", "--data-dir", $DataDir, "--app-id", "srelm", "--channel", $Channel)
if (-not [string]::IsNullOrWhiteSpace($PubKeyPath)) {
    $verifyArgs += @("--pubkey", $PubKeyPath)
}
& $ReleaseTool @verifyArgs
if ($LASTEXITCODE -ne 0) {
    throw "verify 失败 (退出码: $LASTEXITCODE)"
}

if (-not $SkipDeploy) {
    Write-Host "3/3 正在原子部署到上海阿里云..." -ForegroundColor Cyan
    & $ReleaseTool deploy --data-dir $DataDir --server $Server --remote-data-dir $RemoteDataDir --owner $Owner
    if ($LASTEXITCODE -ne 0) {
        throw "deploy 失败 (退出码: $LASTEXITCODE)"
    }
} else {
    Write-Host "3/3 已跳过远端部署 (-SkipDeploy)。" -ForegroundColor Yellow
}

Write-Host "Srelm 发布流程完成 (v$Version)。" -ForegroundColor Green
