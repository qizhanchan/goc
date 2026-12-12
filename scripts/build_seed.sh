#!/bin/sh
# Builds bin/goc-seed, a goc compiler made without a goc compiler: clang
# compiles bootstrap/seed.ll.xz, the LLVM IR that goc emits for compiler/
# (`goc -emit-ir compiler`), and links it with the runtime and the LLVM
# bridge. The IR names no target and assumes only a 64-bit little-endian
# machine, so one seed serves macOS and Linux, arm64 and x86-64.
#
# scripts/build_goc.sh runs this when there is no bin/goc and no $GOC_SEED;
# scripts/update_seed.sh writes a new bootstrap/seed.ll.xz.
# Needs scripts/build_cabi.sh to have run.
set -e
cd "$(dirname "$0")/.."

LLVM_DIR="${GOC_LLVM_DIR:-/opt/homebrew/opt/llvm@22}"
CC="$LLVM_DIR/bin/clang"
CXX="$LLVM_DIR/bin/clang++"
if [ ! -x "$CC" ]; then
  CC=clang
  CXX=clang++
fi

tmp=$(mktemp -d "${TMPDIR:-/tmp}/goc-seed.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
xz -dc bootstrap/seed.ll.xz >"$tmp/seed.ll"

cxxlib=-lstdc++
extra_ldflags=
if [ "$(uname -s)" = Darwin ]; then
  cxxlib=-lc++
elif [ "$(uname -s)" = Linux ]; then
  # Match std/os/sys.goc's //goc:ldflags linux directive.
  extra_ldflags="-Wl,--defsym=__error=__errno_location -Wl,--defsym=_NSGetEnviron=__errno_location"
fi
# clang fills in the host's target for IR that names none.
"$CC" -O2 -Wno-override-module -c "$tmp/seed.ll" -o "$tmp/seed.o"
mkdir -p bin
# shellcheck disable=SC2046,SC2086
"$CXX" "$tmp/seed.o" runtime/cabi/libgoc_rt.a bridge/llvm/libgoc_llvm_bridge.a \
  $(PKG_CONFIG_PATH=bridge/llvm pkg-config --libs goc-llvm) \
  $extra_ldflags $cxxlib -lm -lpthread -o bin/goc-seed.new
mv -f bin/goc-seed.new bin/goc-seed
echo "built bin/goc-seed from bootstrap/seed.ll.xz"
