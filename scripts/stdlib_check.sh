#!/bin/bash
# Checks the standard library against Go's, the way Go tests its own:
# each std/<pkg>/ that has an example_test.go holds the same examples in
# example_test.go (package <pkg>_test, using Go's <pkg>) and
# example_test.goc (using goc's). Every ExampleX ends in an `// Output:`
# comment; `go test` proves that output is Go's behaviour, `goc test` that
# goc matches it, and scripts/example_output.py --compare that both
# files expect the same text. Both test binaries run guarded, and the CPU
# time (user+sys) and peak RSS of each are printed side by side.
#
#   scripts/stdlib_check.sh              every package
#   scripts/stdlib_check.sh strings      packages whose path contains "strings"
#   STDLIB_PKGS="strings net/url" scripts/stdlib_check.sh
#                                        exactly these packages
#   BENCH=. scripts/stdlib_check.sh x   also run the benchmarks of x in both
#   STDLIB_O=2 scripts/stdlib_check.sh  goc tests built at -O2 (the
#                                        default is -O0, or $CHECK_O, unless
#                                        BENCH is set: a performance run)
#   SANITIZE=address scripts/stdlib_check.sh
#                                        goc tests built with
#                                        `goc test -sanitize=address`; any
#                                        sanitizer report fails the package
#   STDLIB_GO=0 scripts/stdlib_check.sh  goc side only (where Go's runtime
#                                        cannot run, e.g. amd64 emulation)
#
# Runs on macOS (/usr/bin/time -l) and Linux (GNU /usr/bin/time -v).
# Limits: $GUARD_SECS seconds (default 60; 4x with SANITIZE) and $GUARD_MB
# MB (2048) per binary, for the whole process group. Builds run $JOBS at a
# time (default: one per CPU). $GOC is the compiler (default bin/goc). Exits non-zero
# on failure. Run by scripts/selfhost.sh and scripts/linux/in_container.sh.
cd "$(dirname "$0")/.." || exit 1
root=$PWD
GUARD_SECS=${GUARD_SECS:-60}
GUARD_MB=${GUARD_MB:-2048}
JOBS=${JOBS:-$(sysctl -n hw.ncpu 2>/dev/null || nproc 2>/dev/null || echo 4)}
GOC=${GOC:-bin/goc}
case "$GOC" in /*) ;; */*) GOC="$root/$GOC" ;; esac
SANITIZE=${SANITIZE:-}
# Correctness runs build the goc tests at -O0, several times faster
# to compile; then the cpu column is not comparable with Go's.
if [ -n "${BENCH:-}" ]; then GOC_O=${STDLIB_O:-2}; else GOC_O=${STDLIB_O:-${CHECK_O:-0}}; fi
STDLIB_GO=${STDLIB_GO:-1}
# Packages whose tests take too long at -O0 (thousands of signatures; 95
# million conversions): -O2.
SLOW_AT_O0=" crypto/x509 text/charset "
# Packages whose `// Output:` is what Go prints on arm64 only. goc's
# std/math follows Go's arm64 code (the FMAs its compiler fuses there, and
# exp_arm64.s: std/math/arch.goc), goc never fuses on its own (Spec4.1.5)
# and saturates out-of-range float-to-int conversions as arm64 does
# (Spec4.1.6), so goc prints that output on every machine; Go on amd64
# differs in the last bits and in such conversions. Off arm64, only the goc
# side of these runs.
GO_ARM64_ONLY=" math "
case "$(uname -m)" in arm64 | aarch64) GO_ARM64_ONLY=" " ;; esac
[ -n "$SANITIZE" ] && GUARD_SECS=$((GUARD_SECS * 4)) && GUARD_MB=$((GUARD_MB * 2))
filter=${1:-}
out=$(mktemp -d "${TMPDIR:-/tmp}/stdlib_check.XXXXXX")
trap 'rm -rf "$out"' EXIT

case "$(uname -s)" in
  Darwin) TIMEFLAG=-l ;;
  *) TIMEFLAG=-v ;;
esac
if ! /usr/bin/time $TIMEFLAG true >/dev/null 2>&1; then
  echo "stdlib_check: /usr/bin/time $TIMEFLAG does not work (install GNU time on Linux)"; exit 1
fi

# guard_rss PGID: total RSS (KB) of the processes in process group PGID.
guard_rss() {
  ps -A -o pgid= -o rss= 2>/dev/null | awk -v g="$1" '$1 == g { s += $2 } END { print s + 0 }'
}

