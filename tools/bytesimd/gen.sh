#!/bin/sh
# Generates simd_{darwin,linux}_arm64.S of std/internal/bytealg from simd.c.
# usage: gen.sh [outdir]
set -e
d=$(cd "$(dirname "$0")" && pwd)
exec "$d/../simdgen.sh" "$d/simd.c" bk "${1:-$d/../../std/internal/bytealg}"
