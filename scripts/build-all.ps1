param(
    [string]$Version = "1.2.14",
    [switch]$InstallDeps,
    [switch]$Package,
    [switch]$SkipInstaller
)

$ErrorActionPreference = "Stop"

$root = Split-Path -Parent $PSScriptRoot

function Ensure-NodeDeps {
    param(
        [Parameter(Mandatory = $true)][string]$WebDir
    )
    $nodeModules = Join-Path $WebDir "node_modules"
    if ($InstallDeps -or -not (Test-Path -LiteralPath $nodeModules -PathType Container)) {
        Write-Host "==> 安装前端依赖: $WebDir"
        Push-Location $WebDir
        try {
            npm ci
            if ($LASTEXITCODE -ne 0) {
                throw "npm ci 失败 ($WebDir)，退出码：$LASTEXITCODE"
            }
        }
        finally {
            Pop-Location
        }
    }
}

$baseFrontend = Join-Path $root "cmd\gui-wails\frontend"
Ensure-NodeDeps -WebDir $baseFrontend
Write-Host "==> 构建底座前端"
Push-Location $baseFrontend
try {
    npm run build
    if ($LASTEXITCODE -ne 0) {
        throw "底座前端构建失败，退出码：$LASTEXITCODE"
    }
}
finally {
    Pop-Location
}

Write-Host "==> 构建底座主程序 (v$Version)"
& (Join-Path $PSScriptRoot "build-app.ps1") -Version $Version
if ($LASTEXITCODE -ne 0) {
    throw "底座主程序构建失败，退出码：$LASTEXITCODE"
}

Write-Host "==> 构建插件：Srelm锁链整蛊"
& (Join-Path $PSScriptRoot "build-plugin.ps1")
if ($LASTEXITCODE -ne 0) {
    throw "Srelm锁链整蛊 构建失败，退出码：$LASTEXITCODE"
}

$monopolyWeb = Join-Path $root "plugins\srelm-monopoly\web"
Ensure-NodeDeps -WebDir $monopolyWeb
Write-Host "==> 构建插件：直播间大富翁 (srelm-monopoly)"
& (Join-Path $root "plugins\srelm-monopoly\scripts\build-plugin.ps1")
if ($LASTEXITCODE -ne 0) {
    throw "srelm-monopoly 构建失败，退出码：$LASTEXITCODE"
}

$leafWeb = Join-Path $root "plugins\srelm-leaf\web"
Ensure-NodeDeps -WebDir $leafWeb
Write-Host "==> 构建插件：捡叶子模拟器 (srelm-leaf)"
& (Join-Path $root "plugins\srelm-leaf\scripts\build.ps1")
if ($LASTEXITCODE -ne 0) {
    throw "srelm-leaf 构建失败，退出码：$LASTEXITCODE"
}

$copybookWeb = Join-Path $root "plugins\srelm-copybook\web"
Ensure-NodeDeps -WebDir $copybookWeb
Write-Host "==> 构建插件：鼠标写字帖 (srelm-copybook)"
& (Join-Path $root "plugins\srelm-copybook\scripts\build-plugin.ps1")
if ($LASTEXITCODE -ne 0) {
    throw "srelm-copybook 构建失败，退出码：$LASTEXITCODE"
}

if ($Package) {
    Write-Host "==> 打包发布产物与安装程序 (v$Version)"
    if ($SkipInstaller) {
        & (Join-Path $PSScriptRoot "package-release.ps1") -Version $Version -SkipInstaller
    }
    else {
        & (Join-Path $PSScriptRoot "package-release.ps1") -Version $Version
    }
    if ($LASTEXITCODE -ne 0) {
        throw "发布打包失败，退出码：$LASTEXITCODE"
    }
}

Write-Output "ALL WORKSPACE BUILDS COMPLETE"
