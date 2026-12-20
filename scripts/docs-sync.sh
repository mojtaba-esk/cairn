#!/bin/sh
# Copy docs Markdown into the Starlight content tree with titles.
set -eu
ROOT=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
SRC="$ROOT/docs"
DST="$ROOT/docs/site/src/content/docs"
rm -rf "$DST"
mkdir -p "$DST"
copy_md() {
  src=$1
  rel=${src#"$SRC"/}
  case "$rel" in
    AUDIT.md|launch/*|site/*) return 0 ;;
  esac
  dest="$DST/$rel"
  mkdir -p "$(dirname "$dest")"
  title=$(sed -n 's/^# //p' "$src" | head -n 1)
  if [ -z "$title" ]; then
    title=$rel
  fi
  {
    printf '%s\n' '---'
    printf 'title: "%s"\n' "$(printf '%s' "$title" | sed 's/"/\\"/g')"
    printf '%s\n' '---'
    printf '\n'
    cat "$src"
  } >"$dest"
}
# index
{
  printf '%s\n' '---'
  printf '%s\n' 'title: Cairn'
  printf '%s\n' '---'
  printf '\n'
  printf '%s\n' 'Cairn is a self-hosted RAG server with a built-in eval gate.'
  printf '\n'
  printf '%s\n' 'Start with [Why Cairn](/why/) and [Install](/install/).'
} >"$DST/index.md"
find "$SRC" -name '*.md' | while IFS= read -r f; do
  copy_md "$f"
done
