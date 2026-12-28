# Cairn

[![CI](https://github.com/mojtaba-esk/cairn/actions/workflows/pr.yml/badge.svg?branch=main)](https://github.com/mojtaba-esk/cairn/actions/workflows/pr.yml)
[![Nightly](https://github.com/mojtaba-esk/cairn/actions/workflows/nightly.yml/badge.svg)](https://github.com/mojtaba-esk/cairn/actions/workflows/nightly.yml)
[![Demo eval gate](https://img.shields.io/endpoint?url=https%3A%2F%2Fraw.githubusercontent.com%2Fmojtaba-esk%2Fcairn%2Fmain%2Feval%2Fbadge.json)](docs/eval.md)
[![Coverage](https://img.shields.io/endpoint?url=https%3A%2F%2Fraw.githubusercontent.com%2Fmojtaba-esk%2Fcairn%2Fmain%2Feval%2Fcoverage.json)](docs/eval.md)
[![Go](https://img.shields.io/github/go-mod/go-version/mojtaba-esk/cairn)](go.mod)
[![License](https://img.shields.io/github/license/mojtaba-esk/cairn)](LICENSE)

**RAG you can trust. Citations in, regressions out.**

Cairn is a single-binary RAG server with a built-in eval gate. Ingest runbooks and internal docs, ask a question, and get an answer with source citations. `cairn eval` measures retrieval and citation quality and fails CI when they regress.

Status: **v0.x**. The HTTP API and golden-set format can still change. See [docs/ROADMAP.md](docs/ROADMAP.md).

## Quickstart

Requirements: Docker and Go 1.27+.

```bash
docker compose -f deploy/docker-compose.yml up -d postgres
make build
export CAIRN_DATABASE_URL=postgres://cairn:cairn@localhost:5433/cairn?sslmode=disable
./bin/cairn migrate up
./bin/cairn ingest examples/runbooks
./bin/cairn ask "How do I fail over the payments database?"
```

Compose publishes Postgres on host port 5433. Default providers are `fake`, so this path needs no API keys. Fake answers are extractive. Point `chat` at a real model when you want prose.

`make demo` runs the same corpus, then shows a healthy eval passing and a degraded retriever failing the gate. It uses `--config eval/ci.yaml` and the isolated `cairn_ci` database.

If migrate reports an embedding dimension mismatch, run `cairn doctor`, then `cairn reindex`, and ingest again.

## Ask from the console or browser

```bash
./bin/cairn console
./bin/cairn web
```

`cairn ingest` and `cairn ask` stay the default one-shot CLI. `cairn console` keeps a terminal session. `cairn web` serves `http://127.0.0.1:8080/ui`. `cairn serve` stays API-only unless you pass `--ui`.

In the web chat, Enter asks, Up arrow recalls the latest prompt, follow-up questions keep the current chat, New chat starts over, and Stop or Escape cancels. The top bar selects chat provider and model. A walkthrough is in [docs/console.md](docs/console.md).

![Cairn web chat answering a runbook question with citations](docs/assets/web-ui.example_01.png)

![Cairn web chat follow-up with citations](docs/assets/web-ui.example_02.png)

## Configure a chat model

Cairn reads `cairn.yaml`, then `CAIRN_*` overrides. Put API keys in the environment. Anthropic and OpenCode are chat-only, so keep a separate `embed` provider. Changing the embedding model or dimension needs `cairn reindex` and a fresh ingest. Changing the chat model does not.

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
```

Set `base_url` to another Chat Completions server when needed.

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
```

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
```

OpenCode Go uses `https://opencode.ai/inference/go/openai/v1`.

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

More keys are in [docs/configuration.md](docs/configuration.md). Cairn sends no telemetry.

## Why Cairn

- One binary and Postgres with pgvector
- Hybrid retrieval: vector search, full-text search, and Reciprocal Rank Fusion
- Answers cite path, heading, and lines, or abstain
- Works offline with Ollama or an OpenAI-compatible endpoint
- Eval is part of the product: golden YAML, deterministic metrics, and a pass/warn/fail gate

## How the hub works

CLI, HTTP, and MCP all open `internal/app`. SQL lives in `internal/store`.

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

Detailed charts:

- [Architecture](docs/architecture.md)
- [Ingest](docs/ingest.md)
- [Eval](docs/eval.md)
- [Snapshots](docs/snapshots.md)

Published scale numbers are in [docs/performance.md](docs/performance.md). They come from `scripts/scale.sh` and `scripts/dbsize.sh`.

## Docs

Start: [Quickstart](docs/quickstart.md) · [Console and web](docs/console.md) · [Install](docs/install.md) · [Configuration](docs/configuration.md)

Operate: [Ingest](docs/ingest.md) · [Eval](docs/eval.md) · [Golden sets](docs/golden-set.md) · [Snapshots](docs/snapshots.md) · [Backup](docs/backup.md) · [Troubleshooting](docs/troubleshooting.md) · [Security](docs/security.md)

More: [Why Cairn](docs/why.md) · [Architecture](docs/architecture.md) · [GitHub Action](docs/action.md) · [Interop](docs/interop.md) · [FAQ](docs/faq.md) · [Roadmap](docs/ROADMAP.md) · [Contributing](CONTRIBUTING.md)

## License

Apache-2.0. See [LICENSE](LICENSE).
