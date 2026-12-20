# Observability

Server logs are JSON via `log/slog`. CLI logs are text. Document contents are not logged at info level. API keys are never logged.

`/metrics` exposes Prometheus histograms and counters for request latency, ingest duration, abstain count, and invalid citations.

Set `obs.otlp_endpoint` or `CAIRN_OTLP_ENDPOINT` to export traces. Tracing is off by default.

`obs.pprof_enabled` serves `/debug/pprof/` when true. Leave it off unless the port is private. See [performance](performance.md).
