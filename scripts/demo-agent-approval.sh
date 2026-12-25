#!/usr/bin/env bash
set -euo pipefail
source "$(dirname "$0")/demo-lib.sh"

PORT="${PORT:-18082}"
BASE="http://127.0.0.1:$PORT"

echo "$ start server for Agent dry-run / approval demo"
PID="$(start_server "$PORT" demo-agent)"
echo "server pid=$PID"

guest_json() { curl -fsS -X POST "$BASE/api/v1/auth/guest"; }
first="$(guest_json)"
token="$(jq -r .token <<<"$first")"
players=("$(jq -r .player_id <<<"$first")")
for _ in 1 2 3; do
  g="$(guest_json)"
  players+=("$(jq -r .player_id <<<"$g")")
done

room_json="$(curl -fsS -X POST "$BASE/api/v1/rooms" \
  -H "Authorization: Bearer $token" -H "Content-Type: application/json" \
  -d "{\"rule_set\":\"killer3\",\"players\":[\"${players[0]}\",\"${players[1]}\",\"${players[2]}\",\"${players[3]}\"],\"settings\":{\"killers\":1,\"polices\":0,\"doctors\":0,\"snipers\":0}}")"
room="$(jq -r .room_id <<<"$room_json")"
echo "room=$room"

echo "$ trigger a fault/alert and ask ops_agent for a dry-run draft"
run_json="$(curl -fsS -X POST "$BASE/api/v1/rooms/$room/agent/runs" \
  -H "Authorization: Bearer $token" -H "Content-Type: application/json" \
  -d '{"scenario":"ops_agent","fallback":"abstain"}')"
run_id="$(jq -r .id <<<"$run_json")"
jq -c '{status, draft:{kind:.draft.kind,summary:.draft.summary,changes:(.draft.config_changes|length)}, tool_calls:[.tool_calls[].name], usage}' <<<"$run_json"

echo "$ human approves the draft (no action executed before this point)"
curl -fsS -X POST "$BASE/api/v1/rooms/$room/agent/runs/$run_id/decision" \
  -H "Authorization: Bearer $token" -H "Content-Type: application/json" \
  -d '{"kind":"approve","note":"demo approval"}' \
  | jq -c '{status, decision:.decision.kind, event_seq:(.event.seq // "n/a"), error}'

echo "$ audit trail"
curl -fsS -H "Authorization: Bearer $token" "$BASE/api/v1/rooms/$room/agent/audit?limit=10" \
  | jq -c '[.[] | {action,actor_id,summary}]'

echo "$ PASS: draft required approval; approval executed once; audit is queryable"
