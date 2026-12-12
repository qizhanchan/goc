#!/bin/sh
# Runs inside the Linux container (scripts/linux/selfhost.sh): builds the
# runtime and bridges, compiles the seed IR into bin/goc-seed, then the
# three-stage self-host with goc_check, sanitize and stdlib_check on Stage 3.
set -e
export GOC_LLVM_DIR=${GOC_LLVM_DIR:-/usr/lib/llvm-22}
export PATH="$GOC_LLVM_DIR/bin:$PATH"
uname -sm
scripts/build_cabi.sh >/dev/null
clang -O2 -c seed.ll -o seed.o
# shellcheck disable=SC2046
clang++ seed.o runtime/cabi/libgoc_rt.a bridge/llvm/libgoc_llvm_bridge.a \
  $(PKG_CONFIG_PATH=bridge/llvm pkg-config --libs goc-llvm) \
  -lstdc++ -lm -lpthread -o bin/goc-seed
echo "linux: seed compiler built from macOS IR"
cp bin/goc-seed bin/goc
# Everything runs under amd64 emulation here, several times slower than
# natively: give the guarded steps more time.
export GUARD_SECS=${GUARD_SECS:-900}
# AddressSanitizer checks goc code and the C/C++ runtime; UBSan checks
# only the C/C++ runtime (it is a Clang front-end instrumentation and puts
# nothing into the LLVM IR goc emits), see scripts/sanitize.sh. Under amd64
# emulation ASan's allocator can abort on the emulator's high addresses;
# sanitize.sh retries exactly that abort, and fails on anything else.
export SANITIZERS=${SANITIZERS:-address undefined}
# Go's runtime crashes under the emulation (lfstack.push), so the standard
# library check runs the goc side only by default (its Output comments
# are the Go-proved ones, checked equal to example_test.go's). Set
# STDLIB_GO=1 on real x86-64.
export STDLIB_GO=${STDLIB_GO:-0}
echo "linux: sanitizers: $SANITIZERS (undefined = C/C++ runtime only); stdlib_check with STDLIB_GO=$STDLIB_GO"
GOC_SEED="$PWD/bin/goc-seed" scripts/selfhost.sh
