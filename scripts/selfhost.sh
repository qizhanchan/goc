#!/bin/sh
# Go 1.5-style self-host check:
#   stage0 = $GOC_SEED, or bin/goc as scripts/build_goc.sh builds it
#   stage1 = stage0 compiles compiler/
#   stage2 = stage1 compiles compiler/
#   stage3 = stage2 compiles compiler/
# stage2 and stage3 must be byte-identical although they are built to
# different directories, under different names, from different working
# directories and from copies of compiler/ at different absolute paths, and
# so must their LLVM IR and a -debug build of the same program. A main
# package's files are named relative to the working directory (Spec34.3.2),
# so both stages see compiler/ as ./compiler; only the absolute paths differ,
# and none of them may reach the binary.  Stage 3 then passes scripts/goc_check.sh
# (SELFHOST_GOC_CHECK=1, the default) and, with
# SELFHOST_SANITIZE=1 (the default), scripts/sanitize.sh; then
# scripts/stdlib_check.sh (SELFHOST_STDLIB=1, the default), also with
# SANITIZE=address when ASan is among the sanitizers. SELFHOST_QUICK=1
# leaves out the sanitizer phases; SELFHOST_PART is goc_check.sh's
# GOC_CHECK_PART (scripts/check.sh gate: core).
set -e
cd "$(dirname "$0")/.."
root=$PWD
# The physical path: stage 3's GOC_ROOT lies below it and must match the
# working directory the compiler sees (macOS's $TMPDIR is under the
# /var -> /private/var link).
out=$(cd "$(mktemp -d "${TMPDIR:-/tmp}/goc-selfhost.XXXXXX")" && pwd -P)
trap 'rm -rf "$out"' EXIT
mkdir -p "$out/a" "$out/b/root"

# guarded CMD...: CMD in its own process group, killed (the whole group)
# past $GUARD_SECS seconds or $GUARD_MB MB, since a miscompiled compiler
# can loop or allocate without end.
GUARD_SECS=${GUARD_SECS:-600}
GUARD_MB=${GUARD_MB:-4096}
. scripts/guard.sh

# GOC_SEED names a ready seed compiler (scripts/linux/selfhost.sh builds one
# from the IR that bin/goc emits; scripts/build_seed.sh from bootstrap/).
seed=${GOC_SEED:-}
# GOC_SKIP_CABI=1: the runtime and bridges are built already (CI builds
# them, and the seed, in the step before).
[ "${GOC_SKIP_CABI:-0}" = 1 ] || scripts/build_cabi.sh
export GOC_ROOT="$root"
if [ -z "$seed" ]; then
  # The bin/goc there was compiles compiler/ into a new bin/goc: that is
  # stage 1 (built by the previous compiler from these sources).
  GOC_SKIP_CABI=1 scripts/build_goc.sh
  cp "$root/bin/goc" "$out/stage1"
else
  guarded "$seed" build -o "$out/stage1" compiler
