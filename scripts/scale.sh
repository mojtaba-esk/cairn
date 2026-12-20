#!/usr/bin/env bash
# Measure ingest and query latency at growing chunk counts. Fake providers only.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
export PATH="${HOME}/.local/go1.27.5/bin:${HOME}/go/bin:${PATH}"
export GOTOOLCHAIN=local

LABEL="${1:-after}"
OUTDIR="docs/results/scale-${LABEL}"
mkdir -p "$OUTDIR" bin
CONFIG="${CAIRN_SCALE_CONFIG:-eval/ci.yaml}"
DBURL="${CAIRN_SCALE_DATABASE_URL:-postgres://cairn:cairn@localhost:5433/cairn_ci?sslmode=disable}"

make build
make ci-reset
CAIRN_DATABASE_URL="$DBURL" ./bin/cairn --config "$CONFIG" migrate up

python3 - "$OUTDIR" "$CONFIG" "$DBURL" <<'PY'
import json, os, subprocess, time, pathlib, statistics, concurrent.futures, urllib.request

outdir = pathlib.Path(os.sys.argv[1])
config = os.sys.argv[2]
dburl = os.sys.argv[3]
env = os.environ.copy()
env["CAIRN_DATABASE_URL"] = dburl
bin_path = "./bin/cairn"

def run(args):
    subprocess.check_call([bin_path, "--config", config, *args], env=env)

def gen(root, files, lines):
    pathlib.Path(root).mkdir(parents=True, exist_ok=True)
    for i in range(files):
        body = [f"# Doc {i}", "", f"## Section {i}", ""]
        for j in range(lines):
            body.append(f"token{i}_{j} unique payload for scale measurement.")
        pathlib.Path(root, f"doc-{i:05d}.md").write_text("\n".join(body) + "\n")

# Target roughly 1k / 10k / 50k chunks. Heading chunker emits a handful of chunks per file.
plans = [
    {"name": "1k", "files": 250, "lines": 8},
    {"name": "10k", "files": 2500, "lines": 8},
    {"name": "50k", "files": 12500, "lines": 8},
]
results = []
work = pathlib.Path("/tmp/cairn-scale")
for plan in plans:
    corpus = work / plan["name"]
    if corpus.exists():
        subprocess.check_call(["rm", "-rf", str(corpus)])
    gen(corpus, plan["files"], plan["lines"])
    subprocess.check_call(["make", "ci-reset"])
    run(["migrate", "up"])
    t0 = time.perf_counter()
    run(["ingest", str(corpus)])
    ingest_s = time.perf_counter() - t0
    # start server
    srv = subprocess.Popen([bin_path, "--config", config, "serve"], env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    try:
        for _ in range(50):
            try:
                urllib.request.urlopen("http://127.0.0.1:8080/healthz", timeout=1)
                break
            except Exception:
                time.sleep(0.1)
        qbody = json.dumps({"query": "unique payload for scale measurement"}).encode()
        def one():
            req = urllib.request.Request("http://127.0.0.1:8080/v1/search", data=qbody, headers={"Content-Type": "application/json"})
            t = time.perf_counter()
            with urllib.request.urlopen(req, timeout=30) as resp:
                resp.read()
            return (time.perf_counter() - t) * 1000
        conc = {}
        for c in (1, 8, 32):
            n = max(32, c * 4)
            lat = []
            with concurrent.futures.ThreadPoolExecutor(max_workers=c) as ex:
                futs = [ex.submit(one) for _ in range(n)]
                for f in futs:
                    lat.append(f.result())
            lat.sort()
            conc[str(c)] = {
                "n": n,
                "p50_ms": lat[len(lat)//2],
                "p95_ms": lat[max(0, int(len(lat)*0.95)-1)],
                "mean_ms": statistics.mean(lat),
            }
    finally:
        srv.terminate()
        try:
            srv.wait(timeout=10)
        except subprocess.TimeoutExpired:
            srv.kill()
    # chunk count
    import subprocess as sp
    chunks = sp.check_output(["docker","compose","-f","deploy/docker-compose.yml","exec","-T","postgres","psql","-U","cairn","-d","cairn_ci","-tc","SELECT COUNT(*) FROM chunks;"], text=True).strip()
    results.append({"plan": plan, "chunks": int(chunks), "ingest_s": ingest_s, "search": conc})
    print(plan["name"], "chunks", chunks, "ingest_s", round(ingest_s, 3), flush=True)

payload = {
    "label": outdir.name,
    "hardware": {
        "cpu": "AMD Ryzen 9 7945HX",
        "cores": os.cpu_count(),
        "os": os.uname().sysname + " " + os.uname().release,
    },
    "provider": "fake",
    "results": results,
}
(outdir / "run.json").write_text(json.dumps(payload, indent=2) + "\n")
lines = ["# Scale " + payload["label"], "", "Numbers below are copied from `run.json` by `scripts/scale.sh`.", ""]
lines.append(f"- cpu: {payload['hardware']['cpu']}")
lines.append(f"- cores: {payload['hardware']['cores']}")
lines.append(f"- os: {payload['hardware']['os']}")
lines.append(f"- provider: {payload['provider']}")
lines.append("")
for r in payload["results"]:
    lines.append(f"## {r['plan']['name']} target, {r['chunks']} chunks")
    lines.append("")
    lines.append(f"- ingest_s: {r['ingest_s']}")
    for conc, m in r["search"].items():
        lines.append(f"- search concurrency {conc}: n={m['n']} p50_ms={m['p50_ms']} p95_ms={m['p95_ms']}")
    lines.append("")
(outdir / "summary.md").write_text("\n".join(lines) + "\n")
print("wrote", outdir / "run.json")
PY
