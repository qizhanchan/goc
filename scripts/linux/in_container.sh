#!/bin/sh
# Inside the container (scripts/linux/test.sh): builds goc from bootstrap/,
# then runs the checks named (default: all), the ones the CI runs. Each
# writes to /tmp/logs; the end of a failed one is shown.
set -e
logs=/tmp/logs
mkdir -p "$logs"
export GOC_ROOT="$PWD"
if [ "${EMULATED:-0}" = 1 ]; then
  # Several times slower; Go's runtime crashes (lfstack.push).
  export GUARD_SECS=${GUARD_SECS:-900} STDLIB_GO=${STDLIB_GO:-0}
fi

# A system logger that drops what it gets, for log/syslog.
python3 -c '
import os, socket
s = socket.socket(socket.AF_UNIX, socket.SOCK_DGRAM)
s.bind("/tmp/syslog.sock")
while True: s.recv(65536)
' &

# With ASan the largest packages take about 3 GB each to compile.
mem=$(awk '/^MemTotal/ { print int($2 / 1048576) }' /proc/meminfo)
asan_jobs=$((mem / 3))
[ "$asan_jobs" -ge 1 ] || asan_jobs=1
[ "$asan_jobs" -le "$(nproc)" ] || asan_jobs=$(nproc)

# step NAME CMD...
step() {
  n=$1
  shift
  t0=$(date +%s)
  if "$@" >"$logs/$n.log" 2>&1; then
    echo "$n: ok ($(($(date +%s) - t0))s)"
  else
    echo "$n: FAILED ($(($(date +%s) - t0))s)"
    grep -a 'FAILED' "$logs/$n.log" | head -40 || true
    echo "--- the end of $n.log"
    tail -25 "$logs/$n.log"
    return 1
  fi
}

build() {
  scripts/build_cabi.sh &&
    scripts/build_seed.sh &&
    GOC_SKIP_CABI=1 GOC_SEED="$PWD/bin/goc-seed" GOC_OUT=bin/goc-stage1 scripts/build_goc.sh &&
    GOC_SKIP_CABI=1 GOC_SEED="$PWD/bin/goc-stage1" scripts/build_goc.sh
}

check() {
  case $1 in
    selfhost)
      step selfhost env GOC_SEED="$PWD/bin/goc-seed" GOC_SKIP_CABI=1 SELFHOST_GOC_CHECK=0 \
        SELFHOST_SANITIZE=0 SELFHOST_STDLIB=0 scripts/selfhost.sh ;;
    goc_check) step goc_check scripts/goc_check.sh ;;
    sanitize) step sanitize env SANITIZER_COMPILER=goc scripts/sanitize.sh ;;
    stdlib) step stdlib scripts/stdlib_check.sh ;;
    stdlib-asan) step stdlib-asan env SANITIZE=address STDLIB_GO=0 JOBS="${JOBS:-$asan_jobs}" scripts/stdlib_check.sh ;;
  esac
}

mode=${1:-all}
if [ "$mode" = all ]; then
  set -- selfhost goc_check sanitize stdlib stdlib-asan
  # The sanitizers' runtimes do not start under qemu.
  [ "${EMULATED:-0}" != 1 ] || set -- selfhost goc_check stdlib
fi
if [ "$mode" != shell ] && [ "$mode" != run ]; then
  for c in "$@"; do
    case $c in
      selfhost | goc_check | sanitize | stdlib | stdlib-asan) ;;
      *) echo "unknown check $c (selfhost goc_check sanitize stdlib stdlib-asan, shell, run)" >&2; exit 2 ;;
    esac
  done
fi

echo "goc on $(uname -sm), $(nproc) CPUs"
step build build
case $mode in
  shell) exec bash ;;
  run) shift; exec "$@" ;;
esac
failed=
for c in "$@"; do
  check "$c" || failed="$failed $c"
done
if [ -n "$failed" ]; then
  echo "linux: FAILED:$failed"
  if [ "${EMULATED:-0}" = 1 ]; then
    echo "note: an emulated CPU. With qemu these fail for any program, not only goc's:"
    echo "  ASan (CHECK failed: sanitizer_allocator) and TSan (incompatible memory layout) at start;"
    echo "  posix_spawn of a missing program (it succeeds, the child exits with 127)."
    echo "  Tests with a time limit can run past it (net/http TestTLSSlowReader, goc lsp sched)."
  fi
  exit 1
fi
echo "linux: ok"
