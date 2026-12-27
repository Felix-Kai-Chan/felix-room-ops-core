#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

TARGET="${1:-all}"
OPEN="${OPEN:-1}"
API_PORT="${API_PORT:-10000}"
PORTAL_PORT="${PORTAL_PORT:-5180}"
WEREWOLF_PORT="${WEREWOLF_PORT:-5175}"
KILLER3_PORT="${KILLER3_PORT:-5176}"
OPS_PORT="${OPS_PORT:-5177}"
BIN="${FELIX_DEMO_BIN:-/tmp/felix-demo-server}"
STORE="${STORE:-auto}"           # auto | pg | memory
DEMO_RESTART="${DEMO_RESTART:-0}" # 1 = kill existing listeners on demo ports first
PG_PORT="${PG_PORT:-}"           # optional local PG port override
PG_DB="${PG_DB:-felix_demo}"
PG_USER="${PG_USER:-felix}"
PG_PASS="${PG_PASS:-felix}"
DATABASE_URL="${DATABASE_URL:-}"

PIDS=()
STARTED_API=0

usage() {
  cat <<USAGE
usage: ./scripts/demo.sh [all|portal|werewolf|killer3|ops]

  all       一键登录：后端 + 总入口 + 狼人杀 + 杀手 3.0 + Ops（默认）
  portal    卡通总入口 + 两个客户端（不含 Ops）
  werewolf  只启动狼人杀客户端并自动进演示房
  killer3   只启动杀手 3.0 客户端并自动进演示房
  ops       只启动 Ops Control Plane

store:
  STORE=auto    默认：自动拉起 PostgreSQL（本地 PG → Docker Compose → 内存回退）
  STORE=pg      强制 PostgreSQL，不可用则报错退出
  STORE=memory  强制内存 Store（重启即清空）
  DATABASE_URL=...  直接使用指定数据库（优先）

env:
  OPEN=0            不自动打开浏览器
  DEMO_RESTART=1    先停掉占用演示端口的旧进程再启动
  API_PORT=10000    后端端口
  PHASE_DURATION=0 后端自动推进（剧本由前端导演自动推进）
  PORTAL_PORT=5180  总入口端口
  WEREWOLF_PORT=5175
  KILLER3_PORT=5176
  OPS_PORT=5177     Ops Control Plane 端口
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

kill_port() {
  local port="$1"
  command -v lsof >/dev/null 2>&1 || return 0
  local pids
  pids="$(lsof -nP -tiTCP:"$port" -sTCP:LISTEN 2>/dev/null || true)"
  if [ -n "$pids" ]; then
    # shellcheck disable=SC2086
    kill $pids >/dev/null 2>&1 || true
  fi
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

find_psql() {
  local c
  for c in psql \
    /Applications/Postgres.app/Contents/Versions/latest/bin/psql \
    /opt/homebrew/bin/psql \
    /usr/local/bin/psql \
    /Applications/Postgres.app/Contents/Versions/18/bin/psql; do
    if command -v "$c" >/dev/null 2>&1; then echo "$c"; return 0; fi
    if [ -x "$c" ]; then echo "$c"; return 0; fi
  done
  return 1
}

pg_url() {
  echo "postgres://${PG_USER}:${PG_PASS}@127.0.0.1:$1/${PG_DB}?sslmode=disable"
}

# 尝试使用本机已运行的 PostgreSQL（Postgres.app / Homebrew / 系统服务）
ensure_local_pg() {
  local psql_bin port
  psql_bin="$(find_psql || true)"
  [ -n "$psql_bin" ] || return 1
  for port in $PG_PORT 5432 5433; do
    [ -n "$port" ] || continue
    if "$psql_bin" -h 127.0.0.1 -p "$port" -d postgres -tAc 'select 1' >/dev/null 2>&1; then
      # 确保角色/数据库存在，并修正所有权与授权，保证迁移可建表
      "$psql_bin" -h 127.0.0.1 -p "$port" -d postgres -tAc "SELECT 1 FROM pg_roles WHERE rolname='${PG_USER}'" 2>/dev/null | grep -q 1 \
        || "$psql_bin" -h 127.0.0.1 -p "$port" -d postgres -c "CREATE ROLE ${PG_USER} LOGIN PASSWORD '${PG_PASS}'" >/dev/null 2>&1 || true
      "$psql_bin" -h 127.0.0.1 -p "$port" -d postgres -tAc "SELECT 1 FROM pg_database WHERE datname='${PG_DB}'" 2>/dev/null | grep -q 1 \
        || "$psql_bin" -h 127.0.0.1 -p "$port" -d postgres -c "CREATE DATABASE ${PG_DB} OWNER ${PG_USER}" >/dev/null 2>&1 || true
      "$psql_bin" -h 127.0.0.1 -p "$port" -d postgres -c "ALTER DATABASE ${PG_DB} OWNER TO ${PG_USER}" >/dev/null 2>&1 || true
      "$psql_bin" -h 127.0.0.1 -p "$port" -d "$PG_DB" -c "ALTER SCHEMA public OWNER TO ${PG_USER}; GRANT ALL PRIVILEGES ON ALL TABLES IN SCHEMA public TO ${PG_USER}; GRANT ALL PRIVILEGES ON ALL SEQUENCES IN SCHEMA public TO ${PG_USER}; GRANT ALL ON SCHEMA public TO ${PG_USER};" >/dev/null 2>&1 || true
      "$psql_bin" -h 127.0.0.1 -p "$port" -d "$PG_DB" -c "DO \$\$ DECLARE r record; BEGIN FOR r IN SELECT tablename FROM pg_tables WHERE schemaname='public' LOOP EXECUTE format('ALTER TABLE public.%I OWNER TO ${PG_USER}', r.tablename); END LOOP; FOR r IN SELECT sequencename FROM pg_sequences WHERE schemaname='public' LOOP EXECUTE format('ALTER SEQUENCE public.%I OWNER TO ${PG_USER}', r.sequencename); END LOOP; END \$\$;" >/dev/null 2>&1 || true
      if PGPASSWORD="$PG_PASS" "$psql_bin" -h 127.0.0.1 -p "$port" -U "$PG_USER" -d "$PG_DB" -tAc 'select 1' >/dev/null 2>&1; then
        DATABASE_URL="$(pg_url "$port")"
        echo "demo: local PostgreSQL ready on :$port (db $PG_DB)"
        return 0
      fi
    fi
  done
  return 1
}

# 尝试通过 Docker Compose 拉起 db（映射 5433）
ensure_docker_pg() {
  command -v docker >/dev/null 2>&1 || return 1
  docker info >/dev/null 2>&1 || return 1
  echo "demo: starting PostgreSQL via docker compose (db on :5433)"
  (cd "$ROOT" && docker compose up -d db >/dev/null 2>&1) || return 1
  local i psql_bin
  psql_bin="$(find_psql || true)"
  for i in $(seq 1 60); do
    if docker compose -f "$ROOT/docker-compose.yml" exec -T db pg_isready -U "$PG_USER" -d "$PG_DB" >/dev/null 2>&1; then
      if [ -n "$psql_bin" ]; then
        if PGPASSWORD="$PG_PASS" "$psql_bin" -h 127.0.0.1 -p 5433 -U "$PG_USER" -d "$PG_DB" -tAc 'select 1' >/dev/null 2>&1; then
          DATABASE_URL="postgres://${PG_USER}:${PG_PASS}@127.0.0.1:5433/${PG_DB}?sslmode=disable"
          echo "demo: docker PostgreSQL ready on :5433"
          return 0
        fi
      else
        DATABASE_URL="postgres://${PG_USER}:${PG_PASS}@127.0.0.1:5433/${PG_DB}?sslmode=disable"
        echo "demo: docker PostgreSQL ready on :5433"
        return 0
      fi
    fi
    sleep 1
  done
  return 1
}

resolve_database() {
  if [ "$STORE" = "memory" ]; then
    DATABASE_URL=""
    return 0
  fi
  if [ -n "$DATABASE_URL" ]; then
    echo "demo: using DATABASE_URL from environment"
    return 0
  fi
  if ensure_local_pg; then return 0; fi
  if ensure_docker_pg; then return 0; fi
  if [ "$STORE" = "pg" ]; then
    echo "demo: STORE=pg but no PostgreSQL available (tried local PG & docker compose)" >&2
    exit 1
  fi
  echo "demo: no PostgreSQL available; falling back to in-memory store" >&2
  return 0
}

if [ "$DEMO_RESTART" = "1" ]; then
  echo "demo: restarting (stopping old listeners on demo ports)"
  for p in "$API_PORT" "$PORTAL_PORT" "$WEREWOLF_PORT" "$KILLER3_PORT" "$OPS_PORT"; do
    kill_port "$p"
  done
  sleep 0.5
fi

if curl -fsS "http://127.0.0.1:$API_PORT/healthz" >/dev/null 2>&1; then
  echo "demo: reusing backend on :$API_PORT (set DEMO_RESTART=1 to restart it)"
else
  resolve_database
  echo "demo: building backend"
  go build -o "$BIN" ./cmd/server
  if [ -n "$DATABASE_URL" ]; then
    echo "demo: starting backend :$API_PORT (postgres store)"
  else
    echo "demo: starting backend :$API_PORT (in-memory store)"
  fi
  env HTTP_ADDR=":$API_PORT" \
    DATABASE_URL="$DATABASE_URL" \
    SESSION_SECRET="${SESSION_SECRET:-demo-insecure-secret}" \
    RATE_RPS="${RATE_RPS:-0}" \
    REWARDED_AD_DURATION_SECONDS="${REWARDED_AD_DURATION_SECONDS:-15}" \
    PHASE_DURATION="${PHASE_DURATION:-0}" \
    "$BIN" >/tmp/felix-demo-api.log 2>&1 &
  PIDS+=("$!")
  STARTED_API=1
  if ! wait_http "http://127.0.0.1:$API_PORT/healthz" "backend"; then
    tail -20 /tmp/felix-demo-api.log >&2 || true
    exit 1
  fi
fi

start_web() {
  local dir="$1" port="$2" name="$3" log="$4"
  if curl -fsS "http://127.0.0.1:$port/" >/dev/null 2>&1; then
    echo "demo: reusing $name on :$port (set DEMO_RESTART=1 to restart it)"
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
  if ! wait_http "http://127.0.0.1:$port/" "$name"; then
    tail -20 "$log" >&2 || true
    exit 1
  fi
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
if [ "$STARTED_API" = "1" ] && [ -n "$DATABASE_URL" ]; then
  echo "  Store:    PostgreSQL"
elif [ "$STARTED_API" = "1" ]; then
  echo "  Store:    in-memory"
fi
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
