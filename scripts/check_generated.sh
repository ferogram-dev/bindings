#!/usr/bin/env bash
# Fails when a committed generated file or header copy does not match schema/schema.json
# and include/ferogram.h. Needs no native library.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
schema="$root/schema/schema.json"
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
status=0

check() { # <script> <committed file>
  python3 "$root/$1" --schema "$schema" --out "$tmp/out" >/dev/null
  if cmp -s "$tmp/out" "$root/$2"; then echo "ok       $2"; else echo "OUTDATED $2 (run scripts/regenerate.sh)"; status=1; fi
}
same() { # <file> <copy>
  if cmp -s "$root/$1" "$root/$2"; then echo "ok       $2"; else echo "OUTDATED $2 (run scripts/sync.sh)"; status=1; fi
}

check python/generate.py python/ferogram_ffi/_api.py
check kotlin/generate.py kotlin/src/main/kotlin/ferogram/Api.kt
check go/generate.py go/api_gen.go
check node/generate.py node/src/api.ts
check cpp/generate.py cpp/include/ferogram/api.hpp
same include/ferogram.h go/include/ferogram.h
same include/ferogram.h cpp/include/ferogram.h
exit $status
