#!/usr/bin/env bash
# Lightweight M3 room-server load probe. For a clean read/write baseline run
# the server with RATE_RPS=0; keep a realistic rate limit for admission tests.
set -euo pipefail

BASE="${1:-http://127.0.0.1:10000}"
ROOMS="${ROOMS:-2}"
PLAYERS="${PLAYERS:-12}"
DURATION="${DURATION:-10s}"
CONCURRENCY="${CONCURRENCY:-16}"

exec go run ./cmd/loadtest \
  -base "$BASE" \
  -rooms "$ROOMS" \
  -players "$PLAYERS" \
  -duration "$DURATION" \
  -concurrency "$CONCURRENCY"
