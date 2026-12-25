#!/bin/sh
# Generates simd_{darwin,linux}_arm64.S of std/encoding/json from simd.c.
# usage: gen.sh [outdir]
set -e
d=$(cd "$(dirname "$0")" && pwd)
exec "$d/../simdgen.sh" "$d/simd.c" jk "${1:-$d/../../std/encoding/json}"
