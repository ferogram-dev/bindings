#!/usr/bin/env bash
# Usage: scripts/host_lib.sh [dir=native]
# Unpacks the shared library for this machine from the fetched archives and prints its path.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
dir="${1:-$root/native}"
version="$(tr -d '[:space:]' < "$root/NATIVE_VERSION")"
case "$(uname -s)-$(uname -m)" in
  Linux-x86_64)  target=x86_64-unknown-linux-gnu ;;
  Linux-aarch64) target=aarch64-unknown-linux-gnu ;;
  Darwin-arm64)  target=aarch64-apple-darwin ;;
  Darwin-x86_64) target=x86_64-apple-darwin ;;
  *) echo "unsupported platform $(uname -s)-$(uname -m)" >&2; exit 1 ;;
esac
[ "$(uname -o 2>/dev/null)" = "Android" ] && target=aarch64-linux-android
archive="$dir/ferogram-ffi-$version-$target.tar.gz"
[ -f "$archive" ] || { echo "$archive not found; run scripts/fetch_native.sh" >&2; exit 1; }
out="$dir/host"
rm -rf "$out"; mkdir -p "$out"
tar -xzf "$archive" -C "$out" --strip-components=1
ls "$out"/lib/libferogram_ffi.* | head -1
