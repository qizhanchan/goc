#!/bin/sh
# guarded CMD...: runs CMD with limits, since a miscompiled program can loop
# or allocate without end. CMD runs in its own process group; the group is
# killed (SIGKILL, every process in it: clang, lld, a test binary's
# children) once it runs past $GUARD_SECS seconds or the group's total RSS
# passes $GUARD_MB MB. Returns CMD's status, 124 on timeout, 137 on memory.
#
# Sourced by scripts/goc_check.sh, sanitize.sh, selfhost.sh and
# stdlib_check.sh; also runnable directly:
#   GUARD_SECS=30 GUARD_MB=1024 scripts/guard.sh ./a.out args...
GUARD_SECS=${GUARD_SECS:-60}
GUARD_MB=${GUARD_MB:-2048}

# guard_rss PGID: total RSS (KB) of the processes in process group PGID.
guard_rss() {
  ps -A -o pgid= -o rss= 2>/dev/null | awk -v g="$1" '$1 == g { s += $2 } END { print s + 0 }'
}

guarded() {
  # perl's setpgrp puts CMD in a new process group whose id is its pid
  # (setsid(1) is Linux-only; job control in sh is not reliable here).
  perl -e 'setpgrp(0, 0); exec { $ARGV[0] } @ARGV or die "exec $ARGV[0]: $!\n"' "$@" &
  gpid=$!
  # `kill -9 -PGID`, not `kill -9 -- -PGID`: dash's kill (Linux's /bin/sh)
  # rejects `--` and would then kill nothing.
  # Most commands end within a fraction of a second: the first tenth of a
  # second is watched in steps of 0.01s, so a quick one costs no more than
  # that. Then every 0.1s, the group's RSS every 0.2s (`ps -A` lists every
  # process on the machine: with many guards at once its cost adds up).
  ticks=0
  quick=0
  while kill -0 $gpid 2>/dev/null; do
    if [ $quick -lt 10 ]; then
      quick=$((quick + 1))
      sleep 0.01
      continue
    fi
    if [ $((ticks % 2)) = 0 ]; then
      rss=$(guard_rss $gpid)
      if [ -n "$rss" ] && [ "$rss" -gt $((GUARD_MB * 1024)) ]; then
        echo "guard: killed $1 at ${rss}KB" >&2
        kill -9 -$gpid 2>/dev/null; kill -9 $gpid 2>/dev/null; wait $gpid 2>/dev/null; return 137
      fi
    fi
    if [ $ticks -ge $((GUARD_SECS * 10)) ]; then
      echo "guard: $1 ran past ${GUARD_SECS}s" >&2
      kill -9 -$gpid 2>/dev/null; kill -9 $gpid 2>/dev/null; wait $gpid 2>/dev/null; return 124
    fi
    sleep 0.1
    ticks=$((ticks + 1))
  done
  # (`|| …` and `|| true`: a caller under `set -e` must get CMD's status,
  # not be ended by it, nor by the sweep finding the group already gone.)
  grc=0
  wait $gpid || grc=$?
  # Whatever CMD left behind in its group (a detached child) goes too.
  kill -9 -$gpid 2>/dev/null || true
  return $grc
}

case "$0" in
  */guard.sh | guard.sh)
    [ $# -gt 0 ] || { echo "usage: scripts/guard.sh CMD [ARGS...]" >&2; exit 2; }
    guarded "$@"
    exit $?
    ;;
esac
