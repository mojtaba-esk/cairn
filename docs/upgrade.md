# Upgrade

## From the previous schema

1. Stop `cairn serve`.
2. Back up Postgres with `scripts/backup.sh`.
3. Install the new binary.
4. Run `cairn migrate up`.
5. If `chunk.IndexVersion` changed, run `cairn ingest` on each source so documents rechunk. Current `IndexVersion` is `3`.
6. If embedding provider, model, or dimension changed, run `cairn reindex` and ingest again.
7. Start `cairn serve`. Interrupted ingest runs from a crash are marked `interrupted`; re-run ingest. Files already indexed with the same content hash are skipped.

Migration `00002_api_key_scopes.sql` adds `api_keys.scopes` with default `{admin}` so existing keys keep working.

Migration `00003_audit.sql` adds `audit_events` for ingest and admin actions.

`cairn migrate down` rolls back one version. Restore the dump if a down migration is not enough.
