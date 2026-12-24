# Cairn

**RAG you can trust. Citations in, regressions out.**

Cairn is a single-binary, self-hosted RAG server with a built-in eval gate. Teams ingest runbooks, postmortems, and internal docs, ask questions, and get cited answers. After every change, `cairn eval` measures retrieval and citation quality and fails CI on regression.

Other self-hosted RAG tools focus on connectors, agents, or a chat UI. Eval libraries such as Ragas, DeepEval, and promptfoo sit beside the server. Cairn keeps a small operable server and a deterministic eval gate in one project.

Status: **v0.x**. The HTTP API and golden-set format can still change. See [docs/ROADMAP.md](docs/ROADMAP.md).

## Quickstart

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

## Operator surfaces

`cairn ingest` and `cairn ask` stay the default one-shot CLI.

```bash
./bin/cairn ingest examples/runbooks
./bin/cairn ask "How do I fail over the payments database?"
./bin/cairn console
./bin/cairn web
```

| Surface | Use it for |
|---|---|
| `cairn ingest` / `cairn ask` | Scripts, CI, and one question at a time |
| `cairn console` | An interactive terminal session with follow-up history |
| `cairn web` | The browser chat at `http://127.0.0.1:8080/ui` |

`cairn serve` stays API-only unless you pass `--ui` or set `server.ui_enabled`. A console walkthrough is in [docs/console.md](docs/console.md).

### Web chat

Start `cairn web`, ingest a corpus, then ask in the browser. Enter asks. Up arrow recalls the latest prompt. Follow-up questions keep the current chat. New chat starts over. Stop or Escape cancels a request. The top bar selects chat provider and model. The library panel lists sources, last eval, and an optional API key.

The first screenshot is a cited answer. The second is a follow-up in the same chat, with citation cards and the retrieved passages.

![Cairn web chat showing a cited answer and source cards](docs/assets/web-ui.example_01.png)

![Cairn web chat follow-up with citations and retrieved passages](docs/assets/web-ui.example_02.png)

## Configure a chat model

Cairn reads `cairn.yaml`, then `CAIRN_*` environment overrides. Put API keys in the environment, not in git. Embeddings stay on a separate `embed` provider: Anthropic and OpenCode are chat-only here. After you change an embedding model or dimension, run `cairn reindex` and ingest again. Chat model changes do not require a reindex. The web UI can switch chat provider and model for each ask. Embeddings stay on the configured `embed` provider.

`cairn init --provider openai|anthropic|opencode|ollama` writes a starter file.

### OpenAI or any OpenAI-compatible server

```yaml
embed:
  provider: openai
  model: text-embedding-3-small
  dim: 1536
  base_url: https://api.openai.com/v1
chat:
  provider: openai
  model: gpt-4o-mini
  base_url: https://api.openai.com/v1
```

```bash
export CAIRN_CHAT_API_KEY=...   # or OPENAI_API_KEY
export CAIRN_EMBED_API_KEY=...  # or OPENAI_API_KEY
./bin/cairn doctor
./bin/cairn ask "How do I fail over the payments database?"
```

Point `base_url` at another Chat Completions server, including DeepSeek or a local gateway. Cairn posts `/chat/completions` and retries with `max_completion_tokens` when a model rejects `max_tokens`.

### Anthropic

```yaml
embed:
  provider: ollama
  model: nomic-embed-text
  dim: 768
  base_url: http://127.0.0.1:11434
chat:
  provider: anthropic
  model: claude-sonnet-4-5
```

```bash
export CAIRN_CHAT_API_KEY=...   # or ANTHROPIC_API_KEY
./bin/cairn doctor
```

Optional `chat.base_url` overrides the official Anthropic host.

### OpenCode

```yaml
embed:
  provider: ollama
  model: nomic-embed-text
  dim: 768
  base_url: http://127.0.0.1:11434
chat:
  provider: opencode
  model: glm-5.3-flash
  base_url: https://opencode.ai/inference/openai/v1
```

```bash
export CAIRN_CHAT_API_KEY=...   # or OPENCODE_API_KEY
./bin/cairn doctor
```

OpenCode Console is OpenAI-compatible at `https://opencode.ai/inference/openai/v1`. For OpenCode Go, set:

```yaml
chat:
  provider: opencode
  model: glm-5.3-flash
  base_url: https://opencode.ai/inference/go/openai/v1
```

