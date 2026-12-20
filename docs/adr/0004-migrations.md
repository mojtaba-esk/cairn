# ADR 0004: Database migrations

- **Status:** Accepted
- **Date:** 2026-12-20

## Context

The brief requires embedded migrations run by `cairn migrate`, using a well-maintained tool. Candidates checked on 2026-12-20:

| Tool | Latest | Notes |
|---|---|---|
| pressly/goose | v3.30.2 (2026-11-25) | Embeddable, transactional SQL by default, up/down, library API |
| golang-migrate | v4.20.1 | Widely used; dirty-state recovery is manual; no implicit transaction wrap |
| Atlas | v1.4.0 | Strong lint/drift features; heavier than this project needs |

## Decision

Use **goose v3** as a library. Migration SQL is embedded with `embed`. `cairn migrate up|status` is the operator interface. Down migrations exist so tests can assert up/down.

## Consequences

- Failed transactional migrations roll back cleanly.
- Concurrent index builds that cannot run in a transaction will use goose’s no-transaction annotation.
- Operators do not need a separate migrate binary.
