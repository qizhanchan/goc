#!/bin/sh
# Builds the examples, sqlite and the self-hosted compiler itself (compiler/,
# i.e. bin/goc) with AddressSanitizer and UndefinedBehaviorSanitizer, and
# checks that they run cleanly with the same output as before.
# The sanitized goc then compiles an example, which must run. ThreadSanitizer
# runs the programs that use more than one thread (docs/spec 23): the
# tests/goc programs that import thread, queue, sync or net/http, and the
# examples.
#
# What each sanitizer covers (goc builds):
#   address    goc code (goc marks every function sanitize_address and
#              clang's ASan pass instruments the IR) and the C/C++ runtime
#              (runtime/cabi/libgoc_rt_asan.a). The compiler's own C++, the
#              LLVM bridge and libLLVM, is not instrumented, so its run has
#              no container-overflow check (see below).
#   undefined  the C/C++ runtime only (libgoc_rt_ubsan.a). UBSan is a
#              Clang front-end instrumentation: it inserts nothing into the
#              LLVM IR goc emits, so goc code itself is NOT checked.
#   thread     goc code (sanitize_thread) and the C/C++ runtime
#              (libgoc_rt_tsan.a): data races between threads.
# A canary keeps the address run honest: tests/sanitize/uaf is a deliberate
# heap use-after-free that ASan must report, or the run fails.
#
# $GOC is the compiler (default bin/goc).
#
# SANITIZERS selects which to run: "address undefined thread" by default.
set -e
cd "$(dirname "$0")/.."
out=$(mktemp -d "${TMPDIR:-/tmp}/sanitize.XXXXXX")
# Tests that bind the runtime with @runtime (only the toolchain may, 03 E8)
# build from a copy under tests/, where the compiler counts them as its own.
intree=$(mktemp -d "$PWD/tests/.san-run.XXXXXX")
trap 'rm -rf "$out" "$intree"' EXIT
status=0

# guarded CMD...: CMD in its own process group, killed (the whole group)
# past $GUARD_SECS seconds or $GUARD_MB MB.
GUARD_SECS=${GUARD_SECS:-120}
GUARD_MB=${GUARD_MB:-4096}
. scripts/guard.sh
. scripts/exdir.sh
# Built to find what the sanitizers report, not to be fast: -O0
# ($CHECK_O), several times faster to compile than goc's default -O2.
O=${CHECK_O:-0}

# Under amd64 emulation (scripts/linux on Apple silicon) ASan's allocator
# sometimes aborts on the high addresses the emulator hands out
# (sanitizer_allocator_primary32.h, kNumPossibleRegions). Only that abort is
# retried, at most twice; anything else, or a third abort, is a failure.
emu_abort() { grep -qE "kNumPossibleRegions|sanitizer_allocator_primary32" "$1" 2>/dev/null; }
# san_run ERRFILE CMD...: guarded CMD with stderr to ERRFILE.
san_run() {
  errf=$1
  shift
  tries=0
  while :; do
    guarded "$@" 2>"$errf" && return 0
    rc=$?
    tries=$((tries + 1))
    if emu_abort "$errf" && [ $tries -lt 3 ]; then
      echo "  (retrying $1: ASan allocator abort under emulation)" >&2
      continue
    fi
    return $rc
  done
}

