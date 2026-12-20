# ADR 0008: Full-text search language

- **Status:** Accepted
- **Date:** 2026-12-20

## Context

The brief leaves the default FTS language to an ADR (`simple` vs `english`). The hero corpus is on-call runbooks: command names, flags, hostnames, error codes, and mixed English prose.

Postgres `english` stems and drops stop words. That helps prose recall and hurts exact identifier matches such as `pg_promote` or `SQLSTATE`. `simple` tokenizes without stemming.

## Decision

Default `fts_language` to **`simple`**. Make it configurable in `cairn.yaml`. Changing it requires reindex, same as embedding fingerprint changes. Document the tradeoff.

## Consequences

- Identifier search stays predictable.
- English prose relies more on vector retrieval and RRF, which is the intended hybrid design.
- Operators with prose-heavy corpora can switch to `english` and reindex.
