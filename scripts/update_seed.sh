#!/bin/sh
# Rewrites bootstrap/seed.ll.xz, the seed scripts/build_seed.sh compiles,
# from the compiler in compiler/ as $GOC (default bin/goc) compiles it.
# Run it after scripts/selfhost.sh passes, when the compiler's source starts
# using something the current seed cannot compile.
set -e
cd "$(dirname "$0")/.."
GOC=${GOC:-bin/goc}
tmp=$(mktemp -d "${TMPDIR:-/tmp}/goc-seed.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
GOC_ROOT="$PWD" "$GOC" -emit-ir -o "$tmp/seed.ll" compiler
xz -9 -T0 -c "$tmp/seed.ll" >bootstrap/seed.ll.xz.new
mv -f bootstrap/seed.ll.xz.new bootstrap/seed.ll.xz
echo "wrote bootstrap/seed.ll.xz ($(wc -c <bootstrap/seed.ll.xz | tr -d ' ') bytes)"
