# Disk full

## Node disk

If a node reports disk pressure, drain the node and expand the volume. Delete only files under `/var/log` older than 7 days.

## Postgres disk

If Postgres data disk is full, stop noncritical vacuums, add disk, then `VACUUM`. Never delete WAL by hand.
