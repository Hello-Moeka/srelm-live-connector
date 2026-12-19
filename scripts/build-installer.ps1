param(
    [string]$Version = "1.4.2",
    [string]$LeafPluginDir = "",
    [string]$BombPluginDir = "",
    [string]$ISCCPath = ""
)

$ErrorActionPreference = "Stop"

$root = Split-Path -Parent $PSScriptRoot
if ([string]::IsNullOrWhiteSpace($LeafPluginDir)) {
    $LeafPluginDir = Join-Path $root "plugins\srelm-leaf\dist\捡叶子模拟器"
}
if ([string]::IsNullOrWhiteSpace($BombPluginDir)) {
    $BombPluginDir = Join-Path $root "plugins\srelm-bomb\dist\数字炸弹"
}
$distDir = Join-Path $root "dist"
$appFolderName = "SrelmB站玩法连接器"
$pluginName = "Srelm锁链整蛊"
$leafPluginName = "捡叶子模拟器"
$bombPluginName = "数字炸弹"

$guiExe = Join-Path $root "cmd\gui-wails\build\bin\$appFolderName.exe"
$pluginSourceDir = Join-Path $root "plugins\srelm-chain"
$pluginExe = Join-Path $pluginSourceDir "$pluginName.exe"
$pluginManifestPath = Join-Path $pluginSourceDir "plugin.json"
$leafManifestPath = Join-Path $LeafPluginDir "plugin.json"
$leafExe = Join-Path $LeafPluginDir "$leafPluginName.exe"
$bombManifestPath = Join-Path $BombPluginDir "plugin.json"
$bombExe = Join-Path $BombPluginDir "$bombPluginName.exe"

$licensePath = Join-Path $root "LICENSE"
$readmePath = Join-Path $root "README.md"
$readmeAssetsDir = Join-Path $root "assets\readme"
$fontLicensePath = Join-Path $root "OFL.txt"
$embeddedFontLicensePath = Join-Path $root "cmd\gui-wails\frontend\src\assets\fonts\OFL.txt"
$iconPath = Join-Path $root "cmd\gui-wails\build\windows\icon.ico"
$issPath = Join-Path $PSScriptRoot "installer\srelm-setup.iss"
$islPath = Join-Path $PSScriptRoot "installer\ChineseSimplified.isl"

function Resolve-ISCC {
    param([string]$ExplicitPath)
    if (-not [string]::IsNullOrWhiteSpace($ExplicitPath)) {
        if (-not (Test-Path -LiteralPath $ExplicitPath -PathType Leaf)) {
            throw "指定的 ISCC.exe 不存在：$ExplicitPath"
        }
        return [System.IO.Path]::GetFullPath($ExplicitPath)
    }
    $candidates = @(
        "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe",
        "${env:ProgramFiles}\Inno Setup 6\ISCC.exe",
        "${env:LOCALAPPDATA}\Programs\Inno Setup 6\ISCC.exe"
    )
    foreach ($candidate in $candidates) {
        if ($candidate -and (Test-Path -LiteralPath $candidate -PathType Leaf)) {
            return $candidate
        }
    }
    $cmd = Get-Command iscc -ErrorAction SilentlyContinue
    if ($cmd) {
        return $cmd.Source
    }
    throw "未找到 Inno Setup 6 编译器 (ISCC.exe)，请先安装 Inno Setup 6"
}

function Read-CheckedManifest {
    param(
        [Parameter(Mandatory = $true)][string]$ManifestPath,
        [Parameter(Mandatory = $true)][string]$ExpectedName
    )
    if (-not (Test-Path -LiteralPath $ManifestPath -PathType Leaf)) {
        throw "缺少插件清单：$ManifestPath"
    }
    $m = Get-Content -LiteralPath $ManifestPath -Raw -Encoding UTF8 | ConvertFrom-Json
    if ($m.name -ne $ExpectedName) {
        throw "插件清单 name $($m.name) 与预期 $ExpectedName 不一致"
    }
    foreach ($removedField in @("sourceDir")) {
        if ($m.PSObject.Properties.Name -contains $removedField) {
            throw "插件清单仍包含已移除字段：$removedField ($ManifestPath)"
        }
    }
    return $m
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
        [Parameter(Mandatory = $true)][string]$Path
    )
    $config = [ordered]@{
        configVersion = 2
        enabled = [ordered]@{
            $pluginName = $true
            $leafPluginName = $true
            $bombPluginName = $true
        }
        live = [ordered]@{
            enabled = $false
            room = ""
        }
    }
    $configJson = (($config | ConvertTo-Json -Depth 4) + "`n")
    Write-Utf8NoBom -Path $Path -Text $configJson
}

