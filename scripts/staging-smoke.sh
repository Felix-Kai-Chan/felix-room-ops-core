#!/usr/bin/env bash
set -euo pipefail

BASE="${BASE:-https://felix-staging.example.com}"
ADMIN_TOKEN="${ADMIN_TOKEN:-}"
if [ -z "$ADMIN_TOKEN" ]; then
  echo "staging-smoke: set ADMIN_TOKEN to check /metrics" >&2
  exit 2
fi

echo "staging-smoke: health"
curl -fsS "$BASE/healthz" | jq -c .

echo "staging-smoke: metrics"
curl -fsS -H "X-Admin-Token: $ADMIN_TOKEN" "$BASE/metrics" | grep -E '^(felix_http_requests_total|felix_agent_runs_total|felix_ws_connections)' | head -5

echo "staging-smoke: guest + room + dry-run agent"
first="$(curl -fsS -X POST "$BASE/api/v1/auth/guest")"
token="$(jq -r .token <<<"$first")"
players=("$(jq -r .player_id <<<"$first")")
for _ in 1 2 3; do
  g="$(curl -fsS -X POST "$BASE/api/v1/auth/guest")"
  players+=("$(jq -r .player_id <<<"$g")")
done
room="$(curl -fsS -X POST "$BASE/api/v1/rooms" \
  -H "Authorization: Bearer $token" -H "Content-Type: application/json" \
  -d "{\"rule_set\":\"killer3\",\"players\":[\"${players[0]}\",\"${players[1]}\",\"${players[2]}\",\"${players[3]}\"],\"settings\":{\"killers\":1}}" | jq -r .room_id)"
echo "staging-smoke: room=$room"
curl -fsS -X POST "$BASE/api/v1/rooms/$room/agent/runs" \
  -H "Authorization: Bearer $token" -H "Content-Type: application/json" \
  -d '{"scenario":"ops_agent","fallback":"abstain"}' \
  | jq -c '{status, draft_kind:.draft.kind, tool_calls:[.tool_calls[].name]}'
echo "staging-smoke: PASS"
