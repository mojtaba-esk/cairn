# Operator errors

Each common failure names the cause and the fix.

| Cause | Fix |
|---|---|
| Postgres is unreachable | Start Compose Postgres and set `CAIRN_DATABASE_URL` |
| pgvector is missing | Use `pgvector/pgvector:pg16` or `CREATE EXTENSION vector` |
| Migrations are pending | `cairn migrate up` |
| Embedding dimension mismatch | `cairn reindex` and ingest after setting `embed.dim` |
| Embedding fingerprint mismatch | `cairn reindex` and ingest after changing provider or model |
| Embed or chat provider unreachable | Start the provider or switch to `fake` |
| Unknown config field | Fix `cairn.yaml` |
| Ingest path missing | Pass a readable directory or https Git URL |
| Git URL blocked | Use a public https URL or `ingest.url_allowlist` |
| Replay cassette missing | Re-run `cairn eval run --mode live` |
| Missing bearer token | Send `Authorization: Bearer` or disable auth |
| API key lacks scope | Use a key with `read`, `ingest`, or `admin` |
| File exceeds `max_file_bytes` | Raise the limit or split the file |
| `cairn.yaml` already exists | `cairn init --force` or edit the file |
| Secrets detected | Change `ingest.secrets_mode`, or remove the secret from the source file |
| Rate limited | Retry after the per-key bucket refills, or raise `auth.rate_rps` |

`cairn doctor` prints the same class of fix for live dependency checks.
