# Performance

Numbers on this page come from `scripts/scale.sh` and `scripts/dbsize.sh`. Re-run those scripts on the named machine before quoting them elsewhere.

## Hardware

- CPU: AMD Ryzen 9 7945HX, 32 cores
- OS: Linux 7.0.0-43-generic
- Providers: fake embed and fake chat
- Database: Compose `pgvector/pgvector:pg16` on host port 5433

## Before and after

`docs/results/scale-before/` is sequential ingest with no embedding cache. `docs/results/scale-after/` is the current path: in-memory embedding cache keyed by fingerprint and text, plus concurrent embed batches. Document writes stay in walk order so retrieval ties stay deterministic.

The generator writes two chunks per file, so the 1k / 10k / 50k plans produced 500 / 5000 / 25000 chunks. Compare the same plan names across the two artifacts.

On this generator, ingest wall time stayed in the same range: 25000 chunks took about 33 s before and after. Each file has two chunks, so concurrent embed batches rarely fire. The cache helps repeated identical strings more than a first ingest of unique files.

A concurrent document-write experiment ingested 25000 chunks in about 10 s, then moved nDCG@5 from 0.9595150772424903 to 0.9605271123332079. Those writes were removed so eval ranking stays deterministic.

One after-run 5000-chunk search at concurrency 1 recorded p95 303 ms. That outlier is in `scale-after/run.json`.

## Profiling

Enable `obs.pprof_enabled` and load `/debug/pprof/`. Keep it off in production unless the port is private.

A 5-second CPU profile under concurrent `/v1/search` is summarized in `docs/results/pprof-top.txt`. Most samples were syscalls into Postgres. The top Cairn frame was `store.scanChunks`. Search already omits embedding vectors from the selected columns.

## Disk

After the 25000-chunk fake ingest, `scripts/dbsize.sh` reported:

```
chunks = 25000
chunks_total = 103 MB
db_total = 114 MB
```

See `docs/results/dbsize-25k.txt`.

## Where HNSW gets uncomfortable

On the machine listed above, 25000 chunks still answered search in about 100 ms p50 at concurrency 1 with fake embeddings. Larger corpora, live embedding models, and smaller machines will move those numbers. Re-run `scripts/scale.sh` rather than extrapolating.

Incremental re-ingest skips files whose content hash is unchanged. `TestIngestGoYAMLGitignoreIdempotent` asserts that a one-file edit rewrites one document.
