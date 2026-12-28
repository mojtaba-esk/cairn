# Configuration

Cairn loads `cairn.yaml` if present, then applies `CAIRN_*` environment overrides. Unknown YAML fields are rejected.

Secrets belong in environment variables: `CAIRN_EMBED_API_KEY`, `CAIRN_CHAT_API_KEY`, `CAIRN_AUTH_KEYS`. If a chat or embed key is empty, Cairn also reads `OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, or `OPENCODE_API_KEY` for the matching provider. `CAIRN_*` wins.

Other `CAIRN_*` overrides include `CAIRN_DATABASE_URL`, `CAIRN_EMBED_PROVIDER`, `CAIRN_EMBED_MODEL`, `CAIRN_EMBED_DIM`, `CAIRN_EMBED_BASE_URL`, `CAIRN_CHAT_PROVIDER`, `CAIRN_CHAT_MODEL`, `CAIRN_CHAT_BASE_URL`, `CAIRN_SERVER_ADDR`, `CAIRN_OBS_LEVEL`, `CAIRN_OTLP_ENDPOINT`, and `CAIRN_INGEST_SECRETS_MODE`.

| Key | Default | Notes |
|---|---|---|
| `database.url` | `postgres://cairn:cairn@localhost:5433/cairn?sslmode=disable` | Matches Compose host port 5433. Override with `CAIRN_DATABASE_URL`. |
| `embed.provider` | `fake` | `fake`, `openai`, `ollama` |
| `embed.dim` | `384` | Must be 1..2000 |
| `chat.provider` | `fake` | `fake`, `openai`, `ollama`, `anthropic`, `opencode` |
| `retrieve.top_k` | `5` | |
| `retrieve.diversity_cap` | `6` | Max chunks kept per document in the candidate pool. The final `top_k` list keeps at most two headings per document, prefers one heading from each document first, and reserves one slot for the second heading of the top document when `top_k` is at least 4 |
| `retrieve.rrf_k` | `60` | |
| `retrieve.fts_language` | `simple` | |
| `retrieve.min_score` | `0.01` | Fused RRF score floor. Hybrid rank-1 on one list is about `1/61 ≈ 0.0164`, so this default does not drop that hit. Raising it above ~0.016 abstains on otherwise usable retrievals. |
| `retrieve.min_coverage` | `0.25` | Query-token coverage floor |
| `retrieve.token_budget` | `1800` | Ask context budget |
| `retrieve.ef_search` | `40` | pgvector HNSW `ef_search` |
| `retrieve.rerank` | `false` | Lexical rerank; experiments did not adopt it as a default |
| `retrieve.parent_section` | `false` | Opt-in expansion of the matching heading section |
| `retrieve.candidate_k` | `20` | Candidates kept before heading rank and the final `top_k` cut |
| `retrieve.heading_rank` | `true` | After fusion, add sibling chunks from retrieved documents and promote combined heading and body overlap inside each document. Query-token IDF is counted per document. Asked identifiers such as `MinDeposit` outrank ordinary word overlap, search prefers the chunk inside each heading that matches those identifiers, then documents containing the asked identifier are packed first. Short identifiers match whole tokens, so `PR` does not match `process` |
| `retrieve.expand` | `true` | Second retrieval pass that adds distinctive heading and identifier terms from the first hits |
| `retrieve.rewrite` | `false` | Live chat rewrite of the search query. Leave off for the fake CI gate |
| `retrieve.vector_weight` | `1` | RRF weight for the vector list |
| `retrieve.fts_weight` | `0.75` | RRF weight for the FTS list |
| `chunk.max_tokens` | `256` | Approximate tokens |
| `chunk.overlap` | `32` | Must be `>= 0` and `< max_tokens` |
| `ingest.respect_gitignore` | `true` | Skip paths matched by `.gitignore` files under the ingest root |
| `ingest.secrets_mode` | `redact` | `redact`, `skip`, or `fail` when the capture redactor finds secrets. Override with `CAIRN_INGEST_SECRETS_MODE` |
| `ingest.include` | docs, Go, YAML/JSON/TOML, RST/AsciiDoc | See [ingest](ingest.md) |
| `ingest.max_file_bytes` | `8388608` | 8 MiB |
| `ingest.allowed_roots` | process working directory | HTTP directory sources must stay inside one of these roots. CLI and console ingest are unchanged. Override with `CAIRN_INGEST_ALLOWED_ROOTS`. |
| `server.addr` | `127.0.0.1:8080` | Loopback by default. Compose and Helm set `:8080` inside the container. |
| `server.write_timeout` | `0` | `0` keeps SSE streams alive. Per-request deadlines still apply to JSON routes. |
| `server.ui_enabled` | `false` | Serves the `/ui` chat page. `cairn web` and `cairn serve --ui` turn this on for that process |
| `obs.pprof_enabled` | `false` | Serves `/debug/pprof/` when true |
| `auth.enabled` | `false` | Static bearer keys, hashed at rest |
| `auth.keys` | `[]` | Legacy keys; treated as `admin` |
| `auth.scoped_keys` | `[]` | `{key, scopes}` with `read`, `ingest`, or `admin` |
| `auth.rate_rps` | `20` | Per-key token bucket |
| `eval.cassette_dir` | `eval/cassettes` | |
| `eval.judge_enabled` | `false` | Optional noisy LLM judge |

`cairn init` writes a starter file. `cairn init --provider opencode` writes an OpenCode chat config. OpenCode Console uses `https://opencode.ai/inference/openai/v1`. OpenCode Go uses `https://opencode.ai/inference/go/openai/v1`. Anthropic and OpenCode are chat-only; keep a separate embedder.

Changing embedding provider, model, or dimension requires `cairn reindex` and a fresh ingest. Chat provider or model changes do not.
