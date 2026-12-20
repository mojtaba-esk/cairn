# Experiment 005: HNSW ef_search=80

Date registered: 2026-12-20  
Status: rejected; default unchanged

## Measurement

`eval/runs/exp-005-ef80.json` matched the campaign-1 fake metrics exactly. This corpus is small enough that `ef_search=40` already returns the same hits.

## Verdict

No improvement. Keep `retrieve.ef_search=40`.
