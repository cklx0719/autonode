param(
  [switch]$BackendOnly,
  [switch]$FrontendOnly
)

$ErrorActionPreference = "Stop"

$root = Split-Path -Parent $PSScriptRoot
$backend = Join-Path $root "backend"
$frontend = Join-Path $root "frontend"

Write-Host "[1/4] 检查 Go 环境"
if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
  throw "未找到 go，请先安装 Go。"
}

$goSource = (Get-Command go).Source
if ($goSource -like "C:\Program Files\Go\bin\go.exe") {
  $env:GOROOT = "C:\Program Files\Go"
}

Write-Host "[2/4] 检查 Yarn 与镜像"
if (-not (Get-Command yarn -ErrorAction SilentlyContinue)) {
  throw "未找到 yarn，请先安装 Yarn。"
}

Push-Location $root
yarn config set registry https://registry.npmmirror.com | Out-Null
Pop-Location

if (-not $FrontendOnly) {
  Write-Host "[3/4] 启动后台 :8080"
  Start-Process powershell -ArgumentList @(
    "-NoExit",
    "-Command",
    "cd '$backend'; `$env:GOROOT='C:\Program Files\Go'; go run ."
  ) | Out-Null
}

if (-not $BackendOnly) {
  Write-Host "[4/4] 启动前端 :5173"
  Start-Process powershell -ArgumentList @(
    "-NoExit",
    "-Command",
    "cd '$frontend'; yarn dev --host 0.0.0.0 --port 5173"
  ) | Out-Null
}

Write-Host "已启动。前端: http://localhost:5173  后端: http://localhost:8080"
