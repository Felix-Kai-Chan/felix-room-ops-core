#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

OPEN="${OPEN:-1}"
DEMO="${DEMO:-1}"
SEATS="${SEATS:-6}"
API_PORT="${API_PORT:-10000}"
WEB_PORT="${WEB_PORT:-5175}"
API_LOG="${API_LOG:-/tmp/felix-dev-api.log}"
WEB_LOG="${WEB_LOG:-/tmp/felix-dev-web.log}"
BIN="${FELIX_DEV_BIN:-/tmp/felix-dev-server}"
STARTED_DB=0

for arg in "$@"; do
  case "$arg" in
    --no-open) OPEN=0 ;;
    --no-demo) DEMO=0 ;;
    --seats=*) SEATS="${arg#*=}" ;;
    *) echo "unknown option: $arg" >&2; exit 2 ;;
  esac
done

need() {
  command -v "$1" >/dev/null 2>&1 || { echo "dev: missing dependency: $1" >&2; exit 2; }
}
need go
need node
need npm
need curl

if [ -z "${DATABASE_URL:-}" ]; then
  if command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1; then
    echo "dev: starting postgres via docker compose db"
    docker compose up -d db >/tmp/felix-dev-db.log 2>&1
    for _ in $(seq 1 40); do
      if docker compose exec -T db pg_isready -U felix -d felix >/dev/null 2>&1; then
        break
      fi
      sleep 0.5
    done
    export DATABASE_URL="postgres://felix:felix@127.0.0.1:5433/felix?sslmode=disable"
    STARTED_DB=1
  else
    echo "dev: Docker/PG unavailable; using in-memory store (state resets on restart)" >&2
  fi
fi

export SESSION_SECRET="${SESSION_SECRET:-dev-insecure-secret-change-me}"
export ADMIN_TOKEN="${ADMIN_TOKEN:-dev-admin-token}"
export RATE_RPS="${RATE_RPS:-0}"
export INSTANCE_ID="${INSTANCE_ID:-dev-local}"
export INSTANCE_ENDPOINT="${INSTANCE_ENDPOINT:-http://127.0.0.1:$API_PORT}"

echo "dev: building server"
go build -o "$BIN" ./cmd/server

echo "dev: starting backend :$API_PORT"
env HTTP_ADDR=":$API_PORT" "$BIN" >"$API_LOG" 2>&1 &
API_PID=$!

cleanup() {
  kill "${API_PID:-}" "${WEB_PID:-}" >/dev/null 2>&1 || true
  if [ "$STARTED_DB" = "1" ] && [ "${STOP_DB:-1}" = "1" ]; then
    docker compose stop db >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT INT TERM

for _ in $(seq 1 100); do
  if curl -fsS "http://127.0.0.1:$API_PORT/healthz" >/dev/null 2>&1; then break; fi
  sleep 0.1
done
if ! curl -fsS "http://127.0.0.1:$API_PORT/healthz" >/dev/null 2>&1; then
  echo "dev: backend failed; log:" >&2
  tail -30 "$API_LOG" >&2
  exit 1
fi

if [ ! -d web/node_modules ]; then
  echo "dev: installing frontend dependencies"
  (cd web && npm install --no-audit --no-fund)
fi
echo "dev: starting frontend :$WEB_PORT"
(cd web && npm run dev -- --host 127.0.0.1 --port "$WEB_PORT") >"$WEB_LOG" 2>&1 &
WEB_PID=$!

for _ in $(seq 1 100); do
  if curl -fsS "http://127.0.0.1:$WEB_PORT/" >/dev/null 2>&1; then break; fi
  sleep 0.1
done

LOGIN="$(curl -fsS -X POST "http://127.0.0.1:$API_PORT/api/v1/auth/guest")"
PLAYER_ID="$(printf '%s' "$LOGIN" | jq -r .player_id 2>/dev/null || true)"
URL="http://127.0.0.1:$WEB_PORT"
if [ "$DEMO" = "1" ]; then
  URL="$URL/?demo=1&seats=$SEATS"
fi

echo "dev: ready"
echo "  API:   http://127.0.0.1:$API_PORT"
echo "  Web:   $URL"
echo "  Admin: X-Admin-Token: $ADMIN_TOKEN"
if [ -n "$PLAYER_ID" ]; then
  echo "  Login: guest player $PLAYER_ID (frontend auto-login creates a demo room)"
fi
echo "  Logs:  tail -f $API_LOG $WEB_LOG"

if [ "$OPEN" = "1" ]; then
  if command -v open >/dev/null 2>&1; then open "$URL" || true
  elif command -v xdg-open >/dev/null 2>&1; then xdg-open "$URL" >/dev/null 2>&1 || true
  fi
fi

wait
