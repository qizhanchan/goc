#!/bin/sh
# The diagnostics evaluation set (Spec34): seven small programs, each with
# one bug (an index, a division, an error chain, a cycle that overflows the
# stack, a thread, a RefCell conflict, a CPU hot spot). This builds each one
# with -O 2 as a user would, runs it under a watchdog and collects what a
# maintainer would see: standard output and error, the exit code, and for
# `hot` the profile as `go tool pprof -top` and `-peek` print it.
#
#   tests/diag/run.sh OUTDIR
#
# OUTDIR/<case>/output.txt is what a reviewer reads first; the sources are
# tests/diag/<case>/main.goc. Uses bin/goc (GOC overrides).
set -u
cd "$(dirname "$0")/../.."
outdir=${1:?usage: tests/diag/run.sh OUTDIR}
GOC=${GOC:-bin/goc}
mkdir -p "$outdir"
for d in tests/diag/*/; do
  c=$(basename "$d")
  o="$outdir/$c"
  mkdir -p "$o"
  if ! GOC_ROOT="$PWD" "$GOC" build -o "$o/app" "$d" >"$o/build.txt" 2>&1; then
    echo "$c: build FAILED"; cat "$o/build.txt"; continue
  fi
  # Run from the case's output directory: `hot` writes cpu.pb there.
  (cd "$o" && perl -e 'alarm 60; exec @ARGV' ./app >output.txt 2>&1; echo "exit status $?" >>output.txt)
  if [ -f "$o/cpu.pb" ] && command -v go >/dev/null; then
    { echo "--- go tool pprof -top"; go tool pprof -top -nodecount=15 "$o/app" "$o/cpu.pb" 2>&1
      echo "--- go tool pprof -peek main"; go tool pprof -peek 'main\.' "$o/app" "$o/cpu.pb" 2>&1 | head -60
    } >>"$o/output.txt"
  fi
  echo "$c: $(tail -1 "$o/output.txt" | head -c 80)"
done