function Copy-DirectoryContents {
    param(
        [Parameter(Mandatory = $true)][string]$Source,
        [Parameter(Mandatory = $true)][string]$Destination,
        [switch]$ExcludeBuildArtifacts
    )
    New-Item -ItemType Directory -Path $Destination -Force | Out-Null
    foreach ($item in Get-ChildItem -LiteralPath $Source -Force) {
        if ($ExcludeBuildArtifacts) {
            if ($item.PSIsContainer -and ($item.Name -eq "node_modules" -or $item.Name -eq "dist")) {
                continue
            }
            if (-not $item.PSIsContainer -and ($item.Extension -eq ".exe" -or $item.Extension -eq ".test" -or $item.Extension -eq ".syso")) {
                continue
            }
        }
        $target = Join-Path $Destination $item.Name
        if ($item.PSIsContainer) {
            Copy-DirectoryContents -Source $item.FullName -Destination $target -ExcludeBuildArtifacts:$ExcludeBuildArtifacts
        } else {
            Copy-Item -LiteralPath $item.FullName -Destination $target -Force
        }
    }
}

function Copy-PluginFiles {
    param(
        [Parameter(Mandatory = $true)][string]$Destination
    )
    New-Item -ItemType Directory -Path $Destination -Force | Out-Null
    Copy-Item -LiteralPath $pluginExe -Destination (Join-Path $Destination "$pluginName.exe")
    Copy-Item -LiteralPath $pluginManifestPath -Destination (Join-Path $Destination "plugin.json")
    Copy-Item -LiteralPath (Join-Path $pluginSourceDir "onboarding.json") -Destination (Join-Path $Destination "onboarding.json")
    Copy-Item -LiteralPath (Join-Path $pluginSourceDir "rules.schema.json") -Destination $Destination
    Copy-Item -LiteralPath (Join-Path $pluginSourceDir "README.md") -Destination $Destination
    Copy-Item -LiteralPath $licensePath -Destination $Destination
}

function Copy-GenericPluginFiles {
    param(
        [Parameter(Mandatory = $true)][string]$SourceDir,
        [Parameter(Mandatory = $true)][string]$Destination
    )
    New-Item -ItemType Directory -Path $Destination -Force | Out-Null
    foreach ($item in Get-ChildItem -LiteralPath $SourceDir -Force) {
        if ($item.Name -match '^(\.git|node_modules|plugin-data|logs|session\.dat|config\.json|state\.json|event-rules\.draft\.json|rules\.json(?:\.bak)?|.*\.corrupt-.*)$') {
            continue
        }
        Copy-Item -LiteralPath $item.FullName -Destination $Destination -Recurse -Force
    }
}

$iscc = Resolve-ISCC -ExplicitPath $ISCCPath

$pluginManifest = Read-CheckedManifest -ManifestPath $pluginManifestPath -ExpectedName $pluginName
$pluginVersion = [string]$pluginManifest.version
$leafManifest = Read-CheckedManifest -ManifestPath $leafManifestPath -ExpectedName $leafPluginName
$leafVersion = [string]$leafManifest.version
$bombManifest = Read-CheckedManifest -ManifestPath $bombManifestPath -ExpectedName $bombPluginName
$bombVersion = [string]$bombManifest.version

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
$matchedBaseVersion = $null
if ($processSource -match 'var\s+BaseVersion\s*=\s*"([^"]+)"' -or $processSource -match '"base"\s*:\s*"([^"]+)"') {
    $matchedBaseVersion = $Matches[1]
}
if ($matchedBaseVersion -ne $Version) {
    $found = if ($matchedBaseVersion) { $matchedBaseVersion } else { "未找到" }
    throw "插件握手版本 $found 与打包版本 $Version 不一致"
}

