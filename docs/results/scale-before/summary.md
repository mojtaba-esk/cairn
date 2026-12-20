# Scale scale-before

Numbers below are copied from `run.json` by `scripts/scale.sh`.

- cpu: AMD Ryzen 9 7945HX
- cores: 32
- os: Linux 7.0.0-43-generic
- provider: fake

## 1k target, 500 chunks

- ingest_s: 0.5723594999872148
- search concurrency 1: n=32 p50_ms=7.80846131965518 p95_ms=8.40773805975914
- search concurrency 8: n=32 p50_ms=10.062235873192549 p95_ms=15.661927871406078
- search concurrency 32: n=128 p50_ms=22.635276429355145 p95_ms=48.307270742952824

## 10k target, 5000 chunks

- ingest_s: 6.317981789819896
- search concurrency 1: n=32 p50_ms=20.67401586100459 p95_ms=22.055415902286768
- search concurrency 8: n=32 p50_ms=20.93198476359248 p95_ms=30.082572251558304
- search concurrency 32: n=128 p50_ms=32.996749971061945 p95_ms=71.00812206044793

## 50k target, 25000 chunks

- ingest_s: 33.09238188806921
- search concurrency 1: n=32 p50_ms=102.47243428602815 p95_ms=104.11445004865527
- search concurrency 8: n=32 p50_ms=76.57233579084277 p95_ms=100.8826089091599
- search concurrency 32: n=128 p50_ms=141.98438310995698 p95_ms=215.89489094913006

