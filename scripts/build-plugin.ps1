param()

$ErrorActionPreference = "Stop"

$root = Split-Path -Parent $PSScriptRoot
$pluginDir = Join-Path $root "plugins\srelm-chain"
$manifestPath = Join-Path $pluginDir "plugin.json"
$syso = Join-Path $pluginDir "versioninfo_windows_amd64.syso"
$manifest = Join-Path $pluginDir "app.manifest"

if (Test-Path -LiteralPath $syso) {
    throw "Version resource already exists: $syso"
}

$plugin = Get-Content -LiteralPath $manifestPath -Raw -Encoding UTF8 | ConvertFrom-Json
$version = [string]$plugin.version
$exe = Join-Path $pluginDir "$($plugin.name).exe"
if ($version -notmatch '^\d+\.\d+\.\d+$') {
    throw "plugin.json version must use x.y.z: $version"
}

Push-Location $root
try {
    go run ./tools/winresgen `
        -out $syso `
        -version $version `
        -product-name $plugin.name `
        -company-name "Srelm" `
        -description $plugin.name `
        -copyright "Copyright Srelm" `
        -comments "Official Srelm live connector plugin" `
        -manifest $manifest
    if ($LASTEXITCODE -ne 0) {
        throw "Failed to generate plugin version resources"
    }

    go build -trimpath -o $exe ./plugins/srelm-chain
    if ($LASTEXITCODE -ne 0) {
        throw "Plugin build failed"
    }

    $info = (Get-Item -LiteralPath $exe).VersionInfo
    if ([string]::IsNullOrWhiteSpace($info.FileVersion) -or
        $info.FileVersion -notlike "$version*") {
        throw "Built file version $($info.FileVersion) does not match plugin.json version $version"
    }
}
finally {
    Pop-Location
    if (Test-Path -LiteralPath $syso) {
        Remove-Item -LiteralPath $syso -Force
    }
}

Write-Output "PLUGIN_EXE=$exe"
Write-Output "FILE_VERSION=$((Get-Item -LiteralPath $exe).VersionInfo.FileVersion)"
