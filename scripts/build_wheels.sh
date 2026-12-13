#!/usr/bin/env bash
# Usage: scripts/build_wheels.sh [dir=native]
# Builds one Python wheel per platform for which the fetched release has an archive.
# Output: python/dist/*.whl
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
dir="${1:-$root/native}"
version="$(tr -d '[:space:]' < "$root/NATIVE_VERSION")"
declare -A TAG=(
  [x86_64-unknown-linux-gnu]=manylinux2014_x86_64
  [aarch64-unknown-linux-gnu]=manylinux2014_aarch64
  [x86_64-apple-darwin]=macosx_10_12_x86_64
  [aarch64-apple-darwin]=macosx_11_0_arm64
  [x86_64-pc-windows-msvc]=win_amd64
  [aarch64-pc-windows-msvc]=win_arm64
)
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
rm -rf "$root/python/dist"
built=0
for target in "${!TAG[@]}"; do
  archive="$(ls "$dir"/ferogram-ffi-"$version"-"$target".tar.gz "$dir"/ferogram-ffi-"$version"-"$target".zip 2>/dev/null | head -1 || true)"
  [ -n "$archive" ] || { echo "skip $target (no archive)"; continue; }
  mkdir -p "$tmp/$target"
  case "$archive" in *.zip) unzip -q "$archive" -d "$tmp/$target" ;; *) tar -xzf "$archive" -C "$tmp/$target" ;; esac
  lib="$(find "$tmp/$target" -path '*/lib/*' \( -name 'libferogram_ffi.so' -o -name 'libferogram_ffi.dylib' -o -name 'ferogram_ffi.dll' \) | head -1)"
  FEROGRAM_LIB_PATH="$lib" python3 "$root/python/build_wheel.py" "${TAG[$target]}" >/dev/null
  echo "built wheel for $target (${TAG[$target]})"
  built=$((built + 1))
done
[ "$built" -gt 0 ] || { echo "no archives found in $dir" >&2; exit 1; }
ls -l "$root/python/dist" | awk 'NR>1{printf "  %-62s %5.1f MB\n",$9,$5/1048576}'