# guarded LOG CMD...: runs CMD under /usr/bin/time in its own process
# group, within the limits; the time report goes to LOG and a guard
# message to LOG.guard. The whole group is killed on a limit.
guarded() {
  local log=$1
  shift
  perl -e 'setpgrp(0, 0); exec { $ARGV[0] } @ARGV or die "exec: $!\n"' \
    /usr/bin/time $TIMEFLAG -o "$log" "$@" &
  local pid=$! ticks=0 rss
  while kill -0 $pid 2>/dev/null; do
    rss=$(guard_rss $pid)
    if [ -n "$rss" ] && [ "$rss" -gt $((GUARD_MB * 1024)) ]; then
      kill -9 -$pid 2>/dev/null; echo "guard: killed at ${rss}KB" >>"$log.guard"; break
    fi
    if [ $ticks -ge $((GUARD_SECS * 10)) ]; then
      kill -9 -$pid 2>/dev/null; echo "guard: ran past ${GUARD_SECS}s" >>"$log.guard"; break
    fi
    sleep 0.1
    ticks=$((ticks + 1))
  done
  wait $pid
  local rc=$?
  kill -9 -$pid 2>/dev/null
  return $rc
}

# usage LOG: "cpu_ms rss_mb" from a /usr/bin/time report (BSD -l: RSS in
# bytes; GNU -v: in KB).
usage() {
  [ -s "$1" ] || { echo "- -"; return; }
  awk '/ real / && / user / {u=$3; s=$5}
       /maximum resident set size/ {r=$1/1048576}
       /User time \(seconds\)/ {u=$NF}
       /System time \(seconds\)/ {s=$NF}
       /Maximum resident set size \(kbytes\)/ {r=$NF/1024}
       END {printf "%d %d", (u+s)*1000, r}' "$1"
}

# go_side PKG: whether the Go side of PKG runs here.
go_side() {
  [ "$STDLIB_GO" = 1 ] && [ -f "std/$1/example_test.go" ] || return 1
  case "$GO_ARM64_ONLY" in *" $1 "*) return 1 ;; esac
}

build_one() {
  local pkg=$1 key=${1//\//_}
  if go_side "$pkg"; then
    (cd std && go test -c -o "$out/$key.go.test" "./$pkg") >"$out/$key.go.build" 2>&1 ||
      echo fail >"$out/$key.go.buildfail"
  fi
  local san=() o=$GOC_O
  case "$SLOW_AT_O0" in *" $pkg "*) [ "$o" != 0 ] || o=2 ;; esac
  [ -n "$SANITIZE" ] && san=(-sanitize="$SANITIZE")
  "$GOC" test -O "$o" "${san[@]}" -o "$out/$key.goc.test" -run '^$' "std/$pkg" >"$out/$key.goc.build" 2>&1 ||
    echo fail >"$out/$key.goc.buildfail"
}
export -f build_one go_side

# run_one PKG: runs the package's two test binaries (built), their status
# in $out/KEY.goc.rc and $out/KEY.go.rc. The binaries run $JOBS at a time;
# each one's CPU time and RSS are its own, whatever runs beside it.
run_one() {
  local pkg=$1 key=${1//\//_}
  [ -e "$out/$key.go.buildfail" ] || [ -e "$out/$key.goc.buildfail" ] && return 0
  (cd "std/$pkg" && guarded "$out/$key.goc.time" "$out/$key.goc.test" -test.count=1 >"$out/$key.goc.out" 2>&1 </dev/null)
  echo $? >"$out/$key.goc.rc"
  # The package's own tests, when it has external ones (the examples) too:
  # goc test -o builds them beside those, with -internal.
  if [ -x "$out/$key.goc.test-internal" ]; then
    (cd "std/$pkg" && guarded "$out/$key.goci.time" "$out/$key.goc.test-internal" -test.count=1 >"$out/$key.goci.out" 2>&1 </dev/null)
    local irc=$?
    if [ $irc -ne 0 ]; then
      echo $irc >"$out/$key.goc.rc"
      echo "the package's own tests: exit $irc" >>"$out/$key.goc.out"
      cat "$out/$key.goci.time.guard" >>"$out/$key.goc.time.guard" 2>/dev/null
      [ -s "$out/$key.goc.time.guard" ] || rm -f "$out/$key.goc.time.guard"
    fi
    grep -v '^PASS$' "$out/$key.goci.out" >>"$out/$key.goc.out"
  fi
  if go_side "$pkg"; then
    (cd "std/$pkg" && guarded "$out/$key.go.time" "$out/$key.go.test" -test.count=1 >"$out/$key.go.out" 2>&1 </dev/null)
    echo $? >"$out/$key.go.rc"
  else
    echo 0 >"$out/$key.go.rc"
  fi
}
export -f run_one guarded guard_rss
export SLOW_AT_O0 out GOC SANITIZE STDLIB_GO GO_ARM64_ONLY TIMEFLAG GUARD_SECS GUARD_MB GOC_O

# Every package with tests; those without an example_test.go (goc's own, and
# internal ones) have no Go side.
pkgs=()
while IFS= read -r f; do
  pkg=${f#std/}
  if [ -n "${STDLIB_PKGS:-}" ]; then
    case " $STDLIB_PKGS " in *" $pkg "*) pkgs+=("$pkg") ;; esac
  else
    case "$pkg" in *"$filter"*) pkgs+=("$pkg") ;; esac
  fi
