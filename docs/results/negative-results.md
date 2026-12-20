# Negative results

These experiments did not justify a default change. Numbers come from the committed run artifacts under `docs/results/experiments/` and `eval/runs/` copies referenced by each experiment note.

- Lexical rerank on: `must_contain` unchanged, `mrr` fell. See `docs/experiments/001-lexical-rerank.md`.
- MMR: `hit_at_5` and `must_contain` fell. Code removed. See `docs/experiments/003-mmr.md`.
- RRF `k=30`: metrics unchanged. See `docs/experiments/004-rrf-k.md`.
- `ef_search=80`: metrics unchanged. See `docs/experiments/005-ef-search.md`.
- Abstention coverage 0.15 and 0.35: `abstention_accuracy` fell from 1 to 0.9761904761904762. See `docs/experiments/006-abstention-coverage.md`.
- Query rewrite: not run on the fake gate. See `docs/experiments/007-query-rewrite.md`.
- Metadata/recency defaults: no labeled cases. See `docs/experiments/008-metadata-filters.md`.

Parent-section expansion raised `must_contain` to 1 and lowered `citation_correctness`. It remains opt-in. See `docs/experiments/002-parent-section.md`.

Concurrent document writes during ingest were faster on the scale corpus and changed nDCG@5. Writes stay ordered. See `docs/performance.md`.
