#!/usr/bin/env bash
# Usage: scripts/native_summary.sh <artifacts-dir> <version> <ferogram-commit>
# Prints the markdown used for the release notes and the job summary.
set -euo pipefail
dir="$1"; version="$2"; commit="$3"
core="${CORE_REPO:-ankit-chaubey/ferogram}"
base=""
[ -z "${GITHUB_REPOSITORY:-}" ] || base="https://github.com/$GITHUB_REPOSITORY/releases/download/native-v$version"

size() { numfmt --to=si --suffix=B "$(stat -c %s "$1")"; }
link() { # <file> <text>
  if [ -n "$base" ]; then echo "[$2]($base/$(basename "$1"))"; else echo "$2"; fi
}
cell() { # <file or empty>
  if [ -n "$1" ]; then link "$1" "$(size "$1")"; else echo "-"; fi
}
first() { ls "$dir"/$1 2>/dev/null | head -n1 || true; }

# <triple> -> "<sort key>|<platform>|<arch>"
describe() {
  case "$1" in
    x86_64-unknown-linux-gnu)    echo "1a|Linux (glibc)|x86_64" ;;
    aarch64-unknown-linux-gnu)   echo "1b|Linux (glibc)|arm64" ;;
    x86_64-unknown-linux-musl)   echo "2a|Linux (musl)|x86_64" ;;
    aarch64-unknown-linux-musl)  echo "2b|Linux (musl)|arm64" ;;
    aarch64-linux-android)       echo "3a|Android|arm64-v8a" ;;
    armv7-linux-androideabi)     echo "3b|Android|armeabi-v7a" ;;
    x86_64-linux-android)        echo "3c|Android|x86_64" ;;
    aarch64-apple-darwin)        echo "4a|macOS|arm64" ;;
    x86_64-apple-darwin)         echo "4b|macOS|x86_64" ;;
    aarch64-apple-ios)           echo "5a|iOS|arm64" ;;
    aarch64-apple-ios-sim)       echo "5b|iOS simulator|arm64" ;;
    x86_64-pc-windows-msvc)      echo "6a|Windows|x86_64" ;;
    aarch64-pc-windows-msvc)     echo "6b|Windows|arm64" ;;
    *)                           echo "9|$1|" ;;
  esac
}

abi="$(sed -nE 's/^#define[[:space:]]+FG_ABI_VERSION[[:space:]]+([0-9]+).*/\1/p' "$dir/ferogram.h" 2>/dev/null || true)"
facts="$(python3 - "$dir/ferogram-ffi-$version-schema.json" 2>/dev/null <<'PY' || true
import json, sys
d = json.load(open(sys.argv[1]))
print(f"TL layer {d['layer']} · {len(d['functions'])} functions")
PY
)"

line="Built from ferogram [\`${commit:0:7}\`](https://github.com/$core/commit/$commit)"
[ -z "$abi" ] || line+=" · ABI $abi"
[ -z "$facts" ] || line+=" · $facts"
echo "$line"
echo
echo "| Platform | Arch | Shared | Static |"
echo "|---|---|---|---|"
targets="$(ls "$dir" | sed -nE "s/^(ferogram-ffi|libferogram_ffi-static)-$version-(.*)\.(tar\.gz|zip)$/\2/p" | sort -u)"
for t in $targets; do
  echo "$(describe "$t")|$t"
done | sort -t'|' -k1,1 | while IFS='|' read -r _ platform arch t; do
  echo "| $platform | $arch | $(cell "$(first "ferogram-ffi-$version-$t.*")") | $(cell "$(first "libferogram_ffi-static-$version-$t.*")") |"
done
if ls "$dir" | grep -q -- '-ios'; then echo; echo "iOS ships static libraries only."; fi
echo
files=()
for f in ferogram.h abi.md "ferogram-ffi-$version-schema.json" SHA256SUMS.txt; do
  [ -f "$dir/$f" ] || continue
  files+=("$(link "$dir/$f" "\`$f\`") ($(size "$dir/$f"))")
done
printf '%s' "${files[0]}"; for f in "${files[@]:1}"; do printf ' · %s' "$f"; done; echo
echo
echo "Verify downloads with \`sha256sum -c SHA256SUMS.txt\`."
exit 0
