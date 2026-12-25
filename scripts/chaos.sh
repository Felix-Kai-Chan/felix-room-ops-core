#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

MODE="${1:-suite}"
: "${TEST_DATABASE_URL:=${DATABASE_URL:-}}"

run_go() {
  if [ -z "$TEST_DATABASE_URL" ]; then
    echo "chaos: TEST_DATABASE_URL not set; PG-backed cases will be skipped" >&2
  fi
  TEST_DATABASE_URL="$TEST_DATABASE_URL" go test "$@" -race -count=1
}

case "$MODE" in
  suite)
    echo "chaos: lease/fencing + WS failover + agent degradation"
    run_go ./internal/lobby -run 'TestM3_Lease|TestM5_Graceful'
    run_go ./internal/gateway -run 'TestM3_Gateway|TestM5_'
    run_go ./internal/agent -run 'TestAgentOfflineEval|TestService_PlannerFailure|TestService_Stale'
    ;;
  owner-kill)
    : "${DATABASE_URL:?owner-kill needs DATABASE_URL}"
    echo "chaos: hard-kill owner and verify client reconnect/backfill"
    DATABASE_URL="$DATABASE_URL" ./scripts/demo-owner-failover.sh
    ;;
  llm-timeout)
    echo "chaos: LLM timeout/degradation eval"
    go test ./internal/agent -run 'TestAgentOfflineEval/(delegate-llm-timeout|ops-llm-timeout|coach-llm-timeout)' -v -count=1
    ;;
  *)
    echo "usage: $0 [suite|owner-kill|llm-timeout]" >&2
    exit 2
    ;;
esac
