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
| `ingest.respect_gitignore` | `true` | Skip paths matched by `.gitignore` files under the ingest root |
| `ingest.secrets_mode` | `redact` | `redact`, `skip`, or `fail` when the capture redactor finds secrets. Override with `CAIRN_INGEST_SECRETS_MODE` |
| `ingest.include` | docs, Go, YAML/JSON/TOML, RST/AsciiDoc | See [ingest](ingest.md) |
| `server.ui_enabled` | `false` | Serves the read-only `/ui` debug page |
| `obs.pprof_enabled` | `false` | Serves `/debug/pprof/` when true |
| `auth.enabled` | `false` | Static bearer keys, hashed at rest |
| `auth.keys` | `[]` | Legacy keys; treated as `admin` |
| `auth.scoped_keys` | `[]` | `{key, scopes}` with `read`, `ingest`, or `admin` |
| `eval.cassette_dir` | `eval/cassettes` | |

`cairn init` writes a starter file.

Changing embedding provider, model, or dimension requires `cairn reindex` and a fresh ingest.
