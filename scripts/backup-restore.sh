#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

: "${DATABASE_URL:?set DATABASE_URL to the source database}"
RESTORE_DB="${RESTORE_DB:-felix_restore_check}"
RESTORE_URL="${RESTORE_URL:-${DATABASE_URL%/*}/$RESTORE_DB}"
DUMP="${DUMP:-/tmp/felix-$(date +%Y%m%d-%H%M%S).dump}"

echo "backup: dump $DATABASE_URL -> $DUMP"
pg_dump --no-owner --format=custom --file="$DUMP" "$DATABASE_URL"

echo "backup: recreate $RESTORE_DB"
psql "${DATABASE_URL%/*}/postgres" -v ON_ERROR_STOP=1 \
  -c "DROP DATABASE IF EXISTS \"$RESTORE_DB\";" \
  -c "CREATE DATABASE \"$RESTORE_DB\";"

echo "backup: restore"
pg_restore --no-owner --clean --if-exists --dbname="$RESTORE_URL" "$DUMP"

echo "backup: verify"
psql "$RESTORE_URL" -v ON_ERROR_STOP=1 <<'SQL'
SELECT 'rooms' AS table_name, count(*) FROM rooms
UNION ALL SELECT 'room_events', count(*) FROM room_events
UNION ALL SELECT 'room_owners', count(*) FROM room_owners
UNION ALL SELECT 'agent_runs', count(*) FROM agent_runs
UNION ALL SELECT 'users', count(*) FROM users;
SQL

echo "backup: restore drill complete ($RESTORE_DB). Drop it with:"
echo "  psql '${DATABASE_URL%/*}/postgres' -c 'DROP DATABASE \"$RESTORE_DB\";'"