Cairn sends a stable `x-opencode-session` header. Paid Console models need account credit. Free Console models are for the OpenCode client. Keep the same embedder as the current index.

### Ollama

```yaml
embed:
  provider: ollama
  model: nomic-embed-text
  dim: 768
  base_url: http://127.0.0.1:11434
chat:
  provider: ollama
  model: qwen3:8b
  base_url: http://127.0.0.1:11434
```

More keys are listed in [docs/configuration.md](docs/configuration.md). Cairn sends no telemetry. Outbound calls go only to configured providers.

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
- Providers: fake, OpenAI-compatible, Ollama, Anthropic chat, OpenCode chat
- `cairn eval run|diff|gate|export|import|synthesize|review|report|history|badge|flake|calibrate|explain`
- `cairn capture` for bounded incident snapshots; `cairn doctor` and `cairn init` for first-run setup; `cairn audit` for ingest/admin events
- Chat surfaces for follow-up questions: `cairn console` and `cairn web`

## How the hub works

Cairn is one process. CLI commands, the HTTP server, and MCP all open `internal/app`. SQL lives in `internal/store`. Providers never import the store. Retrieve never imports generate.

```mermaid
flowchart TB
  subgraph surfaces ["Operator surfaces"]
    CLI["CLI: ingest, ask, eval"]
    Console["console"]
    Web["web, HTTP API, MCP"]
  end

  subgraph hub ["Cairn process"]
    App["app use-cases"]
    Ingest["ingest and chunk"]
    Retrieve["hybrid retrieve"]
    Generate["cited generate"]
    Eval["eval gate"]
    Capture["capture snapshot"]
  end

  subgraph backends ["Backends"]
    PG[("Postgres and pgvector")]
    Embed["embed provider"]
    Chat["chat provider"]
  end

  CLI --> App
  Console --> App
  Web --> App
  App --> Ingest
  App --> Retrieve
  App --> Generate
  App --> Eval
  App --> Capture
  Ingest --> Embed
  Ingest --> PG
  Retrieve --> Embed
  Retrieve --> PG
  Generate --> Retrieve
  Generate --> Chat
  Eval --> Ingest
  Eval --> Generate
  Capture --> Ingest
```

Detailed charts live on the matching pages:

- [Architecture](docs/architecture.md): surfaces, boot, search and ask, stored tables
- [Ingest](docs/ingest.md): walk, hash skip, chunk, embed, replace
- [Eval](docs/eval.md): golden set, record/replay, gate
- [Snapshots](docs/snapshots.md): capture, redact, optional ingest

## Benchmarks

Published scale and profile numbers live in [docs/performance.md](docs/performance.md) and [docs/results](docs/results/README.md). They come from `scripts/scale.sh`, `scripts/dbsize.sh`, and the pprof capture on the named workstation. `make bench` writes `bench.txt`. Do not copy numbers into docs unless they come from those scripts.

## Docs

Start here:

- [Quickstart](docs/quickstart.md)
- [Console and web walkthrough](docs/console.md)
- [Install](docs/install.md)
- [Configuration](docs/configuration.md)
- [Architecture](docs/architecture.md)

Operate:

- [Ingest](docs/ingest.md)
- [Eval guide](docs/eval.md)
- [Golden sets](docs/golden-set.md)
- [Snapshots](docs/snapshots.md)
- [Backup](docs/backup.md)
- [Upgrade](docs/upgrade.md)
- [Operator errors](docs/errors.md)
- [Troubleshooting](docs/troubleshooting.md)
- [Security](docs/security.md)
- [GitHub Action](docs/action.md)
- [Starter](examples/starter/README.md)

Reference:

- [Why Cairn](docs/why.md)
- [Interop](docs/interop.md)
- [Performance](docs/performance.md)
- [Results](docs/results/README.md)
- [Demo transcript](docs/results/demo-transcript.txt)
- [Observability](docs/observability.md)
- [Prompt injection](docs/prompt-injection.md)
- [Threat model](docs/threat-model.md)
- [Failure modes](docs/failure-modes.md)
- [FAQ](docs/faq.md)
- [Roadmap](docs/ROADMAP.md)
- [Contributing](CONTRIBUTING.md)

## License

Apache-2.0. See [LICENSE](LICENSE).
