#!/bin/sh
# Write a shields.io coverage badge from a Go cover profile.
set -eu
profile=${1:-coverage.out}
out=${2:-eval/coverage.json}

if [ ! -f "$profile" ]; then
  echo "coverage profile $profile is missing" >&2
  exit 1
fi

pct=$(go tool cover -func="$profile" | awk '/^total:/ { gsub(/%/, "", $3); print $3 }')
if [ -z "$pct" ]; then
  echo "coverage total missing in $profile" >&2
  exit 1
fi

color=$(awk -v p="$pct" 'BEGIN {
  if (p + 0 >= 80) print "brightgreen"
  else if (p + 0 >= 60) print "yellow"
  else print "red"
}')
msg=$(awk -v p="$pct" 'BEGIN { printf "%.1f%%", p + 0 }')

mkdir -p "$(dirname "$out")"
cat > "$out" <<EOF
{
  "schemaVersion": 1,
  "label": "coverage",
  "message": "$msg",
  "color": "$color"
}
EOF
