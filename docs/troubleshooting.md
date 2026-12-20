# Troubleshooting

- `ping database`: start Postgres and set `CAIRN_DATABASE_URL`.
- `embedding dim`: keep `embed.dim` at or below 2000.
- Replay cassette missing: re-run eval with `--mode live`.
- Demo healthy eval failed: confirm the example corpus ingested and fake providers are configured.
