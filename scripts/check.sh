#!/bin/sh
# Checks in two tiers: what a change has to pass before work goes on runs
# now and is waited for; the rest (slower, rarely the first to break) runs
# in the background.
#
#   scripts/check.sh [fast]  bin/goc rebuilt if compiler/, std/, runtime/ or
#                            bridge/ changed since it was built; goc_check.sh's
#                            core part; stdlib_check.sh on the std packages
#                            changed since $CHECK_BASE (default: the merge
#                            base with dev, so uncommitted changes on dev).
#                            Then the side checks start in the background.
#   scripts/check.sh gate    before merging: selfhost.sh (the fixed point,
#                            goc_check.sh's core part, all of stdlib_check.sh);
#                            then the side checks start in the background, on
#                            stage 3.
#   scripts/check.sh side    the side checks, here, waited for: goc_check.sh's
#                            side part, sanitize.sh, stdlib_check.sh under ASan
#                            and (after fast) all of stdlib_check.sh.
#   scripts/check.sh status  the background run: still running, or its result.
#   scripts/check.sh wait    waits for the background run and prints its result.
#
# The background run works on a copy of the tree in $TMPDIR (goc-check-*)
# and keeps its results in .check/: side.log (its output; each phase's
# whole output in side/), side.status
# (running|ok|FAILED, the commit, the time), goc (the compiler it uses: a
# copy, so a bin/goc rebuilt meanwhile does not change what it checks). A new
# background run stops the one before, whose result would be stale.
# CHECK_SIDE=0: do not start it.
cd "$(dirname "$0")/.." || exit 1
root=$PWD
mode=${1:-fast}
state=${CHECK_STATE:-$root/.check}
mkdir -p "$state"
# The side checks run on a copy of the tree (sources, built runtime and
# compiler; no .git, no .check), so that edits made meanwhile -- the reason
# they run in the background -- do not reach them.
snap="${TMPDIR:-/tmp}/goc-check-$(echo "$root" | shasum | cut -c1-12)"

now() { date +%s; }
commit() {
  c=$(git rev-parse --short HEAD 2>/dev/null || echo none)
  [ -n "$(git status --porcelain --untracked-files=no 2>/dev/null)" ] && c="$c+dirty"
  echo "$c"
}

# tree_pids PID: PID's descendants (guarded commands have process groups of
# their own, and macOS's pkill has no -s for a session).
tree_pids() {
  ps -A -o pid= -o ppid= | awk -v r="$1" '{ par[$1] = $2 }
    END { for (x in par) { y = x; while ((y in par) && y > 1) { if (y == r) { print x; break }; y = par[y] } } }'
}

# side_stop: ends a background run still going, and everything it started.
side_stop() {
  [ -f "$state/side.status" ] || return 0
  set -- $(cat "$state/side.status")
  # Only a detached run (led by `check.sh side-run`): a recycled pid must
  # not take another process tree down.
  if [ "$1" = running ] && ps -o command= -p "$2" 2>/dev/null | grep -q "scripts/check.sh side-run"; then
    kill -TERM "$2" $(tree_pids "$2") 2>/dev/null
    sleep 1
    kill -KILL "$2" $(tree_pids "$2") 2>/dev/null
    echo "check: stopped the background run of $3"
  fi
}

# side_snapshot: $snap/tree from the working tree, its bin/goc the
# compiler under test ($state/goc).
side_snapshot() {
  rm -rf "$snap"
  mkdir -p "$snap/tree"
  # The physical path: the compiler tells the toolchain's own packages by
  # where they are, and macOS's $TMPDIR is under the /var -> /private/var link.
  snap=$(cd "$snap" && pwd -P)
  (cd "$root" && tar cf - --exclude ./.check --exclude ./.git .) | (cd "$snap/tree" && tar xf -) || return 1
  cp "$state/goc" "$snap/tree/bin/goc"
}

# side_start STDLIB: the side checks in a session of their own, detached
# from this shell and its terminal; STDLIB=1 includes the plain stdlib_check.
side_start() {
  if [ "${CHECK_SIDE:-1}" = 0 ]; then
    echo "check: side checks not started (CHECK_SIDE=0)"
    return
  fi
  side_stop
  side_snapshot || { echo "check: could not copy the tree for the side checks"; return; }
  # Niced: the foreground work after it comes first.
  perl -MPOSIX=setsid -e 'exit 0 if fork; setsid; exec @ARGV or die "exec: $!\n"' \
    nice -n 10 env GOC="$snap/tree/bin/goc" CHECK_STATE="$state" SIDE_STDLIB="$1" CHECK_DETACHED=1 CHECK_COMMIT="$(commit)" sh "$snap/tree/scripts/check.sh" side-run \
    </dev/null >"$state/side.log" 2>&1
  echo "check: side checks running in the background (scripts/check.sh status | wait; log .check/side.log)"
}