# A `goc test` running meanwhile copies packages into .goc-test-* dirs.
done < <(find std -name '.goc-test-*' -prune -o -name '*_test.goc' -print | sed 's|/[^/]*$||' | sort -u)
[ ${#pkgs[@]} -eq 0 ] && { echo "no packages match '$filter'"; exit 1; }
printf '%s\0' "${pkgs[@]}" | xargs -0 -n 1 -P "$JOBS" bash -c 'build_one "$1"' _
printf '%s\0' "${pkgs[@]}" | xargs -0 -n 1 -P "$JOBS" bash -c 'run_one "$1"' _

status=0
# The .go and .goc files must expect the same output.
withgo=()
for pkg in "${pkgs[@]}"; do [ -f "std/$pkg/example_test.go" ] && withgo+=("$pkg"); done
if [ ${#withgo[@]} -gt 0 ] && ! python3 -I scripts/example_output.py --compare "${withgo[@]}"; then
  echo "example_test.go and example_test.goc disagree (above)"; status=1
fi

san_re='ERROR: AddressSanitizer|ERROR: LeakSanitizer|runtime error:'
echo "goc tests built at -O$GOC_O${SANITIZE:+ with -sanitize=$SANITIZE}"
printf '%-22s %-6s %9s %9s %7s %7s\n' package result goc_cpu_ms go_cpu_ms goc_MB go_MB
for pkg in "${pkgs[@]}"; do
  key=${pkg//\//_}
  if [ -e "$out/$key.go.buildfail" ]; then
    printf '%-22s %s\n' "$pkg" "GO BUILD FAILED"; head -8 "$out/$key.go.build"; status=1; continue
  fi
  if [ -e "$out/$key.goc.buildfail" ]; then
    printf '%-22s %s\n' "$pkg" "BUILD FAILED"; grep -v warning "$out/$key.goc.build" | grep -v '^PASS$' | head -8; status=1; continue
  fi
  gst=$(cat "$out/$key.goc.rc" 2>/dev/null || echo 1)
  ost=$(cat "$out/$key.go.rc" 2>/dev/null || echo 1)
  read -r gcpu grss <<<"$(usage "$out/$key.goc.time")"
  read -r ocpu orss <<<"$(usage "$out/$key.go.time")"
  if [ -e "$out/$key.goc.time.guard" ] || [ -e "$out/$key.go.time.guard" ]; then
    result=GUARD
  elif [ $ost -ne 0 ]; then
    result=GOFAIL
  elif grep -qE "$san_re" "$out/$key.goc.out"; then
    result=SANITIZER
  elif [ $gst -ne 0 ]; then
    result=FAIL
  else
    result=ok
  fi
  printf '%-22s %-6s %9s %9s %7s %7s\n' "$pkg" "$result" "$gcpu" "$ocpu" "$grss" "$orss"
  if [ "$STDLIB_GO" = 1 ] && ! go_side "$pkg"; then
    [ ! -f "std/$pkg/example_test.go" ] || echo "  (goc side only: its Output is Go's on arm64, see GO_ARM64_ONLY)"
  fi
  if [ "$result" != ok ]; then
    status=1
    cat "$out/$key.goc.time.guard" "$out/$key.go.time.guard" 2>/dev/null
    # Every failing example and the lines where it differs from its Output
    # (scripts/example_diff.py); the raw output when one has no got/want.
    if [ "$result" = GOFAIL ]; then
      python3 -I scripts/example_diff.py "$out/$key.go.out" "  go: " || head -20 "$out/$key.go.out"
    elif [ "$result" = SANITIZER ]; then
      grep -m3 -A12 -E "$san_re" "$out/$key.goc.out"
    else
      python3 -I scripts/example_diff.py "$out/$key.goc.out" "  goc: " || grep -v '^PASS$' "$out/$key.goc.out" | head -20
    fi
    # The goc side too, when the Go side failed first.
    if [ "$result" = GOFAIL ] && [ "$gst" -ne 0 ]; then
      python3 -I scripts/example_diff.py "$out/$key.goc.out" "  goc: " || true
    fi
  fi
  if [ -n "${BENCH:-}" ]; then
    # pipefail: a crashing benchmark binary fails the run, not just grep.
    echo "  goc:"
    (set -o pipefail; cd "std/$pkg" && "$out/$key.goc.test" -test.run='^$' -test.bench="$BENCH" | sed -n 's/^Benchmark/    Benchmark/p') ||
      { echo "    goc benchmarks FAILED"; status=1; }
    if go_side "$pkg"; then
      echo "  go:"
      (set -o pipefail; cd "std/$pkg" && "$out/$key.go.test" -test.run='^$' -test.bench="$BENCH" | sed -n 's/^Benchmark/    Benchmark/p') ||
        { echo "    go benchmarks FAILED"; status=1; }
    fi
  fi
done
exit $status
