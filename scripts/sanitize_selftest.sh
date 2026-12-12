#!/bin/sh
# Expected-failure check for scripts/sanitize.sh: with a goc that drops
# -sanitize (tests/sanitize/noasan_goc.sh) the address run must FAIL on the
# heap use-after-free canary (tests/sanitize/uaf). A green run here would
# mean sanitize.sh can be green without ASan doing anything.
cd "$(dirname "$0")/.." || exit 1
GOC_REAL=${GOC:-$PWD/bin/goc}
case "$GOC_REAL" in /*) ;; *) GOC_REAL="$PWD/$GOC_REAL" ;; esac
out=$(mktemp -d "${TMPDIR:-/tmp}/sanitize_selftest.XXXXXX")
trap 'rm -rf "$out"' EXIT
if ! GOC="$GOC_REAL" SANITIZERS=address SANITIZE_CANARY_ONLY=1 scripts/sanitize.sh >"$out/real" 2>&1; then
  echo "sanitize selftest: FAILED: the real goc's ASan build misses the canary"; cat "$out/real"; exit 1
fi
if REAL_GOC="$GOC_REAL" GOC="$PWD/tests/sanitize/noasan_goc.sh" SANITIZERS=address SANITIZE_CANARY_ONLY=1 \
   scripts/sanitize.sh >"$out/log" 2>&1; then
  echo "sanitize selftest: FAILED: sanitize.sh passed without ASan"; cat "$out/log"; exit 1
fi
if grep -q "address canary (tests/sanitize/uaf): NOT REPORTED" "$out/log"; then
  echo "sanitize selftest: ok (ASan reports the canary; without ASan sanitize.sh goes red)"
else
  echo "sanitize selftest: FAILED: sanitize.sh failed, but not on the canary"; cat "$out/log"; exit 1
fi
