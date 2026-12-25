#!/usr/bin/env bash
# Repeatable M3 fault drill. Requires a disposable PostgreSQL test database.
set -euo pipefail

if [[ -z "${TEST_DATABASE_URL:-}" ]]; then
  echo "TEST_DATABASE_URL must point at a disposable PostgreSQL database" >&2
  exit 2
fi

echo "== lease takeover / fencing / durable idempotency / owner forwarding / WS takeover =="
go test ./internal/lobby ./internal/gateway -race -count=1 -run 'M3'

echo "== slow-client / bounded inbox backpressure =="
go test ./internal/room -race -count=1 -run 'Inbox|Backpressure'

echo "M3 drill passed"
