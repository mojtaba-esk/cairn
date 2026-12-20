# Eval guide

Golden sets are YAML files (`version: 1`) with cases. Each case has a question, `answerable`, and optional `expect.sources`, `must_contain`, and `must_not_contain`.

```bash
cairn eval run -f eval/set.yaml --mode live -o eval/runs/live.json
cairn eval run -f eval/set.yaml --mode replay -o eval/runs/latest.json
cairn eval gate eval/runs/latest.json --config eval/cairn.eval.yaml
cairn eval diff eval/runs/base.json eval/runs/latest.json
cairn eval export --format ragas-jsonl
```

`--mode live` records provider cassettes. `--mode replay` fails if a cassette is missing and tells you to re-record.

## Deterministic metrics

The default gate uses hit@k, recall@k, MRR, nDCG@k, citation validity/presence/correctness, must-contain checks, and abstention accuracy. No LLM is required.

## Optional LLM judge

`eval.judge_enabled` turns on faithfulness and answer relevance. These scores are **noisy**. Judges can be biased and unstable, and Cairn does not claim they match human labels. Cache keys include rubric version `v1`.

To calibrate: sample 20–30 cases, label them by hand, and compare judge scores to those labels. Treat disagreement as a reason to distrust the judge, not as a product metric.

## Gate exit codes

- `0` pass
- `1` fail
- `2` warn

Production `min_cases` defaults to 30. The demo gate uses a lower value because the demo set is small.
