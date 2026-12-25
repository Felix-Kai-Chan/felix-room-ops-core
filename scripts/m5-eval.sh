#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
go test ./internal/agent -run TestAgentOfflineEval -count=1 -v
