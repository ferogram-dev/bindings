#!/bin/sh
# The module ships its own copy of the C header, because `go get` only downloads this directory.
# Run after changing include/ferogram.h.
set -e
here=$(cd "$(dirname "$0")/.." && pwd)
cp "$here/../include/ferogram.h" "$here/include/ferogram.h"
