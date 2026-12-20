# Campaign 3: Celestia local trial

This is a trial, not a published metrics campaign.

## Pins (2026-12-20)

| Item | Value |
|---|---|
| celestia-app | tag `v11.0.1-mocha`, commit `474efba06c1b08899ed8b7153ca4e302c17b0ad5` |
| reported binary version | `11.0.1-corto` (`git describe` on the same commit; mocha and corto tags share it) |
| celestia-core | `v0.42.11` from that module's `go.mod` replace |
| host | Linux, glibc 2.43, cubic congestion control, no passwordless sudo |
| Cairn providers | fake (`eval/ci.yaml`) |

## What ran

Official docs: local single node via `celestia-app` `scripts/single-node.sh`. The first start failed because BBR was not enabled. The same home then started with the documented `--force-no-bbr` flag. RPC `http://127.0.0.1:26657/status` reported chain ID `test` and increasing height.

Reproduced failures:

- start without BBR / without `--force-no-bbr`
- RPC connection refused after the process stopped
- start against an empty home (missing initialized config)

Bridge / `celestia-node` was not installed, so the optional bridge half of the local-devnet guide was not run.

## Golden set

`eval/celestia.set.yaml` cases are `reviewed: false`. Unreviewed cases never count in `eval run` or the gate, so this directory has **no published hit/MRR numbers**.

## What did not work

- Host BBR could not be enabled without sudo.
- `celestia-core` no longer ships a maintained localnet.
- Public install of current `celestia-appd` still depends on the host or the local bypass flag.
