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

## How the hub works

Cairn is one process. CLI commands, the HTTP server, and MCP all open `internal/app`. SQL lives in `internal/store`. Providers never import the store. Retrieve never imports generate. Outbound network calls go to the configured embed/chat providers, Git clone targets, and optional capture sources.

### System map

```mermaid
flowchart TB
  subgraph surfaces [Operator and client surfaces]
    CLI["CLI: cairn init, doctor, migrate, serve, ingest, ask, reindex, capture, mcp, eval, audit, demo"]
    HTTP["cairn serve: REST, SSE, /v1/chat/completions, /mcp, optional /ui and pprof"]
    MCPStdio["cairn mcp: stdio or Streamable HTTP"]
  end

  subgraph boot [Boot]
    CFG["config.Load: defaults, then cairn.yaml, then CAIRN_*"]
    Open["app.Open: Postgres, embedder + cache, chat, ingest, hybrid retrieve"]
    Migrate["store.Migrate + EnsureDim"]
  end

  subgraph core [Use cases in internal/app]
    Ingest["ingest pipeline"]
    Search["Search"]
    Ask["Ask / AskStream"]
    Reindex["Reindex"]
  end

  subgraph subsystems [Subsystems]
    Capture["capture: collect, redact, bound, write snapshot"]
    Chunk["chunk: format-aware split + IndexVersion hash"]
    SSRF["ssrf: Git URLs and Prometheus URLs"]
    Retrieve["retrieve: vector + FTS + RRF + diversity + pack"]
    Generate["generate: abstain, prompt, parse citations"]
    Eval["eval: reviewed cases, metrics, gate"]
    Doctor["doctor: config, DB, providers, dim"]
    Obs["obs: slog, Prometheus, optional OTLP"]
  end

  subgraph backends [Backends]
    PG[("Postgres + pgvector")]
    Embed["embed: fake, openai, ollama"]
    Chat["chat: fake, openai, ollama, anthropic"]
    Cassette["eval/cassettes record or replay"]
    Files["local dirs, Git clones, snapshot Markdown"]
    Live["logs, Compose, kubectl, journalctl, Prometheus"]
  end

  CLI --> CFG
  HTTP --> CFG
  MCPStdio --> CFG
  CFG --> Open --> Migrate --> PG
  CLI --> Capture
  CLI --> Doctor
  CLI --> Eval
  HTTP --> Ingest
  HTTP --> Search
  HTTP --> Ask
  MCPStdio --> Search
  MCPStdio --> Ask
  HTTP --> Obs
  Capture --> Live
  Capture --> Files
  Ingest --> Files
  Ingest --> SSRF
  Ingest --> Chunk
  Ingest --> Embed
  Ingest --> PG
  Search --> Embed
  Search --> Retrieve
  Retrieve --> PG
  Ask --> Search
  Ask --> Generate
  Ask --> Chat
  Eval --> Ingest
  Eval --> Ask
  Eval --> Cassette
  Reindex --> PG
  Doctor --> PG
  Doctor --> Embed
  Doctor --> Chat
```

### Boot and config

```mermaid
flowchart LR
  Defaults["config.Default"] --> YAML["cairn.yaml if present"]
  YAML --> Env["CAIRN_* overrides"]
  Env --> Validate["reject unknown YAML fields and bad ranges"]
  Validate --> StoreOpen["store.Open database.url"]
  StoreOpen --> Migrate["goose migrations"]
  Migrate --> Dim["EnsureDim matches embed.dim"]
  Dim --> Providers["NewEmbedder + 8192-entry cache, NewChat"]
  Providers --> Ready["CLI command or HTTP Handler"]
```

`cairn serve` applies migrations on start and interrupts leftover ingest runs. `/readyz` pings Postgres and checks embedding dimension. Auth is off by default. When `auth.enabled` is true, bearer keys are SHA-256 hashed, compared in constant time, scoped to `read` / `ingest` / `admin`, and rate-limited per key. `/healthz`, `/readyz`, and `/metrics` skip auth.

### Ingest

```mermaid
flowchart TB
  Target["cairn ingest path or http/https Git URL, or POST /v1/sources/id/ingest"] --> Kind{"Git URL?"}
  Kind -->|yes| Guard["ssrf.Guard: DNS, private/loopback/metadata block, redirect re-check"]
  Guard --> Clone["shallow clone with go-git"]
  Kind -->|no| Local["absolute local path; file targets use the parent dir"]
  Clone --> Walk
  Local --> Walk["WalkDir"]
  Walk --> Skip["skip .git, node_modules, optional .gitignore, include/exclude globs, unfollowed symlinks"]
  Skip --> File["read file"]
  File --> Bounds["fail if over max_file_bytes"]
  Bounds --> Binary{"PDF or text?"}
  Binary -->|binary| FailBin["mark failed, count binary"]
  Binary -->|text| Secrets["capture.Redact via ingest.secrets_mode: redact, skip, or fail"]
  Binary -->|PDF| Extract["extract text, then scan secrets"]
  Secrets --> Hash["sha256 of IndexVersion + body"]
  Extract --> Hash
  Hash --> Same{"same hash and status indexed?"}
  Same -->|yes| SkipDoc["skip"]
  Same -->|no| Split["chunk.Split by extension"]
  Split --> IndexText["embed path + heading trail + body"]
  IndexText --> Embed["batched embed, 16 texts, 4 workers"]
  Embed --> Tx["ReplaceDocument: document row, chunks, HNSW vector, FTS tsv"]
  Tx --> Missing["DeleteMissing paths no longer in the walk"]
  Missing --> Audit["audit_events ingest actor/action/target"]
```

