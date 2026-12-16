param(
    [switch]$SkipFrontend
)

$ErrorActionPreference = "Stop"

$root = Split-Path -Parent $PSScriptRoot

function Invoke-Step {
    param(
        [Parameter(Mandatory = $true)][string]$Name,
        [Parameter(Mandatory = $true)][string]$WorkDir,
        [Parameter(Mandatory = $true)][scriptblock]$Action
    )
    Write-Host "==> $Name"
    Push-Location $WorkDir
    try {
        & $Action
        if ($LASTEXITCODE -ne 0) {
            throw "$Name 失败，退出码：$LASTEXITCODE"
        }
    }
    finally {
        Pop-Location
    }
}

$embedDistDir = Join-Path $root "cmd\gui-wails\frontend\dist"
$createdEmbedPlaceholder = $false
if (-not (Test-Path -LiteralPath $embedDistDir)) {
    New-Item -ItemType Directory -Path $embedDistDir -Force | Out-Null
    [System.IO.File]::WriteAllText((Join-Path $embedDistDir "index.html"), "<!doctype html><html><body></body></html>`n", (New-Object System.Text.UTF8Encoding($false)))
    $createdEmbedPlaceholder = $true
}

try {
    Invoke-Step -Name "底座 Go 测试 (go test)" -WorkDir $root -Action {
        go test -count=1 ./...
    }

    Invoke-Step -Name "底座 Go 静态检查 (go vet)" -WorkDir $root -Action {
        go vet ./...
    }
}
finally {
    if ($createdEmbedPlaceholder -and (Test-Path -LiteralPath $embedDistDir)) {
        Remove-Item -LiteralPath $embedDistDir -Recurse -Force -ErrorAction SilentlyContinue
    }
}

if (-not $SkipFrontend) {
    $baseFrontend = Join-Path $root "cmd\gui-wails\frontend"
    Invoke-Step -Name "底座前端类型检查 (tsc)" -WorkDir $baseFrontend -Action {
        npx tsc --noEmit
    }
    Invoke-Step -Name "底座前端单元测试 (vitest)" -WorkDir $baseFrontend -Action {
        npm test
    }
}

$chainDir = Join-Path $root "plugins\srelm-chain"
Invoke-Step -Name "Srelm锁链整蛊 Go 测试 (go test)" -WorkDir $chainDir -Action {
    go test -count=1 ./...
}
Invoke-Step -Name "Srelm锁链整蛊 Go 静态检查 (go vet)" -WorkDir $chainDir -Action {
    go vet ./...
}

$minimalDir = Join-Path $root "docs\examples\minimal-plugin"
Invoke-Step -Name "最小示例插件 Go 测试 (go test)" -WorkDir $minimalDir -Action {
    go test -count=1 ./...
}
Invoke-Step -Name "最小示例插件 Go 静态检查 (go vet)" -WorkDir $minimalDir -Action {
    go vet ./...
}

$monopolyGoDir = Join-Path $root "plugins\srelm-monopoly\plugin"
$monopolyEmbedDir = Join-Path $monopolyGoDir "webdist"
$createdMonopolyPlaceholder = $false
if (-not (Test-Path -LiteralPath $monopolyEmbedDir)) {
    New-Item -ItemType Directory -Path $monopolyEmbedDir -Force | Out-Null
    [System.IO.File]::WriteAllText((Join-Path $monopolyEmbedDir "index.html"), "<!doctype html><html><body></body></html>`n", (New-Object System.Text.UTF8Encoding($false)))
    $createdMonopolyPlaceholder = $true
}
try {
    Invoke-Step -Name "直播间大富翁 Go 测试 (go test)" -WorkDir $monopolyGoDir -Action {
        go test -count=1 ./...
    }
    Invoke-Step -Name "直播间大富翁 Go 静态检查 (go vet)" -WorkDir $monopolyGoDir -Action {
        go vet ./...
    }
}
finally {
    if ($createdMonopolyPlaceholder -and (Test-Path -LiteralPath $monopolyEmbedDir)) {
        Remove-Item -LiteralPath $monopolyEmbedDir -Recurse -Force -ErrorAction SilentlyContinue
    }
}

if (-not $SkipFrontend) {
    $monopolyWebDir = Join-Path $root "plugins\srelm-monopoly\web"
    Invoke-Step -Name "直播间大富翁前端类型检查 (typecheck)" -WorkDir $monopolyWebDir -Action {
        npm run typecheck
    }
    Invoke-Step -Name "直播间大富翁前端单元测试 (test)" -WorkDir $monopolyWebDir -Action {
        npm test
    }
}

$leafDir = Join-Path $root "plugins\srelm-leaf"
$leafEmbedDir = Join-Path $leafDir "internal\server\dist"
$createdLeafPlaceholder = $false
if (-not (Test-Path -LiteralPath $leafEmbedDir)) {
    New-Item -ItemType Directory -Path $leafEmbedDir -Force | Out-Null
    [System.IO.File]::WriteAllText((Join-Path $leafEmbedDir "index.html"), "<!doctype html><html><body></body></html>`n", (New-Object System.Text.UTF8Encoding($false)))
    $createdLeafPlaceholder = $true
}
try {
    Invoke-Step -Name "捡叶子模拟器 Go 测试 (go test)" -WorkDir $leafDir -Action {
        go test -count=1 ./...
    }
    Invoke-Step -Name "捡叶子模拟器 Go 静态检查 (go vet)" -WorkDir $leafDir -Action {
        go vet ./...
    }
}
finally {
    if ($createdLeafPlaceholder -and (Test-Path -LiteralPath $leafEmbedDir)) {
        Remove-Item -LiteralPath $leafEmbedDir -Recurse -Force -ErrorAction SilentlyContinue
    }
}

if (-not $SkipFrontend) {
    $leafWebDir = Join-Path $root "plugins\srelm-leaf\web"
    Invoke-Step -Name "捡叶子模拟器前端类型检查 (typecheck)" -WorkDir $leafWebDir -Action {
        npm run typecheck
    }
    Invoke-Step -Name "捡叶子模拟器前端单元测试 (vitest)" -WorkDir $leafWebDir -Action {
        npm test
    }
}

Write-Output "ALL WORKSPACE CHECKS PASSED"
