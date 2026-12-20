#!/usr/bin/env bash
# Print Cairn relation sizes for the configured database.
set -euo pipefail
COMPOSE="${COMPOSE:-docker compose -f deploy/docker-compose.yml}"
DB="${CAIRN_BACKUP_DB:-cairn_ci}"
OUT="${1:-docs/results/dbsize.txt}"
mkdir -p "$(dirname "$OUT")"
$COMPOSE exec -T postgres psql -U cairn -d "$DB" -c "SELECT COUNT(*) AS chunks FROM chunks;" | tee "$OUT"
$COMPOSE exec -T postgres psql -U cairn -d "$DB" -c "SELECT pg_size_pretty(pg_total_relation_size('chunks')) AS chunks_total, pg_size_pretty(pg_database_size(current_database())) AS db_total;" | tee -a "$OUT"
