# Architecture

`cmd/cairn` is a thin CLI. Use-cases live in `internal/app`. SQL lives in `internal/store`. Providers never import the store. Retrieve never imports generate.

The [README](../README.md#how-the-hub-works) keeps one overview diagram. This page is the detailed map of surfaces, boot, search and ask, and stored tables. Pipeline charts live on [ingest](ingest.md), [eval](eval.md), and [snapshots](snapshots.md).

Cairn is one process. CLI commands, the HTTP server, and MCP all open `internal/app`. Outbound network calls go to the configured embed/chat providers, Git clone targets, and optional capture sources.

The default operator surface is the one-shot CLI. `cairn console` is an interactive prompt over the same ingest/search/ask use-cases. `cairn serve` exposes REST/SSE, `/mcp`, and OpenAI-compatible `/v1/chat/completions`. `cairn web` and `cairn serve --ui` also serve the `/ui` chat page. `cairn mcp` is the same read-only MCP server over stdio. `cairn capture` writes a bounded snapshot; it does not stream live telemetry into the index.

## System map

```mermaid
flowchart TB
  subgraph surfaces [Operator and client surfaces]
    CLI["CLI default: cairn ingest, cairn ask, and the other one-shot commands"]
    Console["cairn console: interactive ask, search, ingest"]
    HTTP["cairn serve or cairn web: REST, SSE, /mcp, optional /ui"]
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
    Chat["chat: fake, openai, ollama, anthropic, opencode"]
    Cassette["eval/cassettes record or replay"]
    Files["local dirs, Git clones, snapshot Markdown"]
    Live["logs, Compose, kubectl, journalctl, Prometheus"]
  end

  CLI --> CFG
  Console --> CFG
  HTTP --> CFG
  MCPStdio --> CFG
  CFG --> Open --> Migrate --> PG
  CLI --> Capture
  CLI --> Doctor
  CLI --> Eval
  Console --> Ingest
  Console --> Search
  Console --> Ask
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

## Boot and config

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

`cairn serve` applies migrations on start and interrupts leftover ingest runs. `/readyz` pings Postgres and checks embedding dimension. Auth is off by default. The default listen address is `127.0.0.1:8080`. When `auth.enabled` is true, bearer keys are SHA-256 hashed, compared in constant time, scoped to `read` / `ingest` / `admin`, and rate-limited per key. `/healthz` and `/readyz` skip auth. `/metrics` skips auth only when auth is disabled. The `/ui` shell is public; `/ui/last-eval` still needs `read`. HTTP directory ingest is limited to `ingest.allowed_roots`.

## Search and ask

Search optionally rewrites the query, embeds it, runs vector and FTS over `candidate_k`, fuses with weighted RRF, optionally expands the query from retrieved headings, promotes combined heading and body overlap, prefers the chunk inside each heading that matches the asked identifiers, promotes documents that contain those identifiers, then selects across documents and packs to the token budget. When the question names an identifier, FTS searches that identifier.

Ask abstains when retrieval is empty or coverage/score is too low. Otherwise it generates, parses `[n]` citations, and returns structured citations. Follow-up questions can send prior turns in an optional `history` array.

```mermaid
flowchart TB
  Q["question from CLI ask, POST /v1/ask, MCP ask, OpenAI chat last user message, or eval case"] --> FP{"indexed fingerprint matches current embedder?"}
  FP -->|no| Err["error: run cairn reindex"]
  FP -->|yes| Rewrite{"retrieve.rewrite?"}
  Rewrite -->|yes| QRewrite["chat rewrite of the search query"]
  Rewrite -->|no| QEmbed["embed the query"]
  QRewrite --> QEmbed["embed the rewritten query"]
  QEmbed --> Vec["SearchVector HNSW cosine, fetch candidate_k * 4, ef_search"]
  QEmbed --> FTS["SearchFTS path+heading+body+identifier aliases, OR tsquery, fetch candidate_k * 4"]
  Vec --> RRF["Weighted RRF, vector_weight 1, fts_weight 0.75"]
  FTS --> RRF
  RRF --> Div["diversity cap per document, drop near-duplicates"]
  Div --> Cand["keep candidate_k"]
  Cand --> Exp{"retrieve.expand?"}
  Exp -->|yes| ExpQ["add heading and identifier terms, retrieve again, fuse"]
  Exp -->|no| Head{"retrieve.heading_rank?"}
  ExpQ --> Head
  Head -->|yes| Sib["add sibling chunks, promote heading and body overlap inside each document using per-document IDF"]
  Head -->|no| Fact["prefer the matching chunk inside each heading"]
  Sib --> Fact
  Fact --> Promo["promote documents that contain the asked identifier"]
  Promo --> TopK["select across documents, at most two headings per document"]
  TopK --> Pack["pack until retrieve.token_budget"]
  Pack --> Parent{"retrieve.parent_section?"}
  Parent -->|yes| Expand["expand the matching heading section, pack again"]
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
  Cite --> Unknown{"model said it does not know based on the indexed sources?"}
  Unknown -->|yes| NoLLM
  Unknown -->|no| Out["answer + structured citations"]
```

`POST /v1/search` stops at ranked hits. `POST /v1/ask` with `stream: true` uses SSE. Optional `provider` and `model` on ask select a chat backend for that request. Embeddings stay on the configured embedder. `/v1/chat/completions` routes only the last user message into ask and returns citations in `cairn_citations` / `cairn_abstained`. MCP exposes read-only `search`, `ask`, `list_sources`, `get_chunk`, and `cairn://doc/{path}` resources.

## Stored data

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

## Operator loops

`cairn demo` ingests `examples/runbooks`, asks the failover question, gates a healthy run, then swaps in a mismatched fake embedder so the same gate fails. `make eval` and `make demo` use `eval/ci.yaml` and recreate `cairn_ci` so leftover sources cannot change the published gate.

```mermaid
flowchart TB
  Init["cairn init writes cairn.yaml"] --> Doctor["cairn doctor"]
  Doctor --> Serve["cairn serve, console, web, or CLI ingest/ask"]
  ReindexCmd["cairn reindex clears chunks and resets dim"] --> IngestAgain["ingest again"]
  AuditCmd["cairn audit prints recent events"]
  Backup["scripts/backup.sh and restore.sh dump Postgres"]
```
