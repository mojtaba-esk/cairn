# Experiment 001: lexical rerank

Date registered: 2026-12-20  
Status: rejected

## Hypothesis

The baseline campaign retrieved the right document for the three `must_contain` misses, but fake-chat cited a neighboring chunk. Reordering the already-retrieved top-k by query-token overlap should move the answering chunk first and raise `must_contain`.

## Measurement

Artifact: `eval/runs/exp-001-rerank.json` (copied under `docs/results/experiments/`).

| Metric | Baseline | Rerank on |
|---|---|---|
| `must_contain` | 0.9285714285714286 | 0.9285714285714286 |
| `mrr` | 0.9452380952380953 | 0.9035714285714287 |
| `hit_at_5` | 1 | 1 |
| `abstention_accuracy` | 1 | 1 |
| `citation_validity` | 1 | 1 |

The same three cases still missed `must_contain`: `payments-api-deploy`, `kafka-dlq`, `auth-signing-key-name`.

## Verdict

Rejected. Enabling the existing lexical reranker did not raise `must_contain` and lowered `mrr`. Default remains `retrieve.rerank=false`. The reranker code stays as an opt-in reference implementation.
