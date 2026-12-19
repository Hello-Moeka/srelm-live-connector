param(
    [string]$PluginDir = "plugins\srelm-chain"
)

$ErrorActionPreference = "Stop"

$root = Split-Path -Parent $PSScriptRoot
$resolvedDir = if ([System.IO.Path]::IsPathRooted($PluginDir)) { $PluginDir } else { Join-Path $root $PluginDir }
$buildScript = Join-Path $resolvedDir "scripts\build.ps1"
if (-not (Test-Path -LiteralPath $buildScript -PathType Leaf)) {
    throw "未找到插件构建脚本：$buildScript"
}
& $buildScript
exit $LASTEXITCODE
