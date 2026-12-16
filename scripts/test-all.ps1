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

$copybookWebDir = Join-Path $root "plugins\srelm-copybook\web"
$copybookGoDir = Join-Path $root "plugins\srelm-copybook\plugin"
$copybookStrokeCounts = Join-Path $copybookGoDir "strokedata\stroke-counts.json"
$copybookStrokeZip = Join-Path $copybookGoDir "strokedata\strokes.zip"
if (-not (Test-Path -LiteralPath $copybookStrokeCounts -PathType Leaf) -or
    -not (Test-Path -LiteralPath $copybookStrokeZip -PathType Leaf)) {
    Invoke-Step -Name "鼠标写字帖生成离线笔顺资源 (build-strokes)" -WorkDir $copybookWebDir -Action {
        npm run build-strokes
    }
}

$copybookEmbedDir = Join-Path $copybookGoDir "webdist"
$createdCopybookPlaceholder = $false
if (-not (Test-Path -LiteralPath $copybookEmbedDir)) {
    New-Item -ItemType Directory -Path $copybookEmbedDir -Force | Out-Null
    [System.IO.File]::WriteAllText((Join-Path $copybookEmbedDir "index.html"), "<!doctype html><html><body></body></html>`n", (New-Object System.Text.UTF8Encoding($false)))
    $createdCopybookPlaceholder = $true
}
try {
    Invoke-Step -Name "鼠标写字帖 Go 测试 (go test)" -WorkDir $copybookGoDir -Action {
        go test -count=1 ./...
    }
    Invoke-Step -Name "鼠标写字帖 Go 静态检查 (go vet)" -WorkDir $copybookGoDir -Action {
        go vet ./...
    }
    Invoke-Step -Name "鼠标写字帖桌面端静态检查 (go vet -tags desktop)" -WorkDir $copybookGoDir -Action {
        go vet -tags desktop ./...
    }
}
finally {
    if ($createdCopybookPlaceholder -and (Test-Path -LiteralPath $copybookEmbedDir)) {
        Remove-Item -LiteralPath $copybookEmbedDir -Recurse -Force -ErrorAction SilentlyContinue
    }
}

if (-not $SkipFrontend) {
    Invoke-Step -Name "鼠标写字帖前端类型检查 (typecheck)" -WorkDir $copybookWebDir -Action {
        npm run typecheck
    }
}

Write-Output "ALL WORKSPACE CHECKS PASSED"
