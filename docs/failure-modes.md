# Failure modes

| Failure | Behavior |
|---|---|
| Provider timeout or 5xx | Retry with backoff, then return an error. Ask does not invent an answer. |
| Corrupt or empty PDF | Document marked `failed`; other files continue. |
| Embed error for one file | Document marked `failed`; other files continue. |
| Empty or low-coverage retrieval | `abstained: true`. The LLM is not called. |
| Chat model says it does not know, or that the indexed sources do not contain the answer | `abstained: true` and the canonical abstain message. Retrieval-only checks cannot catch every unanswerable question. |
| Oversize context | Hits are packed until the token budget is exhausted. |
| Database down | `/readyz` fails. API handlers that need the store return errors. |
| Embedding fingerprint mismatch | Search/ask return an error telling the operator to run `cairn reindex`. |
| Secret found on ingest | Default `redact` indexes masked text. `skip` marks the file failed and continues. `fail` aborts the ingest. Error text does not include the secret. |
| Binary or gitignored file | Binary files are marked failed. `.gitignore` matches are counted in `ignored=` and are not indexed. |
| Rate limit exceeded | Authenticated requests over `auth.rate_rps` return 429. |
