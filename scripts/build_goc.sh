#!/bin/sh
# Builds bin/goc, the goc compiler, which is written in goc (compiler/):
#   1. the runtime and the LLVM bridge (scripts/build_cabi.sh);
#   2. a seed compiler: $GOC_SEED, else the bin/goc already there, else
#      bin/goc-seed, which scripts/build_seed.sh compiles with clang from
#      the compiler's own LLVM IR in bootstrap/seed.ll.xz;
#   3. bin/goc, compiled from compiler/ by the seed.
# scripts/selfhost.sh then checks that the compiler reproduces itself.
#
# GOC_OUT names the output (default bin/goc). GOC_SKIP_CABI=1: step 1 has
# run already.
set -e
cd "$(dirname "$0")/.."
root=$PWD
dest=${GOC_OUT:-bin/goc}
mkdir -p bin

[ "${GOC_SKIP_CABI:-0}" = 1 ] || scripts/build_cabi.sh
seed=${GOC_SEED:-}
if [ -z "$seed" ] && [ -x bin/goc ]; then
  seed="$root/bin/goc"
fi
if [ -z "$seed" ]; then
  scripts/build_seed.sh
  seed="$root/bin/goc-seed"
fi
GOC_ROOT="$root" PKG_CONFIG_PATH="$root/bridge/llvm${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}" \
  "$seed" build -o "$dest.new" compiler
# Replace atomically: other jobs may be running bin/goc.
mv -f "$dest.new" "$dest"
echo "built $dest (seed $seed)"
