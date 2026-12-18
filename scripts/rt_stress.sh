#!/bin/sh
# Builds the C-ABI runtime's C++ tests (runtime/cabi/tests/*.cpp) against
# the AddressSanitizer runtime (runtime/cabi/libgoc_rt_asan.a; run
# scripts/build_cabi.sh first) and runs each guarded; alloc_stress also
# against the plain and TSan runtimes. RT_STRESS_ITERS sets
# the iterations of the looping cases (default 1000).
#
#   scripts/rt_stress.sh              every test program
#   scripts/rt_stress.sh thread_stress one of them (any case filter after it
#                                     is passed to the program)
cd "$(dirname "$0")/.." || exit 1
LLVM_DIR="${GOC_LLVM_DIR:-/opt/homebrew/opt/llvm@22}"
CXX="$LLVM_DIR/bin/clang++"
[ -x "$CXX" ] || CXX=clang++
GUARD_SECS=${GUARD_SECS:-180}
GUARD_MB=${GUARD_MB:-4096}
. scripts/guard.sh
out=$(mktemp -d "${TMPDIR:-/tmp}/rt_stress.XXXXXX")
trap 'rm -rf "$out"' EXIT
case "$(uname -s)" in
  Linux) libs="-lpthread -lm -latomic" ;;
  *) libs="" ;;
esac
status=0
for src in runtime/cabi/tests/*.cpp; do
  name=$(basename "$src" .cpp)
  [ $# -gt 0 ] && [ "$1" != "$name" ] && continue
  # shellcheck disable=SC2086
  if ! "$CXX" -std=c++17 -O1 -g -fsanitize=address -fno-omit-frame-pointer \
       -Iruntime/cabi "$src" runtime/cabi/libgoc_rt_asan.a $libs -o "$out/$name" 2>"$out/$name.build"; then
    echo "rt_stress $name: build FAILED"; head -20 "$out/$name.build"; status=1; continue
  fi
  shift_arg=""
  [ $# -gt 1 ] && shift_arg=$2
  if guarded "$out/$name" $shift_arg >"$out/$name.out" 2>&1 && ! grep -q "ERROR: AddressSanitizer" "$out/$name.out"; then
    cat "$out/$name.out"
  else
    # The report's first lines name the error; the tail has the summary.
    echo "rt_stress $name: FAILED"
    grep -v '^    #' "$out/$name.out" | grep -A12 -m1 'ERROR: AddressSanitizer'
    tail -30 "$out/$name.out"; status=1
  fi
done
# alloc_stress again on the allocator the ASan runtime replaces with malloc
# (rt_alloc.inc): the plain runtime, and the TSan one for its atomics.
for variant in plain tsan; do
  [ $# -gt 0 ] && [ "$1" != alloc_stress ] && continue
  if [ $variant = tsan ]; then
    flags="-fsanitize=thread"; lib=runtime/cabi/libgoc_rt_tsan.a
  else
    flags=""; lib=runtime/cabi/libgoc_rt.a
  fi
  [ -f "$lib" ] || continue
  name=alloc_stress_$variant
  # shellcheck disable=SC2086
  if ! "$CXX" -std=c++17 -O1 -g $flags -fno-omit-frame-pointer \
       -Iruntime/cabi runtime/cabi/tests/alloc_stress.cpp "$lib" $libs -o "$out/$name" 2>"$out/$name.build"; then
    echo "rt_stress $name: build FAILED"; head -20 "$out/$name.build"; status=1; continue
  fi
  if guarded "$out/$name" >"$out/$name.out" 2>&1 && ! grep -q "WARNING: ThreadSanitizer" "$out/$name.out"; then
    sed "s/^alloc_stress/$name/" "$out/$name.out"
  else
    echo "rt_stress $name: FAILED"; grep -A20 -m1 'WARNING: ThreadSanitizer' "$out/$name.out"
    tail -30 "$out/$name.out"; status=1
  fi
done
exit $status
