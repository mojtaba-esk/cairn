# Gate your RAG in CI

The default gate is deterministic. LLM judges are optional and noisy.

```bash
make eval
```

That recreates `cairn_ci`, runs the golden set live, replays cassettes, and applies `eval/cairn.eval.yaml`.

Copy-paste workflow: [GitHub Action](../action.md).

Failed gates print the metric, the threshold, and a diff when a baseline run is provided. Do not tune thresholds on the same cases you use as the published test set.
