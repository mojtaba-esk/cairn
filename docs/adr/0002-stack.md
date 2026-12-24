# ADR 0002: Core stack

- **Status:** Accepted
- **Date:** 2026-12-20

## Context

The brief requires the latest stable Go, standard-library HTTP, pgx, slog, and pinned dependencies. Versions below were checked against upstream release pages on 2026-12-20. Each version is re-checked and pinned in `go.mod` at the moment the dependency is first added. This ADR does not freeze versions forever.

## Decision

| Concern | Choice | Version checked 2026-12-20 | Why |
|---|---|---|---|
| Language | Go | 1.27.5 latest patch; `go 1.27.0` in `go.mod` | Current stable line. 1.25 is EOL. |
| Module | `github.com/mojtaba-esk/cairn` | — | As specified in the brief |
| HTTP | `net/http` ServeMux | stdlib | Brief: no framework |
| CLI | cobra | v1.10.2 | Nested `eval` commands; see ADR 0007 |
| DB driver | pgx/v5 + pgxpool | v5.13.0 | Brief; native Postgres types |
| Vectors | pgvector + pgvector-go | pgvector 1.0.0; pgvector-go v0.4.1 | HNSW cosine; `vector` max 2000 dimensions |
| Postgres | 16+ | compose image `pgvector/pgvector:pg16` | Brief minimum |
| Config YAML | `go.yaml.in/yaml/v4` | v4.0.0 | Maintained successor to archived go-yaml |
| Logging | `log/slog` | stdlib | Brief |
| Markdown | goldmark | v2.2.0 | Brief; v2 dropped Go 1.25 |
| HTML | `golang.org/x/net/html` | pin at M2 | Brief |
| Metrics | Prometheus client | pin at M2 | `/metrics` |
| Tracing | OpenTelemetry Go SDK | pin at M2 | OTLP off by default |
| Lint | golangci-lint | v2.16.0 | Brief linter set |
| Integration tests | testcontainers-go postgres module | v0.45.0 | Real pgvector in CI |
| OpenAPI tests | kin-openapi | v0.154.0 | OpenAPI 3.1 request/response validation |
| Anthropic chat | `anthropic-sdk-go` | v2.25.0 | Official SDK; chat only |
| OpenAI-compatible + Ollama + OpenCode | thin `net/http` clients | — | Avoid a vendor SDK for a compatible subset. OpenCode uses Chat Completions |

Prefer the standard library when it is good enough. OpenAI-compatible embeddings and chat are a small JSON HTTP surface; a thin client keeps retries, timeouts, and cassette recording under our control.

## Consequences

- Contributors need Go 1.27. The current workspace host has Go 1.25.7, which cannot be the build toolchain.
- kin-openapi v0.154.0 requires Go 1.26+, which 1.27 satisfies.
- `vector(N)` with N > 2000 is rejected until a later ADR considers `halfvec`.
- Every new dependency still needs a one-line justification in an ADR or PR.
