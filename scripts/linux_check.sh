#!/usr/bin/env bash
set -euo pipefail

# Linux 发布前最小检查脚本
# 用法:
#   bash scripts/linux_check.sh
# 可选:
#   BACKEND_URL=http://127.0.0.1:8080 bash scripts/linux_check.sh

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
BACKEND_URL="${BACKEND_URL:-http://127.0.0.1:8080}"

echo "[1/4] 后端测试与构建"
cd "${ROOT_DIR}/backend"
go test ./...
go build ./...

echo "[2/4] 前端构建"
cd "${ROOT_DIR}/frontend"
yarn build

echo "[3/4] 在线接口检查: ${BACKEND_URL}"
curl -fsS "${BACKEND_URL}/api/v1/health" >/dev/null
curl -fsS "${BACKEND_URL}/api/v1/subscriptions/json" >/dev/null

echo "[4/4] 完成"
echo "Linux 检查通过。"
