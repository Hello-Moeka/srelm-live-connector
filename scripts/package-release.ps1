param(
    [string]$Version = "1.2.8"
)

$ErrorActionPreference = "Stop"

$root = Split-Path -Parent $PSScriptRoot
$distDir = Join-Path $root "dist"
$appFolderName = "SrelmB站玩法连接器"
$pluginName = "Srelm锁链整蛊"
$guiExe = Join-Path $root "cmd\gui-wails\build\bin\$appFolderName.exe"
$pluginSourceDir = Join-Path $root "plugins\srelm-chain"
$pluginExe = Join-Path $pluginSourceDir "$pluginName.exe"
$pluginManifestPath = Join-Path $pluginSourceDir "plugin.json"
$licensePath = Join-Path $root "LICENSE"
$readmePath = Join-Path $root "README.md"
$readmeAssetsDir = Join-Path $root "assets\readme"
$fontLicensePath = Join-Path $root "OFL.txt"
$embeddedFontLicensePath = Join-Path $root "cmd\gui-wails\frontend\src\assets\fonts\OFL.txt"

$pluginManifest = Get-Content -LiteralPath $pluginManifestPath -Raw -Encoding UTF8 | ConvertFrom-Json
if ($pluginManifest.name -ne $pluginName) {
    throw "插件清单 name $($pluginManifest.name) 与发布名 $pluginName 不一致"
}
foreach ($removedField in @("sourceDir", "minBaseVersion")) {
    if ($pluginManifest.PSObject.Properties.Name -contains $removedField) {
        throw "插件清单仍包含已移除字段：$removedField"
    }
}
$pluginVersion = $pluginManifest.version

$wailsConfigPath = Join-Path $root "cmd\gui-wails\wails.json"
$appSourcePath = Join-Path $root "cmd\gui-wails\app.go"
$processSourcePath = Join-Path $root "internal\plugin\process.go"

$wailsConfig = Get-Content -LiteralPath $wailsConfigPath -Raw | ConvertFrom-Json
if ($wailsConfig.info.productVersion -ne $Version) {
    throw "wails.json 版本 $($wailsConfig.info.productVersion) 与打包版本 $Version 不一致"
}

$appSource = Get-Content -LiteralPath $appSourcePath -Raw
if ($appSource -notmatch 'appVersion\s*=\s*"([^"]+)"' -or $Matches[1] -ne $Version) {
    $found = if ($Matches.Count -gt 1) { $Matches[1] } else { "未找到" }
    throw "app.go 版本 $found 与打包版本 $Version 不一致"
}

$processSource = Get-Content -LiteralPath $processSourcePath -Raw
if ($processSource -notmatch '"base"\s*:\s*"([^"]+)"' -or $Matches[1] -ne $Version) {
    $found = if ($Matches.Count -gt 1) { $Matches[1] } else { "未找到" }
    throw "插件握手版本 $found 与打包版本 $Version 不一致"
}

foreach ($required in @($guiExe, $pluginExe, $licensePath, $readmePath, $fontLicensePath, $embeddedFontLicensePath)) {
    if (-not (Test-Path -LiteralPath $required -PathType Leaf)) {
        throw "缺少发布所需文件：$required"
    }
}
if ((Get-FileHash -LiteralPath $fontLicensePath -Algorithm SHA256).Hash -ne
    (Get-FileHash -LiteralPath $embeddedFontLicensePath -Algorithm SHA256).Hash) {
    throw "根目录 OFL.txt 与前端字体许可证不一致"
}
if (-not (Test-Path -LiteralPath (Join-Path $readmeAssetsDir "hero.svg") -PathType Leaf)) {
    throw "缺少 README 头图：$(Join-Path $readmeAssetsDir 'hero.svg')"
}

