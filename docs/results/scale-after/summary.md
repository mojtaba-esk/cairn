# Scale scale-after

Numbers below are copied from `run.json` by `scripts/scale.sh`.

- cpu: AMD Ryzen 9 7945HX
- cores: 32
- os: Linux 7.0.0-43-generic
- provider: fake

## 1k target, 500 chunks

- ingest_s: 0.5762349707074463
- search concurrency 1: n=32 p50_ms=7.807719986885786 p95_ms=8.355379104614258
- search concurrency 8: n=32 p50_ms=9.206464048475027 p95_ms=16.154642682522535
- search concurrency 32: n=128 p50_ms=18.800612073391676 p95_ms=41.61769198253751

## 10k target, 5000 chunks

- ingest_s: 6.175052364822477
- search concurrency 1: n=32 p50_ms=20.999873988330364 p95_ms=303.9654167369008
- search concurrency 8: n=32 p50_ms=14.99162707477808 p95_ms=26.232548989355564
- search concurrency 32: n=128 p50_ms=33.3869899623096 p95_ms=75.67487424239516

## 50k target, 25000 chunks

- ingest_s: 33.07669283822179
- search concurrency 1: n=32 p50_ms=98.9479087293148 p95_ms=103.37186139076948
- search concurrency 8: n=32 p50_ms=74.53248696401715 p95_ms=98.85751781985164
- search concurrency 32: n=128 p50_ms=146.45089581608772 p95_ms=216.44244901835918

