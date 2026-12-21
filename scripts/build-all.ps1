param(
    [string]$Version = "1.4.3",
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
$leafWeb = Join-Path $root "plugins\srelm-leaf\web"
Ensure-NodeDeps -WebDir $leafWeb
$bombWeb = Join-Path $root "plugins\srelm-bomb\web"
Ensure-NodeDeps -WebDir $bombWeb

Write-Host "==> 并行构建底座与全部官方开源插件 (v$Version)..."
$jobs = @(
    @{
        Name = "base-app"
        Job  = Start-Job -ArgumentList $root, $baseFrontend, $PSScriptRoot, $Version -ScriptBlock {
            param($rootDir, $frontendDir, $scriptsDir, $ver)
            $ErrorActionPreference = "Stop"
            Write-Output "[base-app] 构建底座前端..."
            Set-Location -LiteralPath $frontendDir
            npm run build
            if ($LASTEXITCODE -ne 0) {
                throw "底座前端构建失败，退出码：$LASTEXITCODE"
            }
            Write-Output "[base-app] 构建底座主程序 (v$ver)..."
            Set-Location -LiteralPath $rootDir
            & (Join-Path $scriptsDir "build-app.ps1") -Version $ver
            if ($LASTEXITCODE -ne 0) {
                throw "底座主程序构建失败，退出码：$LASTEXITCODE"
            }
        }
    },
    @{
        Name = "srelm-chain"
        Job  = Start-Job -ArgumentList $root, $PSScriptRoot -ScriptBlock {
            param($rootDir, $scriptsDir)
            $ErrorActionPreference = "Stop"
            Write-Output "[srelm-chain] 构建插件：Srelm锁链整蛊..."
            Set-Location -LiteralPath $rootDir
            & (Join-Path $scriptsDir "build-plugin.ps1")
            if ($LASTEXITCODE -ne 0) {
                throw "Srelm锁链整蛊 构建失败，退出码：$LASTEXITCODE"
            }
        }
    },
    @{
        Name = "srelm-leaf"
        Job  = Start-Job -ArgumentList $root -ScriptBlock {
            param($rootDir)
            $ErrorActionPreference = "Stop"
            Write-Output "[srelm-leaf] 构建插件：捡叶子模拟器..."
            Set-Location -LiteralPath $rootDir
            & (Join-Path $rootDir "plugins\srelm-leaf\scripts\build.ps1")
            if ($LASTEXITCODE -ne 0) {
                throw "srelm-leaf 构建失败，退出码：$LASTEXITCODE"
            }
        }
    },
    @{
        Name = "srelm-bomb"
        Job  = Start-Job -ArgumentList $root -ScriptBlock {
            param($rootDir)
            $ErrorActionPreference = "Stop"
            Write-Output "[srelm-bomb] 构建插件：数字炸弹..."
            Set-Location -LiteralPath $rootDir
            & (Join-Path $rootDir "plugins\srelm-bomb\scripts\build.ps1")
            if ($LASTEXITCODE -ne 0) {
                throw "srelm-bomb 构建失败，退出码：$LASTEXITCODE"
            }
        }
    }
)

$jobFailures = @()
try {
    Wait-Job -Job ($jobs | ForEach-Object { $_.Job }) | Out-Null
    foreach ($entry in $jobs) {
        $j = $entry.Job
        Write-Host "--- [$($entry.Name)] 输出 ---"
        try {
            $out = Receive-Job -Job $j -ErrorAction Stop
            if ($out) { $out | Write-Host }
        }
        catch {
            $jobFailures += "$($entry.Name): $($_.Exception.Message)"
        }
        if ($j.State -eq "Failed" -and -not ($jobFailures | Where-Object { $_ -like "$($entry.Name):*" })) {
            $jobFailures += "$($entry.Name): 作业执行失败 ($($j.ChildJobs[0].JobStateInfo.Reason.Message))"
        }
    }
}
finally {
    foreach ($entry in $jobs) {
        Remove-Job -Job $entry.Job -Force -ErrorAction SilentlyContinue
    }
}

if ($jobFailures.Count -gt 0) {
    throw "并行构建失败：`n$($jobFailures -join "`n")"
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
