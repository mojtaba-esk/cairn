# Architecture

`cmd/cairn` is a thin CLI. Use-cases live in `internal/app`. SQL lives in `internal/store`. Providers never import the store. Retrieve never imports generate.

Ingest walks files, skips unchanged hashes, chunks, embeds, and replaces chunks in one transaction.

Search embeds the query, runs vector and FTS top-K, fuses with RRF, applies diversity and a token budget.

Ask abstains when retrieval is empty or coverage/score is too low. Otherwise it generates, parses `[n]` citations, and returns structured citations.
