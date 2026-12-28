# Eval guide

Golden sets are YAML files (`version: 1`) with cases. Each case has a question, `answerable`, and optional `expect.sources`, `must_contain`, and `must_not_contain`. Optional `reviewed` and `reviewer` fields record human review. See [How to build a good golden set](golden-set.md).

```bash
cairn eval run -f eval/set.yaml --mode live -o eval/runs/live.json
cairn eval run -f eval/set.yaml --mode replay -o eval/runs/latest.json
cairn eval gate eval/runs/latest.json --config eval/cairn.eval.yaml
cairn eval diff eval/runs/base.json eval/runs/latest.json
cairn eval export --format ragas-jsonl
cairn eval export --format ragas-jsonl --from-run eval/runs/latest.json
cairn eval import --format ragas-jsonl -i eval/ragas.jsonl -o eval/imported.yaml
cairn eval synthesize --corpus examples/runbooks
cairn eval review -f eval/candidates.yaml --reviewer your-name
cairn eval history --dir eval/runs
cairn eval badge eval/runs/latest.json
make cover
make badges
cairn eval flake -f eval/set.yaml -n 3 --mode replay
cairn eval calibrate -f eval/calibration.yaml
```

`--mode live` records provider cassettes. `--mode replay` fails if a cassette is missing and tells you to re-record.

Unreviewed cases are skipped by `eval run` and never enter the gate artifact. `eval export` writes only reviewed cases. Default Ragas export uses current `user_input` / `reference` fields. `--format ragas-legacy-jsonl` keeps the older `question` / `ground_truth` shape.

`make eval` recreates the `cairn_ci` database first so leftover sources cannot change the gate. A manual `cairn eval run` still searches every source currently indexed.

The README eval and coverage badges read `eval/badge.json` and `eval/coverage.json`. `cairn eval badge` writes the eval payload from a run artifact. The eval badge label is `demo eval gate`, because CI runs the fake-provider demo set. `scripts/coverage-badge.sh` writes the coverage payload from `coverage.out`. `make badges` writes both files. On `main`, a separate publish job writes those JSON files after the gate passes. Coverage merges the unit profile for `./cmd/cairn` and `./internal/...` with the integration profile.

## Gate flow

```mermaid
flowchart TB
  Set["golden YAML"] --> Reviewed["drop reviewed: false cases"]
  Reviewed --> Mode{"--mode"}
  Mode -->|live| Record["call providers and write cassettes"]
  Mode -->|replay| Replay["read cassettes; fail if missing"]
  Record --> Corpus["ingest dataset corpus"]
  Replay --> Corpus
  Corpus --> Cases["Ask each reviewed case"]
  Cases --> Metrics["hit@k, recall@k, MRR, nDCG@k, citations, must_contain, abstention"]
  Metrics --> RunJSON["eval/runs/*.json"]
  RunJSON --> Gate["cairn eval gate"]
  Gate --> Exit["exit 0 pass, 1 fail, 2 warn"]
```

## Deterministic metrics

The default gate uses hit@k, recall@k, MRR, nDCG@k, citation validity/presence/correctness, must-contain checks, and abstention accuracy. No LLM is required. Source matching uses the expected path and heading anchor. Paths match exactly, or when one path is a directory-boundary suffix of the other and the longer path contains a slash. A golden `README.md` therefore does not match `fibre/cmd/README.md`.

Eval also records diagnostic metrics that do not change the default gate: `file_hit_at_k`, `answer_fact`, `supporting_citation`, and `product_pass`. `expect.supporting_sources` lists extra reviewed sources that can support an answer. An entry without a heading matches any citation from that file. `expect.answer_facts` are the accepted answer strings; if they are omitted, `must_contain` is used. `product_pass` is 1 when an answerable case is answered with the required facts and at least one supporting citation, or when an unanswerable case abstains. Keep heading `hit_at_k` as the retrieval metric.

`eval run` and `eval report` print bootstrap 95% intervals, a warning when the reviewed sample is below 30, per-tag breakdowns, and a likely failure category for each failed case.

`must_contain` and `must_not_contain` needles are matched as regular expressions when they compile, otherwise as plain substrings. A needle such as `payments.events.dlq` therefore treats `.` as a wildcard. Prefer literals that do not rely on regex metacharacters, or escape them.

## Optional LLM judge

`eval.judge_enabled` turns on faithfulness and answer relevance. These scores are **noisy**. Judges can be biased and unstable, and Cairn does not claim they match human labels. Cache keys include rubric version `v1`.

To calibrate: sample 20–30 cases, label them by hand, and run `cairn eval calibrate`. The command reports Cohen's kappa and warns when agreement is poor. Treat disagreement as a reason to distrust the judge, not as a product metric.

## Gate exit codes

- `0` pass
- `1` fail
- `2` warn

Production `min_cases` defaults to 30. The demo gate uses a lower value because the demo set is small.
