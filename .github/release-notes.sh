#!/usr/bin/env bash
# Prints the section of a version from CHANGELOG.md, or fails if there is none.
set -euo pipefail
notes=$(tr -d '\r' < CHANGELOG.md | awk -v head="## [$1]" '
  index($0, "## [") == 1 { on = index($0, head) == 1; next }
  /^\[[^]]+\]: / { on = 0 }
  on')
if [[ -z "${notes//[[:space:]]/}" ]]; then
  echo "CHANGELOG.md não tem a versão $1" >&2
  exit 1
fi
printf '%s\n' "$notes"
