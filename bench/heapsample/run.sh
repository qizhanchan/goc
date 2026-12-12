#!/bin/sh
# What always-on heap sampling costs (docs/spec/34-diagnostics.md P9: under
# 1% at the default rate). Two measurements, each alternating its
# configurations run by run so drift in the machine hits all of them alike:
#
#   hooks       bench/heapsample/hooks.cpp: goc_alloc+goc_free pairs alone,
#               against malloc+free, sampling off (rate 0) and at the
#               default rate; best of 5 inside each run, median of runs.
#   heapsample  bench/heapsample/main.goc: an allocation-heavy goc
#               program, rate 0 against the default; median wall time and,
#               on macOS, median cycles (/usr/bin/time -l), which vary less.
#
#   bench/heapsample/run.sh [RUNS] [THREADS]
#
# Defaults: 5 runs on 1 thread, about two minutes. Uses runtime/cabi's
# libgoc_rt.a (scripts/build_cabi.sh) and bin/goc (GOC overrides).
set -e
cd "$(dirname "$0")/../.."
runs=${1:-5}
threads=${2:-1}
tmp=$(mktemp -d "${TMPDIR:-/tmp}/heapsample.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
LLVM_DIR="${GOC_LLVM_DIR:-/opt/homebrew/opt/llvm@22}"
CXX="$LLVM_DIR/bin/clang++"
[ -x "$CXX" ] || CXX=clang++
"$CXX" -std=c++17 -O2 bench/heapsample/hooks.cpp runtime/cabi/libgoc_rt.a \
  -lpthread -o "$tmp/hooks" 2>"$tmp/cxx.log" || { cat "$tmp/cxx.log"; exit 1; }
GOC_ROOT="$PWD" "${GOC:-bin/goc}" build -o "$tmp/heapsample" bench/heapsample

# guarded CMD...: killed past 120 s (a runaway must not hang the bench).
guarded() { perl -e 'alarm 120; exec @ARGV' "$@"; }
median() { sort -n "$1" | awk '{a[NR]=$1} END {print a[int((NR+1)/2)]}'; }
pct() { awk -v a="$1" -v b="$2" 'BEGIN {printf "%+.2f%%", (b - a) * 100 / a}'; }
cycles=false
[ "$(uname)" = Darwin ] && cycles=true

i=0
while [ $i -lt "$runs" ]; do
  guarded "$tmp/hooks" malloc 0 "$threads" | sed -n 's/.*: \([0-9.]*\) ns.*/\1/p' >>"$tmp/h_malloc"
  guarded "$tmp/hooks" goc 0 "$threads" | sed -n 's/.*: \([0-9.]*\) ns.*/\1/p' >>"$tmp/h_off"
  guarded "$tmp/hooks" goc -1 "$threads" | sed -n 's/.*: \([0-9.]*\) ns.*/\1/p' >>"$tmp/h_on"
  for r in 0 default; do
    if $cycles; then
      guarded /usr/bin/time -l "$tmp/heapsample" $r "$threads" 300 >"$tmp/out" 2>"$tmp/time"
      awk '/cycles elapsed/ {print $1}' "$tmp/time" >>"$tmp/c_$r"
    else
      guarded "$tmp/heapsample" $r "$threads" 300 >"$tmp/out"
    fi
    sed -n 's/^ms //p' "$tmp/out" >>"$tmp/ms_$r"
  done
  i=$((i + 1))
done

m=$(median "$tmp/h_malloc"); off=$(median "$tmp/h_off"); on=$(median "$tmp/h_on")
echo "threads=$threads runs=$runs"
echo "hooks (ns per alloc+free pair):"
echo "  malloc+free           $m"
echo "  goc, rate 0            $off   ($(pct "$m" "$off") vs malloc)"
echo "  goc, default rate      $on   ($(pct "$off" "$on") vs rate 0)"
off=$(median "$tmp/ms_0"); on=$(median "$tmp/ms_default")
echo "heapsample (ms):"
echo "  rate 0                $off   [$(sort -n "$tmp/ms_0" | tr '\n' ' ')]"
echo "  default rate          $on   ($(pct "$off" "$on"))"
if $cycles; then
  off=$(median "$tmp/c_0"); on=$(median "$tmp/c_default")
  echo "heapsample (cycles):"
  echo "  rate 0                $off"
  echo "  default rate          $on   ($(pct "$off" "$on"))"
fi
