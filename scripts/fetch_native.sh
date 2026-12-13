#!/usr/bin/env bash
# Usage: scripts/fetch_native.sh [dest=native]
#
# Downloads the native release named in NATIVE_VERSION (tag native-v<version> of this repository,
# made by the build-native workflow) into <dest>: the shared-library archives for every platform,
# ferogram.h, and the schema. Checksums are verified.
# The large static-library archives are skipped.
#
# Set FEROGRAM_RELEASE_DIR to copy from a local folder instead, for example a fresh local build.
# Set NATIVE_REPO to read from another repository (default: the repository running the workflow,
# else ferogram-dev/bindings).
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
dest="${1:-$root/native}"
version="$(tr -d '[:space:]' < "$root/NATIVE_VERSION")"
repo="${NATIVE_REPO:-${GITHUB_REPOSITORY:-ferogram-dev/bindings}}"
mkdir -p "$dest"

if [ -n "${FEROGRAM_RELEASE_DIR:-}" ]; then
  src="$FEROGRAM_RELEASE_DIR"
  [ -f "$src/SHA256SUMS.txt" ] || { echo "no SHA256SUMS.txt in $src" >&2; exit 1; }
  cp "$src/SHA256SUMS.txt" "$dest/"
  grep -v 'libferogram_ffi-static-' "$dest/SHA256SUMS.txt" | awk '{print $2}' | tr -d '*' | while read -r name; do
    cp "$src/$name" "$dest/$name"
  done
else
  base="https://github.com/$repo/releases/download/native-v$version"
  curl -fsSL "$base/SHA256SUMS.txt" -o "$dest/SHA256SUMS.txt"
  grep -v 'libferogram_ffi-static-' "$dest/SHA256SUMS.txt" | awk '{print $2}' | tr -d '*' | while read -r name; do
    echo "downloading $name"
    curl -fsSL "$base/$name" -o "$dest/$name"
  done
fi

(cd "$dest" && grep -v 'libferogram_ffi-static-' SHA256SUMS.txt | sha256sum -c --quiet -)
echo "ferogram-ffi $version fetched into $dest"
ls "$dest" | sed 's/^/  /'
