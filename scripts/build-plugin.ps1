param()

$ErrorActionPreference = "Stop"

$root = Split-Path -Parent $PSScriptRoot
& (Join-Path $root "plugins\srelm-chain\scripts\build.ps1")
exit $LASTEXITCODE
