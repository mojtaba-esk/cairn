# How to build a good golden set

A golden set is a YAML file of questions with expected sources. Only **reviewed** cases count in `cairn eval run`, `cairn eval gate`, and published numbers. A missing `reviewed` field means the case is a legacy reviewed case. Synthesized or imported cases start with `reviewed: false`.

## Worked example

1. Start from the corpus you actually ingest.

```bash
cairn eval synthesize --corpus examples/runbooks --limit 12 -o eval/candidates.yaml
```

The default synthesizer writes heading-based questions and expected `path#anchor` sources. `--llm` asks the configured chat model for a question and falls back to the heading heuristic if the model abstains.

2. Review each candidate next to the cited passage.

```bash
cairn eval review -f eval/candidates.yaml --reviewer your-name
```

Commands: `a` accept, `e` edit then accept, `r` reject, `s` skip, `q` quit. Noninteractive flags exist for scripts:

```bash
cairn eval review -f eval/candidates.yaml --accept synth-payments-db-failover --reviewer your-name
```

3. Copy accepted cases into the production set, keeping a few unanswerable questions and a held-out test split.

4. Run and inspect failures.

```bash
cairn eval run -f eval/set.yaml --mode live -o eval/runs/live.json
cairn eval explain eval/runs/live.json
cairn eval report eval/runs/live.json -f eval/set.yaml
```

## What to include

- Questions an on-call engineer would actually ask.
- Expected sources at heading granularity, not whole files.
- Optional `supporting_sources` for other reviewed passages that contain the same fact. A supporting entry may omit the heading when any citation from that file is acceptable.
- `must_contain` facts that appear in the source.
- Optional `answer_facts` when the accepted answer wording is broader than the strict `must_contain` needle.
- Unanswerable questions that should abstain.
- Tags so per-tag breakdowns can show weak areas.
- At least 30 reviewed cases before treating percentages as stable. Smaller sets print a sample-size warning.

## What to avoid

- Publishing synthesized questions before a human reads the source passage.
- Tuning retrieval on the same cases used for the published test split.
- Treating LLM-judge scores as ground truth without `cairn eval calibrate`.
- Needles that rely on regex metacharacters unless you meant a regular expression.

## Interop

Formats were checked on 2026-12-20.

- Ragas JSONL uses `user_input`, `reference`, optional `reference_contexts`, `retrieved_contexts`, and `response`. Legacy `question` / `ground_truth` rows still import.
- promptfoo YAML uses `tests[].vars.question` and `assert: [{type: contains, value: ...}]`.

```bash
cairn eval export --format ragas-jsonl -f eval/set.yaml
cairn eval export --format promptfoo -f eval/set.yaml -o eval/promptfoo.yaml
cairn eval import --format ragas-jsonl -i eval/ragas.jsonl -o eval/imported.yaml
```

Imported cases are unreviewed. Gaps: Cairn does not export multi-turn Ragas samples, promptfoo CSV, or non-`contains` assertions. Source-level `expect.sources` stay in the Cairn YAML.
