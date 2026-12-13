#!/usr/bin/env bash
# Usage: scripts/sync.sh [dir=native]
# Takes the header, schema and abi.md of the fetched release, copies the header to the places that
# carry their own copy, and regenerates every binding.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
dir="${1:-$root/native}"
version="$(tr -d '[:space:]' < "$root/NATIVE_VERSION")"
cp "$dir/ferogram.h" "$root/include/ferogram.h"
cp "$root/include/ferogram.h" "$root/go/include/ferogram.h"
cp "$root/include/ferogram.h" "$root/cpp/include/ferogram.h"
cp "$dir/ferogram-ffi-$version-schema.json" "$root/schema/schema.json"
[ ! -f "$dir/abi.md" ] || cp "$dir/abi.md" "$root/docs/abi.md"
bash "$root/scripts/regenerate.sh"
