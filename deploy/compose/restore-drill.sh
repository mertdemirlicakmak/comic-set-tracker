#!/usr/bin/env bash
# Restore drill for a compose stack — decision 29's precondition.
#
# The Kubernetes version lives at deploy/restore-drill.sh; this is the same
# idea against a compose stack. It restores the newest dump into a scratch
# database beside the live one and compares row counts table by table. It
# never writes to the live database.
#
#   deploy/compose/restore-drill.sh                        # newest dump
#   deploy/compose/restore-drill.sh setlist-2026....dump   # a specific one
#
# COMPOSE_DIR picks the stack: it defaults to this directory (the prod
# stack), and `make dev-drill` sets it to the repo root, whose dev stack
# carries the same backup sidecar. Both stacks, one script — the drill
# checks a mechanism, and the mechanism is identical.
#
# Run it on nights when nothing is wrong — that is the only time you find out
# it has quietly stopped working.
set -euo pipefail

cd "${COMPOSE_DIR:-$(dirname "${BASH_SOURCE[0]}")}"

# The body runs inside the backup container, which already has the dumps
# mounted and the password in its environment — no secret and no dump travels
# through this shell. The heredoc is quoted, so nothing here is expanded
# locally; values cross the boundary as environment variables instead.
if docker compose exec -T \
  -e DUMP_ARG="${1:-}" \
  -e SCRATCH="restore_drill" \
  backup sh -s <<'INNER'
set -eu
PSQL="psql -h db -U setlist -v ON_ERROR_STOP=1"

if [ -n "${DUMP_ARG:-}" ]; then
  dump="/backups/$(basename "$DUMP_ARG")"
else
  dump=$(ls -1t /backups/setlist-*.dump 2>/dev/null | head -1)
fi
if [ -z "${dump:-}" ] || [ ! -f "$dump" ]; then
  echo "FAIL: no dump in the backup directory."
  echo "      The backup service dumps at 03:00. To make one now:"
  echo "      docker compose exec backup pg_dump -h db -U setlist -d setlist -Fc -f /backups/setlist-manual.dump"
  exit 1
fi
echo "==> dump: $dump ($(wc -c < "$dump") bytes)"

echo "==> restoring into scratch database"
$PSQL -d postgres -c "DROP DATABASE IF EXISTS $SCRATCH;"
$PSQL -d postgres -c "CREATE DATABASE $SCRATCH OWNER setlist;"
pg_restore -h db -U setlist -d "$SCRATCH" --no-owner "$dump"

echo "==> comparing row counts"
tables=$($PSQL -d setlist -tAc \
  "select tablename from pg_tables where schemaname='public' order by tablename")
if [ -z "$tables" ]; then
  echo "FAIL: the live database has no public tables to compare."
  exit 1
fi

failed=0
for t in $tables; do
  live=$($PSQL -d setlist -tAc "select count(*) from \"$t\"")
  restored=$($PSQL -d "$SCRATCH" -tAc "select count(*) from \"$t\"")
  if [ "$live" = "$restored" ]; then
    printf '    %-26s %s\n' "$t" "$live"
  else
    printf '    %-26s live=%s restored=%s  MISMATCH\n' "$t" "$live" "$restored"
    failed=1
  fi
done

$PSQL -d postgres -c "DROP DATABASE IF EXISTS $SCRATCH;" > /dev/null
[ "$failed" -eq 0 ] || exit 1
echo "DRILL PASSED — $(echo "$tables" | wc -w | tr -d ' ') tables restored, all row counts match."
INNER
then
  :
else
  echo "DRILL FAILED — the dump does not reproduce the live database." >&2
  exit 1
fi