$pluginVersionInfo = (Get-Item -LiteralPath $pluginExe).VersionInfo
if ([string]::IsNullOrWhiteSpace($pluginVersionInfo.FileVersion) -or
    $pluginVersionInfo.FileVersion -notlike "$pluginVersion*") {
    throw "插件版本 $($pluginVersionInfo.FileVersion) 与清单版本 $pluginVersion 不一致"
}
$guiVersionInfo = (Get-Item -LiteralPath $guiExe).VersionInfo
if ([string]::IsNullOrWhiteSpace($guiVersionInfo.FileVersion) -or
    [string]::IsNullOrWhiteSpace($guiVersionInfo.ProductVersion)) {
    throw "主程序缺少 Windows 文件版本信息，请先运行 scripts/build-app.ps1"
}
if ($guiVersionInfo.FileVersion -notlike "$Version*" -or
    $guiVersionInfo.ProductVersion -notlike "$Version*") {
    throw "主程序版本 $($guiVersionInfo.FileVersion) / $($guiVersionInfo.ProductVersion) 与打包版本 $Version 不一致"
}

$baseZipName = "srelm-live-connector-v$Version-base.zip"
$pluginZipName = "srelm-chain-prank-v$pluginVersion-plugin.zip"
$bundleZipName = "srelm-live-connector-v$Version-bundle.zip"
$baseZipPath = Join-Path $distDir $baseZipName
$pluginZipPath = Join-Path $distDir $pluginZipName
$bundleZipPath = Join-Path $distDir $bundleZipName
$checksumPath = Join-Path $distDir "SHA256SUMS.txt"

