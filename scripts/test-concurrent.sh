#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BASE_URL="${FELIX_BASE_URL:-http://127.0.0.1:10000}"
BASE_URL="${BASE_URL%/}"

if ! command -v node >/dev/null 2>&1; then
  echo "未找到 node，请先安装 Node.js 18+。" >&2
  exit 1
fi

if ! curl -fsS --max-time 3 "${BASE_URL}/healthz" >/dev/null 2>&1; then
  echo "后端未就绪：${BASE_URL}" >&2
  echo "请先启动后端与 Ops（例如 ./scripts/demo.sh all，或 go run ./cmd/server），再执行本脚本。" >&2
  exit 1
fi

exec node "${ROOT_DIR}/scripts/concurrent-demo.mjs" --base "${BASE_URL}" "$@"
