#!/usr/bin/env bash
# Usage: scripts/bundle_natives.sh <dir with ferogram-ffi-*.tar.gz / .zip release archives>
# Copies each shared library into native/<process.platform>-<process.arch>/ so it ships in the package.
set -euo pipefail
SRC="$1"
DEST="$(cd "$(dirname "$0")/.." && pwd)/native"
declare -A PLATFORM=(
  [x86_64-unknown-linux-gnu]=linux-x64
  [aarch64-unknown-linux-gnu]=linux-arm64
  [x86_64-apple-darwin]=darwin-x64
  [aarch64-apple-darwin]=darwin-arm64
  [x86_64-pc-windows-msvc]=win32-x64
  [aarch64-pc-windows-msvc]=win32-arm64
)
tmp="$(mktemp -d)"
for target in "${!PLATFORM[@]}"; do
  archive="$(ls "$SRC"/ferogram-ffi-*-"$target".tar.gz "$SRC"/ferogram-ffi-*-"$target".zip 2>/dev/null | head -1 || true)"
  [ -n "$archive" ] || { echo "skip $target (no archive)"; continue; }
  dir="$tmp/$target"; mkdir -p "$dir"
  case "$archive" in
    *.zip) unzip -q "$archive" -d "$dir" ;;
    *) tar -xzf "$archive" -C "$dir" ;;
  esac
  mkdir -p "$DEST/${PLATFORM[$target]}"
  find "$dir" -path '*/lib/*' \( -name '*.so' -o -name '*.dylib' -o -name 'ferogram_ffi.dll' \) \
    -exec cp {} "$DEST/${PLATFORM[$target]}/" \;
  echo "bundled $target -> ${PLATFORM[$target]}"
done
rm -rf "$tmp"
