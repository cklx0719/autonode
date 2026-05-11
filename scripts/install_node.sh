#!/usr/bin/env bash
set -euo pipefail

# AutoNode Agent 安装脚本（雏形）
# 用法：
#   bash install_node.sh <CONTROL_URL>
# 例如：
#   bash install_node.sh http://127.0.0.1:8080

CONTROL_URL="${1:-}"
if [[ -z "${CONTROL_URL}" ]]; then
  echo "用法: bash install_node.sh <CONTROL_URL>"
  exit 1
fi

if ! command -v curl >/dev/null 2>&1; then
  echo "缺少 curl，请先安装"
  exit 1
fi

if ! command -v python3 >/dev/null 2>&1; then
  echo "缺少 python3（用于解析 JSON），请先安装"
  exit 1
fi

HOSTNAME_VAL="$(hostname)"
IP_VAL="$(curl -s --max-time 5 https://api.ipify.org || true)"

if [[ -z "${IP_VAL}" ]]; then
  IP_VAL="127.0.0.1"
fi

echo "[1/5] 注册节点到控制端: ${CONTROL_URL}"
REGISTER_RESP="$(curl -sS -X POST "${CONTROL_URL}/api/v1/agent/register" \
  -H "Content-Type: application/json" \
  -d "{\"hostname\":\"${HOSTNAME_VAL}\",\"ip\":\"${IP_VAL}\"}")"

NODE_TOKEN="$(echo "${REGISTER_RESP}" | python3 -c 'import sys,json; print(json.load(sys.stdin)["data"]["node_token"])')"
POLL_INTERVAL="$(echo "${REGISTER_RESP}" | python3 -c 'import sys,json; print(json.load(sys.stdin)["data"]["poll_interval_sec"])')"

if [[ -z "${NODE_TOKEN}" ]]; then
  echo "注册失败，返回: ${REGISTER_RESP}"
  exit 1
fi

mkdir -p /opt/autonode-agent
cat > /opt/autonode-agent/agent.env <<EOF
CONTROL_URL=${CONTROL_URL}
NODE_TOKEN=${NODE_TOKEN}
POLL_INTERVAL=${POLL_INTERVAL}
EOF

echo "[2/5] 保存配置到 /opt/autonode-agent/agent.env"
echo "[3/5] 执行一次心跳上报"

curl -sS -X POST "${CONTROL_URL}/api/v1/agent/heartbeat" \
  -H "Content-Type: application/json" \
  -H "X-Node-Token: ${NODE_TOKEN}" \
  -d "{\"status\":\"online\",\"ip\":\"${IP_VAL}\"}" >/dev/null

cat > /opt/autonode-agent/agent_loop.sh <<'EOF'
#!/usr/bin/env bash
set -euo pipefail

source /opt/autonode-agent/agent.env

while true; do
  curl -sS -X POST "${CONTROL_URL}/api/v1/agent/heartbeat" \
    -H "Content-Type: application/json" \
    -H "X-Node-Token: ${NODE_TOKEN}" \
    -d '{"status":"online"}' >/dev/null || true

  # 拉取最新配置并上报最小执行闭环
  LATEST="$(curl -sS "${CONTROL_URL}/api/v1/agent/configs/latest" \
    -H "X-Node-Token: ${NODE_TOKEN}" || true)"
  echo "$(date '+%F %T') latest=${LATEST}" >> /opt/autonode-agent/agent.log

  TASK_ID="$(echo "${LATEST}" | python3 -c 'import sys,json; d=json.load(sys.stdin).get("data") or {}; print(d.get("task_id",""))' 2>/dev/null || true)"
  SIGNATURE="$(echo "${LATEST}" | python3 -c 'import sys,json; d=json.load(sys.stdin).get("data") or {}; c=d.get("config") or {}; print(c.get("signature",""))' 2>/dev/null || true)"

  if [[ -n "${TASK_ID}" && "${TASK_ID}" != "0" ]]; then
    RUNNING_RESP="$(curl -sS -X POST "${CONTROL_URL}/api/v1/agent/tasks/${TASK_ID}/report" \
      -H "Content-Type: application/json" \
      -H "X-Node-Token: ${NODE_TOKEN}" \
      -d '{"result":"running","message":"agent loop running"}' || true)"
    echo "$(date '+%F %T') report-running task=${TASK_ID} resp=${RUNNING_RESP}" >> /opt/autonode-agent/agent.log

    if [[ -n "${SIGNATURE}" ]]; then
      SUCCESS_RESP="$(curl -sS -X POST "${CONTROL_URL}/api/v1/agent/tasks/${TASK_ID}/report" \
        -H "Content-Type: application/json" \
        -H "X-Node-Token: ${NODE_TOKEN}" \
        -d "{\"result\":\"success\",\"message\":\"agent mock apply success\",\"signature\":\"${SIGNATURE}\"}" || true)"
      echo "$(date '+%F %T') report-success task=${TASK_ID} resp=${SUCCESS_RESP}" >> /opt/autonode-agent/agent.log
    else
      echo "$(date '+%F %T') skip-success task=${TASK_ID} reason=no-signature" >> /opt/autonode-agent/agent.log
    fi
  fi

  sleep "${POLL_INTERVAL}"
done
EOF

chmod +x /opt/autonode-agent/agent_loop.sh
echo "[4/5] 配置服务托管（优先 systemd）"

if command -v systemctl >/dev/null 2>&1; then
  cat > /etc/systemd/system/autonode-agent.service <<'EOF'
[Unit]
Description=AutoNode Agent
After=network.target

[Service]
Type=simple
ExecStart=/opt/autonode-agent/agent_loop.sh
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
EOF

  systemctl daemon-reload
  systemctl enable autonode-agent >/dev/null 2>&1 || true
  systemctl restart autonode-agent
  echo "已通过 systemd 启动: autonode-agent.service"
else
  echo "未检测到 systemd，回退为 nohup 后台运行"
  nohup /opt/autonode-agent/agent_loop.sh >/opt/autonode-agent/nohup.log 2>&1 &
fi

echo "[5/5] 安装完成"

echo "安装完成。"
echo "日志路径: /opt/autonode-agent/agent.log"
echo "环境文件: /opt/autonode-agent/agent.env"
