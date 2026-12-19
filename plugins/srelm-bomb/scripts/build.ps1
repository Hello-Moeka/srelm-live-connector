param()

$ErrorActionPreference = "Stop"

$Root = Split-Path -Parent $PSScriptRoot
$WebDir = Join-Path $Root "web"
$DistDir = Join-Path $Root "dist"
$Manifest = Get-Content -LiteralPath (Join-Path $Root "plugin.json") -Raw -Encoding UTF8 | ConvertFrom-Json
$PluginName = [string]$Manifest.name
$DisplayName = if (-not [string]::IsNullOrWhiteSpace([string]$Manifest.displayName)) { [string]$Manifest.displayName } else { $PluginName }
$Version = [string]$Manifest.version
if ($Version -notmatch '^\d+\.\d+\.\d+$') {
    throw "plugin.json version must use x.y.z: $Version"
}

$StageDir = Join-Path $DistDir $PluginName
$ZipPath = Join-Path $DistDir "${PluginName}_v${Version}.zip"

Write-Host "==> 1. Building frontend..."
Push-Location $WebDir
try {
    npm run build
    if ($LASTEXITCODE -ne 0) { throw "Frontend build failed" }
}
finally {
    Pop-Location
}

Write-Host "==> 2. Building Go binary (v$Version)..."
if (Test-Path -LiteralPath $StageDir) { Remove-Item -LiteralPath $StageDir -Recurse -Force }
New-Item -ItemType Directory -Force -Path $StageDir | Out-Null

$ExePath = Join-Path $StageDir "${PluginName}.exe"
$RepoRoot = Split-Path -Parent (Split-Path -Parent $Root)
$SysoPath = Join-Path $Root "cmd\srelm-bomb\versioninfo_windows_amd64.syso"
$SysoCreated = $false
Push-Location $Root
$prevGOOS = $env:GOOS
$prevGOARCH = $env:GOARCH
try {
    $env:GOOS = "windows"
    $env:GOARCH = "amd64"
    $winresgenDir = Join-Path $RepoRoot "tools\winresgen"
    if (Test-Path -LiteralPath $winresgenDir) {
        Push-Location $RepoRoot
        try {
            go run ./tools/winresgen `
                -out $SysoPath `
                -version $Version `
                -product-name $DisplayName `
                -company-name "Srelm" `
                -description "$DisplayName - Srelm 直播互动插件" `
                -copyright "Copyright Srelm"
            if ($LASTEXITCODE -ne 0) { throw "winresgen failed" }
            $SysoCreated = $true
        }
        finally {
            Pop-Location
        }
    }
    go build -trimpath -ldflags "-s -w" -o $ExePath ./cmd/srelm-bomb
    if ($LASTEXITCODE -ne 0) { throw "Go build failed" }

    $info = (Get-Item -LiteralPath $ExePath).VersionInfo
    if ([string]::IsNullOrWhiteSpace($info.FileVersion) -or $info.FileVersion -notlike "$Version*") {
        throw "Built file version $($info.FileVersion) does not match plugin.json version $Version"
    }
}
finally {
    if ($SysoCreated -and (Test-Path -LiteralPath $SysoPath)) { Remove-Item -LiteralPath $SysoPath -Force -ErrorAction SilentlyContinue }
    if ($null -eq $prevGOOS) { Remove-Item Env:GOOS -ErrorAction SilentlyContinue } else { $env:GOOS = $prevGOOS }
    if ($null -eq $prevGOARCH) { Remove-Item Env:GOARCH -ErrorAction SilentlyContinue } else { $env:GOARCH = $prevGOARCH }
    Pop-Location
}

Copy-Item -LiteralPath (Join-Path $Root "plugin.json") -Destination (Join-Path $StageDir "plugin.json") -Force
if (Test-Path -LiteralPath (Join-Path $Root "onboarding.json")) {
    Copy-Item -LiteralPath (Join-Path $Root "onboarding.json") -Destination (Join-Path $StageDir "onboarding.json") -Force
}
if (Test-Path -LiteralPath (Join-Path $Root "README.md")) {
    Copy-Item -LiteralPath (Join-Path $Root "README.md") -Destination (Join-Path $StageDir "README.md") -Force
}

Write-Host "==> 3. Creating release zip: $ZipPath"
if (Test-Path -LiteralPath $ZipPath) { Remove-Item -LiteralPath $ZipPath -Force }
Add-Type -AssemblyName System.IO.Compression.FileSystem
[System.IO.Compression.ZipFile]::CreateFromDirectory($StageDir, $ZipPath, [System.IO.Compression.CompressionLevel]::Optimal, $true)

Write-Host "==> Build complete:"
Write-Host "    Stage: $StageDir"
Write-Host "    Zip:   $ZipPath"
