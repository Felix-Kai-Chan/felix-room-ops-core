#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

DEMO_BIN="${DEMO_BIN:-/tmp/felix-demo-server}"
SERVER_PIDS=()

build_demo_bin() {
  if [ ! -x "$DEMO_BIN" ]; then
    echo "building demo server..." >&2
    go build -o "$DEMO_BIN" ./cmd/server
  fi
}

start_server() {
  local port="$1" instance="$2" pprof="${3:-}"
  build_demo_bin
  local -a envs=(
    "HTTP_ADDR=:$port"
    "INSTANCE_ID=$instance"
    "INSTANCE_ENDPOINT=http://127.0.0.1:$port"
    "LEASE_TTL=${LEASE_TTL:-2s}"
    "LEASE_RENEW=${LEASE_RENEW:-500ms}"
    "RATE_RPS=${RATE_RPS:-0}"
    "AGENT_RATE_RPS=${AGENT_RATE_RPS:-0}"
  )
  if [ -n "$pprof" ]; then envs+=("PPROF_ADDR=:$pprof"); fi
  env "${envs[@]}" "$DEMO_BIN" >"/tmp/felix-$instance.log" 2>&1 &
  local pid=$!
  SERVER_PIDS+=("$pid")
  for _ in $(seq 1 100); do
    if curl -fsS "http://127.0.0.1:$port/healthz" >/dev/null 2>&1; then
      echo "$pid"
      return 0
    fi
    sleep 0.1
  done
  echo "server $instance failed; log:" >&2
  tail -20 "/tmp/felix-$instance.log" >&2
  return 1
}

stop_servers() {
  for pid in "${SERVER_PIDS[@]:-}"; do
    kill "$pid" >/dev/null 2>&1 || true
  done
  SERVER_PIDS=()
}
trap stop_servers EXIT
