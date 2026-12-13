#!/usr/bin/env bash
# Usage: scripts/bundle_natives.sh <dir with ferogram-ffi-*.tar.gz / .zip release archives>
# Copies each shared library into src/main/resources/<jna platform>/ so it ships inside the jar.
set -euo pipefail
SRC="$1"
RES="$(cd "$(dirname "$0")/.." && pwd)/src/main/resources"
declare -A PREFIX=(
  [x86_64-unknown-linux-gnu]=linux-x86-64
  [aarch64-unknown-linux-gnu]=linux-aarch64
  [x86_64-apple-darwin]=darwin-x86-64
  [aarch64-apple-darwin]=darwin-aarch64
  [x86_64-pc-windows-msvc]=win32-x86-64
  [aarch64-pc-windows-msvc]=win32-aarch64
  [aarch64-linux-android]=android-aarch64
  [armv7-linux-androideabi]=android-arm
  [x86_64-linux-android]=android-x86-64
)
tmp="$(mktemp -d)"
for target in "${!PREFIX[@]}"; do
  archive="$(ls "$SRC"/ferogram-ffi-*-"$target".tar.gz "$SRC"/ferogram-ffi-*-"$target".zip 2>/dev/null | head -1 || true)"
  [ -n "$archive" ] || { echo "skip $target (no archive)"; continue; }
  dir="$tmp/$target"; mkdir -p "$dir"
  case "$archive" in
    *.zip) unzip -q "$archive" -d "$dir" ;;
    *) tar -xzf "$archive" -C "$dir" ;;
  esac
  mkdir -p "$RES/${PREFIX[$target]}"
  find "$dir" -path '*/lib/*' \( -name '*.so' -o -name '*.dylib' -o -name 'ferogram_ffi.dll' \) \
    -exec cp {} "$RES/${PREFIX[$target]}/" \;
  echo "bundled $target -> ${PREFIX[$target]}"
done
rm -rf "$tmp"
