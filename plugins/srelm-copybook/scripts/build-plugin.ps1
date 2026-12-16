param(
    [string]$BaseInstallRoot = ""
)

$ErrorActionPreference = "Stop"

$root = Split-Path -Parent $PSScriptRoot
$webDir = Join-Path $root "web"
$pluginGoDir = Join-Path $root "plugin"
$webDist = Join-Path $webDir "dist"
$embedDir = Join-Path $pluginGoDir "webdist"
$distPluginDir = Join-Path $root "dist\srelm-copybook"
$manifestPath = Join-Path $root "plugin.json"
$manifest = Get-Content -LiteralPath $manifestPath -Raw -Encoding UTF8 | ConvertFrom-Json
$pluginVersion = [string]$manifest.version
$zipPath = Join-Path $root "dist\srelm-copybook-v$pluginVersion-plugin.zip"

if (-not (Test-Path -LiteralPath (Join-Path $webDir "node_modules"))) {
    Push-Location $webDir
    try {
        npm install
        if ($LASTEXITCODE -ne 0) { throw "npm install 失败" }
    }
    finally {
        Pop-Location
    }
}

Push-Location $webDir
try {
    npm run typecheck
    if ($LASTEXITCODE -ne 0) { throw "前端 typecheck 失败" }
    npm run build
    if ($LASTEXITCODE -ne 0) { throw "前端 build 失败" }
}
finally {
    Pop-Location
}

if (Test-Path -LiteralPath $embedDir) {
    Remove-Item -LiteralPath $embedDir -Recurse -Force
}
New-Item -ItemType Directory -Path $embedDir -Force | Out-Null
Get-ChildItem -LiteralPath $webDist -Force | Copy-Item -Destination $embedDir -Recurse -Force

Push-Location $pluginGoDir
try {
    go test -race -count=1 ./...
    if ($LASTEXITCODE -ne 0) { throw "Go 插件单元测试失败" }
    go vet ./...
    if ($LASTEXITCODE -ne 0) { throw "Go 插件静态检查失败" }
    go vet -tags desktop ./...
    if ($LASTEXITCODE -ne 0) { throw "Go 桌面端静态检查失败" }

    if (Test-Path -LiteralPath $distPluginDir) {
        Remove-Item -LiteralPath $distPluginDir -Recurse -Force
    }
    New-Item -ItemType Directory -Path $distPluginDir -Force | Out-Null

    $exeOut = Join-Path $distPluginDir "srelm-copybook.exe"
    go build -tags "desktop,production" -trimpath -ldflags "-s -w -H windowsgui" -o $exeOut .
    if ($LASTEXITCODE -ne 0) { throw "编译 srelm-copybook.exe 失败" }
    Copy-Item -LiteralPath $exeOut -Destination (Join-Path $root "srelm-copybook.exe") -Force
}
finally {
    Pop-Location
}

Copy-Item -LiteralPath (Join-Path $root "plugin.json") -Destination (Join-Path $distPluginDir "plugin.json") -Force
if (Test-Path -LiteralPath (Join-Path $root "onboarding.json")) {
    Copy-Item -LiteralPath (Join-Path $root "onboarding.json") -Destination (Join-Path $distPluginDir "onboarding.json") -Force
}
if (Test-Path -LiteralPath (Join-Path $root "README.md")) {
    Copy-Item -LiteralPath (Join-Path $root "README.md") -Destination (Join-Path $distPluginDir "README.md") -Force
}

if (Test-Path -LiteralPath $zipPath) {
    Remove-Item -LiteralPath $zipPath -Force
}
Add-Type -AssemblyName System.IO.Compression
Add-Type -AssemblyName System.IO.Compression.FileSystem
$archive = [System.IO.Compression.ZipFile]::Open($zipPath, [System.IO.Compression.ZipArchiveMode]::Create)
try {
    $parentRoot = [System.IO.Path]::GetFullPath((Split-Path -Parent $distPluginDir)).TrimEnd("\", "/")
    foreach ($file in Get-ChildItem -LiteralPath $distPluginDir -Recurse -File | Sort-Object FullName) {
        $rel = $file.FullName.Substring($parentRoot.Length + 1).Replace("\", "/")
        $entry = $archive.CreateEntry($rel, [System.IO.Compression.CompressionLevel]::Optimal)
        $in = $file.OpenRead()
        $out = $entry.Open()
        try { $in.CopyTo($out) } finally { $out.Dispose(); $in.Dispose() }
    }
}
finally {
    $archive.Dispose()
}

if ($BaseInstallRoot -and (Test-Path -LiteralPath $BaseInstallRoot)) {
    $targetDir = Join-Path $BaseInstallRoot "srelm-copybook"
    $resolvedRoot = [System.IO.Path]::GetFullPath($root).TrimEnd("\", "/")
    $resolvedTarget = [System.IO.Path]::GetFullPath($targetDir).TrimEnd("\", "/")
    if ([string]::Equals($resolvedRoot, $resolvedTarget, [System.StringComparison]::OrdinalIgnoreCase)) {
        throw "拒绝覆盖插件源码目录本身：$resolvedTarget"
    }
    if (Test-Path -LiteralPath $targetDir) {
        Remove-Item -LiteralPath $targetDir -Recurse -Force
    }
    New-Item -ItemType Directory -Path $targetDir -Force | Out-Null
    Get-ChildItem -LiteralPath $distPluginDir -Force | Copy-Item -Destination $targetDir -Recurse -Force
    Write-Output "INSTALLED_TO=$targetDir"
}

Write-Output "PLUGIN_EXE=$(Join-Path $distPluginDir 'srelm-copybook.exe')"
Write-Output "PLUGIN_ZIP=$zipPath"
