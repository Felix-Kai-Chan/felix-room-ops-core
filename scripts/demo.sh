#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

TARGET="${1:-portal}"
OPEN="${OPEN:-1}"
API_PORT="${API_PORT:-10000}"
PORTAL_PORT="${PORTAL_PORT:-5180}"
WEREWOLF_PORT="${WEREWOLF_PORT:-5175}"
KILLER3_PORT="${KILLER3_PORT:-5176}"
OPS_PORT="${OPS_PORT:-5177}"
BIN="${FELIX_DEMO_BIN:-/tmp/felix-demo-server}"

PIDS=()
STARTED_API=0

usage() {
  cat <<'USAGE'
usage: ./scripts/demo.sh [portal|werewolf|killer3|ops|all]

  portal    卡通总入口 + 两个客户端（推荐）
  werewolf  只启动狼人杀客户端并自动进演示房
  killer3   只启动杀手 3.0 客户端并自动进演示房
  ops       只启动 Ops Control Plane
  all       portal + werewolf + killer3 + ops

env:
  OPEN=0            不自动打开浏览器
  API_PORT=10000    后端端口
  PHASE_DURATION=0 后端自动推进（剧本由前端导演自动推进）
  PORTAL_PORT=5180  总入口端口
  WEREWOLF_PORT=5175
  KILLER3_PORT=5176
  OPS_PORT=5177      Ops Control Plane 端口
USAGE
}

need() {
  command -v "$1" >/dev/null 2>&1 || { echo "demo: missing dependency: $1" >&2; exit 2; }
}

wait_http() {
  local url="$1" name="$2"
  for _ in $(seq 1 120); do
    if curl -fsS "$url" >/dev/null 2>&1; then return 0; fi
    sleep 0.25
  done
  echo "demo: $name failed to start" >&2
  return 1
}

cleanup() {
  for pid in "${PIDS[@]:-}"; do
    kill "$pid" >/dev/null 2>&1 || true
  done
}
trap cleanup EXIT INT TERM

case "$TARGET" in
  portal) START_PORTAL=1; START_WEREWOLF=1; START_KILLER3=1; START_OPS=0; OPEN_PATH="" ;;
  all) START_PORTAL=1; START_WEREWOLF=1; START_KILLER3=1; START_OPS=1; OPEN_PATH="" ;;
  werewolf) START_PORTAL=0; START_WEREWOLF=1; START_KILLER3=0; START_OPS=0; OPEN_PATH="?demo=1" ;;
  killer3) START_PORTAL=0; START_WEREWOLF=0; START_KILLER3=1; START_OPS=0; OPEN_PATH="?demo=1" ;;
  ops) START_PORTAL=0; START_WEREWOLF=0; START_KILLER3=0; START_OPS=1; OPEN_PATH="" ;;
  -h|--help|help) usage; exit 0 ;;
  *) usage >&2; exit 2 ;;
esac

need go
need node
need npm
need curl

if curl -fsS "http://127.0.0.1:$API_PORT/healthz" >/dev/null 2>&1; then
  echo "demo: reusing backend on :$API_PORT"
else
  echo "demo: building backend"
  go build -o "$BIN" ./cmd/server
  echo "demo: starting backend :$API_PORT (in-memory store)"
  env HTTP_ADDR=":$API_PORT" \
    SESSION_SECRET="${SESSION_SECRET:-demo-insecure-secret}" \
    RATE_RPS="${RATE_RPS:-0}" \
    REWARDED_AD_DURATION_SECONDS="${REWARDED_AD_DURATION_SECONDS:-15}" \
    PHASE_DURATION="${PHASE_DURATION:-0}" \
    "$BIN" >/tmp/felix-demo-api.log 2>&1 &
  PIDS+=("$!")
  STARTED_API=1
  wait_http "http://127.0.0.1:$API_PORT/healthz" "backend"
fi

start_web() {
  local dir="$1" port="$2" name="$3" log="$4"
  if curl -fsS "http://127.0.0.1:$port/" >/dev/null 2>&1; then
    echo "demo: reusing $name on :$port"
    return 0
  fi
  if [ ! -d "$dir/node_modules" ]; then
    echo "demo: installing $name dependencies"
    (cd "$dir" && npm install --no-audit --no-fund)
  fi
  echo "demo: starting $name :$port"
  (
    cd "$dir"
    env VITE_API_PROXY="http://127.0.0.1:$API_PORT" \
      VITE_WEREWOLF_URL="http://127.0.0.1:$WEREWOLF_PORT" \
      VITE_KILLER3_URL="http://127.0.0.1:$KILLER3_PORT" \
      npm run dev -- --host 127.0.0.1 --port "$port"
  ) >"$log" 2>&1 &
  PIDS+=("$!")
  wait_http "http://127.0.0.1:$port/" "$name"
}

[ "$START_PORTAL" = "1" ] && start_web "apps/game-portal" "$PORTAL_PORT" "portal" "/tmp/felix-demo-portal.log"
[ "$START_WEREWOLF" = "1" ] && start_web "apps/werewolf-web" "$WEREWOLF_PORT" "werewolf-web" "/tmp/felix-demo-werewolf.log"
[ "$START_KILLER3" = "1" ] && start_web "apps/killer3-web" "$KILLER3_PORT" "killer3-web" "/tmp/felix-demo-killer3.log"
[ "$START_OPS" = "1" ] && start_web "apps/ops-web" "$OPS_PORT" "ops-web" "/tmp/felix-demo-ops.log"

if [ "$START_PORTAL" = "1" ]; then
  OPEN_URL="http://127.0.0.1:$PORTAL_PORT/"
elif [ "$START_OPS" = "1" ]; then
  OPEN_URL="http://127.0.0.1:$OPS_PORT/"
elif [ "$START_WEREWOLF" = "1" ]; then
  OPEN_URL="http://127.0.0.1:$WEREWOLF_PORT/$OPEN_PATH"
else
  OPEN_URL="http://127.0.0.1:$KILLER3_PORT/$OPEN_PATH"
fi

echo "demo: ready"
[ "$START_PORTAL" = "1" ] && echo "  Portal:   http://127.0.0.1:$PORTAL_PORT/"
[ "$START_WEREWOLF" = "1" ] && echo "  Werewolf: http://127.0.0.1:$WEREWOLF_PORT/"
[ "$START_KILLER3" = "1" ] && echo "  Killer3:  http://127.0.0.1:$KILLER3_PORT/"
[ "$START_OPS" = "1" ] && echo "  Ops:      http://127.0.0.1:$OPS_PORT/"
echo "  API:      http://127.0.0.1:$API_PORT"
echo "  Logs:     /tmp/felix-demo-*.log"
echo ""
echo "  Open: $OPEN_URL"

if [ "$OPEN" = "1" ]; then
  if command -v open >/dev/null 2>&1; then open "$OPEN_URL" >/dev/null 2>&1 || true
  elif command -v xdg-open >/dev/null 2>&1; then xdg-open "$OPEN_URL" >/dev/null 2>&1 || true
  fi
fi

echo "demo: press Ctrl-C to stop"
wait
