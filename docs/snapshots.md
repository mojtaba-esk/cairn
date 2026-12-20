# Incident snapshots

`cairn capture` writes a bounded Markdown snapshot. It does not stream live logs into the index.

## What it collects

Each source is optional:

- `--log-file` plain files
- `--compose` Docker Compose logs
- `--kube-namespace` Kubernetes pod logs and events through `kubectl` (read-only kubeconfig)
- `--journal-unit` `journalctl`
- `--prom-url` plus `--prom-query` for bounded instant queries

The time window defaults to the last hour and cannot exceed 24 hours. Raw input is capped. The rendered snapshot is capped by `--max-bytes`. Capture fails instead of writing an unbounded dump.

## Redaction

Secrets and PII are masked before anything is written: API keys, bearer tokens, JWTs, private keys, passwords in URLs, emails, and card-like numbers. The snapshot reports counts only.

## Schema

Front matter records system, version, window, severity, and tool. Sections cover symptom, resolution notes, redaction counts, error signatures, representative excerpts, metric summaries, and optional config diffs.

## Ingest

```bash
./bin/cairn capture --system payments --symptom "checkout timeouts" \
  --log-file /var/log/checkout.log --out var/snapshots/checkout.md --ingest
```

`--ingest` indexes the snapshot directory. Search then answers from the captured evidence.

## Limits

Cairn still does not scrape a cluster continuously. Capture is an operator action over a chosen window.