New-Item -ItemType Directory -Path $distDir -Force | Out-Null
$distRoot = [System.IO.Path]::GetFullPath($distDir).TrimEnd("\", "/")
foreach ($target in @($baseZipPath, $pluginZipPath, $bundleZipPath, $checksumPath)) {
    $full = [System.IO.Path]::GetFullPath($target)
    if (-not $full.StartsWith($distRoot + [System.IO.Path]::DirectorySeparatorChar, [System.StringComparison]::OrdinalIgnoreCase)) {
        throw "发布目标越出 dist 目录：$full"
    }
}

foreach ($target in @($baseZipPath, $pluginZipPath, $bundleZipPath, $checksumPath)) {
    if (Test-Path -LiteralPath $target) {
        Remove-Item -LiteralPath $target -Force
    }
}

$stagingRoot = Join-Path $distDir ".package-staging-$Version-$PID"
$stagingFull = [System.IO.Path]::GetFullPath($stagingRoot)
if (-not $stagingFull.StartsWith($distRoot + [System.IO.Path]::DirectorySeparatorChar, [System.StringComparison]::OrdinalIgnoreCase)) {
    throw "临时发布目录越出 dist：$stagingFull"
}
if (Test-Path -LiteralPath $stagingRoot) {
    throw "临时发布目录已存在：$stagingRoot"
}

function Write-Utf8NoBom {
    param(
        [Parameter(Mandatory = $true)][string]$Path,
        [Parameter(Mandatory = $true)][string]$Text
    )
    $parent = Split-Path -Parent $Path
    if ($parent) {
        New-Item -ItemType Directory -Path $parent -Force | Out-Null
    }
    [System.IO.File]::WriteAllText($Path, $Text, (New-Object System.Text.UTF8Encoding($false)))
}

function Write-AppConfig {
    param(
        [Parameter(Mandatory = $true)][string]$Path,
        [Parameter(Mandatory = $true)][bool]$EnablePlugin
    )
    $config = [ordered]@{
        configVersion = 2
        enabled = [ordered]@{}
        live = [ordered]@{
            enabled = $false
            room = ""
        }
    }
    if ($EnablePlugin) {
        $config.enabled[$pluginName] = $true
    }
    $configJson = (($config | ConvertTo-Json -Depth 4) + "`n")
    Write-Utf8NoBom -Path $Path -Text $configJson
}

function Copy-DirectoryContents {
    param(
        [Parameter(Mandatory = $true)][string]$Source,
        [Parameter(Mandatory = $true)][string]$Destination
    )
    New-Item -ItemType Directory -Path $Destination -Force | Out-Null
    Get-ChildItem -LiteralPath $Source -Force | Copy-Item -Destination $Destination -Recurse -Force
}

function Copy-ReleaseDocs {
    param(
        [Parameter(Mandatory = $true)][string]$Destination
    )
    Copy-Item -LiteralPath $readmePath -Destination $Destination
    Copy-Item -LiteralPath $licensePath -Destination $Destination
    Copy-Item -LiteralPath $fontLicensePath -Destination (Join-Path $Destination "OFL.txt")
    Copy-DirectoryContents -Source (Join-Path $root "contracts") -Destination (Join-Path $Destination "contracts")
    Copy-DirectoryContents -Source (Join-Path $root "docs") -Destination (Join-Path $Destination "docs")
    Copy-DirectoryContents -Source $readmeAssetsDir -Destination (Join-Path $Destination "assets\readme")
}

function Copy-PluginFiles {
    param(
        [Parameter(Mandatory = $true)][string]$Destination
    )
    New-Item -ItemType Directory -Path $Destination -Force | Out-Null
    Copy-Item -LiteralPath $pluginExe -Destination (Join-Path $Destination "$pluginName.exe")
    Copy-Item -LiteralPath $pluginManifestPath -Destination (Join-Path $Destination "plugin.json")
    Copy-Item -LiteralPath (Join-Path $pluginSourceDir "rules.schema.json") -Destination $Destination
    Copy-Item -LiteralPath (Join-Path $pluginSourceDir "README.md") -Destination $Destination
    Copy-Item -LiteralPath $licensePath -Destination $Destination
}

function New-ReleaseZip {
    param(
        [Parameter(Mandatory = $true)][string]$SourceParent,
        [Parameter(Mandatory = $true)][string]$Destination
    )
    Add-Type -AssemblyName System.IO.Compression
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $sourceRoot = [System.IO.Path]::GetFullPath($SourceParent).TrimEnd("\", "/")
    $archive = [System.IO.Compression.ZipFile]::Open(
        $Destination,
        [System.IO.Compression.ZipArchiveMode]::Create
    )
    try {
        foreach ($file in Get-ChildItem -LiteralPath $sourceRoot -Recurse -File | Sort-Object FullName) {
            $relative = $file.FullName.Substring($sourceRoot.Length + 1).Replace("\", "/")
            $entry = $archive.CreateEntry(
                $relative,
                [System.IO.Compression.CompressionLevel]::Optimal
            )
            $entry.LastWriteTime = $file.LastWriteTime
            $input = $file.OpenRead()
            $output = $entry.Open()
            try {
                $input.CopyTo($output)
            }
            finally {
                $output.Dispose()
                $input.Dispose()
            }
        }
    }
    finally {
        $archive.Dispose()
    }
}

function Assert-ReleaseZip {
    param(
        [Parameter(Mandatory = $true)][string]$Path,
        [Parameter(Mandatory = $true)][string[]]$RequiredEntries,
        [Parameter(Mandatory = $true)][string[]]$ForbiddenEntries
    )
    Add-Type -AssemblyName System.IO.Compression
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $zip = [System.IO.Compression.ZipFile]::OpenRead($Path)
    try {
        $entries = @($zip.Entries | ForEach-Object { $_.FullName.Replace("\", "/") })
        foreach ($required in $RequiredEntries) {
            if ($entries -notcontains $required) {
                throw "ZIP 缺少条目 $required：$Path"
            }
        }
        foreach ($forbidden in $ForbiddenEntries) {
            if ($entries -contains $forbidden) {
                throw "ZIP 包含禁止条目 $forbidden：$Path"
            }
        }
        foreach ($entry in $entries) {
            if ($entry -match '(^|/)(session\.dat|rules\.json(?:\.bak)?|plugin-data/|logs/)') {
                throw "ZIP 包含运行数据或登录信息：$entry"
            }
        }
    }
    finally {
        $zip.Dispose()
    }
}

try {
    $baseStageRoot = Join-Path $stagingRoot "base"
    $pluginStageRoot = Join-Path $stagingRoot "plugin"
    $bundleStageRoot = Join-Path $stagingRoot "bundle"
    $baseAppDir = Join-Path $baseStageRoot $appFolderName
    $pluginDir = Join-Path $pluginStageRoot $pluginName
    $bundleAppDir = Join-Path $bundleStageRoot $appFolderName

    New-Item -ItemType Directory -Path $baseAppDir -Force | Out-Null
    Copy-Item -LiteralPath $guiExe -Destination (Join-Path $baseAppDir "$appFolderName.exe")
    Copy-ReleaseDocs -Destination $baseAppDir
    Write-AppConfig -Path (Join-Path $baseAppDir "config.json") -EnablePlugin $false
    New-Item -ItemType Directory -Path (Join-Path $baseAppDir "plugins") -Force | Out-Null
    Write-Utf8NoBom -Path (Join-Path $baseAppDir "plugins\README.txt") -Text @"
插件安装目录

首次安装：在底座“插件”页使用“导入 ZIP”选择 $pluginZipName。
已有安装更新：选中已安装插件后使用“更新 ZIP”，包必须同名且目标版本更高。
底座只会扫描当前目录下的插件文件夹。
"@

    Copy-PluginFiles -Destination $pluginDir

    New-Item -ItemType Directory -Path $bundleAppDir -Force | Out-Null
    Copy-Item -LiteralPath $guiExe -Destination (Join-Path $bundleAppDir "$appFolderName.exe")
    Copy-ReleaseDocs -Destination $bundleAppDir
    Write-AppConfig -Path (Join-Path $bundleAppDir "config.json") -EnablePlugin $true
    Copy-PluginFiles -Destination (Join-Path $bundleAppDir "plugins\$pluginName")

    New-ReleaseZip -SourceParent $baseStageRoot -Destination $baseZipPath
    New-ReleaseZip -SourceParent $pluginStageRoot -Destination $pluginZipPath
    New-ReleaseZip -SourceParent $bundleStageRoot -Destination $bundleZipPath

    $appRoot = "$appFolderName/"
    $pluginRoot = "$pluginName/"
    $bundledPluginRoot = "${appRoot}plugins/$pluginName/"
    Assert-ReleaseZip `
        -Path $baseZipPath `
        -RequiredEntries @("${appRoot}$appFolderName.exe", "${appRoot}config.json", "${appRoot}README.md", "${appRoot}LICENSE", "${appRoot}OFL.txt", "${appRoot}docs/SRELM-CHAIN-PRANK.md") `
        -ForbiddenEntries @("${bundledPluginRoot}plugin.json", "${appRoot}session.dat")
    Assert-ReleaseZip `
        -Path $pluginZipPath `
        -RequiredEntries @("${pluginRoot}plugin.json", "${pluginRoot}$pluginName.exe", "${pluginRoot}README.md", "${pluginRoot}LICENSE") `
        -ForbiddenEntries @("${pluginRoot}session.dat", "${pluginRoot}rules.json")
    Assert-ReleaseZip `
        -Path $bundleZipPath `
        -RequiredEntries @("${appRoot}$appFolderName.exe", "${appRoot}OFL.txt", "${appRoot}docs/SRELM-CHAIN-PRANK.md", "${bundledPluginRoot}plugin.json", "${bundledPluginRoot}$pluginName.exe") `
        -ForbiddenEntries @("${appRoot}session.dat", "${appRoot}rules.json")

    $checksumLines = foreach ($file in @($baseZipPath, $pluginZipPath, $bundleZipPath)) {
        $hash = (Get-FileHash -LiteralPath $file -Algorithm SHA256).Hash.ToLowerInvariant()
        "$hash  $(Split-Path -Leaf $file)"
    }
    Write-Utf8NoBom -Path $checksumPath -Text (($checksumLines -join "`n") + "`n")
}
finally {
    if (Test-Path -LiteralPath $stagingRoot) {
        $cleanupFull = [System.IO.Path]::GetFullPath($stagingRoot)
        if ($cleanupFull.StartsWith($distRoot + [System.IO.Path]::DirectorySeparatorChar, [System.StringComparison]::OrdinalIgnoreCase) -and
            (Split-Path -Leaf $cleanupFull) -like ".package-staging-*") {
            Remove-Item -LiteralPath $stagingRoot -Recurse -Force
        }
    }
}

Write-Output "BASE_ZIP=$baseZipPath"
Write-Output "PLUGIN_ZIP=$pluginZipPath"
Write-Output "BUNDLE_ZIP=$bundleZipPath"
Write-Output "CHECKSUMS=$checksumPath"
Get-Content -LiteralPath $checksumPath -Encoding UTF8
