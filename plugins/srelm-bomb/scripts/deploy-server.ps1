param(
    [Parameter(Mandatory = $true)][string]$Server,
    [string]$RemoteDir = "/opt/srelm-bomb-server",
    [int]$Port = 18090,
    [string]$RoomSecret = ""
)

$ErrorActionPreference = "Stop"

$PluginDir = Split-Path -Parent $PSScriptRoot
$Binary = Join-Path $PluginDir "dist\srelm-bomb-server-linux-amd64"
$ServiceFile = Join-Path $PluginDir "deploy\srelm-bomb-server.service"

if (-not (Test-Path -LiteralPath $Binary -PathType Leaf)) {
    throw "未找到 $Binary，请先运行 .\scripts\build-server.ps1"
}
if (-not (Test-Path -LiteralPath $ServiceFile -PathType Leaf)) {
    throw "未找到 systemd 服务文件：$ServiceFile"
}

Write-Host "==> 1. 上传 srelm-bomb-server 二进制与 systemd 单元至 $Server..."
ssh $Server "mkdir -p '$RemoteDir'"
if ($LASTEXITCODE -ne 0) { throw "SSH 创建目录失败" }

scp $Binary "${Server}:${RemoteDir}/srelm-bomb-server.new"
if ($LASTEXITCODE -ne 0) { throw "SCP 上传二进制失败" }

scp $ServiceFile "${Server}:/etc/systemd/system/srelm-bomb-server.service"
if ($LASTEXITCODE -ne 0) { throw "SCP 上传 systemd 单元失败" }

$envSetup = ""
if (-not [string]::IsNullOrWhiteSpace($RoomSecret)) {
    $escaped = $RoomSecret.Replace("'", "'\''")
    $envSetup = "printf 'SRELM_BOMB_SERVER_SECRET=%s\n' '$escaped' > '$RemoteDir/server.env' && chmod 600 '$RemoteDir/server.env'"
} else {
    $envSetup = "touch '$RemoteDir/server.env' && chmod 600 '$RemoteDir/server.env'"
}

$remoteCmd = @"
set -e
chmod +x '$RemoteDir/srelm-bomb-server.new'
mv -f '$RemoteDir/srelm-bomb-server.new' '$RemoteDir/srelm-bomb-server'
sed -i 's/--addr :[0-9]*/--addr :$Port/g' /etc/systemd/system/srelm-bomb-server.service
$envSetup
systemctl daemon-reload
systemctl enable srelm-bomb-server
systemctl restart srelm-bomb-server
sleep 1
systemctl --no-pager --full status srelm-bomb-server | head -n 20
curl -fsS http://127.0.0.1:$Port/healthz
echo ""
"@

Write-Host "==> 2. 原子切换并启动 srelm-bomb-server (port=$Port)..."
ssh $Server $remoteCmd
if ($LASTEXITCODE -ne 0) { throw "远端启动 srelm-bomb-server 失败" }

Write-Host "==> 部署完成！请在阿里云安全组与本机防火墙放行 TCP $Port。" -ForegroundColor Green
