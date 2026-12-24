# Changelog

All notable changes to Cairn are documented here. The format follows Keep a Changelog. Versions are `v0.x` until the API is declared stable.

## [Unreleased]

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
