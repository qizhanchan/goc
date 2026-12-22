#!/bin/sh
# Builds the C-ABI runtime (runtime/cabi/libgoc_rt.a) and the thin LLVM 22
# bridge (bridge/llvm/libgoc_llvm_bridge.a) for the 0.5 self-hosted compiler.
set -e
cd "$(dirname "$0")/.."
mkdir -p bin

LLVM_DIR="${GOC_LLVM_DIR:-/opt/homebrew/opt/llvm@22}"
CXX="$LLVM_DIR/bin/clang++"
AR="$LLVM_DIR/bin/llvm-ar"
if [ ! -x "$CXX" ]; then
  CXX="clang++"
  AR="ar"
fi

# Nothing to do when no input changed since the last full build: the
# sources under bridge/ and runtime/, this script and the toolchain. The
# stamp holds their digest (GOC_FORCE_CABI=1 rebuilds anyway).
stamp=runtime/cabi/.build-stamp
digest=$({ find bridge runtime -type f \( -name '*.cpp' -o -name '*.c' -o -name '*.h' -o -name '*.inc' -o -name '*.m' \) | LC_ALL=C sort | xargs shasum; shasum scripts/build_cabi.sh; echo "$CXX $LLVM_DIR"; "$CXX" --version 2>/dev/null | head -1; } | shasum | cut -d' ' -f1)
if [ "${GOC_FORCE_CABI:-0}" != 1 ] && [ -f "$stamp" ] && [ "$(cat "$stamp")" = "$digest" ] &&
   [ -f runtime/cabi/libgoc_rt.a ] && [ -f bridge/llvm/libgoc_llvm_bridge.a ] && [ -x bin/goc-clang ]; then
  echo "runtime and bridges up to date"
  exit 0
fi
rm -f "$stamp"

