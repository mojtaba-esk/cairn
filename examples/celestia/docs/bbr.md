# BBR requirement

Sources:

- https://docs.celestia.org/operate/consensus-validators/install-celestia-app/
- https://docs.celestia.org/operate/consensus-validators/docker/
- `celestia-appd start --help` on `v11.0.1-mocha` (`--force-no-bbr`)

On Linux, `celestia-appd start` refuses to run when TCP congestion control is not BBR. The documented production fix is to enable BBR on the host.

For local testing when BBR is unavailable, the binary accepts `--force-no-bbr`. Official Docker docs use that flag for Docker Desktop local testing and warn that P2P performance is worse.
