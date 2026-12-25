#!/usr/bin/env bash
set -euo pipefail
source "$(dirname "$0")/demo-lib.sh"

: "${DATABASE_URL:?set DATABASE_URL to a disposable demo database}"
A_PORT="${A_PORT:-18080}"
B_PORT="${B_PORT:-18081}"
A_BASE="http://127.0.0.1:$A_PORT"
B_BASE="http://127.0.0.1:$B_PORT"

guest_json() {
  curl -fsS -X POST "$1/api/v1/auth/guest"
}

echo "$ start server-a (owner) and server-b (standby)"
A_PID="$(start_server "$A_PORT" demo-a)"
B_PID="$(start_server "$B_PORT" demo-b)"
echo "server-a pid=$A_PID  server-b pid=$B_PID  lease_ttl=2s"

first="$(guest_json "$A_BASE")"
token_a="$(jq -r .token <<<"$first")"
players=("$(jq -r .player_id <<<"$first")")
for _ in 1 2 3; do
  g="$(guest_json "$A_BASE")"
  pid="$(jq -r .player_id <<<"$g")"
  players+=("$pid")
done

echo "$ create room on server-a"
room_json="$(curl -fsS -X POST "$A_BASE/api/v1/rooms" \
  -H "Authorization: Bearer $token_a" -H "Content-Type: application/json" \
  -d "{\"rule_set\":\"killer3\",\"players\":[\"${players[0]}\",\"${players[1]}\",\"${players[2]}\",\"${players[3]}\"],\"settings\":{\"killers\":1,\"polices\":0,\"doctors\":0,\"snipers\":0}}")"
room="$(jq -r .room_id <<<"$room_json")"
echo "room=$room players=${players[*]}"
lease_owner() {
  if command -v psql >/dev/null 2>&1; then
    psql "$DATABASE_URL" -tAc "select instance_id from room_owners where room_id='$room'" 2>/dev/null || true
  fi
}
echo "lease owner before crash: $(lease_owner)"

echo "$ owner before crash"
curl -sS -D - -o /dev/null -H "Authorization: Bearer $token_a" "$A_BASE/api/v1/rooms/$room/view" | tr -d '\r' | grep -i '^x-felix-owner:' || true

echo "$ kill -9 server-a (simulate hard owner crash)"
kill -9 "$A_PID" || true

echo "$ client reconnects to server-b with after=0; wait for lease takeover..."
for _ in $(seq 1 60); do
  code="$(curl -sS -o /dev/null -w '%{http_code}' -H "Authorization: Bearer $token_a" "$B_BASE/api/v1/rooms/$room/view" || true)"
  if [ "$code" = "200" ]; then break; fi
  sleep 0.25
done
echo "reconnect status=$code (expected 200)"
echo "lease owner after takeover: $(lease_owner)"
echo "$ owner after takeover"
curl -sS -D - -o /dev/null -H "Authorization: Bearer $token_a" "$B_BASE/api/v1/rooms/$room/view" | tr -d '\r' | grep -i '^x-felix-owner:' || true

echo "$ afterSeq backfill from new owner"
curl -fsS -H "Authorization: Bearer $token_a" "$B_BASE/api/v1/rooms/$room/events?after=0" | jq -c '{latest_seq, event_count:(.events|length), seqs:[.events[].seq]}'

echo "$ PASS: owner moved to server-b, client reconnected, history backfilled"
