# Cairn

**RAG you can trust. Citations in, regressions out.**

Cairn is a single-binary, self-hosted RAG server with a built-in eval gate. Teams ingest runbooks, postmortems, and internal docs, ask questions, and get cited answers. After every change, `cairn eval` measures retrieval and citation quality and fails CI on regression.

Other self-hosted RAG tools focus on connectors, agents, or a chat UI. Eval libraries such as Ragas, DeepEval, and promptfoo sit beside the server. Cairn keeps a small operable server and a deterministic eval gate in one project.

Status: **v0.x**. The HTTP API and golden-set format can still change. See [docs/ROADMAP.md](docs/ROADMAP.md).

## 60-second quickstart

Requirements: Docker, Go 1.27+.

```bash
docker compose -f deploy/docker-compose.yml up -d postgres
make build
export CAIRN_DATABASE_URL=postgres://cairn:cairn@localhost:5433/cairn?sslmode=disable
# Compose publishes Postgres on host port 5433 so it does not collide with a local Postgres on 5432.
./bin/cairn migrate up
./bin/cairn demo
```

The demo ingests `examples/runbooks`, asks “How do I fail over the payments database?”, runs a healthy eval, then re-runs with a degraded retriever. The healthy gate passes. The degraded gate fails with a readable diff.

`make demo` does the same after starting Postgres.

## Why Cairn

- One binary and Postgres with pgvector. No separate vector database.
- Hybrid retrieval: HNSW cosine search, Postgres full-text search, Reciprocal Rank Fusion.
- Answers cite source path, heading, and line range. Abstain instead of guessing.
- Offline-capable with Ollama or any OpenAI-compatible endpoint. Fake providers for CI.
- Eval is a product feature: golden YAML, deterministic metrics, record/replay, pass/warn/fail gate.

The most important test is the degraded-retriever suite: the same golden set is run against shuffled results, `top_k=1`, a wrong embedding fingerprint, tiny chunks, and disabled retrieval. The gate must fail.

## Honest comparison

Checked against each project's public README on 2026-12-20.

| Project | What it does well | Cairn's difference |
|---|---|---|
| [RAGFlow](https://github.com/infiniflow/ragflow) | Deep document understanding, templates, agentic retrieval, many formats | Cairn stays a small Go server and gates retrieval quality in CI |
| [Dify](https://github.com/langgenius/dify) | Visual workflows, agents, knowledge pipelines, hosted option | Cairn has no web UI; the product surface is CLI, API, and eval |
| [AnythingLLM](https://github.com/Mintplex-Labs/anything-llm) | All-in-one desktop/Docker chat, agents, many providers | Cairn does not ship a chat app or multi-user workspace |
| [Onyx](https://github.com/onyx-dot-app/onyx) | 50+ connectors, permissions, agents, self-host | Cairn indexes files and Git, not a connector zoo |
| [R2R](https://github.com/SciPhi-AI/R2R) | RAG API, hybrid search, knowledge graphs, agentic research | Cairn's differentiator is the built-in CI eval gate |
| [pgEdge RAG Server](https://github.com/pgEdge/pgedge-rag-server) | Go RAG API on Postgres/pgvector, hybrid search, SSE | Cairn adds ingest of docs/Git plus a first-class eval gate |
| [WeKnora](https://github.com/Tencent/WeKnora) | Knowledge framework with RAG, agents, wiki, many sources | Cairn is narrower: cited answers and regression tests |
| [Ragas](https://github.com/vibrantlabsai/ragas) | Python metrics and test-set generation for LLM apps | Cairn is the server plus a deterministic gate; export exists for Ragas |
| [DeepEval](https://github.com/confident-ai/deepeval) | Python LLM evals and unit-test style assertions | Cairn gates retrieval/citation metrics without requiring Python |
| [promptfoo](https://github.com/promptfoo/promptfoo) | Prompt/model evals and red teaming | Cairn evaluates this RAG server's own retrieval and citations |

## Features

- Ingest Markdown, text, HTML, text PDFs, directories, and Git URLs with SSRF checks
- Heading-aware chunks with citation metadata
- REST API (OpenAPI 3.1), SSE, optional hashed API keys
- Providers: fake, OpenAI-compatible, Ollama, Anthropic chat
- `cairn eval run|diff|gate|export`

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

`make bench` writes `bench.txt`. Do not copy numbers into docs unless they come from that script on a named machine.

## Docs

- [Quickstart](docs/quickstart.md)
- [Eval guide](docs/eval.md)
- [Configuration](docs/configuration.md)
- [Security](docs/security.md)
- [Failure modes](docs/failure-modes.md)
- [Roadmap](docs/ROADMAP.md)
- [Contributing](CONTRIBUTING.md)

## License

Apache-2.0. See [LICENSE](LICENSE).
