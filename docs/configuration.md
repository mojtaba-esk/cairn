# Configuration

Cairn loads `cairn.yaml` if present, then applies `CAIRN_*` environment overrides. Unknown YAML fields are rejected.

Secrets belong in environment variables: `CAIRN_EMBED_API_KEY`, `CAIRN_CHAT_API_KEY`, `CAIRN_AUTH_KEYS`.

| Key | Default | Notes |
|---|---|---|
| `database.url` | `postgres://cairn:cairn@localhost:5433/cairn?sslmode=disable` | Matches Compose host port 5433. Override with `CAIRN_DATABASE_URL`. |
| `embed.provider` | `fake` | `fake`, `openai`, `ollama` |
| `embed.dim` | `384` | Must be 1..2000 |
| `chat.provider` | `fake` | `fake`, `openai`, `ollama`, `anthropic` |
| `retrieve.top_k` | `5` | |
| `retrieve.diversity_cap` | `6` | Max chunks kept per document after fusion |
| `retrieve.rrf_k` | `60` | |
| `retrieve.fts_language` | `simple` | |
| `retrieve.min_score` | `0.01` | Fused RRF score floor |
| `retrieve.min_coverage` | `0.25` | Query-token coverage floor |
| `chunk.max_tokens` | `256` | Approximate tokens |
| `auth.enabled` | `false` | Static bearer keys, hashed at rest |
| `eval.cassette_dir` | `eval/cassettes` | |

`cairn init` writes a starter file.

Changing embedding provider, model, or dimension requires `cairn reindex` and a fresh ingest.
