#!/usr/bin/env bash
# Reproduce a Cairn eval campaign and write docs/results from the run artifact.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
NAME="${1:-campaign-1-fake}"
CONFIG="${CAIRN_CAMPAIGN_CONFIG:-eval/ci.yaml}"
SET="${CAIRN_CAMPAIGN_SET:-eval/set.yaml}"
GATE="${CAIRN_CAMPAIGN_GATE:-eval/cairn.eval.yaml}"
OUTDIR="docs/results/${NAME}"
mkdir -p "$OUTDIR" eval/runs bin
export PATH="${HOME}/.local/go1.27.5/bin:${HOME}/go/bin:${PATH}"
export GOTOOLCHAIN=local

make build
make ci-reset

RUN="$OUTDIR/run.json"
# Always use the isolated CI database unless the campaign caller overrides it.
# A leftover CAIRN_DATABASE_URL from a developer shell must not retarget this run.
DBURL="${CAIRN_CAMPAIGN_DATABASE_URL:-postgres://cairn:cairn@localhost:5433/cairn_ci?sslmode=disable}"
CAIRN_DATABASE_URL="$DBURL" ./bin/cairn --config "$CONFIG" migrate up
CAIRN_DATABASE_URL="$DBURL" ./bin/cairn --config "$CONFIG" eval run -f "$SET" --mode live -o "$RUN"
CAIRN_DATABASE_URL="$DBURL" ./bin/cairn --config "$CONFIG" eval gate "$RUN" --config "$GATE" | tee "$OUTDIR/gate.txt"

{
  echo "name: ${NAME}"
  echo "date_utc: $(date -u +%Y-%m-%dT%H:%M:%SZ)"
  echo "git_commit: $(git rev-parse HEAD 2>/dev/null || echo unknown)"
  echo "git_dirty: $(git status --porcelain | wc -l)"
  echo "go: $(go version)"
  echo "os: $(uname -srmo)"
  echo "cpu: $(nproc) cores"
  echo "config: ${CONFIG}"
  echo "set: ${SET}"
  echo "gate: ${GATE}"
  echo "reproduce: scripts/campaign.sh ${NAME}"
} > "$OUTDIR/environment.txt"

python3 - "$RUN" "$OUTDIR" <<'PY'
import json, sys, pathlib
run = json.loads(pathlib.Path(sys.argv[1]).read_text())
out = pathlib.Path(sys.argv[2])
metrics = run.get("metrics", {})
lines = ["# Campaign metrics", "", "Numbers below are copied from `run.json` by `scripts/campaign.sh`.", ""]
for k in sorted(metrics):
    lines.append(f"- `{k}`: {metrics[k]}")
fails = []
for c in run.get("cases", []):
    m = c.get("metrics") or {}
    answerable = c.get("answerable", True)
    reasons = []
    if not c.get("pass", True):
        reasons.append("pass=false")
    if answerable and m.get("hit_at_k", 1) < 1:
        reasons.append("hit_at_k")
    if answerable and "must_contain" in m and m.get("must_contain", 1) < 1:
        reasons.append("must_contain")
    if (not answerable) and not c.get("abstained", False):
        reasons.append("abstention")
    if reasons:
        c = dict(c)
        c["_reasons"] = reasons
        fails.append(c)
lines += ["", f"Cases with a miss: {len(fails)} / {len(run.get('cases', []))}", ""]
for c in fails:
    lines.append(f"## {c.get('id')}")
    lines.append("")
    lines.append(f"- reasons: {', '.join(c.get('_reasons') or [])}")
    lines.append(f"- question: {c.get('question')}")
    lines.append(f"- answer: {c.get('answer')}")
    lines.append(f"- abstained: {c.get('abstained')}")
    lines.append(f"- metrics: {c.get('metrics')}")
    hits = c.get("hits") or []
    lines.append("- hits:")
    for h in hits[:5]:
        lines.append(f"  - {h.get('path')}#{h.get('anchor')} score={h.get('score')}")
    lines.append("")
(out / "summary.md").write_text("\n".join(lines) + "\n")
print(f"wrote {out / 'summary.md'}")
PY
