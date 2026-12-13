#!/usr/bin/env bash
# Regenerates every typed API from schema/schema.json.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
schema="$root/schema/schema.json"
python3 "$root/python/generate.py" --schema "$schema"
python3 "$root/kotlin/generate.py" --schema "$schema"
python3 "$root/go/generate.py" --schema "$schema"
python3 "$root/node/generate.py" --schema "$schema"
python3 "$root/cpp/generate.py" --schema "$schema"