# side_run: the side phases, at the same time; the result in side.status.
side_run() {
  t0=$(now)
  c=${CHECK_COMMIT:-$(commit)}
  # A foreground run (scripts/check.sh side) is not stopped by another.
  run=running
  [ "${CHECK_DETACHED:-0}" = 1 ] || run=running-fg
  echo "$run $$ $c $(date '+%F %T')" >"$state/side.status"
  # Each phase's whole output stays in .check/side/NAME.txt.
  out="$state/side"
  rm -rf "$out"
  mkdir -p "$out"
  phase() {
    name=$1
    shift
    p0=$(now)
    if "$@" >"$out/$name.txt" 2>&1; then echo ok >"$out/$name.rc"; else echo FAILED >"$out/$name.rc"; fi
    echo "$(($(now) - p0))s" >"$out/$name.secs"
  }
  phases="goc_check sanitize stdlib_asan"
  phase goc_check env GOC="$GOC" GOC_CHECK_PART=side scripts/goc_check.sh &
  phase sanitize env GOC="$GOC" SANITIZER_COMPILER=goc scripts/sanitize.sh &
  phase stdlib_asan env GOC="$GOC" SANITIZE=address STDLIB_GO=0 scripts/stdlib_check.sh &
  if [ "${SIDE_STDLIB:-0}" = 1 ]; then
    phases="$phases stdlib"
    phase stdlib env GOC="$GOC" scripts/stdlib_check.sh &
  fi
  wait
  r=ok
  for name in $phases; do
    echo "== $name: $(cat "$out/$name.rc") [$(cat "$out/$name.secs")]"
    if [ "$(cat "$out/$name.rc")" != ok ]; then
      r=FAILED
      case $name in
        goc_check) grep -vE ": ok$|same as Go|skipped|errors on lines [0-9]|: ok \(" "$out/$name.txt" | head -60 ;;
        sanitize) grep -v clean "$out/$name.txt" | head -30 ;;
        *) grep -vE " ok +[0-9]" "$out/$name.txt" | head -40 ;;
      esac
    fi
  done
  echo "check: side $r [$(($(now) - t0))s]"
  echo "$r $$ $c $(date '+%F %T') $(($(now) - t0))s" >"$state/side.status"
  [ $r = ok ]
}

side_report() {
  if [ ! -f "$state/side.status" ]; then
    echo "check: no background run yet"
    return 1
  fi
  set -- $(cat "$state/side.status")
  case $1 in
    running | running-fg)
      if kill -0 "$2" 2>/dev/null; then
        echo "check: side checks of $3 running since $4 $5"
        return 2
      fi
      echo "check: side checks of $3 interrupted (started $4 $5)"
      return 1 ;;
    ok) echo "check: side checks of $3 ok ($6, finished $4 $5)" ;;
    *) echo "check: side checks of $3 FAILED ($6, finished $4 $5)"; sed -n '/^== /,$p' "$state/side.log" | grep -v ': ok \[' ; return 1 ;;
  esac
}

# changed_std: the std packages (directories with an example_test.go)
# holding a file changed since $CHECK_BASE, uncommitted and untracked
# files included.
changed_std() {
  base=${CHECK_BASE:-$(git merge-base HEAD dev 2>/dev/null || git rev-parse HEAD)}
  { git diff --name-only "$base" -- std; git ls-files --others --exclude-standard -- std; } 2>/dev/null | sort -u |
  while read -r f; do
    d=$(dirname "$f")
    while [ "$d" != std ] && [ "$d" != . ]; do
      if [ -f "$d/example_test.go" ]; then echo "${d#std/}"; break; fi
      d=$(dirname "$d")
    done
  done | sort -u | tr '\n' ' '
}

case $mode in
  fast)
    t0=$(now)
    if [ ! -x bin/goc ] || [ -n "$(find compiler std runtime bridge \( -name '*.goc' -o -name '*.cpp' -o -name '*.c' -o -name '*.h' -o -name '*.inc' -o -name '*.m' \) -newer bin/goc 2>/dev/null | head -1)" ]; then
      scripts/build_goc.sh || exit 1
      echo "check: bin/goc built [$(($(now) - t0))s]"
    fi
    cp bin/goc "$state/goc.new" && mv -f "$state/goc.new" "$state/goc"
    st=0
    t1=$(now)
    GOC="$state/goc" GOC_CHECK_PART=core scripts/goc_check.sh >"$state/core.log" 2>&1 || st=1
    grep -vE ": ok$|same as Go|skipped|errors on lines [0-9]" "$state/core.log"
    echo "check: goc_check core $([ $st = 0 ] && echo ok || echo FAILED) [$(($(now) - t1))s]"
    pkgs=$(changed_std)
    if [ -n "$pkgs" ]; then
      t1=$(now)
      if GOC="$state/goc" STDLIB_PKGS="$pkgs" scripts/stdlib_check.sh >"$state/stdlib.log" 2>&1; then
        echo "check: stdlib_check $pkgs: ok [$(($(now) - t1))s]"
      else
        grep -vE " ok +[0-9]" "$state/stdlib.log" | head -40
        echo "check: stdlib_check $pkgs: FAILED [$(($(now) - t1))s]"; st=1
      fi
    fi
    echo "check: fast $([ $st = 0 ] && echo ok || echo FAILED) [$(($(now) - t0))s] (core log .check/core.log)"
    side_start 1
    exit $st ;;
  gate)
    t0=$(now)
    st=0
    SELFHOST_PART=core SELFHOST_QUICK=1 SELFHOST_KEEP="$state/goc.new" scripts/selfhost.sh || st=1
    echo "check: gate $([ $st = 0 ] && echo ok || echo FAILED) [$(($(now) - t0))s]"
    if [ -x "$state/goc.new" ]; then
      mv -f "$state/goc.new" "$state/goc"
      side_start 0
    fi
    exit $st ;;
  side)
    [ -x "$state/goc" ] || cp bin/goc "$state/goc"
    side_stop
    side_snapshot || exit 1
    env GOC="$snap/tree/bin/goc" CHECK_STATE="$state" SIDE_STDLIB=1 CHECK_COMMIT="$(commit)" sh "$snap/tree/scripts/check.sh" side-run 2>&1 | tee "$state/side.log"
    side_report ;;
  side-run) side_run ;;
  status) side_report ;;
  wait)
    while side_report >/dev/null; [ $? = 2 ]; do sleep 5; done
    side_report ;;
  *) echo "usage: scripts/check.sh [fast|gate|side|status|wait]" >&2; exit 2 ;;
esac
