---
system: "otel-demo"
version: "frozen-ci"
severity: "sev2"
window_from: "2026-12-20T11:00:00Z"
window_to: "2026-12-20T12:00:00Z"
captured_at: "2026-12-20T12:00:00Z"
tool: "cairn-fixture"
---

# Incident snapshot

## Symptom

Checkout requests timed out after a payments dependency slowed down.

## Redaction

Masked 0 secrets or PII values. Secret text is not stored.

## Error signatures

| Count | First | Last | Signature |
|---|---|---|---|
| 12 | 2026-12-20T11:41:02Z | 2026-12-20T11:58:44Z | `checkout timeout waiting for payments charge` |
| 4 | 2026-12-20T11:42:10Z | 2026-12-20T11:57:01Z | `payments charge handler exceeded <n> seconds` |

## Representative excerpts

- `2026-12-20T11:41:02Z checkout timeout waiting for payments charge`
- `2026-12-20T11:42:10Z payments charge handler exceeded 4 seconds`

## Metric summaries

- `histogram_quantile(0.95, rate(payments_charge_latency_seconds_bucket[5m]))`: series=1 points=1 p95 rose above 4s
