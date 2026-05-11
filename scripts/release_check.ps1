param(
  [string]$BackendUrl = "http://localhost:8080",
  [string]$FrontendDir = "f:\code\autonode\frontend",
  [string]$BackendDir = "f:\code\autonode\backend"
)

$ErrorActionPreference = "Stop"

Write-Host "[1/5] 后端测试"
Push-Location $BackendDir
$env:GOROOT = "C:\Program Files\Go"
go test ./...
go build ./...
Pop-Location

Write-Host "[2/5] 前端构建"
Push-Location $FrontendDir
yarn build
Pop-Location

Write-Host "[3/5] 健康检查"
$health = Invoke-RestMethod -Uri "$BackendUrl/api/v1/health"
if ($health.code -ne 0) {
  throw "健康检查失败"
}

Write-Host "[4/5] 核心接口检查"
$nodes = Invoke-RestMethod -Uri "$BackendUrl/api/v1/nodes"
if ($nodes.code -ne 0) {
  throw "节点列表接口失败"
}
$subs = Invoke-RestMethod -Uri "$BackendUrl/api/v1/subscriptions/json"
if ($subs.code -ne 0) {
  throw "订阅接口失败"
}

Write-Host "[5/5] 完成"
Write-Host "Release Check 通过。"
