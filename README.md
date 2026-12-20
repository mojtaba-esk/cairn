# Cairn

**RAG you can trust. Citations in, regressions out.**

Cairn is a single-binary, self-hosted RAG server with a built-in eval gate. Teams ingest runbooks, postmortems, and internal docs, ask questions, and get cited answers. After every change, `cairn eval` measures retrieval and citation quality and fails CI on regression.

Other self-hosted RAG tools focus on connectors, agents, or a chat UI. Eval libraries such as Ragas, DeepEval, and promptfoo sit beside the server. Cairn keeps a small operable server and a deterministic eval gate in one project.

Status: **v0.x**. The HTTP API and golden-set format can still change. See [docs/ROADMAP.md](docs/ROADMAP.md).

## 60-second quickstart

Requirements: Docker, Go 1.27+ on `PATH`.

```bash
docker compose -f deploy/docker-compose.yml up -d postgres
make build
export CAIRN_DATABASE_URL=postgres://cairn:cairn@localhost:5433/cairn?sslmode=disable
# Compose publishes Postgres on host port 5433 so it does not collide with a local Postgres on 5432.
./bin/cairn migrate up
./bin/cairn demo
```

`./bin/cairn demo` loads `cairn.yaml` when that file exists, because the CLI default is `--config cairn.yaml`. For the fake-provider demo, use `make demo`. `make demo` and `make eval` pass `--config eval/ci.yaml` and talk to the isolated `cairn_ci` database, so a developer Ollama config cannot change the gate.

If migrate fails because the stored embedding dimension does not match config, run `cairn doctor`, then `cairn reindex` and ingest again.

The demo ingests `examples/runbooks`, asks “How do I fail over the payments database?”, runs a healthy eval, then re-runs with a degraded retriever. The healthy gate passes. The degraded gate fails with a readable diff. Fake-chat answers are extractive and deterministic; they are not a production model.

Cairn sends no telemetry. Outbound calls go only to configured providers.

## Why Cairn

- One binary and Postgres with pgvector. No separate vector database.
- Hybrid retrieval: HNSW cosine search, Postgres full-text search, Reciprocal Rank Fusion.
- Answers cite source path, heading, and line range. Abstain instead of guessing.
- Offline-capable with Ollama or any OpenAI-compatible endpoint. Fake providers for CI.
- Eval is a product feature: golden YAML, deterministic metrics, record/replay, pass/warn/fail gate.

The most important test is the degraded-retriever suite: the same golden set is run against shuffled results, `top_k=1`, a wrong embedding fingerprint, tiny chunks, and disabled retrieval. The gate must fail.

## Features

- Ingest Markdown, text, HTML, text PDFs, Go, YAML/JSON/TOML, OpenAPI, RST/AsciiDoc, directories, and Git URLs with SSRF checks, `.gitignore`, and a secrets scan (`redact` / `skip` / `fail`)
- Heading-aware chunks with citation metadata
- REST API (OpenAPI 3.1), SSE, optional hashed API keys with read/ingest/admin scopes
- Read-only MCP (`cairn mcp`) and OpenAI-compatible `/v1/chat/completions`
- Providers: fake, OpenAI-compatible, Ollama, Anthropic chat
- `cairn eval run|diff|gate|export|import|synthesize|review|report|history|badge|flake|calibrate|explain`
- `cairn capture` for bounded incident snapshots; `cairn doctor` and `cairn init` for first-run setup; `cairn audit` for ingest/admin events

```mermaid
flowchart LR
  CLI[CLI] --> App[internal/app]
  API[REST/SSE] --> App
  App --> Ingest
  App --> Retrieve
  App --> Generate
  Ingest --> PG[(Postgres + pgvector)]
  Retrieve --> PG
  Eval[eval gate] --> App
```

## Benchmarks

Published scale and profile numbers live in [docs/performance.md](docs/performance.md) and [docs/results](docs/results/README.md). They come from `scripts/scale.sh`, `scripts/dbsize.sh`, and the pprof capture on the named workstation. `make bench` writes `bench.txt`. Do not copy numbers into docs unless they come from those scripts.

## Docs

- [Quickstart](docs/quickstart.md)
- [Install](docs/install.md)
- [Why Cairn](docs/why.md)
- [Eval guide](docs/eval.md)
- [GitHub Action](docs/action.md)
- [Starter](examples/starter/README.md)
- [Results](docs/results/README.md)
- [Celestia trial](docs/results/campaign-3-celestia/README.md)
- [Demo transcript](docs/results/demo-transcript.txt)
- [Golden sets](docs/golden-set.md)
- [Snapshots](docs/snapshots.md)
- [Interop](docs/interop.md)
- [Ingest](docs/ingest.md)
- [Backup](docs/backup.md)
- [Upgrade](docs/upgrade.md)
- [Operator errors](docs/errors.md)
- [Performance](docs/performance.md)
- [Configuration](docs/configuration.md)
- [Security](docs/security.md)
- [Failure modes](docs/failure-modes.md)
- [Troubleshooting](docs/troubleshooting.md)
- [Architecture](docs/architecture.md)
- [Observability](docs/observability.md)
- [Prompt injection](docs/prompt-injection.md)
- [Threat model](docs/threat-model.md)
- [FAQ](docs/faq.md)
- [Roadmap](docs/ROADMAP.md)
- [Contributing](CONTRIBUTING.md)

## License

Apache-2.0. See [LICENSE](LICENSE).
