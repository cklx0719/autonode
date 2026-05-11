#!/usr/bin/env bash
set -euo pipefail

# NFR 快速基准脚本（Linux）
# 目标：给出接入/上线时延与 100 节点基础吞吐数据
# 用法：
#   BACKEND_URL=http://127.0.0.1:8080 bash scripts/nfr_benchmark.sh

BACKEND_URL="${BACKEND_URL:-http://127.0.0.1:8080}"
COUNT="${COUNT:-100}"

now_ms() {
  python3 - <<'PY'
import time
print(int(time.time()*1000))
PY
}

echo "[1/4] 健康检查"
curl -fsS "${BACKEND_URL}/api/v1/health" >/dev/null

echo "[2/4] 采样单节点接入+上线时延"
t0="$(now_ms)"
create_resp="$(curl -fsS -X POST "${BACKEND_URL}/api/v1/nodes" -H "Content-Type: application/json" -d '{"name":"bench-single","mode":"snippet"}')"
node_id="$(echo "${create_resp}" | python3 -c 'import sys,json; print(int(json.load(sys.stdin)["data"]["id"]))')"
publish_resp="$(curl -fsS -X POST "${BACKEND_URL}/api/v1/nodes/${node_id}/configs/publish" -H "Content-Type: application/json" -d '{"protocol":"vless","transport":"ws","enable_tls":false}')"
task_id="$(echo "${publish_resp}" | python3 -c 'import sys,json; print(int(json.load(sys.stdin)["data"]["dispatch_task_id"]))')"
sig="$(echo "${publish_resp}" | python3 -c 'import sys,json; print(json.load(sys.stdin)["data"]["signature"])')"
token="$(echo "${create_resp}" | python3 -c 'import sys,json; print(json.load(sys.stdin)["data"]["token"])')"
curl -fsS "${BACKEND_URL}/api/v1/agent/configs/latest" -H "X-Node-Token: ${token}" >/dev/null
curl -fsS -X POST "${BACKEND_URL}/api/v1/agent/tasks/${task_id}/report" \
  -H "Content-Type: application/json" -H "X-Node-Token: ${token}" \
  -d "{\"result\":\"success\",\"message\":\"bench\",\"signature\":\"${sig}\"}" >/dev/null
t1="$(now_ms)"
single_ms="$((t1-t0))"

echo "[3/4] 批量创建节点并发布配置（COUNT=${COUNT}）"
b0="$(now_ms)"
for i in $(seq 1 "${COUNT}"); do
  resp="$(curl -fsS -X POST "${BACKEND_URL}/api/v1/nodes" -H "Content-Type: application/json" -d "{\"name\":\"bench-${i}\",\"mode\":\"snippet\"}")"
  id="$(echo "${resp}" | python3 -c 'import sys,json; print(int(json.load(sys.stdin)["data"]["id"]))')"
  curl -fsS -X POST "${BACKEND_URL}/api/v1/nodes/${id}/configs/publish" -H "Content-Type: application/json" -d '{"protocol":"vless","transport":"ws","enable_tls":false}' >/dev/null
done
b1="$(now_ms)"
bulk_ms="$((b1-b0))"

echo "[4/4] 输出结果"
echo "single_flow_ms=${single_ms}"
echo "bulk_${COUNT}_nodes_ms=${bulk_ms}"
echo "avg_ms_per_node=$((bulk_ms/COUNT))"
