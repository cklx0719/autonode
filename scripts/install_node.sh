#!/usr/bin/env bash
set -euo pipefail

# AutoNode Agent 安装脚本
# 用法：
#   bash install_node.sh <CONTROL_URL>
# 例如：
#   bash install_node.sh http://127.0.0.1:8080

CONTROL_URL="${1:-}"
if [[ -z "${CONTROL_URL}" ]]; then
  echo "用法: bash install_node.sh <CONTROL_URL>"
  exit 1
fi
if [[ "${CONTROL_URL}" != http://* && "${CONTROL_URL}" != https://* ]]; then
  echo "CONTROL_URL 必须以 http:// 或 https:// 开头"
  exit 1
fi
if [[ "$(uname -s)" != "Linux" ]]; then
  echo "当前脚本仅支持 Linux"
  exit 1
fi
if [[ "${EUID:-$(id -u)}" -ne 0 ]]; then
  echo "请使用 root 运行安装脚本"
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
if ! command -v nginx >/dev/null 2>&1; then
  echo "缺少 nginx，请先安装并确保 nginx 命令可用"
  exit 1
fi

HOSTNAME_VAL="$(hostname)"
IP_VAL="$(curl -s --max-time 5 https://api.ipify.org || true)"

if [[ -z "${IP_VAL}" ]]; then
  IP_VAL="127.0.0.1"
fi

ensure_nginx_include() {
  local include_line="include /etc/nginx/proxy_nodes/*.conf;"
  local main_conf=""
  local candidates=(
    "/etc/nginx/nginx.conf"
    "/www/server/nginx/conf/nginx.conf"
  )
  for c in "${candidates[@]}"; do
    if [[ -f "${c}" ]]; then
      main_conf="${c}"
      break
    fi
  done
  if [[ -z "${main_conf}" ]]; then
    echo "无法找到 nginx 主配置文件，请手动添加: ${include_line}"
    return 1
  fi
  if grep -Fq "${include_line}" "${main_conf}"; then
    mkdir -p /etc/nginx/proxy_nodes
    return 0
  fi
  local backup="${main_conf}.autonode.bak"
  cp -f "${main_conf}" "${backup}"
  python3 - "${main_conf}" "${include_line}" <<'PY'
import sys
path = sys.argv[1]
line = sys.argv[2]
text = open(path, "r", encoding="utf-8").read()
if line in text:
    sys.exit(0)
needle = "http {"
idx = text.find(needle)
if idx < 0:
    print("not found http block")
    sys.exit(2)
insert_pos = idx + len(needle)
new_text = text[:insert_pos] + "\n    " + line + text[insert_pos:]
open(path, "w", encoding="utf-8").write(new_text)
PY
  if nginx -t >/dev/null 2>&1; then
    mkdir -p /etc/nginx/proxy_nodes
    nginx -s reload >/dev/null 2>&1 || true
    return 0
  fi
  mv -f "${backup}" "${main_conf}"
  nginx -t >/dev/null 2>&1 || true
  echo "写入 nginx include 失败，已回滚，请手动处理"
  return 1
}

echo "[1/6] 注册节点到控制端: ${CONTROL_URL}"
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

echo "[2/6] 保存配置到 /opt/autonode-agent/agent.env"
echo "[3/6] 检查并引导 nginx include"
ensure_nginx_include
echo "[4/6] 执行一次心跳上报"

curl -sS -X POST "${CONTROL_URL}/api/v1/agent/heartbeat" \
  -H "Content-Type: application/json" \
  -H "X-Node-Token: ${NODE_TOKEN}" \
  -d "{\"status\":\"online\",\"ip\":\"${IP_VAL}\"}" >/dev/null

cat > /opt/autonode-agent/agent_loop.sh <<'EOF'
#!/usr/bin/env bash
set -euo pipefail

source /opt/autonode-agent/agent.env

report_task() {
  local task_id="$1"
  local result="$2"
  local message="$3"
  local signature="${4:-}"
  local payload
  if [[ -n "${signature}" ]]; then
    payload="{\"result\":\"${result}\",\"message\":\"${message}\",\"signature\":\"${signature}\"}"
  else
    payload="{\"result\":\"${result}\",\"message\":\"${message}\"}"
  fi
  curl -sS -X POST "${CONTROL_URL}/api/v1/agent/tasks/${task_id}/report" \
    -H "Content-Type: application/json" \
    -H "X-Node-Token: ${NODE_TOKEN}" \
    -d "${payload}" || true
}

apply_nginx_snippet() {
  local route_path="$1"
  local listen_port="$2"
  local conf_dir="/etc/nginx/proxy_nodes"
  local conf_file="${conf_dir}/autonode-node.conf"
  local backup_file="${conf_file}.bak"

  if ! command -v nginx >/dev/null 2>&1; then
    echo "nginx-not-found"
    return 2
  fi

  if [[ -z "${route_path}" ]]; then
    route_path="/autonode"
  fi
  if [[ "${route_path}" != /* ]]; then
    route_path="/${route_path}"
  fi
  if [[ -z "${listen_port}" ]]; then
    listen_port="20001"
  fi

  mkdir -p "${conf_dir}"
  if [[ -f "${conf_file}" ]]; then
    cp -f "${conf_file}" "${backup_file}"
  fi

  cat > "${conf_file}" <<CONF
location ${route_path} {
    proxy_pass http://127.0.0.1:${listen_port};
    proxy_http_version 1.1;
    proxy_set_header Upgrade \$http_upgrade;
    proxy_set_header Connection "upgrade";
    proxy_set_header Host \$host;
}

ensure_mock_proxy() {
  local listen_port="$1"
  local run_dir="/opt/autonode-agent/run"
  local pid_file="${run_dir}/mock_proxy.pid"
  local port_file="${run_dir}/mock_proxy.port"
  mkdir -p "${run_dir}"

  if [[ -f "${port_file}" ]]; then
    local old_port
    old_port="$(cat "${port_file}" 2>/dev/null || true)"
    if [[ -n "${old_port}" && "${old_port}" != "${listen_port}" && -f "${pid_file}" ]]; then
      local old_pid
      old_pid="$(cat "${pid_file}" 2>/dev/null || true)"
      if [[ -n "${old_pid}" ]] && kill -0 "${old_pid}" >/dev/null 2>&1; then
        kill "${old_pid}" >/dev/null 2>&1 || true
      fi
      rm -f "${pid_file}"
    fi
  fi

  if [[ -f "${pid_file}" ]]; then
    local pid
    pid="$(cat "${pid_file}" 2>/dev/null || true)"
    if [[ -n "${pid}" ]] && kill -0 "${pid}" >/dev/null 2>&1; then
      echo "mock-proxy-up port=${listen_port}"
      return 0
    fi
    rm -f "${pid_file}"
  fi

  nohup python3 -m http.server "${listen_port}" --bind 127.0.0.1 >/opt/autonode-agent/mock_proxy.log 2>&1 &
  local new_pid="$!"
  echo "${new_pid}" > "${pid_file}"
  echo "${listen_port}" > "${port_file}"
  sleep 1
  if kill -0 "${new_pid}" >/dev/null 2>&1; then
    echo "mock-proxy-started port=${listen_port}"
    return 0
  fi
  echo "mock-proxy-failed port=${listen_port}"
  return 1
}
CONF

  if nginx -t >/dev/null 2>&1 && nginx -s reload >/dev/null 2>&1; then
    rm -f "${backup_file}" || true
    echo "nginx-applied path=${route_path} port=${listen_port}"
    return 0
  fi

  if [[ -f "${backup_file}" ]]; then
    mv -f "${backup_file}" "${conf_file}"
  else
    rm -f "${conf_file}" || true
  fi
  nginx -t >/dev/null 2>&1 && nginx -s reload >/dev/null 2>&1 || true
  echo "nginx-rollback path=${route_path} port=${listen_port}"
  return 1
}

while true; do
  LATENCY_MS_RAW="$(curl -o /dev/null -s -w '%{time_total}' "${CONTROL_URL}/api/v1/health" || true)"
  LATENCY_MS="$(python3 -c 'import sys; v=(sys.argv[1] or "0").strip(); print(int(float(v)*1000) if v else 0)' "${LATENCY_MS_RAW}" 2>/dev/null || echo 0)"
  if [[ -z "${LATENCY_MS}" ]]; then
    LATENCY_MS=0
  fi

  curl -sS -X POST "${CONTROL_URL}/api/v1/agent/heartbeat" \
    -H "Content-Type: application/json" \
    -H "X-Node-Token: ${NODE_TOKEN}" \
    -d "{\"status\":\"online\",\"latency_ms\":${LATENCY_MS}}" >/dev/null || true

  # 拉取最新配置并上报最小执行闭环
  LATEST="$(curl -sS "${CONTROL_URL}/api/v1/agent/configs/latest" \
    -H "X-Node-Token: ${NODE_TOKEN}" || true)"
  echo "$(date '+%F %T') latest=${LATEST}" >> /opt/autonode-agent/agent.log

  PARSED="$(echo "${LATEST}" | python3 -c 'import sys,json; d=(json.load(sys.stdin).get("data") or {}); c=(d.get("config") or {}); r=(d.get("route") or {}); print("|".join([str(d.get("task_id","")),str(c.get("signature","")),str(r.get("path","")),str(r.get("domain","")),str(r.get("listen_port",""))]))' 2>/dev/null || true)"
  IFS='|' read -r TASK_ID SIGNATURE ROUTE_PATH ROUTE_DOMAIN LISTEN_PORT <<< "${PARSED}"

  if [[ -n "${TASK_ID}" && "${TASK_ID}" != "0" ]]; then
    RUNNING_RESP="$(report_task "${TASK_ID}" "running" "agent loop running")"
    echo "$(date '+%F %T') report-running task=${TASK_ID} resp=${RUNNING_RESP}" >> /opt/autonode-agent/agent.log

    if [[ -n "${SIGNATURE}" ]]; then
      APPLY_RESP="$(apply_nginx_snippet "${ROUTE_PATH}" "${LISTEN_PORT}" 2>&1 || true)"
      if [[ "${APPLY_RESP}" == nginx-applied* ]]; then
        PROXY_RESP="$(ensure_mock_proxy "${LISTEN_PORT}" 2>&1 || true)"
        if [[ "${PROXY_RESP}" != mock-proxy-up* && "${PROXY_RESP}" != mock-proxy-started* ]]; then
          FAIL_RESP="$(report_task "${TASK_ID}" "failed" "${PROXY_RESP}" "${SIGNATURE}")"
          echo "$(date '+%F %T') report-failed task=${TASK_ID} domain=${ROUTE_DOMAIN} path=${ROUTE_PATH} resp=${FAIL_RESP}" >> /opt/autonode-agent/agent.log
          sleep "${POLL_INTERVAL}"
          continue
        fi
        SUCCESS_RESP="$(report_task "${TASK_ID}" "success" "${APPLY_RESP}" "${SIGNATURE}")"
        echo "$(date '+%F %T') report-success task=${TASK_ID} domain=${ROUTE_DOMAIN} path=${ROUTE_PATH} resp=${SUCCESS_RESP}" >> /opt/autonode-agent/agent.log
      else
        FAIL_RESP="$(report_task "${TASK_ID}" "failed" "${APPLY_RESP}" "${SIGNATURE}")"
        echo "$(date '+%F %T') report-failed task=${TASK_ID} domain=${ROUTE_DOMAIN} path=${ROUTE_PATH} resp=${FAIL_RESP}" >> /opt/autonode-agent/agent.log
      fi
    else
      echo "$(date '+%F %T') skip-success task=${TASK_ID} reason=no-signature" >> /opt/autonode-agent/agent.log
    fi
  fi

  sleep "${POLL_INTERVAL}"
done
EOF

chmod +x /opt/autonode-agent/agent_loop.sh
echo "[5/6] 配置服务托管（优先 systemd）"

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

echo "[6/6] 安装完成"

echo "安装完成。"
echo "日志路径: /opt/autonode-agent/agent.log"
echo "环境文件: /opt/autonode-agent/agent.env"
