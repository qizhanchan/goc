#!/bin/sh
# goc_check_one.sh KIND TEST RESULT: one case of scripts/goc_check.sh's
# per-file loops, which runs them $JOBS at a time. Writes what the case
# reports to RESULT and creates RESULT.fail when it fails. KIND is
#   run   TEST is x.goc: built and run, its output compared with x.out
#   fail  TEST is fail_x.goc: each line marked ERROR (or GOC-ERROR) is
#         reported by -check, on that line, and nothing else
# Needs GOC, out and intree from goc_check.sh (exported), and runs from
# the repository root.
kind=$1
t=$2
res=$3
GUARD_SECS=${GUARD_SECS:-60}
GUARD_MB=${GUARD_MB:-2048}
. scripts/guard.sh

check_rc() {
  case $2 in
    1) return 0 ;;
    0) echo "goc $1: -check exited 0 (accepted)"; return 1 ;;
    *) echo "goc $1: -check exited $2 (crash?)"; return 1 ;;
  esac
}

# Runs a binary; exit status 0, or 2 (an expected panic), is fine.
runs_ok() {  # binary, output file
  guarded "$1" >"$2" 2>&1
  rc=$?
  [ $rc = 0 ] || [ $rc = 2 ]
}

one_run() {
  name=$(basename "$t" .goc)
  dir="$out/t_$(basename "$(dirname "$t")")_$name"
  grep -q '^@runtime' "$t" && dir="$intree/t_$(basename "$(dirname "$t")")_$name"
  mkdir -p "$dir"
  cp "$t" "$dir/main.goc"
  want="${t%.goc}.out"
  if "$GOC" build -O "${O:-0}" -o "$dir/bin" "$dir" >"$dir.build" 2>&1 &&
     runs_ok "$dir/bin" "$dir.out" && diff -q "$dir.out" "$want" >/dev/null; then
    echo "goc $t: ok"
  else
    echo "goc $t: FAILED"; grep -v warning "$dir.build" | head -10; diff "$dir.out" "$want" 2>/dev/null | head -10
    return 1
  fi
}

one_fail() {
  st=0
  name=$(basename "$t" .goc)
  mkdir -p "$out/f_$name"
  cp "$t" "$out/f_$name/main.goc"
  hdrs="$(dirname "$t")/${name#fail_}"
  [ -d "$hdrs" ] && cp "$hdrs"/*.h "$out/f_$name/" 2>/dev/null
  guarded "$GOC" -check "$out/f_$name" >"$out/f_$name.err" 2>&1
  check_rc "$t" $? || st=1
  want=$(grep -nE "// (GOC-)?ERROR" "$t" | cut -d: -f1 | sort -n | tr '\n' ' ')
  got=$(grep -oE "main\.goc:[0-9]+:" "$out/f_$name.err" | cut -d: -f2 | sort -n | uniq | tr '\n' ' ')
  if [ "$got" = "$want" ]; then
    echo "goc $t: errors on lines $got"
  else
    echo "goc $t: errors on lines [$got], want [$want]"; head -10 "$out/f_$name.err"; st=1
  fi
  return $st
}

case $kind in
  run) one_run >"$res" 2>&1 || : >"$res.fail" ;;
  fail) one_fail >"$res" 2>&1 || : >"$res.fail" ;;
  *) echo "goc_check_one.sh: unknown kind $kind" >"$res"; : >"$res.fail" ;;
esac
exit 0
