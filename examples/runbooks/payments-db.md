# Payments database

The payments primary is `pay-db-1.internal`. The replica is `pay-db-2.internal`.

## Health

Check replication lag with `SELECT pg_last_wal_replay_lsn()`. Alert if lag exceeds 30 seconds.

## Failover

To fail over the payments database:

1. Fence writes on `pay-db-1.internal` by enabling read-only mode.
2. Confirm the replica has caught up.
3. Run `pg_promote` on `pay-db-2.internal` to promote the replica.
4. Point the payments API at the new primary.
5. Open an incident and page the database owner.

Do not delete the database during failover.

## Restore

Restore from the nightly base backup plus WAL archive in `s3://cairn-pay-wal`.
