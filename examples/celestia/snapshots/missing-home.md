---
system: "celestia-app"
version: "11.0.1-mocha"
severity: "sev4"
window_from: "2026-12-20T17:07:03Z"
window_to: "2026-12-20T20:07:03Z"
captured_at: "2026-12-20T19:07:03Z"
tool: "cairn dev"
---

# Incident snapshot

## Symptom

start against an empty home failed

## Resolution notes

initialize with scripts/single-node.sh before start

## Redaction

Masked 0 secrets or PII values. Secret text is not stored.

## Error signatures

| Count | First | Last | Signature |
|---|---|---|---|
| 1 | - | - | `error: must set the rpc grpc listen address in config.toml (grpc_laddr) or by flag (--rpc.grpc_laddr)` |

## Representative excerpts

- `Error: must set the RPC GRPC listen address in config.toml (grpc_laddr) or by flag (--rpc.grpc_laddr)`

