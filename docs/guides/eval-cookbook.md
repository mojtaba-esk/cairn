# Eval cookbook

## Record a baseline

```bash
cairn eval run -f eval/set.yaml --mode live -o eval/runs/base.json
```

## Replay in CI

```bash
cairn eval run -f eval/set.yaml --mode replay -o eval/runs/latest.json
cairn eval gate eval/runs/latest.json --config eval/cairn.eval.yaml
```

## Compare two runs

```bash
cairn eval diff eval/runs/base.json eval/runs/latest.json
```

## Add a case

Edit `eval/set.yaml`. Prefer a real operator question, expected sources, and `must_contain` strings from the source. Add `answerable: false` cases that should abstain.

Unreviewed synthesized cases stay out of the gate until a human sets `reviewed: true`.

## Export

```bash
cairn eval export --format ragas-jsonl -o /tmp/ragas.jsonl
cairn eval export --format promptfoo -o /tmp/promptfoo.yaml
```
