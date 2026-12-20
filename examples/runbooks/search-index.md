# Search index

The product search index is rebuilt nightly.

## Rebuild

Trigger a rebuild with `searchctl reindex --alias products`. Swap the alias only after document counts match.

## Stale results

If results are stale, check the indexer lag metric `search_indexer_lag_seconds`.
