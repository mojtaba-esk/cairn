# Troubleshooting

- `ping database`: start Postgres and set `CAIRN_DATABASE_URL`. Compose publishes Postgres on host port 5433.
- `embedding dim` / dimension mismatch: a leftover volume still has another model's index. Run `cairn doctor`, then `cairn reindex`, then ingest again. Keep `embed.dim` at or below 2000.
- Fingerprint mismatch: the indexed chunks were embedded with a different provider, model, or dimension. Reindex and ingest.
- `./bin/cairn demo` used Ollama unexpectedly: a local `cairn.yaml` is loaded by default. Use `make demo` or pass `--config eval/ci.yaml`.
- Replay cassette missing: re-run eval with `--mode live`.
- Demo healthy eval failed: confirm the example corpus ingested and fake providers are configured. `make demo` is the isolated path.
- Ingest skipped or failed a file: check `ingest.secrets_mode`, `.gitignore`, binary detection, and `max_file_bytes`.
- `cairn serve` exits on start: `serve` applies migrations. A dim mismatch still fails closed.
