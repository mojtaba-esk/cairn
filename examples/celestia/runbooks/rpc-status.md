# Consensus RPC status

Observed on a local single-node `celestia-app` `v11.0.1-mocha` with chain ID `test`.

## Healthy

`curl http://127.0.0.1:26657/status` returns JSON. In this trial, `latest_block_height` moved from 0 to 4 within a few seconds after start, and `catching_up` was false.

## RPC down

If the consensus process is stopped, the same curl fails with `Failed to connect to 127.0.0.1 port 26657`. Restart the node. Do not treat a connection error as a chain halt until the process is confirmed running.