fi
guarded "$out/stage1" build -o "$out/a/stage2" compiler
# Stage 3: another directory, another name, another working directory, and
# the toolchain tree at another absolute path: $out/b/root holds a copy of
# compiler/ and links to the rest of $root, and is GOC_ROOT. Spec34.3.2 names
# a main package's files relative to the working directory, so stage 3 is
# built from that tree's root as stage 2 is from $root: compiler/ is
# ./compiler for both.
for e in "$root"/*; do
  [ "$(basename "$e")" = compiler ] || ln -s "$e" "$out/b/root/"
done
cp -R "$root/compiler" "$out/b/root/compiler"
(cd "$out/b/root" && export GOC_ROOT="$out/b/root" && guarded "$out/a/stage2" build -o ../goc-stage3 compiler)
stage2="$out/a/stage2"
stage3="$out/b/goc-stage3"

if cmp -s "$stage2" "$stage3"; then
  echo "selfhost: stage2 == stage3 (binary, different paths)"
else
  echo "selfhost: stage2 and stage3 binaries differ"; exit 1
fi

guarded "$stage2" -emit-ir -o "$out/stage2.ll" compiler
guarded "$stage3" -emit-ir -o "$out/stage3.ll" compiler
if cmp -s "$out/stage2.ll" "$out/stage3.ll"; then
  echo "selfhost: stage2 == stage3 (IR)"
else
  echo "selfhost: stage2 and stage3 IR differ"; exit 1
fi

guarded "$stage2" build -debug -o "$out/a/dbg" tests/debug
guarded "$stage3" build -debug -o "$out/b/other" tests/debug
if cmp -s "$out/a/dbg" "$out/b/other"; then
  echo "selfhost: -debug builds identical across paths"
else
  echo "selfhost: -debug builds differ"; exit 1
fi

guarded "$stage3" -check compiler >/dev/null
guarded "$stage3" run tests/goc/control.goc >"$out/control.out"
if diff -q "$out/control.out" tests/goc/control.out >/dev/null; then
  echo "selfhost: stage3 checks itself and runs control.goc"
else
  echo "selfhost: stage3 control.goc output differs"; exit 1
fi
# SELFHOST_KEEP=path keeps a copy of stage 3 there (scripts/check.sh gate
# runs the side checks with it after this script has ended).
[ -n "${SELFHOST_KEEP:-}" ] && cp "$stage3" "$SELFHOST_KEEP"
# The four checks of stage 3 are independent: they run at the same time
# (each in its own temporary directories), and are reported in this order.
# SELFHOST_SERIAL=1 runs them one after another.
# phase NAME CMD...: runs CMD, its output in $out/NAME.txt, status in $out/NAME.rc.
phase() {
  name=$1
  shift
  t0=$(date +%s)
  if "$@" >"$out/$name.txt" 2>&1; then echo 0 >"$out/$name.rc"; else echo 1 >"$out/$name.rc"; fi
  echo "$(($(date +%s) - t0))s" >"$out/$name.secs"
}
gocc=0
[ "${SELFHOST_GOC_CHECK:-1}" = 1 ] && gocc=1
san=0
[ "${SELFHOST_SANITIZE:-1}" = 1 ] && san=1
# SELFHOST_QUICK=1: the fixed point, goc_check and the stdlib comparison
# only, without the two sanitizer phases (for iterating; run the whole
# check before merging).
[ "${SELFHOST_QUICK:-0}" = 1 ] && san=0
std=0
[ "${SELFHOST_STDLIB:-1}" = 1 ] && std=1
stdasan=0
[ $std = 1 ] && [ $san = 1 ] && echo " ${SANITIZERS:-address} " | grep -q " address " && stdasan=1
start_phase() {
  if [ "${SELFHOST_SERIAL:-0}" = 1 ]; then
    phase "$@"
  else
    phase "$@" &
  fi
}
# SELFHOST_GOC_CHECK=0 skips scripts/goc_check.sh (CI runs it, and the
# others, as jobs of their own on the stage 2 they build: equal to stage 3).
[ $gocc = 1 ] && start_phase goc_check env GOC="$stage3" GOC_CHECK_PART="${SELFHOST_PART:-all}" scripts/goc_check.sh
[ $san = 1 ] && start_phase sanitize env GOC="$stage3" SANITIZER_COMPILER=goc scripts/sanitize.sh
# The standard library's examples against Go's (and, with
# SELFHOST_SANITIZE, under ASan: the goc side only, as the Go side is the
# same as in the first run). SELFHOST_STDLIB=0 skips them.
[ $std = 1 ] && start_phase stdlib env GOC="$stage3" scripts/stdlib_check.sh
[ $stdasan = 1 ] && start_phase stdlib_asan env GOC="$stage3" SANITIZE=address STDLIB_GO=0 scripts/stdlib_check.sh
wait

failed=0
if [ $gocc = 1 ]; then
  if [ "$(cat "$out/goc_check.rc")" = 0 ]; then
    echo "selfhost: stage3 passes scripts/goc_check.sh [$(cat "$out/goc_check.secs")]"
  else
    echo "selfhost: stage3 fails scripts/goc_check.sh [$(cat "$out/goc_check.secs")]"; grep -vE ": ok$|same as Go|skipped|errors on lines [0-9]" "$out/goc_check.txt" | head -60; failed=1
  fi
fi
if [ $san = 1 ]; then
  if [ "$(cat "$out/sanitize.rc")" = 0 ]; then
    echo "selfhost: stage3 passes scripts/sanitize.sh (${SANITIZERS:-address undefined}; UBSan covers the C/C++ runtime only) [$(cat "$out/sanitize.secs")]"
  else
    echo "selfhost: stage3 fails scripts/sanitize.sh [$(cat "$out/sanitize.secs")]"; grep -v clean "$out/sanitize.txt" | head -20; failed=1
  fi
fi
if [ $std = 1 ]; then
  if [ "$(cat "$out/stdlib.rc")" = 0 ]; then
    echo "selfhost: stage3 passes scripts/stdlib_check.sh [$(cat "$out/stdlib.secs")]"
  else
    echo "selfhost: stage3 fails scripts/stdlib_check.sh [$(cat "$out/stdlib.secs")]"; grep -vE " ok +[0-9]" "$out/stdlib.txt" | head -40; failed=1
  fi
fi
if [ $stdasan = 1 ]; then
  if [ "$(cat "$out/stdlib_asan.rc")" = 0 ]; then
    echo "selfhost: stage3 passes SANITIZE=address scripts/stdlib_check.sh [$(cat "$out/stdlib_asan.secs")]"
  else
    echo "selfhost: stage3 fails SANITIZE=address scripts/stdlib_check.sh [$(cat "$out/stdlib_asan.secs")]"; grep -vE " ok +[0-9]" "$out/stdlib_asan.txt" | head -40; failed=1
  fi
fi
[ $failed = 0 ] || exit 1
echo "selfhost: ok"
