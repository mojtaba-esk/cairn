# Redis cache

Session cache runs on `redis-sessions`.

## Eviction

If `evicted_keys` spikes, raise `maxmemory` only after confirming the working set.

## Flush

Never `FLUSHALL` in production. Flush a single prefix with `SCAN` plus `UNLINK`.
