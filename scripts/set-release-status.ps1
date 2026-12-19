param(
    [Parameter(Mandatory = $true)][string]$Target,
    [Parameter(Mandatory = $true)][string]$Version,
    [Parameter(Mandatory = $true)][ValidateSet("stable", "beta", "yanked")][string]$Status,
    [string]$Reason = "",
    [string]$FallbackBase = "",
    [string]$ReleaseTool = "",
    [string]$ServiceRepoDir = "",
    [string]$DataDir = "",
    [string]$KeyPath = "",
    [string]$PubKeyPath = "",
    [string]$PublicUrl = "https://update.srelm.cn",
    [string]$Server = $env:SRELM_DEPLOY_SERVER,
    [string]$RemoteDataDir = "/www/wwwroot/update.srelm.cn/data",
    [string]$Owner = "www:www",
    [switch]$Deploy
)

$ErrorActionPreference = "Stop"

$RootDir = Split-Path -Parent $PSScriptRoot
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

$argsList = @(
    "set-status",
    "--data-dir", $DataDir,
    "--key", $KeyPath,
    "--public-url", $PublicUrl,
    "--target", $Target,
    "--version", $Version,
    "--status", $Status
)
if (-not [string]::IsNullOrWhiteSpace($Reason)) {
    $argsList += @("--reason", $Reason)
}
if (-not [string]::IsNullOrWhiteSpace($FallbackBase)) {
    $argsList += @("--fallback-base", $FallbackBase)
}

Write-Host "1/3 正在更新版本状态表并重签双通道清单 ($Target v$Version -> $Status)..." -ForegroundColor Cyan
& $ReleaseTool @argsList
if ($LASTEXITCODE -ne 0) {
    throw "set-status 失败 (退出码: $LASTEXITCODE)"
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

if ($Deploy) {
    if ([string]::IsNullOrWhiteSpace($Server)) {
        throw "未指定部署服务器，请通过 -Server 参数或环境变量 SRELM_DEPLOY_SERVER 提供（如 user@host）。"
    }
    Write-Host "3/3 正在原子部署到上海阿里云..." -ForegroundColor Cyan
    & $ReleaseTool deploy --data-dir $DataDir --server $Server --remote-data-dir $RemoteDataDir --owner $Owner
    if ($LASTEXITCODE -ne 0) {
        throw "deploy 失败 (退出码: $LASTEXITCODE)"
    }
} else {
    Write-Host "3/3 已跳过远端部署（如需上线请显式传入 -Deploy）。" -ForegroundColor Yellow
}

Write-Host "状态变更完成：$Target v$Version -> $Status。" -ForegroundColor Green
