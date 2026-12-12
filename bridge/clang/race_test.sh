#!/bin/sh
# bridge/clang/race_test.sh GOC_CLANG HEADER. Concurrent goc-clang runs on one header with a fresh cache: all succeed,
# all print the same manifest, and its archive is a valid one.
GC=$1
H=$2
export GOCCACHE=$(mktemp -d "${TMPDIR:-/tmp}/goc-clang-race.XXXXXX")
i=0
while [ $i -lt 8 ]; do
  "$GC" "$H" >"$GOCCACHE/out.$i" 2>"$GOCCACHE/err.$i" &
  i=$((i + 1))
done
wait
fail=0
i=0
while [ $i -lt 8 ]; do
  cmp -s "$GOCCACHE/out.0" "$GOCCACHE/out.$i" || { echo "run $i differs"; fail=1; }
  [ -s "$GOCCACHE/err.$i" ] && { echo "run $i stderr:"; head -3 "$GOCCACHE/err.$i"; }
  i=$((i + 1))
done
a=$(grep '^L|' "$GOCCACHE/out.0" | cut -c3-)
ar t "$a" >/dev/null || { echo "bad archive"; fail=1; }
ls "$GOCCACHE/clang" | grep -v -E '\.(manifest|deps|cc|c|bc|a)$|^\.lock$' && { echo "stray files"; fail=1; }
ls -ld "$GOCCACHE/clang"
rm -rf "$GOCCACHE"
echo "fail=$fail"
exit $fail
