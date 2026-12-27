#!/usr/bin/env bash
# 统一压测入口：HTTP 轻量压测 / WebSocket 连接压测 / 多轮 soak。
#   ./scripts/loadtest.sh load [base]   HTTP: view/events + advance, RPS 与 p50/p95/p99
#   ./scripts/loadtest.sh ws [base]     WebSocket 并发连接压测 (cmd/wsloadtest)
#   ./scripts/loadtest.sh soak [base]   多轮持久压测并抓取 /metrics 关键指标
set -euo pipefail
cd "$(dirname "$0")/.."

MODE="${1:-load}"
if [[ "$MODE" == http* ]]; then
  BASE="$MODE"
  MODE="load"
else
  shift || true
  BASE="${1:-${BASE:-http://127.0.0.1:10000}}"
fi

usage() {
  cat <<'USAGE'
usage: ./scripts/loadtest.sh [load|ws|soak] [base-url]

  load  HTTP 轻量压测（默认）
        ROOMS=2 PLAYERS=12 DURATION=10s CONCURRENCY=16 ./scripts/loadtest.sh load http://127.0.0.1:10000
  ws    WebSocket 并发连接压测
        ROOMS=10 SEATS=12 DURATION=15s ./scripts/loadtest.sh ws
  soak  多轮持久压测 + /metrics 快照
        ROUNDS=3 DURATION=30s ROOMS=4 ADMIN_TOKEN=... ./scripts/loadtest.sh soak
USAGE
}

case "$MODE" in
  load)
    ROOMS="${ROOMS:-2}"
    PLAYERS="${PLAYERS:-12}"
    DURATION="${DURATION:-10s}"
    CONCURRENCY="${CONCURRENCY:-16}"
    exec go run ./cmd/loadtest \
      -base "$BASE" -rooms "$ROOMS" -players "$PLAYERS" \
      -duration "$DURATION" -concurrency "$CONCURRENCY"
    ;;
  ws)
    ROOMS="${ROOMS:-10}"
    SEATS="${SEATS:-12}"
    DURATION="${DURATION:-15s}"
    exec go run ./cmd/wsloadtest \
      -base "$BASE" -rooms "$ROOMS" -seats "$SEATS" -duration "$DURATION"
    ;;
  soak)
    ROOMS="${ROOMS:-4}"
    PLAYERS="${PLAYERS:-12}"
    CONCURRENCY="${CONCURRENCY:-16}"
    DURATION="${DURATION:-30s}"
    ROUNDS="${ROUNDS:-3}"
    ADMIN_TOKEN="${ADMIN_TOKEN:-}"
    echo "soak: base=$BASE rooms=$ROOMS players=$PLAYERS concurrency=$CONCURRENCY duration=$DURATION rounds=$ROUNDS"
    for i in $(seq 1 "$ROUNDS"); do
      echo "--- round $i/$ROUNDS $(date -u +%H:%M:%S) ---"
      RATE_RPS="${RATE_RPS:-0}" go run ./cmd/loadtest \
        -base "$BASE" -rooms "$ROOMS" -players "$PLAYERS" \
        -concurrency "$CONCURRENCY" -duration "$DURATION"
      if command -v curl >/dev/null 2>&1; then
        if [ -n "$ADMIN_TOKEN" ]; then
          curl -fsS -H "X-Admin-Token: $ADMIN_TOKEN" "$BASE/metrics" \
            | grep -E '^(felix_ws_connections|felix_agent_runs_total|felix_rate_limited_total|felix_http_requests_total)' \
            | head -12 || true
        else
          curl -fsS "$BASE/metrics" \
            | grep -E '^(felix_ws_connections|felix_agent_runs_total|felix_rate_limited_total)' \
            | head -8 || true
        fi
      fi
    done
    echo "soak complete"
    ;;
  -h|--help|help) usage ;;
  *)
    usage >&2
    exit 2
    ;;
esac
