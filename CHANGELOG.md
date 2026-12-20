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
- Install notes, Action docs, an in-repo starter, a Starlight docs build, and a demo transcript script. Public install paths that need a published release remain unverified.
- Celestia local-node trial notes in `docs/results/campaign-3-celestia/`. Golden-set cases stay unreviewed, so no campaign 3 metrics are published. No `v0.2.0` tag was created.

### Changed

- `cairn eval export --format ragas-jsonl` now writes current Ragas fields (`user_input`, `reference`). Use `--format ragas-legacy-jsonl` for the previous `question` / `ground_truth` shape. Legacy files still import.
- Initial Cairn server: ingest, hybrid retrieval, cited ask, eval gate, CLI, and packaging.
