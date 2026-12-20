# Node will not start: BBR

Observed on this Linux host on 2026-12-20.

`./scripts/single-node.sh` initialized a home directory, then `celestia-appd start` exited with:

```
Error: BBR not enabled because output cubic
 does not contain 'bbr'
```

`sysctl net.ipv4.tcp_congestion_control` was `cubic`. Enabling BBR needs root. This trial started the same home with the documented local flag `--force-no-bbr`. After that, RPC on port 26657 produced blocks.

Do not use `--force-no-bbr` as a production setting. Enable BBR when the host allows it.
