#!/usr/bin/env bash
set -euo pipefail

# AutoNode 控制端安装脚本（Linux）

APP_DIR="/opt/autonode-backend"
BIN_NAME="autonode-backend"
SERVICE_NAME="autonode-backend"
ENV_FILE="/etc/autonode/backend.env"

require_root() {
  if [[ "${EUID:-$(id -u)}" -ne 0 ]]; then
    echo "请使用 root 运行安装脚本"
    exit 1
  fi
}

require_linux() {
  if [[ "$(uname -s)" != "Linux" ]]; then
    echo "当前脚本仅支持 Linux"
    exit 1
  fi
}

ensure_systemd() {
  if ! command -v systemctl >/dev/null 2>&1; then
    echo "未检测到 systemd，无法托管后台服务"
    exit 1
  fi
}

echo "[1/6] 检查依赖"
require_linux
require_root
ensure_systemd
if ! command -v go >/dev/null 2>&1; then
  echo "未找到 go，请先安装 Go 1.22+"
  exit 1
fi
if ! command -v curl >/dev/null 2>&1; then
  echo "未找到 curl，请先安装 curl"
  exit 1
fi

echo "[2/6] 准备目录"
mkdir -p "${APP_DIR}"
mkdir -p "$(dirname "${ENV_FILE}")"

echo "[3/6] 拷贝源码"
SRC_DIR="$(cd "$(dirname "$0")/.." && pwd)"
if command -v rsync >/dev/null 2>&1; then
  rsync -a --delete "${SRC_DIR}/backend/" "${APP_DIR}/"
else
  cp -r "${SRC_DIR}/backend/." "${APP_DIR}/"
fi

echo "[4/6] 编译后端"
cd "${APP_DIR}"
go build -o "${BIN_NAME}" .
cat > "${ENV_FILE}" <<EOF
ADMIN_API_KEY=${ADMIN_API_KEY:-}
MOCK_CLOUDFLARE=${MOCK_CLOUDFLARE:-1}
MOCK_BT=${MOCK_BT:-1}
CONTROL_PUBLIC_URL=${CONTROL_PUBLIC_URL:-}
INSTALL_NODE_SCRIPT_URL=${INSTALL_NODE_SCRIPT_URL:-}
EOF

echo "[5/6] 配置 systemd"
cat >/etc/systemd/system/${SERVICE_NAME}.service <<EOF
[Unit]
Description=AutoNode Backend
After=network.target

[Service]
Type=simple
WorkingDirectory=${APP_DIR}
ExecStart=${APP_DIR}/${BIN_NAME}
EnvironmentFile=${ENV_FILE}
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl enable --now ${SERVICE_NAME}

echo "[6/6] 完成"
echo "控制端已启动：http://<你的IP>:8080"
if curl -sS --max-time 5 "http://127.0.0.1:8080/api/v1/health" >/dev/null; then
  echo "健康检查通过：/api/v1/health"
else
  echo "警告：健康检查未通过，请执行 systemctl status ${SERVICE_NAME} 查看日志"
fi
