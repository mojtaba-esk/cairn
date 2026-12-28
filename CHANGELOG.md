# Changelog

All notable changes to Cairn are documented here. The format follows Keep a Changelog. Versions are `v0.x` until the API is declared stable.

## [Unreleased]

### Added

- README badges for CI, nightly, the demo eval gate, coverage, Go version, and license. A publish job on `main` writes the eval and coverage badge JSON.
- Eval diagnostics `file_hit_at_k`, `answer_fact`, `supporting_citation`, and `product_pass`. Optional `expect.supporting_sources` and `expect.answer_facts` do not change the default gate.
- Chunks are indexed with identifiers from their own body, including split dotted names. The first chunk of a heading also carries section aliases.
- Search prefers the chunk inside a heading whose body matches the asked identifiers, so a parameter table can pack the asked row.
- When a question names an identifier, FTS searches that identifier and documents containing it are packed first.

### Fixed

- Compose starts Cairn against a separate `cairn_demo` database, so a leftover host index with another embedding dimension no longer stops `docker compose up --build`.
- Compose starts `cairn serve --ui`, so `http://127.0.0.1:8080/ui` is available after `docker compose up --build`.
- Compose starts Ollama from a host model store and points Cairn at `qwen3-embedding:0.6b` and `qwen3.5:9b`. Compose Ollama stays on the Compose network so it does not take host port 11434. The web UI falls back to a ready chat provider when a saved selection is unavailable, and an unreachable default chat provider is no longer marked ready. HTTP ingest may run for up to 45 minutes so a CPU embedding pass can finish.
- Short identifiers such as `PR` match whole tokens, so ranking no longer treats `process` as a hit for `PR`.
- Eval source matching now requires a path-boundary match, so `README.md` no longer counts as a hit for `fibre/cmd/README.md`.
- Parent-section expansion now stays inside the matching heading instead of the whole document.
- Ask treats near-refusals such as "not possible to determine" plus "indexed sources" as abstentions. `generate.PromptVersion` is `v3`.
- Ask sets `abstained: true` when the chat model says it does not know based on the indexed sources. Retrieval score and coverage checks still run first.
- Nightly fuzz now runs one package and one fuzz target at a time, because `go test -fuzz` rejects multiple packages and multiple matching targets.

### Changed

- Search keeps `retrieve.candidate_k` fused hits (default 20), optionally expands the query from retrieved headings, adds sibling chunks, ranks sections by combined heading and body overlap, then builds `top_k` across documents with at most two headings per document. When `top_k` is at least 4 and enough documents were retrieved, one slot keeps the second heading of the top document. Sibling chunks keep the retrieved document score so `min_score` still sees the original retrieval strength. Section IDF is counted per document, and CLI flags such as `--force` stay intact as query tokens.
- Hybrid RRF weights default to `vector_weight=1` and `fts_weight=0.75`.
- `retrieve.rewrite` can ask the chat model to rewrite the search query. It stays off for the fake CI gate.
- `retrieve.shuffle` now scrambles the final ranked hits so heading rank cannot undo the degraded-retriever demo.
- Markdown headings that contain only a code span now keep that text in `heading_anchor`.
- A single line longer than `chunk.max_tokens` is split before embedding.
- An embedding error for one file marks that document failed and continues the ingest walk.
- `chunk.IndexVersion` is `7`; re-ingest after upgrade. Section aliases stay on the first chunk of a heading so table rows remain distinguishable. Hex digests are omitted from alias lines, and alias lines are length-capped.
- Default ingest skips `.agents`, `.claude`, and `.cursor` directories.

### Added

- `cairn doctor`, `cairn capture`, read-only MCP, OpenAI-compatible chat completions, and API key scopes.
- Eval tooling: synthesize/review with `reviewed: false` candidates, bootstrap intervals, history/badge, flake detection, judge calibration, failure explanations, and Ragas/promptfoo import/export. Unreviewed cases never count in gates.
- `make eval` recreates `cairn_ci` so leftover ingested sources cannot change gate metrics.
- Ingest now chunks Go declarations, YAML/JSON/TOML keys, OpenAPI operations, RST/AsciiDoc headings, respects `.gitignore`, skips binary files, and reports per-format counts. `chunk.IndexVersion` is `3`; re-ingest after upgrade.
- `cairn init` wizard, optional `/ui` debug page, graceful shutdown, ingest interrupt/resume, backup/restore scripts, and operator error docs.
- Embedding cache, batched embedding with sequential document writes, optional pprof, and published scale measurements in `docs/results/`.
- Ingest secret scan (`redact` / `skip` / `fail`), audit log, key-rotation hash replacement, expanded fuzz targets, and supply-chain CI checks.
- Install notes, Action docs, an in-repo starter, and a demo transcript script. Public install paths that need a published release remain unverified. No `v0.2.0` tag was created.
- `cairn console` interactive prompt and `cairn web` / `cairn serve --ui` browser UI. One-shot `cairn ingest` and `cairn ask` stay the default.
- Console and web walkthrough in `docs/console.md`, using the in-repo `examples/runbooks` corpus.
- `/ui` is a chat-style operator page: Enter asks, markdown answers, citation cards, dark mode, and live searching/writing status.
- `/ui` Stop or Escape cancels an in-flight ask. The conversation is kept across a refresh, and streaming asks time out if the embed or chat model does not respond.
- `/ui` and `cairn console` keep chat history for follow-up questions. New chat or `:new` starts a fresh context. `POST /v1/ask` accepts an optional `history` array.
- `/ui` Up arrow recalls the latest prompt into the chat box.
- Chat provider `opencode` talks to OpenCode Console or Go. OpenAI, Anthropic, and OpenCode keys can come from `CAIRN_CHAT_API_KEY` or the provider's own env var. README documents the YAML and env setup.
- `/ui` can select a chat provider and model. `GET /v1/chat` lists them, and `POST /v1/ask` accepts optional `provider` and `model`. Embeddings stay on the configured embedder.

### Changed

- HTTP directory ingest is jailed to `ingest.allowed_roots`. Default listen address is `127.0.0.1:8080`. SSE write timeout default is `0`. Capture `--ingest` indexes only the snapshot file.
- README keeps one hub overview diagram. Detailed flowcharts live on the architecture, ingest, eval, and snapshot pages. README shows web chat screenshots from the runbooks example.
- Config tests ignore leftover provider API keys in the shell.
- Public documentation is Markdown in `docs/`. A hosted HTML docs site is deferred.
- `cairn eval export --format ragas-jsonl` now writes current Ragas fields (`user_input`, `reference`). Use `--format ragas-legacy-jsonl` for the previous `question` / `ground_truth` shape. Legacy files still import.
- `POST /v1/ask` with `stream: true` emits `status` events before tokens. Ask and chat-completions skip the buffering request timeout so SSE can flush.
- SSE ask and chat streams send `: ping` comments while the model is working, so Firefox does not drop the idle connection.
- Provider HTTP calls no longer retry a timeout, so a blocked model fails once instead of multiplying the wait.
- Initial Cairn server: ingest, hybrid retrieval, cited ask, eval gate, CLI, and packaging.