GOC=${GOC:-$PWD/bin/goc}
for san in ${SANITIZERS:-address undefined thread}; do
  case $san in
    undefined)
      report="runtime error"
      echo "undefined: checks the C/C++ runtime only (UBSan does not instrument goc's LLVM IR)" ;;
    address)
      report="ERROR: AddressSanitizer"
      echo "address: checks goc code and the C/C++ runtime" ;;
    thread)
      report="WARNING: ThreadSanitizer"
      echo "thread: checks goc code and the C/C++ runtime for data races" ;;
    *) echo "unknown sanitizer $san"; exit 2 ;;
  esac
  if [ "$san" = address ]; then
    # Canary: a known heap use-after-free must be reported.
    if guarded "$GOC" build -O "$O" -sanitize=address -o "$out/uaf" tests/sanitize/uaf 2>"$out/uaf.build"; then
      san_run "$out/uaf.err" "$out/uaf" >/dev/null || true
      if grep -q "AddressSanitizer: heap-use-after-free" "$out/uaf.err"; then
        echo "address canary (tests/sanitize/uaf): reported, as it must be"
      else
        echo "address canary (tests/sanitize/uaf): NOT REPORTED: ASan is not live"; tail -5 "$out/uaf.err"; status=1
      fi
    else
      echo "address canary: build failed"; tail -5 "$out/uaf.build"; status=1
    fi
  fi
  [ "${SANITIZE_CANARY_ONLY:-0}" = 1 ] && continue
  if [ "$san" = thread ]; then
    # Canary: a known data race must be reported.
    if guarded "$GOC" build -O "$O" -sanitize=thread -o "$out/race" tests/sanitize/race 2>"$out/race.build"; then
      san_run "$out/race.err" "$out/race" >/dev/null || true
      if grep -q "ThreadSanitizer: data race" "$out/race.err"; then
        echo "thread canary (tests/sanitize/race): reported, as it must be"
      else
        echo "thread canary (tests/sanitize/race): NOT REPORTED: TSan is not live"; tail -5 "$out/race.err"; status=1
      fi
    else
      echo "thread canary: build failed"; tail -5 "$out/race.build"; status=1
    fi
    # The programs with threads: tests/goc, then the examples below. The
    # single-threaded compiler and sqlite are left to the other runs.
    for t in $(grep -lE '"(thread|queue|sync|net/http)"' tests/goc/*.goc); do
      name=$(basename "$t" .goc)
      case $name in fail_*) continue ;; esac
      mkdir -p "$out/t_$name" "$intree/t_$name"
      cp "$t" "$intree/t_$name/main.goc"
      if guarded "$GOC" build -O "$O" -sanitize=thread -o "$out/t_$name/bin" "$intree/t_$name" 2>"$out/t_$name.build" &&
         (GUARD_SECS=$((GUARD_SECS * 3)); san_run "$out/t_$name.err" "$out/t_$name/bin" >"$out/t_$name.out") &&
         ! grep -q "$report" "$out/t_$name.err" &&
         diff -q "$out/t_$name.out" "${t%.goc}.out" >/dev/null; then
        echo "thread $t: clean"
      else
        echo "thread $t: FAILED"; grep -m3 -A20 "$report" "$out/t_$name.err" 2>/dev/null || tail -5 "$out/t_$name.build" "$out/t_$name.err" 2>/dev/null || true; status=1
      fi
    done
  fi
  # The runtime regressions (tests/goc/r3): several are memory
  # errors only a sanitizer sees (map_range_grow's use-after-free).
  if [ "$san" != thread ]; then
    for t in tests/goc/r3/*.goc; do
      [ -e "$t" ] || continue
      name=$(basename "$t" .goc)
      case $name in fail_*) continue ;; esac
      mkdir -p "$out/r3_$name" "$intree/r3_$name"
      cp "$t" "$intree/r3_$name/main.goc"
      if guarded "$GOC" build -O "$O" -sanitize="$san" -o "$out/r3_$name/bin" "$intree/r3_$name" 2>"$out/r3_$name.build" &&
         san_run "$out/r3_$name.err" "$out/r3_$name/bin" >"$out/r3_$name.out" &&
         ! grep -q "$report" "$out/r3_$name.err" &&
         diff -q "$out/r3_$name.out" "${t%.goc}.out" >/dev/null; then
        echo "$san $t: clean"
      else
        echo "$san $t: FAILED"; grep -m5 -A5 "$report" "$out/r3_$name.err" 2>/dev/null || tail -5 "$out/r3_$name.build" "$out/r3_$name.err" 2>/dev/null || true; status=1
      fi
    done
  fi
  for d in mathcalc lrucache orders pipeline webserver; do
    guarded "$GOC" build -O "$O" -sanitize="$san" -o "$out/$d" $(exdir $d) 2>"$out/$d.build" ||
      { echo "$san $d: build failed"; head -20 "$out/$d.build"; status=1; continue; }
    if (cd $(exdir $d) && san_run "$out/$d.err" "$out/$d") >"$out/$d.out" &&
       ! grep -q "$report" "$out/$d.err" &&
       { if [ -n "${GO_REF_DIR:-}" ] && [ -f "$GO_REF_DIR/$d.out" ]; then cat "$GO_REF_DIR/$d.out"; \
         else (cd $(exdir $d) && go run main.go); fi; } | diff -q - "$out/$d.out" >/dev/null; then
      echo "$san $d: clean"
    else
      echo "$san $d: FAILED"; grep -m5 -A5 "$report" "$out/$d.err" || tail -5 "$out/$d.err"; status=1
    fi
  done
  if [ "$san" != thread ]; then
    if guarded "$GOC" build -O "$O" -sanitize="$san" -o "$out/sqlite" examples/16-sqlite 2>"$out/sqlite.build" &&
       san_run "$out/sqlite.err" "$out/sqlite" >"$out/sqlite.out" &&
       ! grep -q "$report" "$out/sqlite.err" &&
       diff -q "$out/sqlite.out" examples/16-sqlite/want.out >/dev/null; then
      echo "$san sqlite: clean"
    else
      echo "$san sqlite: FAILED"; grep -m5 -A5 "$report" "$out/sqlite.err"; status=1
    fi
    # The compiler itself (compiler/),
    # sanitized, compiles a demo that then runs.
    # Its LLVM bridge (bridge/llvm) is plain C++ linked with the ASan
    # runtime archive, and both instantiate the same libc++ templates: the
    # linker keeps one copy, so the bridge's inlined push_back writes into
    # a vector whose spare capacity an instrumented out-of-line copy
    # poisoned. Container annotations hold only when every piece of code
    # that touches a container is instrumented (ASan's container-overflow
    # FAQ), so they are off for this run; heap, stack and use-after-free
    # checks stay on.
    gocs_env() {
      if [ "$san" = address ]; then
        ASAN_OPTIONS="${ASAN_OPTIONS:+$ASAN_OPTIONS:}detect_container_overflow=0"
        export ASAN_OPTIONS
      fi
    }
    # (Subshells: an assignment before a function call may persist in sh.)
    if (GUARD_SECS=$((GUARD_SECS * 5)); guarded "$GOC" build -O "$O" -sanitize="$san" -o "$out/gocs" compiler 2>"$out/gocs.build") &&
       (GUARD_SECS=$((GUARD_SECS * 3)); gocs_env; san_run "$out/gocs.err" "$out/gocs" build -O "$O" -o "$out/gocs_lru" examples/12-lrucache) &&
       ! grep -q "$report" "$out/gocs.err" &&
       (cd examples/12-lrucache && guarded "$out/gocs_lru" >/dev/null); then
      echo "$san goc: clean"
    else
      echo "$san goc: FAILED"
      grep -m5 -A5 "$report" "$out/gocs.err" || { tail -5 "$out/gocs.build"; tail -5 "$out/gocs.err"; }
      status=1
    fi
    rm -f "$out/gocs"
  fi
done
exit $status
