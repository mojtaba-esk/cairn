#!/usr/bin/env bash
# Dump the Cairn Postgres database. Does not print secrets.
set -euo pipefail
COMPOSE="${COMPOSE:-docker compose -f deploy/docker-compose.yml}"
DB="${CAIRN_BACKUP_DB:-cairn}"
OUT="${1:-cairn-backup.sql}"
$COMPOSE exec -T postgres pg_dump -U cairn -d "$DB" --no-owner --format=plain > "$OUT"
echo "wrote $OUT"