foreach ($required in @($guiExe, $pluginExe, $leafExe, $bombExe, $licensePath, $readmePath, $fontLicensePath, $embeddedFontLicensePath, $iconPath, $issPath, $islPath)) {
    if (-not (Test-Path -LiteralPath $required -PathType Leaf)) {
        throw "缺少安装程序构建所需文件：$required"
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
$leafVersionInfo = (Get-Item -LiteralPath $leafExe).VersionInfo
if ([string]::IsNullOrWhiteSpace($leafVersionInfo.FileVersion) -or
    $leafVersionInfo.FileVersion -notlike "$leafVersion*") {
    throw "插件 $leafPluginName 版本 $($leafVersionInfo.FileVersion) 与清单版本 $leafVersion 不一致"
}
$bombVersionInfo = (Get-Item -LiteralPath $bombExe).VersionInfo
if ([string]::IsNullOrWhiteSpace($bombVersionInfo.FileVersion) -or
    $bombVersionInfo.FileVersion -notlike "$bombVersion*") {
    throw "插件 $bombPluginName 版本 $($bombVersionInfo.FileVersion) 与清单版本 $bombVersion 不一致"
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

New-Item -ItemType Directory -Path $distDir -Force | Out-Null
$distRoot = [System.IO.Path]::GetFullPath($distDir).TrimEnd("\", "/")
$installerExeName = "$appFolderName-Setup-v$Version.exe"
$installerExePath = Join-Path $distDir $installerExeName
$installerFull = [System.IO.Path]::GetFullPath($installerExePath)
if (-not $installerFull.StartsWith($distRoot + [System.IO.Path]::DirectorySeparatorChar, [System.StringComparison]::OrdinalIgnoreCase)) {
    throw "安装程序输出目标越出 dist 目录：$installerFull"
}
if (Test-Path -LiteralPath $installerExePath) {
    Remove-Item -LiteralPath $installerExePath -Force
}

$stagingDir = Join-Path $distDir ".installer-staging-$Version-$PID"
$stagingFull = [System.IO.Path]::GetFullPath($stagingDir)
if (-not $stagingFull.StartsWith($distRoot + [System.IO.Path]::DirectorySeparatorChar, [System.StringComparison]::OrdinalIgnoreCase)) {
    throw "临时暂存目录越出 dist：$stagingFull"
}
if (Test-Path -LiteralPath $stagingDir) {
    throw "临时暂存目录已存在：$stagingDir"
}

try {
    New-Item -ItemType Directory -Path $stagingDir -Force | Out-Null
    Copy-Item -LiteralPath $guiExe -Destination (Join-Path $stagingDir "$appFolderName.exe")
    Copy-Item -LiteralPath $readmePath -Destination $stagingDir
    Copy-Item -LiteralPath $licensePath -Destination $stagingDir
    Copy-Item -LiteralPath $fontLicensePath -Destination (Join-Path $stagingDir "OFL.txt")
    Copy-DirectoryContents -Source (Join-Path $root "contracts") -Destination (Join-Path $stagingDir "contracts")
    Copy-DirectoryContents -Source (Join-Path $root "docs") -Destination (Join-Path $stagingDir "docs") -ExcludeBuildArtifacts
    Copy-DirectoryContents -Source $readmeAssetsDir -Destination (Join-Path $stagingDir "assets\readme")
    Write-AppConfig -Path (Join-Path $stagingDir "config.json")

    New-Item -ItemType Directory -Path (Join-Path $stagingDir "plugins") -Force | Out-Null
    Write-Utf8NoBom -Path (Join-Path $stagingDir "plugins\README.txt") -Text @"
插件安装目录

首次安装：在底座“插件”页使用“导入 ZIP”选择插件 ZIP，或通过安装程序默认携带的插件直接使用。
已有安装更新：选中已安装插件后使用“更新 ZIP”，或直接运行新版 Setup 安装包进行覆盖升级。
底座只会扫描当前目录下的插件文件夹。
"@

    Copy-PluginFiles -Destination (Join-Path $stagingDir "plugins\$pluginName")
    Copy-GenericPluginFiles -SourceDir $LeafPluginDir -Destination (Join-Path $stagingDir "plugins\$leafPluginName")
    Copy-GenericPluginFiles -SourceDir $BombPluginDir -Destination (Join-Path $stagingDir "plugins\$bombPluginName")

    $isccArgs = @(
        "/DAppVersion=$Version",
        "/DChainPluginVersion=$pluginVersion",
        "/DLeafPluginVersion=$leafVersion",
        "/DBombPluginVersion=$bombVersion",
        "/DStageDir=$stagingFull",
        "/DOutputDir=$distRoot",
        "/DIconFile=$iconPath",
        "/DLicenseFile=$licensePath",
        "/DChineseIslFile=$islPath",
        $issPath
    )
    & $iscc @isccArgs
    if ($LASTEXITCODE -ne 0) {
        throw "ISCC 编译安装程序失败，退出码：$LASTEXITCODE"
    }
    if (-not (Test-Path -LiteralPath $installerExePath -PathType Leaf)) {
        throw "未生成安装程序：$installerExePath"
    }
}
finally {
    if (Test-Path -LiteralPath $stagingDir) {
        $cleanupFull = [System.IO.Path]::GetFullPath($stagingDir)
        if ($cleanupFull.StartsWith($distRoot + [System.IO.Path]::DirectorySeparatorChar, [System.StringComparison]::OrdinalIgnoreCase) -and
            (Split-Path -Leaf $cleanupFull) -like ".installer-staging-*") {
            Remove-Item -LiteralPath $stagingDir -Recurse -Force
        }
    }
}

Write-Output "INSTALLER_EXE=$installerExePath"