echo "building bridge/llvm/libgoc_llvm_bridge.a ..."
# Names the bridge in the build cache's keys (llvm_bridge.cpp).
bridge_digest=$({ cat bridge/llvm/*.cpp bridge/llvm/*.h; echo "$LLVM_DIR"; "$CXX" --version 2>/dev/null | head -1; } | shasum | cut -d' ' -f1)
"$CXX" -std=c++17 -O2 -fno-exceptions -Wall -Wextra \
  -isystem "$LLVM_DIR/include" -DGOC_BRIDGE_DIGEST="\"$bridge_digest\"" \
  -c bridge/llvm/llvm_bridge.cpp -o bridge/llvm/llvm_bridge.o
"$CXX" -std=c++17 -O2 -fno-exceptions -Wall -Wextra \
  -isystem "$LLVM_DIR/include" \
  -c bridge/llvm/pcln.cpp -o bridge/llvm/pcln.o
"$CXX" -std=c++17 -O2 -fno-exceptions -Wall -Wextra \
  -isystem "$LLVM_DIR/include" \
  -c bridge/llvm/partition.cpp -o bridge/llvm/partition.o
rm -f bridge/llvm/libgoc_llvm_bridge.a
"$AR" rcs bridge/llvm/libgoc_llvm_bridge.a bridge/llvm/llvm_bridge.o bridge/llvm/pcln.o bridge/llvm/partition.o
rm -f bridge/llvm/llvm_bridge.o bridge/llvm/pcln.o bridge/llvm/partition.o

echo "building bin/goc-clang ..."
"$CXX" -std=c++17 -O2 -isystem "$LLVM_DIR/include" \
  bridge/clang/goc_clang.cpp -L"$LLVM_DIR/lib" -lclang \
  -Wl,-rpath,"$LLVM_DIR/lib" -o bin/goc-clang.new
mv -f bin/goc-clang.new bin/goc-clang

# goc links LLVM through `//goc:pkg-config goc-llvm` (compiler/llvm.goc);
# this .pc file points it at $GOC_LLVM_DIR.
LLVM_LIBDIR="$LLVM_DIR/lib"
LLVM_LIB=$(cd "$LLVM_LIBDIR" 2>/dev/null && ls libLLVM-*.dylib libLLVM-*.so libLLVM.so 2>/dev/null | head -1 | sed -e 's/^lib//' -e 's/\.dylib$//' -e 's/\.so$//')
[ -n "$LLVM_LIB" ] || LLVM_LIB=LLVM
cat >bridge/llvm/goc-llvm.pc <<EOF
Name: goc-llvm
Description: LLVM for the goc self-hosted compiler
Version: 22
Libs: -L$LLVM_LIBDIR -l$LLVM_LIB -Wl,-rpath,$LLVM_LIBDIR
Cflags:
EOF

if pkg-config --exists libonnxruntime 2>/dev/null; then
  echo "building bridge/onnx/libgoc_onnx.a ..."
  "$CXX" -std=c++20 -O2 -fPIC \
    $(pkg-config --cflags libonnxruntime) \
    -c bridge/onnx/onnx_shim.cpp -o bridge/onnx/onnx_shim.o
  "$AR" rcs bridge/onnx/libgoc_onnx.a bridge/onnx/onnx_shim.o
  rm -f bridge/onnx/onnx_shim.o
fi

echo "building runtime/bare/libgoc_bare.a ..."
"$CXX" --target=thumbv7m-none-eabi -mcpu=cortex-m3 -mthumb -std=c++17 -O2 \
  -ffreestanding -fno-exceptions -nostdinc++ -I runtime \
  -c runtime/bare/goc_bare.cpp -o runtime/bare/goc_bare.o
"$AR" rcs runtime/bare/libgoc_bare.a runtime/bare/goc_bare.o
rm -f runtime/bare/goc_bare.o

# wasm32-unknown-unknown has the same core layer (docs/spec 33 2.2).
echo "building runtime/bare/libgoc_bare_wasm32.a ..."
"$CXX" --target=wasm32-unknown-unknown -std=c++17 -O2 \
  -ffreestanding -fno-exceptions -nostdinc++ -I runtime \
  -c runtime/bare/goc_bare.cpp -o runtime/bare/goc_bare_wasm32.o
"$AR" rcs runtime/bare/libgoc_bare_wasm32.a runtime/bare/goc_bare_wasm32.o
rm -f runtime/bare/goc_bare_wasm32.o

# On macOS, build for the deployment target goc links with (compiler/link.goc,
# bridge/llvm resolve_triple); otherwise ld64 warns that the objects are newer.
min_flag=""
if [ "$(uname -s)" = Darwin ]; then
  if [ "$(uname -m)" = x86_64 ]; then
    min_flag="-mmacosx-version-min=10.15"
  else
    min_flag="-mmacosx-version-min=11.0"
  fi
fi

build_rt() {
  out_lib="$1"
  san_flags="$2 $min_flag"
  opt_flag="$3"
  echo "building $out_lib ..."
  objs=""
  for f in rt_core rt_thread rt_prof rt_trace rt_json rt_evloop rt_async rt_wasi rt_wasi_sjlj rt_unwind; do
    obj="runtime/cabi/$f.o"
    # rt_async.cpp uses clang's coroutine builtins, which need C++20.
    std_flag=-std=c++17
    [ "$f" = rt_async ] && std_flag=-std=c++20
    # Host runtime enables exceptions so panics can unwind through runtime frames
    # (goc_panic, goc_bounds_fail, goc_coro_resume, etc.) back to runtime.Catch.
    # shellcheck disable=SC2086
    "$CXX" "$std_flag" "$opt_flag" -fexceptions -Wall -Wextra \
      -fno-omit-frame-pointer $san_flags \
      -Iruntime/cabi \
      -c "runtime/cabi/$f.cpp" -o "$obj"
    objs="$objs $obj"
  done
  # Replace atomically: builds running meanwhile link the old one.
  rm -f "$out_lib.new"
  # shellcheck disable=SC2086
  "$AR" rcs "$out_lib.new" $objs
  mv -f "$out_lib.new" "$out_lib"
  # shellcheck disable=SC2086
  rm -f $objs
}

build_rt runtime/cabi/libgoc_rt.a "" -O2

# The runtime for WASI 0.1 and 0.2 (docs/spec 33 2.3), over wasi-libc and
# libc++ from a WASI sysroot ($WASI_SYSROOT, or Homebrew's wasi-libc and
# wasi-runtimes). Skipped when there is none.
wasi_sysroot="${WASI_SYSROOT:-}"
for d in /opt/homebrew/share/wasi-sysroot /usr/local/share/wasi-sysroot /opt/wasi-sdk/share/wasi-sysroot; do
  [ -z "$wasi_sysroot" ] && [ -d "$d/include/wasm32-wasip1" ] && wasi_sysroot=$d
done
if [ -n "$wasi_sysroot" ]; then
  for w in wasip1 wasip2; do
    echo "building runtime/cabi/libgoc_rt_$w.a ..."
    objs=""
    for f in rt_core rt_thread rt_prof rt_trace rt_json rt_evloop rt_async rt_wasi rt_wasi_sjlj rt_unwind; do
      obj="runtime/cabi/${f}_$w.o"
      std_flag=-std=c++17
      [ "$f" = rt_async ] && std_flag=-std=c++20
      # setjmp/longjmp as wasm exceptions, for std/testing only (33 2.5).
      sjlj=""
      [ "$f" = rt_wasi_sjlj ] && sjlj="-mllvm -wasm-enable-sjlj -mllvm -wasm-use-legacy-eh=false"
      # shellcheck disable=SC2086
      "$CXX" --target=wasm32-$w --sysroot="$wasi_sysroot" "$std_flag" -O2 $sjlj \
        -fno-exceptions -Wall -Wextra -D_WASI_EMULATED_SIGNAL \
        -D_WASI_EMULATED_PROCESS_CLOCKS -D_WASI_EMULATED_MMAN -D_WASI_EMULATED_GETPID \
        -Iruntime/cabi -c "runtime/cabi/$f.cpp" -o "$obj"
      objs="$objs $obj"
    done
    rm -f "runtime/cabi/libgoc_rt_$w.a"
    # shellcheck disable=SC2086
    "$AR" rcs "runtime/cabi/libgoc_rt_$w.a" $objs
    # shellcheck disable=SC2086
    rm -f $objs
  done
else
  echo "no WASI sysroot: skipping runtime/cabi/libgoc_rt_wasip1.a and _wasip2.a"
fi
build_rt runtime/cabi/libgoc_rt_asan.a "-fsanitize=address -fno-sanitize-recover=all" -O1
build_rt runtime/cabi/libgoc_rt_ubsan.a "-fsanitize=undefined -fno-sanitize-recover=all" -O1
build_rt runtime/cabi/libgoc_rt_asan_ubsan.a "-fsanitize=address,undefined -fno-sanitize-recover=all" -O1
build_rt runtime/cabi/libgoc_rt_tsan.a "-fsanitize=thread" -O1

echo "built:"
ls -lh bridge/llvm/libgoc_llvm_bridge.a runtime/cabi/libgoc_rt*.a runtime/bare/libgoc_bare*.a

echo "$digest" >"$stamp"
