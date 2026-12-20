# Backup and restore

Cairn stores documents, chunks, embeddings, and hashed API keys in Postgres. Back up that database. Config files and provider API keys live outside the dump.

## Dump

```bash
scripts/backup.sh cairn-backup.sql
```

This runs `pg_dump` inside the Compose Postgres container against database `cairn`. Set `CAIRN_BACKUP_DB=cairn_ci` to dump the CI database.

## Restore

Restore replaces the target database. Stop `cairn serve` first.

```bash
scripts/restore.sh cairn-backup.sql
cairn migrate up
```

## What the dump contains

Plain SQL from `pg_dump --no-owner`. It includes document text. Store dumps with the same care as the source corpus. Do not paste dump contents into logs.
