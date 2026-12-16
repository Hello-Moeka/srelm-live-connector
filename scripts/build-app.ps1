param(
    [string]$Version = "1.2.14"
)

$ErrorActionPreference = "Stop"

$root = Split-Path -Parent $PSScriptRoot
$wailsDir = Join-Path $root "cmd\gui-wails"
$syso = Join-Path $wailsDir "versioninfo_windows_amd64.syso"
$exe = Join-Path $wailsDir "build\bin\SrelmB站玩法连接器.exe"

if (Test-Path -LiteralPath $syso) {
    throw "版本资源文件已存在，请先确认并清理：$syso"
}

Push-Location $root
try {
    go run ./tools/winresgen `
        -out $syso `
        -version $Version `
        -product-name "SrelmB站玩法连接器" `
        -company-name "Srelm" `
        -description "SrelmB站玩法连接器" `
        -copyright "Copyright Srelm" `
        -comments "B站直播玩法连接底座的插件宿主" `
        -icon "cmd/gui-wails/build/windows/icon.ico" `
        -manifest "cmd/gui-wails/build/windows/wails.exe.manifest"
    if ($LASTEXITCODE -ne 0) {
        throw "生成 Windows 版本资源失败"
    }

    Push-Location $wailsDir
    try {
        $ldflags = "-X main.appVersion=$Version -X lockchain-base/internal/plugin.BaseVersion=$Version"
        wails build -clean -trimpath -nopackage -ldflags $ldflags
        if ($LASTEXITCODE -ne 0) {
            throw "Wails 构建失败"
        }
    }
    finally {
        Pop-Location
    }

    $info = (Get-Item -LiteralPath $exe).VersionInfo
    if (-not $info.FileVersion -or -not $info.ProductVersion) {
        throw "构建产物没有写入 Windows 文件版本信息"
    }
}
finally {
    Pop-Location
    if (Test-Path -LiteralPath $syso) {
        Remove-Item -LiteralPath $syso -Force
    }
}

Write-Output "APP_EXE=$exe"
Write-Output "FILE_VERSION=$((Get-Item -LiteralPath $exe).VersionInfo.FileVersion)"
Write-Output "PRODUCT_VERSION=$((Get-Item -LiteralPath $exe).VersionInfo.ProductVersion)"
