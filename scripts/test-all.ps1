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

$echoGoDir = Join-Path $root "plugins\_echo-go"
Invoke-Step -Name "联调示例插件 _echo-go Go 静态检查与构建" -WorkDir $echoGoDir -Action {
    go vet ./...
    if ($LASTEXITCODE -ne 0) { return }
    $tmpExe = Join-Path ([System.IO.Path]::GetTempPath()) ("srelm-echo-go-" + [guid]::NewGuid().ToString("N") + ".exe")
    try {
        go build -trimpath -o $tmpExe .
    }
    finally {
        Remove-Item -LiteralPath $tmpExe -Force -ErrorAction SilentlyContinue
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

$bombDir = Join-Path $root "plugins\srelm-bomb"
$bombEmbedDir = Join-Path $bombDir "internal\server\dist"
$createdBombPlaceholder = $false
if (-not (Test-Path -LiteralPath $bombEmbedDir)) {
    New-Item -ItemType Directory -Path $bombEmbedDir -Force | Out-Null
    [System.IO.File]::WriteAllText((Join-Path $bombEmbedDir "index.html"), "<!doctype html><html><body></body></html>`n", (New-Object System.Text.UTF8Encoding($false)))
    $createdBombPlaceholder = $true
}
try {
    Invoke-Step -Name "数字炸弹 Go 测试 (go test)" -WorkDir $bombDir -Action {
        go test -count=1 ./...
    }
    Invoke-Step -Name "数字炸弹 Go 静态检查 (go vet)" -WorkDir $bombDir -Action {
        go vet ./...
    }
}
finally {
    if ($createdBombPlaceholder -and (Test-Path -LiteralPath $bombEmbedDir)) {
        Remove-Item -LiteralPath $bombEmbedDir -Recurse -Force -ErrorAction SilentlyContinue
    }
}

if (-not $SkipFrontend) {
    $bombWebDir = Join-Path $root "plugins\srelm-bomb\web"
    Invoke-Step -Name "数字炸弹前端类型检查 (typecheck)" -WorkDir $bombWebDir -Action {
        npm run typecheck
    }
    Invoke-Step -Name "数字炸弹前端单元测试 (vitest)" -WorkDir $bombWebDir -Action {
        npm test
    }
}

Write-Output "ALL WORKSPACE CHECKS PASSED"
