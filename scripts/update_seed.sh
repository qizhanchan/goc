#!/bin/sh
# Rewrites bootstrap/seed.ll.xz, the seed scripts/build_seed.sh compiles,
# from the compiler in compiler/ as $GOC (default bin/goc) compiles it.
# Run it after scripts/selfhost.sh passes, when the compiler's source starts
# using something the current seed cannot compile.
#
# -tags noasm: the seed is one file of IR for every machine, linked with no
# assembly (crypto/sha256, which the build cache uses, has some). -tags seed:
# and it calls only what macOS and Linux both have (compiler/lsp_mem_*.goc).
set -e
cd "$(dirname "$0")/.."
GOC=${GOC:-bin/goc}
tmp=$(mktemp -d "${TMPDIR:-/tmp}/goc-seed.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
GOC_ROOT="$PWD" "$GOC" -emit-ir -tags noasm,seed -o "$tmp/seed.ll" compiler
xz -9 -T0 -c "$tmp/seed.ll" >bootstrap/seed.ll.xz.new
mv -f bootstrap/seed.ll.xz.new bootstrap/seed.ll.xz
echo "wrote bootstrap/seed.ll.xz ($(wc -c <bootstrap/seed.ll.xz | tr -d ' ') bytes)"
