#!/usr/bin/env bash
# Restore a Cairn SQL dump into a target database.
set -euo pipefail
COMPOSE="${COMPOSE:-docker compose -f deploy/docker-compose.yml}"
DB="${CAIRN_BACKUP_DB:-cairn}"
IN="${1:-cairn-backup.sql}"
$COMPOSE exec -T postgres psql -U cairn -d postgres -c "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname='${DB}' AND pid <> pg_backend_pid();" >/dev/null
$COMPOSE exec -T postgres psql -U cairn -d postgres -c "DROP DATABASE IF EXISTS ${DB};"
$COMPOSE exec -T postgres psql -U cairn -d postgres -c "CREATE DATABASE ${DB} OWNER cairn;"
$COMPOSE exec -T postgres psql -U cairn -d "$DB" -c "CREATE EXTENSION IF NOT EXISTS vector;" >/dev/null
$COMPOSE exec -T postgres psql -U cairn -d "$DB" < "$IN" >/dev/null
echo "restored $IN into $DB"
