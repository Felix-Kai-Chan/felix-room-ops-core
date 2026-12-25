#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

BASE="${BASE:-http://127.0.0.1:10000}"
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
      curl -fsS -H "X-Admin-Token: $ADMIN_TOKEN" "$BASE/metrics" | grep -E '^(felix_ws_connections|felix_agent_runs_total|felix_rate_limited_total|felix_http_requests_total)' | head -12 || true
    else
      curl -fsS "$BASE/metrics" | grep -E '^(felix_ws_connections|felix_agent_runs_total|felix_rate_limited_total)' | head -8 || true
    fi
  fi
done
echo "soak complete"
