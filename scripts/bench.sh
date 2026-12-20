#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
make bench
echo "Wrote bench.txt. Record hardware, corpus, and providers next to any published numbers."
