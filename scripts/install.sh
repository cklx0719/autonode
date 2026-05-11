#!/usr/bin/env bash
set -euo pipefail

# AutoNode 控制端安装脚本（Linux）

APP_DIR="/opt/autonode-backend"
BIN_NAME="autonode-backend"
SERVICE_NAME="autonode-backend"

echo "[1/6] 检查依赖"
if ! command -v go >/dev/null 2>&1; then
  echo "未找到 go，请先安装 Go 1.22+"
  exit 1
fi

echo "[2/6] 准备目录"
mkdir -p "${APP_DIR}"

echo "[3/6] 拷贝源码"
SRC_DIR="$(cd "$(dirname "$0")/.." && pwd)"
rsync -a --delete "${SRC_DIR}/backend/" "${APP_DIR}/" >/dev/null 2>&1 || cp -r "${SRC_DIR}/backend/." "${APP_DIR}/"

echo "[4/6] 编译后端"
cd "${APP_DIR}"
go mod tidy
go build -o "${BIN_NAME}" .

echo "[5/6] 配置 systemd"
cat >/etc/systemd/system/${SERVICE_NAME}.service <<EOF
[Unit]
Description=AutoNode Backend
After=network.target

[Service]
Type=simple
WorkingDirectory=${APP_DIR}
ExecStart=${APP_DIR}/${BIN_NAME}
Environment=ADMIN_API_KEY=
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl enable --now ${SERVICE_NAME}

echo "[6/6] 完成"
echo "控制端已启动：http://<你的IP>:8080"
