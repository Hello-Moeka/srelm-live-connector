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

Invoke-Step -Name "底座 Go 测试 (go test)" -WorkDir $root -Action {
    go test -count=1 ./...
}

Invoke-Step -Name "底座 Go 静态检查 (go vet)" -WorkDir $root -Action {
    go vet ./...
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
Invoke-Step -Name "直播间大富翁 Go 测试 (go test)" -WorkDir $monopolyGoDir -Action {
    go test -count=1 ./...
}
Invoke-Step -Name "直播间大富翁 Go 静态检查 (go vet)" -WorkDir $monopolyGoDir -Action {
    go vet ./...
}

if (-not $SkipFrontend) {
    $monopolyWebDir = Join-Path $root "plugins\srelm-monopoly\web"
    Invoke-Step -Name "直播间大富翁前端类型检查 (typecheck)" -WorkDir $monopolyWebDir -Action {
        npm run typecheck
    }
}

$leafDir = Join-Path $root "plugins\srelm-leaf"
Invoke-Step -Name "捡叶子模拟器 Go 测试 (go test)" -WorkDir $leafDir -Action {
    go test -count=1 ./...
}
Invoke-Step -Name "捡叶子模拟器 Go 静态检查 (go vet)" -WorkDir $leafDir -Action {
    go vet ./...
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
