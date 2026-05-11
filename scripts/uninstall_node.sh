#!/usr/bin/env bash
set -euo pipefail

# AutoNode Agent 卸载脚本（Linux）

echo "[1/4] 停止 systemd 服务（若存在）"
if command -v systemctl >/dev/null 2>&1; then
  systemctl stop autonode-agent >/dev/null 2>&1 || true
  systemctl disable autonode-agent >/dev/null 2>&1 || true
  rm -f /etc/systemd/system/autonode-agent.service
  systemctl daemon-reload >/dev/null 2>&1 || true
fi

echo "[2/4] 结束 nohup 后台进程（若存在）"
if command -v pkill >/dev/null 2>&1; then
  pkill -f "/opt/autonode-agent/agent_loop.sh" >/dev/null 2>&1 || true
  pkill -f "python3 -m http.server" >/dev/null 2>&1 || true
fi

echo "[3/4] 清理目录"
rm -rf /opt/autonode-agent

echo "[4/4] 完成"
echo "AutoNode Agent 已卸载。"
