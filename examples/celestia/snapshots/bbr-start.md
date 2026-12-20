---
system: "celestia-app"
version: "11.0.1-mocha"
severity: "sev3"
window_from: "2026-12-20T17:07:03Z"
window_to: "2026-12-20T20:07:03Z"
captured_at: "2026-12-20T19:07:03Z"
tool: "cairn dev"
---

# Incident snapshot

## Symptom

single-node start failed because BBR was not enabled

## Resolution notes

started with documented --force-no-bbr for local testing

## Redaction

Masked 0 secrets or PII values. Secret text is not stored.

## Error signatures

| Count | First | Last | Signature |
|---|---|---|---|
| 2 | - | - | `does not contain 'bbr'` |
| 2 | - | - | `error: bbr not enabled because output cubic` |
| 1 | - | - | `adding a new key to the keyring...` |
| 1 | - | - | `adding genesis account...` |
| 1 | - | - | `celestia-app genesis file: /tmp/cairn-celestia-w10/home/config/genesis.json` |
| 1 | - | - | `celestia-app home: /tmp/cairn-celestia-w10/home` |
| 1 | - | - | `celestia-app version: 11.0.1-corto` |
| 1 | - | - | `collecting genesis txs...` |
| 1 | - | - | `creating a genesis tx...` |
| 1 | - | - | `initializing validator and node config files...` |
| 1 | - | - | `starting celestia-app...` |
| 1 | - | - | `tracing is set up with the ability to pull traced data from the node on the address http://<ip>:<n>` |

## Representative excerpts

- ` does not contain 'bbr'`
- ` does not contain 'bbr'`
- `Error: BBR not enabled because output cubic`
- `Error: BBR not enabled because output cubic`
- `Adding a new key to the keyring...`
- `Adding genesis account...`
- `celestia-app genesis file: /tmp/cairn-celestia-w10/home/config/genesis.json`
- `celestia-app home: /tmp/cairn-celestia-w10/home`
- `celestia-app version: 11.0.1-corto`
- `Collecting genesis txs...`
- `Creating a genesis tx...`
- `Initializing validator and node config files...`
- `Starting celestia-app...`
- `Tracing is set up with the ability to pull traced data from the node on the address http://127.0.0.1:26661`

