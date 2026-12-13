#!/usr/bin/env bash
# Usage: scripts/package_native.sh <ferogram-dir> <target-triple> [profile=dist] [out-dir=dist-out]
#
# Writes up to two archives per target:
#   ferogram-ffi-<version>-<target>           shared library, header, docs
#   libferogram_ffi-static-<version>-<target> static library, header
# The static one is large (links every dependency), so it is separate.
set -euo pipefail
ROOT="$(cd "$1" && pwd)"; TARGET="$2"; PROFILE="${3:-dist}"; OUT="${4:-dist-out}"
BIN="$ROOT/target/$TARGET/$PROFILE"
# native builds without --target land in target/<profile>
[ -d "$BIN" ] || BIN="$ROOT/target/$PROFILE"
VER="$(grep -m1 '^version' "$ROOT/Cargo.toml" | sed 's/.*"\(.*\)".*/\1/')"
mkdir -p "$OUT"

archive() { # <name> <files...>
  local name="$1"; shift
  local stage="$OUT/$name"
  rm -rf "$stage"; mkdir -p "$stage/lib" "$stage/include"
  for f in "$@"; do cp "$BIN/$f" "$stage/lib/"; done
  cp "$ROOT/ferogram-ffi/include/ferogram.h" "$stage/include/"
  cp "$ROOT/LICENSE-MIT" "$ROOT/LICENSE-APACHE" "$stage/"
  case "$name" in ferogram-ffi-*) cp "$ROOT/ferogram-ffi/README.md" "$stage/" ;; esac
  case "$TARGET" in
    *windows*) (cd "$stage" && { 7z a -tzip -bd -bso0 "../$name.zip" . >/dev/null 2>&1 || zip -qr "../$name.zip" .; }) ;;
    *) tar -czf "$OUT/$name.tar.gz" -C "$OUT" "$name" ;;
  esac
  rm -rf "$stage"
  echo "packaged $name"
}

present() { for f in "$@"; do if [ -f "$BIN/$f" ]; then echo "$f"; fi; done; }

shared=($(present libferogram_ffi.so libferogram_ffi.dylib ferogram_ffi.dll ferogram_ffi.dll.lib))
static=($(present libferogram_ffi.a ferogram_ffi.lib))
[ ${#shared[@]} -gt 0 ] || [ ${#static[@]} -gt 0 ] || { echo "no artifacts in $BIN" >&2; exit 1; }

[ ${#shared[@]} -eq 0 ] || archive "ferogram-ffi-$VER-$TARGET" "${shared[@]}"
[ ${#static[@]} -eq 0 ] || archive "libferogram_ffi-static-$VER-$TARGET" "${static[@]}"
