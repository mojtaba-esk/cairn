# ADR 0003: SQL access

- **Status:** Accepted
- **Date:** 2026-12-20

## Context

The brief allows hand-written SQL or sqlc, and forbids a heavy ORM. The schema is small: sources, documents, chunks, ingest runs, later API keys. Queries include pgvector distance operators and `tsvector` ranking, which code generators handle unevenly.

## Decision

Use **hand-written SQL with pgx/v5**. No ORM. No sqlc in v0.1.

Repositories live in `internal/store`. SQL is visible in `.sql` files or adjacent string constants, reviewed like any other code. Integration tests run against real Postgres.

## Consequences

- Reviewers can read every query.
- We own scanning and null handling; tests must cover them.
- sqlc can be reconsidered if the query surface grows past what is comfortable to maintain by hand.
