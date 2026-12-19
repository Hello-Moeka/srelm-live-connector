param()

$ErrorActionPreference = "Stop"

$PluginDir = Split-Path -Parent $PSScriptRoot
$DistDir = Join-Path $PluginDir "dist"
New-Item -ItemType Directory -Force -Path $DistDir | Out-Null

$LinuxOut = Join-Path $DistDir "srelm-bomb-server-linux-amd64"
$WinOut = Join-Path $DistDir "srelm-bomb-server.exe"
$ChecksumPath = Join-Path $DistDir "srelm-bomb-server.SHA256SUMS.txt"

Push-Location $PluginDir
$prevGOOS = $env:GOOS
$prevGOARCH = $env:GOARCH
$prevCGO = $env:CGO_ENABLED
try {
    $env:CGO_ENABLED = "0"

    Write-Host "==> 1. Building srelm-bomb-server (linux/amd64)..."
    $env:GOOS = "linux"
    $env:GOARCH = "amd64"
    go build -trimpath -ldflags "-s -w" -o $LinuxOut ./cmd/srelm-bomb-server
    if ($LASTEXITCODE -ne 0) { throw "linux/amd64 server build failed" }

    Write-Host "==> 2. Building srelm-bomb-server (windows/amd64)..."
    $env:GOOS = "windows"
    $env:GOARCH = "amd64"
    go build -trimpath -ldflags "-s -w" -o $WinOut ./cmd/srelm-bomb-server
    if ($LASTEXITCODE -ne 0) { throw "windows/amd64 server build failed" }
}
finally {
    if ($null -eq $prevGOOS) { Remove-Item Env:GOOS -ErrorAction SilentlyContinue } else { $env:GOOS = $prevGOOS }
    if ($null -eq $prevGOARCH) { Remove-Item Env:GOARCH -ErrorAction SilentlyContinue } else { $env:GOARCH = $prevGOARCH }
    if ($null -eq $prevCGO) { Remove-Item Env:CGO_ENABLED -ErrorAction SilentlyContinue } else { $env:CGO_ENABLED = $prevCGO }
    Pop-Location
}

$lines = foreach ($f in @($LinuxOut, $WinOut)) {
    $h = (Get-FileHash -LiteralPath $f -Algorithm SHA256).Hash.ToLowerInvariant()
    "$h  $(Split-Path -Leaf $f)"
}
[System.IO.File]::WriteAllText($ChecksumPath, (($lines -join "`n") + "`n"), (New-Object System.Text.UTF8Encoding($false)))

Write-Host "==> Server builds complete:"
Get-Content -LiteralPath $ChecksumPath -Encoding UTF8