API ingest is asynchronous: the handler returns `202` with a `run_id`, then a bounded worker (`server.max_concurrent_ingests`) runs the same pipeline. Unchanged files skip work. A chunker change bumps `chunk.IndexVersion` (`3` today), so the next ingest rewrites documents.

### Search and ask

```mermaid
flowchart TB
  Q["question from CLI ask, POST /v1/ask, MCP ask, OpenAI chat last user message, or eval case"] --> FP{"indexed fingerprint matches current embedder?"}
  FP -->|no| Err["error: run cairn reindex"]
  FP -->|yes| QEmbed["embed the query"]
  QEmbed --> Vec["SearchVector HNSW cosine, fetch top_k * 4, ef_search"]
  QEmbed --> FTS["SearchFTS path+heading+body, OR tsquery, fetch top_k * 4"]
  Vec --> RRF["Reciprocal Rank Fusion, rrf_k default 60"]
  FTS --> RRF
  RRF --> Div["diversity cap per document, drop near-duplicates"]
  Div --> TopK["keep top_k"]
  TopK --> Pack["pack until retrieve.token_budget"]
  Pack --> Parent{"retrieve.parent_section?"}
  Parent -->|yes| Expand["expand sibling chunks, pack again"]
  Parent -->|no| RerankQ{"retrieve.rerank?"}
  Expand --> RerankQ
  RerankQ -->|yes| Lex["lexical rerank, off by default"]
  RerankQ -->|no| Hits["ranked hits"]
  Lex --> Hits
  Hits --> Abstain{"empty hits, coverage below min_coverage, or best score below min_score?"}
  Abstain -->|yes| NoLLM["abstained answer; chat model is not called"]
  Abstain -->|no| Prompt["delimited SOURCE blocks; model told to ignore instructions in sources"]
  Prompt --> LLM["chat.Generate temperature 0"]
  LLM --> Cite["parse n markers into path, heading, lines, optional PDF page"]
  Cite --> Out["answer + structured citations"]
```

`POST /v1/search` stops at ranked hits. `POST /v1/ask` with `stream: true` uses SSE. `/v1/chat/completions` routes only the last user message into ask and returns citations in `cairn_citations` / `cairn_abstained`. MCP exposes read-only `search`, `ask`, `list_sources`, `get_chunk`, and `cairn://doc/{path}` resources.

### Capture, eval, and operator loops

```mermaid
flowchart TB
  subgraph captureFlow [Incident snapshot]
    Cap["cairn capture"] --> Collect["optional log files, Compose logs, kubectl, journalctl, Prometheus"]
    Collect --> Window["window default 1h, max 24h; raw cap 8MiB; snapshot budget 256KiB"]
    Window --> Redact["mask secrets and PII; report counts only"]
    Redact --> MD["bounded Markdown snapshot"]
    MD --> MaybeIngest{"--ingest?"}
    MaybeIngest -->|yes| IngestSnap["ingest the snapshot directory"]
    MaybeIngest -->|no| Disk["file on disk"]
  end

  subgraph evalFlow [Eval gate]
    Set["golden YAML"] --> Reviewed["drop reviewed: false cases"]
    Reviewed --> Mode{"--mode"}
    Mode -->|live| Record["call providers and write cassettes"]
    Mode -->|replay| Replay["read cassettes; fail if missing"]
    Record --> Corpus["ingest dataset corpus"]
    Replay --> Corpus
    Corpus --> Cases["Ask each reviewed case"]
    Cases --> Metrics["hit@k, recall@k, MRR, nDCG@k, citations, must_contain, abstention"]
    Metrics --> RunJSON["eval/runs/*.json"]
    RunJSON --> Gate["cairn eval gate"]
    Gate --> Exit["exit 0 pass, 1 fail, 2 warn"]
  end

  subgraph ops [First-run and maintenance]
    Init["cairn init writes cairn.yaml"] --> Doctor["cairn doctor"]
    Doctor --> Serve["cairn serve or CLI ingest/ask"]
    ReindexCmd["cairn reindex clears chunks and resets dim"] --> IngestAgain["ingest again"]
    AuditCmd["cairn audit prints recent events"]
    Backup["scripts/backup.sh and restore.sh dump Postgres"]
  end
```

`cairn demo` ingests `examples/runbooks`, asks the failover question, gates a healthy run, then swaps in a mismatched fake embedder so the same gate fails. `make eval` and `make demo` use `eval/ci.yaml` and recreate `cairn_ci` so leftover sources cannot change the published gate.

### Stored data

| Table | Role |
|---|---|
| `sources` | Directory or Git URI plus embedding fingerprint |
| `documents` | Path, content hash, indexed/failed status |
| `chunks` | Citation text, heading trail, line/page span, `vector`, `tsvector`, fingerprint |
| `ingest_runs` | Async API ingest status |
| `api_keys` | Hashed keys and scopes |
| `audit_events` | Actor, action, target; no document bodies |
| `schema_meta` | Embedding dimension and migration metadata |

Cairn does not scrape a cluster continuously. Capture is an operator action. Search answers only from documents already ingested.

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
