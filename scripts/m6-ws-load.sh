#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
BASE="${BASE:-http://127.0.0.1:10000}"
ROOMS="${ROOMS:-10}"
SEATS="${SEATS:-12}"
DURATION="${DURATION:-15s}"
go run ./cmd/wsloadtest -base "$BASE" -rooms "$ROOMS" -seats "$SEATS" -duration "$DURATION"
