# Experiment 006: abstention coverage threshold

Date registered: 2026-12-20  
Status: rejected; default unchanged

## Measurement

| `min_coverage` | `abstention_accuracy` | `hit_at_5` | `must_contain` |
|---|---|---|---|
| 0.25 baseline | 1 | 1 | 0.9285714285714286 |
| 0.15 | 0.9761904761904762 | 1 | 0.9285714285714286 |
| 0.35 | 0.9761904761904762 | 1 | 0.9285714285714286 |

## Verdict

Both alternatives reduced abstention accuracy. Keep `retrieve.min_coverage=0.25`.
