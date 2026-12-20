# Failure modes

| Failure | Behavior |
|---|---|
| Provider timeout or 5xx | Retry with backoff, then return an error. Ask does not invent an answer. |
| Corrupt or empty PDF | Document marked `failed`; other files continue. |
| Empty or low-coverage retrieval | `abstained: true`. The LLM is not called. |
| Oversize context | Hits are packed until the token budget is exhausted. |
| Database down | `/readyz` fails. API handlers that need the store return errors. |
| Embedding fingerprint mismatch | Search/ask return an error telling the operator to run `cairn reindex`. |
