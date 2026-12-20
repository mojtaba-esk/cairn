#!/bin/sh
# Rebuild the Linux amd64 binary twice and compare SHA-256 hashes.
set -eu
ROOT=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
cd "$ROOT"
export CGO_ENABLED=0
export GOOS=${GOOS:-linux}
export GOARCH=${GOARCH:-amd64}
export SOURCE_DATE_EPOCH=${SOURCE_DATE_EPOCH:-0}
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
build() {
  go build -trimpath -buildvcs=false -ldflags "-s -w -buildid=" -o "$1" ./cmd/cairn
}
build "$TMP/a"
build "$TMP/b"
HA=$(sha256sum "$TMP/a" | awk '{print $1}')
HB=$(sha256sum "$TMP/b" | awk '{print $1}')
echo "repro-build $HA"
if [ "$HA" != "$HB" ]; then
  echo "reproducible build mismatch: $HA vs $HB" >&2
  exit 1
fi
