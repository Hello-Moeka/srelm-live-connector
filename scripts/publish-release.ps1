param(
    [string]$Version = "1.4.6",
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
    [ValidateSet("stable", "beta")][string]$Channel = "stable",
    [ValidateSet("", "stable", "beta")][string]$Status = "",
    [string]$Server = $env:SRELM_DEPLOY_SERVER,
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

$effectiveStatus = $Status
if ([string]::IsNullOrWhiteSpace($effectiveStatus)) {
    if ($Channel -eq "beta") {
        $effectiveStatus = "beta"
    } else {
        $effectiveStatus = "stable"
    }
}

if ([string]::IsNullOrWhiteSpace($FallbackBase) -and $effectiveStatus -eq "stable") {
    $FallbackBase = "https://github.com/Hello-Moeka/srelm-live-connector/releases/download/v$Version"
}

$pubArgs = @(
    "publish-srelm",
    "--data-dir", $DataDir,
    "--key", $KeyPath,
    "--public-url", $PublicUrl,
    "--channel", $Channel,
    "--status", $effectiveStatus,
    "--base-changelog", $BaseChangelog,
    "--plugin-changelog", $PluginChangelog
)
if (-not [string]::IsNullOrWhiteSpace($FallbackBase) -and $effectiveStatus -eq "stable") {
    $pubArgs += @("--fallback-base", $FallbackBase)
}
if ($Force) {
    $pubArgs += "--force"
}
if (-not [string]::IsNullOrWhiteSpace($MinBaseVersion)) {
    $pubArgs += @("--min-base-version", $MinBaseVersion.Trim())
}

$hasOnlyPlugin = -not [string]::IsNullOrWhiteSpace($OnlyPlugin)
if ($OnlyBase -and $hasOnlyPlugin) {
    throw "-OnlyBase 与 -OnlyPlugin 不能同时使用"
}
$includeBase = -not $hasOnlyPlugin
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
    $allPluginZips = @(Get-ChildItem -LiteralPath $DistDir -Filter "*-plugin.zip" -File | Sort-Object Name)
    if ($allPluginZips.Count -eq 0) {
        throw "未在 '$DistDir' 找到任何插件 ZIP 包"
    }

    $pluginAliasMap = @{
        "srelm-chain"        = "srelm-chain-prank"
        "srelm-chain-prank"  = "srelm-chain-prank"
        "chain"              = "srelm-chain-prank"
        "Srelm锁链整蛊"       = "srelm-chain-prank"
        "把你电脑锁起来"      = "srelm-chain-prank"
        "锁链"               = "srelm-chain-prank"
        "srelm-leaf"         = "srelm-leaf-simulator"
        "srelm-leaf-simulator" = "srelm-leaf-simulator"
        "leaf"               = "srelm-leaf-simulator"
        "捡叶子模拟器"        = "srelm-leaf-simulator"
        "我爱捡叶子"          = "srelm-leaf-simulator"
        "扫树叶"             = "srelm-leaf-simulator"
        "srelm-bomb"         = "srelm-number-bomb"
        "srelm-number-bomb"  = "srelm-number-bomb"
        "bomb"               = "srelm-number-bomb"
        "数字炸弹"           = "srelm-number-bomb"
    }

    $grouped = @{}
    foreach ($pz in $allPluginZips) {
        if ($pz.Name -match '^(.+?)-v(\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?)-plugin\.zip$') {
            $rawSlug = $Matches[1]
        } else {
            $rawSlug = $pz.BaseName
        }
        $canonicalSlug = if ($pluginAliasMap.ContainsKey($rawSlug)) { $pluginAliasMap[$rawSlug] } else { $rawSlug }
        if (-not $grouped.ContainsKey($canonicalSlug)) {
            $grouped[$canonicalSlug] = @()
        }
        $grouped[$canonicalSlug] += $pz
    }

    if (-not [string]::IsNullOrWhiteSpace($OnlyPlugin)) {
        $needle = $OnlyPlugin.Trim()
        $targetSlug = if ($pluginAliasMap.ContainsKey($needle)) { $pluginAliasMap[$needle] } else { $needle }
        if ($grouped.ContainsKey($targetSlug)) {
            $pluginZips = @($grouped[$targetSlug])
        } else {
            $pluginZips = @($allPluginZips | Where-Object { $_.Name -like "$targetSlug-v*-plugin.zip" -or $_.Name -eq $needle })
        }
        if ($pluginZips.Count -gt 1) {
            throw "匹配到多个同插件版本包，请先清理 dist/ 中的旧版本包：$($pluginZips.Name -join ', ')"
        }
        if ($pluginZips.Count -eq 0) {
            throw "未在 '$DistDir' 找到与 '$OnlyPlugin'（目标 slug：$targetSlug）精确匹配的插件 ZIP 包"
        }
    } else {
        foreach ($kv in $grouped.GetEnumerator()) {
            if ($kv.Value.Count -gt 1) {
                $names = ($kv.Value | ForEach-Object { $_.Name }) -join ', '
                throw "发现同一插件 ($($kv.Key)) 存在多个版本 ZIP，请先清理 dist/ 中的旧版本包：$names"
            }
        }
        $pluginZips = $allPluginZips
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

Write-Host "2/3 正在校验 srelm 双通道签名与资产 SHA-256..." -ForegroundColor Cyan
foreach ($ch in @("stable", "beta")) {
    $manPath = if ($ch -eq "stable") {
        Join-Path $DataDir "public\v1\apps\srelm\manifest.json"
    } else {
        Join-Path $DataDir "public\v1\apps\srelm\channels\$ch\manifest.json"
    }
    if (-not (Test-Path -LiteralPath $manPath -PathType Leaf)) {
        continue
    }
    $verifyArgs = @("verify", "--data-dir", $DataDir, "--app-id", "srelm", "--channel", $ch)
    if (-not [string]::IsNullOrWhiteSpace($PubKeyPath)) {
        $verifyArgs += @("--pubkey", $PubKeyPath)
    }
    & $ReleaseTool @verifyArgs
    if ($LASTEXITCODE -ne 0) {
        throw "verify ($ch) 失败 (退出码: $LASTEXITCODE)"
    }
}

if (-not $SkipDeploy) {
    if ([string]::IsNullOrWhiteSpace($Server)) {
        throw "未指定部署服务器，请通过 -Server 参数或环境变量 SRELM_DEPLOY_SERVER 提供（如 user@host）。"
    }
    Write-Host "3/3 正在原子部署到上海阿里云..." -ForegroundColor Cyan
    & $ReleaseTool deploy --data-dir $DataDir --server $Server --remote-data-dir $RemoteDataDir --owner $Owner
    if ($LASTEXITCODE -ne 0) {
        throw "deploy 失败 (退出码: $LASTEXITCODE)"
    }
} else {
    Write-Host "3/3 已跳过远端部署 (-SkipDeploy)。" -ForegroundColor Yellow
}

Write-Host "Srelm 发布流程完成 (v$Version)。" -ForegroundColor Green
