#!/bin/sh
# Conformance tests for docs/spec (33 AM3), the quick subset of
# scripts/goc_check.sh: tests/goc/spec/fail_<RULE>_*.goc must report an error
# on exactly the lines marked `// ERROR`; tests/goc/spec/<RULE>_*.goc must
# build, run (exit 0, or 2 for an expected panic) and print <name>.out.
#
#   scripts/spec_check.sh            every test
#   scripts/spec_check.sh T1         tests whose name contains T1
cd "$(dirname "$0")/.." || exit 1
GOC=${GOC:-bin/goc}
case "$GOC" in /*) ;; */*) GOC="$PWD/$GOC" ;; esac
export GOC_ROOT=${GOC_ROOT:-$PWD}
GUARD_SECS=${GUARD_SECS:-60}
GUARD_MB=${GUARD_MB:-2048}
# As in scripts/goc_check.sh, which runs these tests too: expected outputs
# hold a panic's message line (docs/spec 22 1.2), not the traceback after
# it (Spec34.4.1: its format is not fixed).
export GOCTRACEBACK=none
. scripts/guard.sh
filter=${1:-}
out=$(mktemp -d "${TMPDIR:-/tmp}/spec_check.XXXXXX")
trap 'rm -rf "$out"' EXIT
status=0
for t in tests/goc/spec/*.goc; do
  [ -e "$t" ] || continue
  name=$(basename "$t" .goc)
  case $name in *"$filter"*) ;; *) continue ;; esac
  mkdir -p "$out/$name"
  cp "$t" "$out/$name/main.goc"
  case $name in
  fail_*)
    guarded "$GOC" -check "$out/$name" >"$out/$name.err" 2>&1
    rc=$?
    want=$(grep -nE "// (GOC-)?ERROR" "$t" | cut -d: -f1 | sort -n | tr '\n' ' ')
    got=$(grep -oE "main\.goc:[0-9]+:" "$out/$name.err" | cut -d: -f2 | sort -n | uniq | tr '\n' ' ')
    if [ "$rc" != 1 ]; then
      echo "FAIL $t: -check exited $rc"; head -5 "$out/$name.err"; status=1
    elif [ "$got" != "$want" ]; then
      echo "FAIL $t: errors on lines [$got], want [$want]"; head -10 "$out/$name.err"; status=1
    else
      echo "ok   $t"
    fi
    ;;
  *)
    want="${t%.goc}.out"
    if "$GOC" build -o "$out/$name/bin" "$out/$name" >"$out/$name.build" 2>&1; then
      guarded "$out/$name/bin" >"$out/$name.out" 2>&1
      rc=$?
      if [ $rc != 0 ] && [ $rc != 2 ]; then
        echo "FAIL $t: exit $rc"; head -5 "$out/$name.out"; status=1
      elif ! diff -q "$out/$name.out" "$want" >/dev/null 2>&1; then
        echo "FAIL $t: output differs"; diff "$out/$name.out" "$want" | head -10; status=1
      else
        echo "ok   $t"
      fi
    else
      echo "FAIL $t: build failed"; grep -v warning "$out/$name.build" | head -10; status=1
    fi
    ;;
  esac
done
exit $status
