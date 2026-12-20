# Local Celestia devnet

Source: https://docs.celestia.org/operate/networks/local-devnet/ (checked 2026-12-20).

The official local path is a single consensus node from `celestia-app`:

1. Clone `https://github.com/celestiaorg/celestia-app.git` and run `make install`.
2. Run `./scripts/single-node.sh`. The script sets chain ID `test` and starts `celestia-appd`.
3. Check `curl http://localhost:26657/status`.

A bridge node is optional and needs the `celestia` binary plus `jq`. This trial did not start a bridge node.

`celestia-core` README points install and usage at `celestia-app`. The old 4-node `celestia-core` localnet is unmaintained.
