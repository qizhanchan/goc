#!/bin/sh
# Regression for the 0.5 self-hosted compiler (bin/goc): the
# examples against Go (including mathcalc's CBLAS import), tests/lang without C++ imports,
# tests/modules, the fail_* tests the new front end already checks, and
# tests/goc (cases for the new front end only). Run scripts/build_goc.sh
# first. Exits non-zero on any failure. GOC_CHECK_PART (at the end) runs
# the core part, the side part, or named parts; scripts/check.sh runs the
# core and leaves the side to the background.
cd "$(dirname "$0")/.." || exit 1
status=0
out=$(mktemp -d "${TMPDIR:-/tmp}/goc_check.XXXXXX")
# Tests that bind the runtime with @runtime (only the toolchain may, 03 E8)
# build from a copy under tests/, where the compiler counts them as its own.
intree=$(mktemp -d "$PWD/tests/.goc-run.XXXXXX")
trap 'rm -rf "$out" "$intree"' EXIT
GOC=${GOC:-bin/goc}
case "$GOC" in /*) ;; */*) GOC="$PWD/$GOC" ;; esac

# guarded CMD...: CMD in its own process group, killed (the whole group)
# past $GUARD_SECS seconds or $GUARD_MB MB, since a miscompiled program can
# loop or allocate without end.
GUARD_SECS=${GUARD_SECS:-60}
# Expected outputs hold a panic's message line (docs/spec 22 1.2), not the
# traceback after it (Spec34.4.1: its format is not fixed); the traceback
# has its own check below.
export GOCTRACEBACK=none
GUARD_MB=${GUARD_MB:-2048}
. scripts/guard.sh
. scripts/exdir.sh

# check_rc NAME RC: a front-end check must fail the normal way (status 1),
# not crash (>= 128: a signal) nor accept the program (0).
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

uses_cpp() { grep -lq "^import Cpp" "$@" 2>/dev/null; }

# Programs here are built to check what they do, not how fast: at -O0
# ($CHECK_O), several times faster to compile than goc's default -O2.
O=${CHECK_O:-0}
export O

# The per-file loops run $JOBS cases at a time (scripts/goc_check_one.sh)
# and report them in order. Default: one job per CPU.
JOBS=${JOBS:-$(sysctl -n hw.ncpu 2>/dev/null || nproc 2>/dev/null || echo 4)}
export GOC out intree GUARD_SECS GUARD_MB
# run_pool KIND FILE...: the cases of one loop.
run_pool() {
  kind=$1
  shift
  i=0
  for t; do
    i=$((i + 1))
    printf '%s\n%s\n' "$t" "$out/pool_${kind}_$i"
  done | xargs -n 2 -P "$JOBS" sh scripts/goc_check_one.sh "$kind"
  i=0
  for t; do
    i=$((i + 1))
    if [ -e "$out/pool_${kind}_$i" ]; then
      cat "$out/pool_${kind}_$i"
    else
      echo "goc $t: FAILED (no result)"; status=1
    fi
    [ -e "$out/pool_${kind}_$i.fail" ] && status=1
  done
  return 0
}

side_examples() {
for d in mathcalc lrucache webserver orders pipeline; do
  if ! "$GOC" build -O "$O" -o "$out/$d" "$(exdir $d)" >"$out/$d.build" 2>&1; then
    echo "goc $(exdir $d): build failed"; grep -v "warning" "$out/$d.build" | head -10; status=1; continue
  fi
  if ! (cd "$(exdir $d)" && guarded "$out/$d" >"$out/$d.goc" 2>&1); then
    echo "goc $(exdir $d): run failed"; head -10 "$out/$d.goc"; status=1; continue
  fi
  # GO_REF_DIR: the Go versions' outputs computed elsewhere (Go's runtime
  # does not run under the amd64 emulation scripts/linux uses).
  if [ -n "${GO_REF_DIR:-}" ] && [ -f "$GO_REF_DIR/$d.out" ]; then
    cp "$GO_REF_DIR/$d.out" "$out/$d.go"
  elif ! (cd "$(exdir $d)" && go run main.go >"$out/$d.go" 2>&1); then
    echo "goc $(exdir $d): Go reference failed"; head -10 "$out/$d.go"; status=1; continue
  fi
  if diff -q "$out/$d.goc" "$out/$d.go" >/dev/null; then
    echo "goc $(exdir $d): same as Go"
  else
    echo "goc $(exdir $d): DIFFERS from Go"; diff "$out/$d.goc" "$out/$d.go" | head -10; status=1
  fi
done

# The examples that print a fixed output (examples/<name>/want.out; the
# others are checked below): built, run in their directory, compared.
for d in 01-hello 02-basics 03-structs 04-collections 05-errors 06-types 07-ownership 08-packages 09-stdlib 11-async; do
  dir=examples/$d
  if "$GOC" build -O "$O" -o "$out/ex_$d" "$dir" >"$out/ex_$d.build" 2>&1 &&
     (cd "$dir" && guarded "$out/ex_$d" >"$out/ex_$d.out" 2>&1) &&
     diff -q "$out/ex_$d.out" "$dir/want.out" >/dev/null; then
    echo "goc $dir: ok"
  else
    echo "goc $dir: FAILED"; grep -v warning "$out/ex_$d.build" | head -10
    diff "$out/ex_$d.out" "$dir/want.out" 2>/dev/null | head -10; status=1
  fi
done
if guarded "$GOC" test -O "$O" examples/08-packages/textstat >"$out/ex_textstat.out" 2>&1 &&
   grep -q "^ok" "$out/ex_textstat.out"; then
  echo "goc test examples/08-packages/textstat: ok"
else
  echo "goc test examples/08-packages/textstat: FAILED"; tail -10 "$out/ex_textstat.out"; status=1
fi
}
side_cexamples() {
# examples/23-llama-server needs llama.cpp and a model to run (its run.sh
# runs it): here it is only built, where llama.cpp is installed.
if pkg-config --exists llama ggml 2>/dev/null; then
  if "$GOC" build -O "$O" -o "$out/llama-server" examples/23-llama-server >"$out/llama.build" 2>&1; then
    echo "goc examples/23-llama-server: builds"
  else
    echo "goc examples/23-llama-server: build FAILED"; grep -v warning "$out/llama.build" | head -10; status=1
  fi
else
  echo "goc examples/23-llama-server: skipped (llama.cpp or ggml not installed)"
fi

# sqlite's C API.
if "$GOC" build -O "$O" -o "$out/sqlite" examples/16-sqlite >"$out/sqlite.build" 2>&1 &&
   guarded "$out/sqlite" >"$out/sqlite.out" 2>&1 &&
   diff -q "$out/sqlite.out" examples/16-sqlite/want.out >/dev/null; then
  echo "goc examples/16-sqlite: ok"
else
  echo "goc examples/16-sqlite: FAILED"; grep -v warning "$out/sqlite.build" | head -10
  diff "$out/sqlite.out" examples/16-sqlite/want.out 2>/dev/null | head -10; status=1
fi
# examples/22-shop (an async web service on MySQL and Redis, Spec27) needs
# the servers to run: here it is only built; examples/22-shop/run.sh runs it.
if "$GOC" build -O "$O" -o "$out/shop" examples/22-shop >"$out/shop.build" 2>&1; then
  echo "goc examples/22-shop: builds"
else
  echo "goc examples/22-shop: build FAILED"; grep -v warning "$out/shop.build" | head -10; status=1
fi

if "$GOC" audit examples/16-sqlite >"$out/sqlite.audit" 2>&1 &&
   grep -q "C import: sqlite_shim.h" "$out/sqlite.audit" &&
   grep -q "unsafe.*sqlite3_open" "$out/sqlite.audit"; then
  echo "goc audit examples/16-sqlite: ok"
else
  echo "goc audit examples/16-sqlite: FAILED"; head -10 "$out/sqlite.audit"; status=1
fi

# 29 1.7: the fields read in unsafe(...) and the places that write them.
if "$GOC" audit tests/goc/audit_fields.goc >"$out/fields.audit" 2>&1 &&
   grep -q "unsafe reads field: Buf.n" "$out/fields.audit" &&
   grep -q "written at audit_fields.goc:24:" "$out/fields.audit" &&
   grep -q "changed at audit_fields.goc:13:" "$out/fields.audit"; then
  echo "goc audit tests/goc/audit_fields.goc: ok"
else
  echo "goc audit tests/goc/audit_fields.goc: FAILED"; head -20 "$out/fields.audit"; status=1
fi

# Benchmark entry points: static-inline C wrappers (`ffi`), contracts (`ffi`
# slice), and reusable ONNX sessions.  Use one iteration; the comparison
# with C++ is scripts/bench_compare.py.
for bd in blas ffi onnx; do
  if [ "$bd" = onnx ] && ! pkg-config --exists libonnxruntime 2>/dev/null; then
    echo "goc bench/$bd: skipped (ONNX Runtime not installed)"
    continue
  fi
  if "$GOC" bench -O "$O" -benchtime 1x -bench . bench/$bd >"$out/bench_$bd.out" 2>&1 &&
     grep -q "^PASS" "$out/bench_$bd.out"; then
    echo "goc bench/$bd: ok"
  else
    echo "goc bench/$bd: FAILED"; head -10 "$out/bench_$bd.out"; status=1
  fi
done
if [ -f "$HOME/goc/models/resnet50-v1-7.onnx" ] || [ -n "$GOC_RESNET_MODEL" ]; then
  if "$GOC" bench -O "$O" -benchtime 1x -bench . bench/resnet >"$out/bench_resnet.out" 2>&1 &&
     grep -q "^PASS" "$out/bench_resnet.out"; then
    echo "goc bench/resnet: ok"
  else
    echo "goc bench/resnet: FAILED"; head -10 "$out/bench_resnet.out"; status=1
  fi
fi

# The four C/C++ examples have an audit: every C import, the contracts, and
# every `unsafe(...)` site. The number of unsafe expressions is pinned per
# demo (the summary line is matched exactly, so a new unsafe site fails):
# mathcalc's BLAS call, rocksdb's two C++ interop sites (the comparator
# pointer stored in the options, twice), sqlite's four C calls that write
# through a const contract (sqlite3_exec, three sqlite3_bind_text), none in onnx.
for ad in mathcalc sqlite rocksdb onnx; do
  # As for the examples' builds: skipped where the library is not installed.
  if [ "$ad" = rocksdb ] && ! pkg-config --exists rocksdb 2>/dev/null; then
    echo "goc audit $(exdir $ad): skipped (no rocksdb)"; continue
  fi
  if [ "$ad" = onnx ] && ! pkg-config --exists libonnxruntime 2>/dev/null; then
    echo "goc audit $(exdir $ad): skipped (no libonnxruntime)"; continue
  fi
  case $ad in mathcalc) nunsafe=1 ;; rocksdb) nunsafe=2 ;; sqlite) nunsafe=4 ;; *) nunsafe=0 ;; esac
  if "$GOC" audit $(exdir $ad) >"$out/audit_$ad.txt" 2>&1 &&
     grep -q "^C import:" "$out/audit_$ad.txt"; then
    audit_ok=yes
    if [ "$ad" = mathcalc ] && ! grep -q "^unsafe at .*blas.goc" "$out/audit_$ad.txt"; then
      echo "goc audit $(exdir $ad): missing BLAS unsafe"; status=1; audit_ok=no
    fi
    if ! grep -q "^audit: .*, $nunsafe unsafe expressions$" "$out/audit_$ad.txt"; then
      echo "goc audit $(exdir $ad): want $nunsafe unsafe expressions"; grep "unsafe expressions" "$out/audit_$ad.txt"; status=1; audit_ok=no
    fi
    [ "$audit_ok" = yes ] && echo "goc audit $(exdir $ad): ok"
  else
    echo "goc audit $(exdir $ad): FAILED"; head -10 "$out/audit_$ad.txt"; status=1
  fi
done

}
side_reports() {
# Static inline functions in a header get a compiler-generated C wrapper
# (`F|...|gocw_name` in the manifest and an `L|lib.a` link line).
if "$GOC" build -O "$O" -o "$out/inline" tests/goc/inline >"$out/inline.build" 2>&1 &&
   guarded "$out/inline" >"$out/inline.out" 2>&1 &&
   diff -q "$out/inline.out" tests/goc/inline/want.out >/dev/null; then
  echo "goc C static inline: ok"
else
  echo "goc C static inline: FAILED"; head -10 "$out/inline.build" "$out/inline.out"; status=1
fi

# Tracebacks (Spec34.2, 34.4, 34.5): frames by name and file:line from
# goc.pcln, recursion collapsed to its call, a thread's stack ending at its
# entry. Columns may move with codegen, so patterns.
tb_ok=1
if "$GOC" build -O 0 -o "$out/tb" tests/goc/traceback >"$out/tb.build" 2>&1; then
  # Subshells: an assignment before a shell function may outlive the call.
  (GOCTRACEBACK=single && export GOCTRACEBACK && guarded "$out/tb" >"$out/tb.index" 2>&1)
  (GOCTRACEBACK=single && export GOCTRACEBACK && guarded "$out/tb" overflow >"$out/tb.overflow" 2>&1)
  rc_overflow=$?
  (GOCTRACEBACK=single && export GOCTRACEBACK && guarded "$out/tb" thread >"$out/tb.thread" 2>&1)
  F='tests/goc/traceback/main.goc'
  grep -q '^panic: runtime error: index out of range \[3\] with length 1$' "$out/tb.index" &&
    grep -q '^thread 1 "main" panicked:$' "$out/tb.index" &&
    tr '\n' '|' <"$out/tb.index" | grep -q "  main\.(\*const Grid)\.at  *$F:16:[0-9]*|  main\.lookup  *$F:20:[0-9]*|  main\.main  *$F:48:[0-9]*|\$" &&
    [ "$rc_overflow" = 2 ] &&
    grep -q '^fatal: stack overflow' "$out/tb.overflow" &&
    grep -q "^  main\.depth  *$F:26:[0-9]*   \[x [0-9]*\]\$" "$out/tb.overflow" &&
    grep -q '^panic: in a thread$' "$out/tb.thread" &&
    tr '\n' '|' <"$out/tb.thread" | grep -q "  main\.work  *$F:30:[0-9]*|  main\.main\.func1  *$F:43:[0-9]*|  thread\.run  *std/thread/thread\.goc:[0-9:]*|created by main\.main at $F:43:[0-9]*|\$" ||
    tb_ok=0
else
  tb_ok=0
fi
if [ $tb_ok = 1 ]; then
  echo "goc traceback: ok"
else
  echo "goc traceback: FAILED"; head -10 "$out/tb.build" "$out/tb.index" "$out/tb.overflow" "$out/tb.thread" 2>/dev/null; status=1
fi

# Exact reports, the same at every optimization level: RefCell conflicts
# name the cell and both borrows (Spec34.4.6); failing checks report the
# values they saw (Spec34.4.5); @track_caller call sites and error
# locations (Spec34.7). Each mode of a case ends in one failure.
for rcase in "refcell_sites:nested shared twoshared field plain" \
             "check_values:index divide slice shift guarded" \
             "track_caller:must index nested chain caller thread"; do
  rname=${rcase%%:*}
  rmodes=${rcase#*:}
  r_ok=1
  for rso in 0 2; do
    if "$GOC" build -O $rso -o "$out/$rname$rso" "tests/goc/$rname" >"$out/$rname.build" 2>&1; then
      : >"$out/$rname$rso.out"
      for m in $rmodes; do
        guarded "$out/$rname$rso" $m >>"$out/$rname$rso.out" 2>&1
        echo "exit $?" >>"$out/$rname$rso.out"
      done
      diff -q "$out/$rname$rso.out" "tests/goc/$rname/want.out" >/dev/null || r_ok=0
    else
      r_ok=0
    fi
  done
  if [ $r_ok = 1 ]; then
    echo "goc $rname: ok"
  else
    echo "goc $rname: FAILED"; head -10 "$out/$rname.build"; diff "$out/${rname}2.out" "tests/goc/$rname/want.out" | head -20; status=1
  fi
done

# A panicking test (Spec34.4.8): goc test names it and what did not run;
# -isolate runs the rest.
tp_ok=1
(cd tests/goc/testpanic && GOCTRACEBACK=single && export GOCTRACEBACK && guarded "$GOC" test . >"$out/tp.out" 2>&1)
[ $? = 1 ] || tp_ok=0
grep -q '^  in test TestPanics$' "$out/tp.out" &&
  grep -q '^  pt\.TestPanics  *lib_test\.goc:12:2$' "$out/tp.out" &&
  grep -q '^--- FAIL: TestPanics (panicked)$' "$out/tp.out" &&
  grep -q '^not run (2): TestThree TestFour$' "$out/tp.out" || tp_ok=0
(cd tests/goc/testpanic && guarded "$GOC" test -isolate . >"$out/tp.iso" 2>&1)
[ $? = 1 ] || tp_ok=0
grep -q '^FAIL	\.	1 of 4 failed, 1 panicked$' "$out/tp.iso" || tp_ok=0
# The same on WASI, under wasmtime (the event file's path as the guest sees it).
if command -v wasmtime >/dev/null 2>&1 || [ -x /opt/homebrew/bin/wasmtime ] || [ -x /usr/local/bin/wasmtime ]; then
  (cd tests/goc/testpanic && guarded "$GOC" test -target wasm32-wasip1 . >"$out/tp.wasm" 2>&1)
  [ $? = 1 ] || tp_ok=0
  grep -q '^  in test TestPanics$' "$out/tp.wasm" &&
    grep -q '^--- FAIL: TestPanics (panicked)$' "$out/tp.wasm" &&
    grep -q '^not run (2): TestThree TestFour$' "$out/tp.wasm" || tp_ok=0
fi
if [ $tp_ok = 1 ]; then
  echo "goc test panic attribution: ok"
else
  echo "goc test panic attribution: FAILED"; cat "$out/tp.out" "$out/tp.iso" | head -30; status=1
fi

# Fuzz tests' seed corpora run as go test runs them without -fuzz: every
# seed of FuzzGood passes, FuzzBad's empty seed fails the run.
(cd tests/goc/testfuzz && guarded "$GOC" test -v . >"$out/tf.out" 2>&1)
if [ $? = 1 ] && grep -q '^=== RUN   FuzzGood$' "$out/tf.out" &&
   grep -q '^--- PASS: FuzzGood' "$out/tf.out" &&
   grep -q '^--- FAIL: FuzzBad' "$out/tf.out"; then
  echo "goc test fuzz seeds: ok"
else
  echo "goc test fuzz seeds: FAILED"; head -30 "$out/tf.out"; status=1
fi

# GOCCRASH writes the JSON report; goc symbolize reads its frames back
# against the binary's own table (Spec34.6.2).
gc_ok=1
rm -rf "$out/goccrash" && mkdir -p "$out/goccrash"
if [ -x "$out/tb" ]; then
  (GOCTRACEBACK=single GOCCRASH="$out/goccrash" && export GOCTRACEBACK GOCCRASH && guarded "$out/tb" thread >"$out/gc.out" 2>&1)
  gcf=$(ls "$out"/goccrash/goccrash-*.json 2>/dev/null | head -1)
  if [ -n "$gcf" ] && grep -q '"kind":"panic","message":"in a thread"' "$gcf" &&
     grep -q "^(crash report written to $gcf)\$" "$out/gc.out"; then
    "$GOC" symbolize "$gcf" "$out/tb" >"$out/gc.sym" 2>&1 &&
      tr '\n' '|' <"$out/gc.sym" | grep -q '^kind "panic", message "in a thread"|  main\.work  *tests/goc/traceback/main\.goc:30:[0-9]*[^|]*|  main\.main\.func1 ' || gc_ok=0
  else
    gc_ok=0
  fi
  "$GOC" build -o "$out/gc_other" tests/goc/check_values >/dev/null 2>&1
  [ -n "$gcf" ] && ! "$GOC" symbolize "$gcf" "$out/gc_other" >"$out/gc.wrong" 2>&1 &&
    grep -q '^goc symbolize: the report is from build ' "$out/gc.wrong" || gc_ok=0
else
  gc_ok=0
fi
if [ $gc_ok = 1 ]; then
  echo "goc GOCCRASH + symbolize: ok"
else
  echo "goc GOCCRASH + symbolize: FAILED"; cat "$out/gc.out" "$out/gc.sym" "$out/gc.wrong" 2>/dev/null | head -30; status=1
fi

}
side_profiling() {
# GOCPROF (Spec34.9.5): profiles of a program that does not ask for them,
# written when it ends; goc run -cpuprofile is the same.
gp_ok=1
rm -rf "$out/gocprof" && mkdir -p "$out/gocprof"
if "$GOC" build -o "$out/gocprof/busy" tests/goc/gocprof >"$out/gocprof/build" 2>&1; then
  (cd "$out/gocprof" && GOCPROF=cpu=cpu.pb,heap=heap.pb,allocs=allocs.pb && export GOCPROF && guarded ./busy >/dev/null 2>&1)
  for f in cpu heap allocs; do [ -s "$out/gocprof/$f.pb" ] || gp_ok=0; done
  (cd "$out/gocprof" && GOCPROF=cpu=/nonexistent/x.pb,bogus=1 && export GOCPROF && guarded ./busy 2>&1 >/dev/null) >"$out/gocprof/err"
  grep -q '^GOCPROF: unknown profile bogus' "$out/gocprof/err" &&
    grep -q '^GOCPROF: cannot write /nonexistent/x.pb: ' "$out/gocprof/err" || gp_ok=0
  "$GOC" run -cpuprofile "$out/gocprof/run.pb" tests/goc/gocprof >/dev/null 2>&1 && [ -s "$out/gocprof/run.pb" ] || gp_ok=0
else
  gp_ok=0
fi
if [ $gp_ok = 1 ]; then
  echo "goc GOCPROF: ok"
else
  echo "goc GOCPROF: FAILED"; cat "$out/gocprof/build" "$out/gocprof/err" 2>/dev/null | head; status=1
fi

# Threads (Spec34.8.2, 8.3): the snapshot with lock holders and the lock
# cycle, from debug.WriteThreads, SIGQUIT and GOCTRACEBACK=all; the mutex,
# block, threads and wall profiles (9.3).
th_ok=1
mkdir -p "$out/threads"
if "$GOC" build -o "$out/threads/thr" tests/goc/threads >"$out/threads/build" 2>&1; then
  (cd "$out/threads" && guarded ./thr deadlock >dl.out 2>&1)
  grep -q '^3 threads, 3 distinct stacks$' "$out/threads/dl.out" &&
    grep -q '^thread [23] blocked in sync\.Mutex\.Lock for 0\.[0-9]s (the Mutex made at tests/goc/threads/main\.goc:6[01]:[0-9]*, held by thread [23]):$' "$out/threads/dl.out" &&
    grep -q '^created by main\.main at tests/goc/threads/main\.goc:6[34]:16$' "$out/threads/dl.out" &&
    grep -q '^possible deadlock: thread [23] waits at tests/goc/threads/main\.goc:19 for the Mutex made at tests/goc/threads/main\.goc:6[01]:[0-9]*, held by thread [23];$' "$out/threads/dl.out" || th_ok=0
  (cd "$out/threads" && GOCTRACEBACK=all && export GOCTRACEBACK && guarded ./thr panic >all.out 2>&1)
  grep -q '^the other threads:$' "$out/threads/all.out" && grep -q '^possible deadlock: ' "$out/threads/all.out" || th_ok=0
  # SIGQUIT from a foreground parent (a background job ignores it, and
  # passes that on: selfhost.sh runs this script as one, so reset it).
  (cd "$out/threads" && perl -e 'my $p = fork(); if (!$p) { $SIG{QUIT} = "DEFAULT"; alarm 10; exec @ARGV } select(undef, undef, undef, 0.8); kill "QUIT", $p; waitpid($p, 0); exit($? >> 8)' ./thr hang >quit.out 2>&1)
  grep -q '^SIGQUIT: the threads at this moment' "$out/threads/quit.out" &&
    grep -q '^still running after the snapshot$' "$out/threads/quit.out" || th_ok=0
  (cd "$out/threads" && guarded ./thr profiles >prof.out 2>&1)
  for f in mutex block threads wall; do [ -s "$out/threads/$f.pb" ] || th_ok=0; done
else
  th_ok=0
fi
if [ $th_ok = 1 ]; then
  echo "goc threads snapshot + profiles: ok"
else
  echo "goc threads snapshot + profiles: FAILED"; cat "$out/threads/build" "$out/threads/dl.out" "$out/threads/quit.out" 2>/dev/null | head -40; status=1
fi

# A panic in a task (Spec34.8.1): the task, its executor, where it was
# made; awaits at the awaited call; the executor's frames after a separator.
tk_ok=1
for tko in 0 2; do
  if "$GOC" build -O $tko -o "$out/tk$tko" tests/goc/task_panic >"$out/tk.build" 2>&1; then
    (GOCTRACEBACK=single && export GOCTRACEBACK && guarded "$out/tk$tko" >"$out/tk$tko.out" 2>&1)
    tr '\n' '|' <"$out/tk$tko.out" | grep -q "|task 2 on loop 1 panicked (spawned at tests/goc/task_panic/main\.goc:35:18):|  main\.leaf  *tests/goc/task_panic/main\.goc:15:12   \[inlined\]|  main\.middle  *tests/goc/task_panic/main\.goc:20:13|  main\.top  *tests/goc/task_panic/main\.goc:25:13|  -- executor --|  future\.(\*Frame\[struct{}\])\.Poll " || tk_ok=0
  else
    tk_ok=0
  fi
done
if [ $tk_ok = 1 ]; then
  echo "goc task panic report: ok"
else
  echo "goc task panic report: FAILED"; cat "$out/tk.build" "$out/tk2.out" 2>/dev/null | head -20; status=1
fi

# Suspended tasks (Spec34.8.1, 8.2): a snapshot lists them by the chain of
# awaits they are suspended at, through async function values; the tasks
# and await profiles and the trace (9.3, 9.8), from the program and GOCPROF.
ts_ok=1
TS=tests/goc/task_snap/main\.goc
for tso in 0 2; do
  if "$GOC" build -O $tso -o "$out/ts$tso" tests/goc/task_snap >"$out/ts.build" 2>&1; then
    guarded "$out/ts$tso" snap >"$out/ts$tso.out" 2>&1
    tr '\n' '|' <"$out/ts$tso.out" | grep -q "^|1 thread, 1 distinct stack; 4 tasks, 2 distinct await points||thread 1 \"main\" running (polling task 4 on loop 1):|.*||\[2 tasks: 1, 2\] on loop 1 waiting for up to [0-9]*ms (spawned at $TS:78:18, $TS:79:18):|  exec\.(\*const Rt)\.Sleep  *std/exec/exec\.goc:[0-9]*:[0-9]*|  main\.fetch  *$TS:21:11|  main\.worker\.func1  *$TS:28:14|  prof\.DoAsync  *std/prof/prof\.goc:[0-9]*:[0-9]*|  main\.worker  *$TS:27:13||task 3 on loop 1 waiting for [0-9]*ms (spawned at $TS:80:18):|  exec\.(\*const Rt)\.Sleep  *std/exec/exec\.goc:[0-9]*:[0-9]*|  main\.idle  *$TS:34:11|worker 200|worker 200|\$" || ts_ok=0
  else
    ts_ok=0
  fi
done
mkdir -p "$out/tsp"
if [ -x "$out/ts2" ]; then
  (cd "$out/tsp" && guarded "$out/ts2" profiles >/dev/null 2>&1)
  LC_ALL=C grep -a -q 'main\.fetch' "$out/tsp/tasks.pb" && LC_ALL=C grep -a -q 'worker' "$out/tsp/tasks.pb" &&
    LC_ALL=C grep -a -q 'main\.idle' "$out/tsp/await.pb" &&
    grep -q '"then":"suspended at exec\.(\*const Rt)\.Sleep  std/exec/exec\.goc:' "$out/tsp/trace.json" &&
    grep -q '{"name":"open","cat":"syscall","ph":"X"' "$out/tsp/trace.json" || ts_ok=0
  (cd "$out/tsp" && GOCPROF=tasks=g_tasks.pb,await=g_await.pb,trace=g_trace.json && export GOCPROF && guarded "$out/ts2" snap >/dev/null 2>&1)
  [ -s "$out/tsp/g_tasks.pb" ] && LC_ALL=C grep -a -q 'main\.idle' "$out/tsp/g_await.pb" && grep -q '"cat":"poll"' "$out/tsp/g_trace.json" || ts_ok=0
  # GOCTRACEBACK=all: the waiting tasks in the text report and in GOCCRASH.
  mkdir -p "$out/tsp/crash"
  (GOCTRACEBACK=all GOCCRASH="$out/tsp/crash" && export GOCTRACEBACK GOCCRASH && guarded "$out/ts2" panic >"$out/tsp/panic.out" 2>&1)
  tr '\n' '|' <"$out/tsp/panic.out" | grep -q "|task 4 on loop 1 panicked (spawned at $TS:81:18):|.*|the other threads:|no other threads; 4 tasks, 2 distinct await points||\[2 tasks: 1, 2\] on loop 1 waiting" || ts_ok=0
  grep -q '^  {"task":1,"loop":1,"thread":1,"state":"waiting","spawned_at":{"file":"tests/goc/task_snap/main.goc","line":78,' "$out/tsp/crash"/goccrash-*.json || ts_ok=0
else
  ts_ok=0
fi
# WASI (Spec34.8.2, 9.3): the waiting tasks and the tasks profile.
if command -v wasmtime >/dev/null 2>&1 || [ -x /opt/homebrew/bin/wasmtime ] || [ -x /usr/local/bin/wasmtime ]; then
  mkdir -p "$out/tsw"
  if guarded "$GOC" run -target wasm32-wasip1 tests/goc/task_snap snap >"$out/tsw/snap.out" 2>&1; then
    tr '\n' '|' <"$out/tsw/snap.out" | grep -q "^|1 thread; 4 tasks||task 1 on loop 1 waiting for [0-9]*ms (spawned at $TS:78:18):|  exec\.(\*const Rt)\.Sleep  *std/exec/exec\.goc:[0-9]*:[0-9]*|  main\.fetch  *$TS:21:11|" || ts_ok=0
  else
    ts_ok=0
  fi
fi
if [ $ts_ok = 1 ]; then
  echo "goc task snapshot + tasks/await profiles + trace: ok"
else
  echo "goc task snapshot + tasks/await profiles + trace: FAILED"; cat "$out/ts.build" "$out/ts2.out" 2>/dev/null | head -30; status=1
fi

# Labels (9.6) on CPU samples; GOCDEBUG=peakheap and rccycles (9.9); the
# HTTP endpoints (9.7). lb_why names the parts that failed.
lb_ok=1
lb_why=""
mkdir -p "$out/labels"
if "$GOC" build -o "$out/labels/lbl" tests/goc/prof_labels >"$out/labels/build" 2>&1; then
  (cd "$out/labels" && GOCPROF=cpu=cpu.pb && export GOCPROF && guarded ./lbl >/dev/null 2>&1)
  LC_ALL=C grep -a -q '/orders' "$out/labels/cpu.pb" && LC_ALL=C grep -a -q 'tenant' "$out/labels/cpu.pb" || { lb_ok=0; lb_why="$lb_why cpu-labels"; }
else
  lb_ok=0; lb_why="$lb_why labels-build"
fi
if [ -x "$out/gocprof/busy" ]; then
  (cd "$out/labels" && GOCDEBUG=peakheap=peak.pb && export GOCDEBUG && guarded "$out/gocprof/busy" >peak.out 2>&1)
  [ -s "$out/labels/peak.pb" ] && grep -q '^GOCDEBUG=peakheap: about [0-9.]* MiB in use at the peak' "$out/labels/peak.out" || { lb_ok=0; lb_why="$lb_why peakheap"; }
else
  lb_ok=0; lb_why="$lb_why peakheap-binary"
fi
if "$GOC" build -o "$out/labels/pp" tests/goc/pprof_http >"$out/labels/ppbuild" 2>&1; then
  if command -v curl >/dev/null 2>&1; then
    ppport=$((20000 + $$ % 20000))
    "$out/labels/pp" $ppport >/dev/null 2>&1 &
    pppid=$!
    # Up to 15 s for the server to listen: under a loaded machine (the
    # selfhost phases run at once) 3 s was not always enough.
    i=0
    while [ $i -lt 75 ]; do curl -s --max-time 2 -o /dev/null "http://127.0.0.1:$ppport/" && break; sleep 0.2; i=$((i + 1)); done
    for ep in heap threads mutex block tasks 'await?seconds=1' 'trace?seconds=1'; do
      f="$out/labels/pp_${ep%%\?*}.pb"
      code=$(curl -s --max-time 30 -o "$f" -w '%{http_code}' "http://127.0.0.1:$ppport/debug/pprof/$ep")
      [ "$code" = 200 ] && [ -s "$f" ] || { lb_ok=0; lb_why="$lb_why endpoint:$ep=$code"; }
    done
    grep -q '"traceEvents"' "$out/labels/pp_trace.pb" || { lb_ok=0; lb_why="$lb_why trace-json"; }
    curl -s --max-time 30 "http://127.0.0.1:$ppport/debug/pprof/threads?debug=1" | grep -q '^1 thread, 1 distinct stack' || { lb_ok=0; lb_why="$lb_why threads-debug"; }
    kill $pppid 2>/dev/null; wait $pppid 2>/dev/null
  fi
else
  lb_ok=0
fi
# GOCDEBUG=rccycles (9.9): cycles through a field, a Vec and a map, not
# the c->d chain; in the order the values were made.
if "$GOC" build -o "$out/labels/rcc" tests/goc/rccycles >"$out/labels/rccbuild" 2>&1; then
  (GOCDEBUG=rccycles && export GOCDEBUG && guarded "$out/labels/rcc" >"$out/labels/rcc.out" 2>&1)
  RC='  main\.node  tests/goc/rccycles/main\.goc:21:16, called from main\.main  tests/goc/rccycles/main\.goc'
  tr '\n' '|' <"$out/labels/rcc.out" | grep -q "GOCDEBUG=rccycles: 3 cycles of shared values still alive at exit (never freed):||cycle 1: 2 values, [0-9]* bytes; made at:|$RC:40:7|$RC:41:7||cycle 2: 2 values, [0-9]* bytes; made at:|$RC:47:7|$RC:48:7||cycle 3: 2 values, [0-9]* bytes; made at:|$RC:51:7|$RC:52:7|\$" || { lb_ok=0; lb_why="$lb_why rccycles"; }
else
  lb_ok=0; lb_why="$lb_why rccycles-build"
fi
if [ $lb_ok = 1 ]; then
  echo "goc labels + peakheap + rccycles + pprof endpoints: ok"
else
  echo "goc labels + peakheap + rccycles + pprof endpoints: FAILED:$lb_why"; cat "$out/labels/build" "$out/labels/peak.out" "$out/labels/ppbuild" "$out/labels/rcc.out" 2>/dev/null | head -20; status=1
fi
}

side_native() {
# `unsafe @contract func Cpp.f(p []const T)` lowers the slice to the C
# pointer and length pair; the declared result must match the Clang manifest.
mkdir -p "$out/contract_pkg"
# sum.c stays out of the package directory: a .c file there would be
# compiled into the package (docs/spec 33 3.2a); this test links libsum.a.
cp tests/goc/contract/sum.h "$out/contract_pkg/"
sed "s|-Ltests/goc/contract|-L$out/contract_pkg|" tests/goc/contract/main.goc >"$out/contract_pkg/main.goc"
if cc -c tests/goc/contract/sum.c -o "$out/sum.o" 2>"$out/sum.cc" &&
   ar rcs "$out/contract_pkg/libsum.a" "$out/sum.o" &&
   "$GOC" build -O "$O" -o "$out/contract" "$out/contract_pkg" >"$out/contract.build" 2>&1 &&
   guarded "$out/contract" >"$out/contract.out" 2>&1 &&
   diff -q "$out/contract.out" tests/goc/contract/want.out >/dev/null &&
   "$GOC" audit "$out/contract_pkg" 2>&1 | grep -q "safe   (contract) i64 sum"; then
  echo "goc C contract: ok"
else
  echo "goc C contract: FAILED"; head -10 "$out/sum.cc" "$out/contract.build" "$out/contract.out"
  status=1
fi

# //goc:ldflags libx.a is the archive beside the source, not a planted one
# of the same name in the working directory.
mkdir -p "$out/lp" "$out/lpcwd"
# Only the goc source: a .c file in the package directory would be compiled
# into the package (docs/spec 33 3.2a) and clash with the archive.
cp tests/goc/linkpath/main.goc "$out/lp/"
if cc -c tests/goc/linkpath/answer.c -o "$out/lp/answer.o" 2>"$out/lp.cc" &&
   ar rcs "$out/lp/libgulinkpath.a" "$out/lp/answer.o" &&
   cc -c tests/goc/linkpath/planted.c -o "$out/lpcwd/planted.o" 2>>"$out/lp.cc" &&
   ar rcs "$out/lpcwd/libgulinkpath.a" "$out/lpcwd/planted.o" &&
   (cd "$out/lpcwd" && "$GOC" build -O "$O" -o "$out/lp.bin" "$out/lp") >"$out/lp.build" 2>&1 &&
   guarded "$out/lp.bin" >"$out/lp.out" 2>&1 &&
   diff -q "$out/lp.out" tests/goc/linkpath/want.out >/dev/null; then
  echo "goc //goc:ldflags relative library: ok"
else
  echo "goc //goc:ldflags relative library: FAILED"; head -5 "$out/lp.cc" "$out/lp.build" "$out/lp.out"; status=1
fi

# Low-level attributes: @packed changes the LLVM layout and @section reaches
# the object (on the macOS host a bare name goes into __TEXT or __DATA); @align changes the layout too.
if "$GOC" -emit-ir tests/goc/attrs.goc >"$out/attrs.ir" 2>"$out/attrs.err" &&
   grep -q "type <{ i8, i32, i16 }>" "$out/attrs.ir" &&
   grep -qE 'section "(__DATA,)?\.goc_data"' "$out/attrs.ir" &&
   grep -qE 'section "(__TEXT,)?\.goc_text"' "$out/attrs.ir"; then
  echo "goc attributes: ok"
else
  echo "goc attributes: FAILED"; head -10 "$out/attrs.err"; grep -E "packed|goc_data|goc_text" "$out/attrs.ir" | head; status=1
fi

# Every stack slot is in its function's entry block: LLVM takes one elsewhere
# for a dynamic alloca and no longer inlines the function.
if "$GOC" -emit-ir tests/goc/check_values >"$out/slots.ir" 2>"$out/slots.err" &&
   grep -q '%goc.checkv = alloca' "$out/slots.ir" &&
   awk '/^define /{entry=1; labels=0} /^[A-Za-z0-9_.$-]+:/{if (++labels > 1) entry=0} / = alloca /{if (!entry) {print; bad=1}} END{exit bad}' "$out/slots.ir" >"$out/slots.bad"; then
  echo "goc stack slots in the entry block: ok"
else
  echo "goc stack slots in the entry block: FAILED"; head -5 "$out/slots.err" "$out/slots.bad"; status=1
fi

# RocksDB and ONNX Runtime through their C++ APIs behind narrow C ABIs
# The shims are built by scripts/build_cabi.sh when the
# libraries are installed.
if pkg-config --exists rocksdb 2>/dev/null; then
  if "$GOC" build -O "$O" -o "$out/rocksdb" examples/17-rocksdb >"$out/rocksdb.build" 2>&1 &&
     guarded "$out/rocksdb" >"$out/rocksdb.out" 2>&1 &&
     diff -q "$out/rocksdb.out" examples/17-rocksdb/want.out >/dev/null; then
    echo "goc examples/17-rocksdb: ok"
  else
    echo "goc examples/17-rocksdb: FAILED"; grep -v warning "$out/rocksdb.build" | head -10
    diff "$out/rocksdb.out" examples/17-rocksdb/want.out 2>/dev/null | head -10; status=1
  fi
else
  echo "goc examples/17-rocksdb: skipped (RocksDB not installed)"
fi
if pkg-config --exists libonnxruntime 2>/dev/null; then
  if "$GOC" build -O "$O" -o "$out/onnx" examples/18-onnx >"$out/onnx.build" 2>&1 &&
     (cd examples/18-onnx && guarded "$out/onnx" mlp.onnx >"$out/onnx.out" 2>&1) &&
     diff -q "$out/onnx.out" examples/18-onnx/want.out >/dev/null; then
    echo "goc examples/18-onnx: ok"
  else
    echo "goc examples/18-onnx: FAILED"; grep -v warning "$out/onnx.build" | head -10
    diff "$out/onnx.out" examples/18-onnx/want.out 2>/dev/null | head -10; status=1
  fi
else
  echo "goc examples/18-onnx: skipped (ONNX Runtime not installed)"
fi

# Cortex-M bare-metal target: //goc:target, //goc:runner, the core runtime and
# the SysTick @interrupt.
if command -v qemu-system-arm >/dev/null 2>&1; then
  if guarded "$GOC" run -O "$O" examples/21-cortexm >"$out/cortexm.out" 2>&1 &&
     diff -q "$out/cortexm.out" examples/21-cortexm/want.out >/dev/null; then
    echo "goc examples/21-cortexm: ok"
  else
    echo "goc examples/21-cortexm: FAILED"; head -20 "$out/cortexm.out"
    diff "$out/cortexm.out" examples/21-cortexm/want.out 2>/dev/null | head -10; status=1
  fi
else
  echo "goc examples/21-cortexm: skipped (qemu-system-arm not installed)"
fi

# Assembly files in a package, chosen by file name (docs/spec 33 3.2).
if guarded "$GOC" run -O "$O" examples/20-asm >"$out/asm.out" 2>&1 &&
   diff -q "$out/asm.out" examples/20-asm/want.out >/dev/null; then
  echo "goc examples/20-asm: ok"
else
  echo "goc examples/20-asm: FAILED"; head -10 "$out/asm.out"; status=1
fi
# @asm (docs/spec 33 3.3): a package's tests use its @asm functions; the
# check before linking reports a missing definition and a goc_asm_ symbol
# no @asm declares, and a one-file package has no assembly files.
if guarded "$GOC" test examples/20-asm/vec >"$out/asmtest.out" 2>&1 &&
   ! "$GOC" build -o "$out/asmchk" tests/goc/asmcheck >"$out/asmchk.err" 2>&1 &&
   grep -q "main.goc:8:8: @asm func missing has no definition" "$out/asmchk.err" &&
   grep -q "a_.*\.S: defines goc_asm_main__typo, which is not" "$out/asmchk.err" &&
   ! "$GOC" build -o "$out/asmchk" tests/goc/asmcheck_nofile/one.goc >"$out/asmnf.err" 2>&1 &&
   grep -q "one.goc:4:8: @asm func f has no definition: no assembly file" "$out/asmnf.err"; then
  echo "goc @asm: ok"
else
  echo "goc @asm: FAILED"; cat "$out/asmtest.out" "$out/asmchk.err" "$out/asmnf.err" | head -10; status=1
fi
# -S: the target's assembly, not linked (docs/spec 33 3.1).
if guarded "$GOC" build -S -o "$out/ctl.s" tests/goc/control.goc >"$out/ctl.s.err" 2>&1 &&
   grep -q "goc_main__" "$out/ctl.s"; then
  echo "goc build -S: ok"
else
  echo "goc build -S: FAILED"; head -5 "$out/ctl.s.err"; status=1
fi
# Targets that are not supported, and -target against //goc:target, are
# errors with a reason (docs/spec 33 1.1, 1.2).
if ! "$GOC" build -target wasm64-unknown-unknown -o "$out/w64" tests/goc/control.goc >"$out/w64.err" 2>&1 &&
   grep -q "only wasm32" "$out/w64.err" &&
   ! "$GOC" build -target wasm32-wasip1 -o "$out/tmm" examples/19-webassembly/module >"$out/tmm.err" 2>&1 &&
   grep -q "differs from the package's //goc:target" "$out/tmm.err"; then
  echo "goc -target errors: ok"
else
  echo "goc -target errors: FAILED"; cat "$out/w64.err" "$out/tmm.err" | head -5; status=1
fi

}
side_wasm() {
# WebAssembly (docs/spec 33): a module without WASI, run by node through
# runtime/wasm/goc.mjs; WASI 0.1 and 0.2 programs, run by wasmtime; the
# assembly demo on wasm32; a WASI program through goc.mjs; and a few
# standard-library packages' tests on wasm32-wasip1.
if [ -f runtime/bare/libgoc_bare_wasm32.a ] && command -v node >/dev/null 2>&1; then
  if guarded "$GOC" run -O "$O" examples/19-webassembly/module >"$out/wasm.out" 2>&1 &&
     diff -q "$out/wasm.out" examples/19-webassembly/module/want.out >/dev/null; then
    echo "goc examples/19-webassembly/module: ok"
  else
    echo "goc examples/19-webassembly/module: FAILED"; head -10 "$out/wasm.out"; status=1
  fi
else
  echo "goc examples/19-webassembly/module: skipped (no node, or no wasm32 core runtime)"
fi
if [ -f runtime/cabi/libgoc_rt_wasip1.a ] && command -v wasmtime >/dev/null 2>&1; then
  for t in wasm32-wasip1 wasm32-wasip2; do
    if guarded "$GOC" run -O "$O" -target $t examples/19-webassembly/wasi examples/19-webassembly/wasi/sample.txt >"$out/wasi.out" 2>&1 &&
       diff -q "$out/wasi.out" examples/19-webassembly/wasi/want.out >/dev/null; then
      echo "goc examples/19-webassembly/wasi $t: ok"
    else
      echo "goc examples/19-webassembly/wasi $t: FAILED"; head -10 "$out/wasi.out"; status=1
    fi
  done
  if guarded "$GOC" run -O "$O" -target wasm32-wasip1 examples/20-asm >"$out/asmw.out" 2>&1 &&
     diff -q "$out/asmw.out" examples/20-asm/want.out >/dev/null; then
    echo "goc examples/20-asm wasm32-wasip1: ok"
  else
    echo "goc examples/20-asm wasm32-wasip1: FAILED"; head -10 "$out/asmw.out"; status=1
  fi
  if command -v node >/dev/null 2>&1 &&
     guarded "$GOC" build -O "$O" -target wasm32-wasip1 -o "$out/asm.wasm" examples/20-asm >"$out/asmj.err" 2>&1 &&
     guarded node runtime/wasm/goc.mjs "$out/asm.wasm" >"$out/asmj.out" 2>&1 &&
     diff -q "$out/asmj.out" examples/20-asm/want.out >/dev/null; then
    echo "goc goc.mjs WASI: ok"
  elif command -v node >/dev/null 2>&1; then
    echo "goc goc.mjs WASI: FAILED"; head -10 "$out/asmj.err" "$out/asmj.out"; status=1
  fi
  if GOC="$GOC" scripts/wasm_std_check.sh -short >"$out/wasmstd.out" 2>&1; then
    echo "goc std tests on wasm32-wasip1 (short): ok"
  else
    echo "goc std tests on wasm32-wasip1 (short): FAILED"; grep FAIL "$out/wasmstd.out" | head -10; status=1
  fi
else
  echo "goc WASI: skipped (no wasmtime, or no WASI runtime: scripts/build_cabi.sh with a WASI sysroot)"
fi

# C header imports through the Clang helper.
if [ -d tests/goc/cpp ]; then
  mkdir -p "$out/cpp"
  cp tests/goc/cpp/* "$out/cpp/"
  if "$GOC" build -O "$O" -o "$out/cpp.bin" "$out/cpp" >"$out/cpp.build" 2>&1 &&
     runs_ok "$out/cpp.bin" "$out/cpp.out" &&
     diff -q "$out/cpp.out" tests/goc/cpp/want.out >/dev/null; then
    echo "goc tests/goc/cpp: ok"
  else
    echo "goc tests/goc/cpp: FAILED"; grep -v warning "$out/cpp.build" | head -10
    diff "$out/cpp.out" tests/goc/cpp/want.out 2>/dev/null | head -10; status=1
  fi
fi

# C/C++ interop audit: every imported function is classified.
if "$GOC" audit "$out/cpp" >"$out/cpp.audit" 2>&1 &&
   diff -q "$out/cpp.audit" tests/goc/cpp/audit.out >/dev/null; then
  echo "goc audit tests/goc/cpp: ok"
else
  echo "goc audit tests/goc/cpp: FAILED"; diff "$out/cpp.audit" tests/goc/cpp/audit.out | head -10
  status=1
fi

}
core_runs() {
# tests/lang/x.goc prints x.out; tests/goc/x.goc prints x.out; so do the
# Regression cases in tests/goc/r3.
runs=""
for t in tests/lang/*.goc tests/goc/*.goc tests/goc/r3/*.goc tests/goc/spec/*.goc; do
  [ -e "$t" ] || continue
  case $(basename "$t") in fail_*) continue ;; esac
  uses_cpp "$t" && continue
  runs="$runs $t"
done
# shellcheck disable=SC2086
run_pool run $runs

}
side_cxx() {
# Directories with C and C++ imports run too: C++ classes,
# overloads, templates, and @implements in cpp_handles, implements and cxx.
for d in tests/lang/*/ tests/goc/cnames/ tests/goc/cxx/ tests/goc/cxx2/ tests/goc/cxx_ctor/ tests/goc/cxx_overload/; do
  [ -f "$d/main.goc" ] || continue
  name=$(basename "$d")
  mkdir -p "$out/d_$name"
  cp "$d"* "$out/d_$name/"
  # libstdc++'s std::string points into itself, so on Linux cxx2's
  # std::string-by-value uses are rejected (goc moves values with memcpy).
  if [ "$name" = cxx2 ] && [ "$(uname -s)" = Linux ]; then
    if ! "$GOC" build -O "$O" -o "$out/d_$name.bin" "$out/d_$name" >"$out/d_$name.build" 2>&1 &&
       grep -q "cannot be held by value: it contains std::string (libstdc++)" "$out/d_$name.build"; then
      echo "goc $d: ok (rejected: libstdc++ std::string by value)"
    else
      echo "goc $d: FAILED (want the libstdc++ std::string rejection)"; head -10 "$out/d_$name.build"; status=1
    fi
    continue
  fi
  if "$GOC" build -O "$O" -o "$out/d_$name.bin" "$out/d_$name" >"$out/d_$name.build" 2>&1 &&
     runs_ok "$out/d_$name.bin" "$out/d_$name.out" &&
     diff -q "$out/d_$name.out" "$d/want.out" >/dev/null; then
    echo "goc $d: ok"
  else
    echo "goc $d: FAILED"; head -10 "$out/d_$name.build"
    diff "$out/d_$name.out" "$d/want.out" 2>/dev/null | head -10; status=1
  fi
done

# goc-clang's cache under concurrent builds: several goc
# processes importing the same C++ header into one cold cache each get a
# complete manifest and archive (the cache directory is locked).
mkdir -p "$out/ccache"
pids=""
for i in 1 2 3 4 5 6; do
  mkdir -p "$out/cc_$i"
  cp tests/goc/cxx_ctor/* "$out/cc_$i/"
  (GOCCACHE="$out/ccache" "$GOC" build -O "$O" -o "$out/cc_$i.bin" "$out/cc_$i" >"$out/cc_$i.build" 2>&1 &&
    runs_ok "$out/cc_$i.bin" "$out/cc_$i.out" &&
    diff -q "$out/cc_$i.out" tests/goc/cxx_ctor/want.out >/dev/null) &
  pids="$pids $!"
done
ccfail=0
for p in $pids; do wait "$p" || ccfail=1; done
if [ "$ccfail" = 0 ]; then
  echo "goc-clang cache, 6 concurrent builds: ok"
else
  echo "goc-clang cache, 6 concurrent builds: FAILED"; head -5 "$out"/cc_*.build; status=1
fi

# The build cache (bridge/llvm/partition.cpp): with it, without it and after
# edits, the same binaries.
if GOC="$GOC" scripts/buildcache_check.sh >"$out/buildcache.txt" 2>&1; then
  echo "build cache: ok"
else
  echo "build cache: FAILED"; cat "$out/buildcache.txt"; status=1
fi

# The LLVM bridge's weak goc_str_from_bytes/goc_str_release fallbacks are for
# the stage-0 seed only: a self-hosted goc must link the runtime's strong
# definitions, or every bridge string leaks.
if command -v nm >/dev/null 2>&1; then
  if [ "$(uname -s)" = Darwin ]; then
    weak=$(nm -m "$GOC" 2>/dev/null | grep -E 'weak external _goc_str_(release|from_bytes)$')
  else
    weak=$(nm "$GOC" 2>/dev/null | grep -E ' [Ww] goc_str_(release|from_bytes)$')
  fi
  if [ -z "$weak" ]; then
    echo "goc links the runtime's string functions: ok"
  else
    echo "goc links the runtime's string functions: FAILED (weak bridge fallbacks)"; echo "$weak"; status=1
  fi
fi
}

core_goldens() {
# Borrow-checker golden: every line marked `// error` in
# examples/07-ownership/rejected/borrow_errors.goc is rejected.
guarded "$GOC" -check examples/07-ownership/rejected/borrow_errors.goc >"$out/borrow_errors.err" 2>&1
check_rc borrow_errors $? || status=1
want=$(grep -n "// error" examples/07-ownership/rejected/borrow_errors.goc | cut -d: -f1 | sort -n | tr '\n' ' ')
got=$(grep -oE "borrow_errors.goc:[0-9]+:" "$out/borrow_errors.err" | cut -d: -f2 | sort -n | uniq | tr '\n' ' ')
if [ "$got" = "$want" ]; then
  echo "goc borrow_errors: errors on lines $got"
else
  echo "goc borrow_errors: errors on lines [$got], want [$want]"; head -20 "$out/borrow_errors.err"; status=1
fi

# warn_*.goc: each line marked `// WARN` gets a warning from -check, and
# no other line does; the program is accepted.
for t in tests/goc/warn_*.goc; do
  "$GOC" -check "$t" >"$out/warn.err" 2>&1
  rc=$?
  want=$(grep -n "// WARN" "$t" | cut -d: -f1 | tr '\n' ' ')
  got=$(grep ": warning: " "$out/warn.err" | sed 's/.*\.goc:\([0-9]*\):.*/\1/' | sort -n | uniq | tr '\n' ' ')
  if [ $rc = 0 ] && [ "$got" = "$want" ]; then
    echo "goc $t: warnings on lines $got"
  else
    echo "goc $t: warnings on lines [$got], want [$want] (exit $rc)"; head -5 "$out/warn.err"; status=1
  fi
done

# MIR golden tests: the explicit CFG (basic blocks, terminators, scope
# exits) must stay stable for a few representative programs.
for t in tests/goc/control.goc tests/goc/defer_args.goc tests/lang/switch_break.goc; do
  name=$(basename "$t" .goc)
  if "$GOC" -emit-mir "$t" >"$out/mir_$name.mir" 2>"$out/mir_$name.err" &&
     diff -q "$out/mir_$name.mir" "tests/mir/$name.mir" >/dev/null; then
    echo "goc MIR $t: ok"
  else
    echo "goc MIR $t: FAILED"; head -10 "$out/mir_$name.err"; diff "$out/mir_$name.mir" "tests/mir/$name.mir" | head -20; status=1
  fi
done

GOCMODCACHE="$PWD/tests/modcache"
export GOCMODCACHE
unset GOCWORK
# Fetching modules (goc get, goc mod), beside the rest of this part.
GOC="$GOC" scripts/mod_get_check.sh >"$out/mod_get.out" 2>&1 &
mod_get_pid=$!
for d in tests/modules/*/; do
  name=$(basename "$d")
  if [ -f "$d/want.err" ]; then
    "$GOC" build -O "$O" -o "$out/m_$name" "$d" >"$out/m_$name.err" 2>&1 && ok=no || ok=yes
    while IFS= read -r line; do
      grep -qF -- "$line" "$out/m_$name.err" || ok=no
    done <"$d/want.err"
  elif "$GOC" build -O "$O" -o "$out/m_$name" "$d" >"$out/m_$name.build" 2>&1 &&
       runs_ok "$out/m_$name" "$out/m_$name.out" &&
       diff -q "$out/m_$name.out" "$d/want.out" >/dev/null; then
    ok=yes
  else
    ok=no
  fi
  if [ $ok = yes ]; then
    echo "goc $d: ok"
  else
    echo "goc $d: FAILED"; cat "$out/m_$name.build" "$out/m_$name.err" 2>/dev/null | head -10; status=1
  fi
done
# The workspace of tests/modules/workspace, as every command sees it.
work_ok=1
w="$PWD/tests/modules/workspace"
work_step() { # NAME, then the command: it must succeed
  work_name=$1; shift
  guarded "$@" >"$out/work.out" 2>&1 || { echo "goc.work: $work_name:"; head -5 "$out/work.out"; work_ok=0; }
}
work_fails() { # NAME, what it must say, then the command: it must fail
  work_name=$1; work_msg=$2; shift 2
  if guarded "$@" >"$out/work.out" 2>&1 || ! grep -qF -- "$work_msg" "$out/work.out"; then
    echo "goc.work: $work_name:"; head -5 "$out/work.out"; work_ok=0
  fi
}
work_step "test of a used module" "$GOC" test -O "$O" "$w/lib"
work_step "test of the package beside goc.work" "$GOC" test -O "$O" "$w"
work_step "vet" "$GOC" vet "$w" "$w/lib/..."
work_step "-check" "$GOC" -check "$w/lib/sub"
work_step "audit" "$GOC" audit "$w"
work_step "GOCWORK=file" env GOCWORK="$w/goc.work" "$GOC" -check "$w"
work_fails "a module not listed" "is contained in a module that is not one of the workspace modules" "$GOC" -check "$w/unlisted"
work_fails "vet of a module not listed" "or set GOCWORK=off" "$GOC" vet "$w/unlisted"
work_fails "test of a module not listed" "or set GOCWORK=off" "$GOC" test "$w/unlisted"
work_step "GOCWORK=off, a module not listed" env GOCWORK=off "$GOC" -check "$w/unlisted"
work_fails "GOCWORK=off" "example.com/lib: no goc.mod in" env GOCWORK=off "$GOC" -check "$w"
work_fails "GOCWORK, no such file" "no such file" env GOCWORK="$w/none.work" "$GOC" -check "$w"
work_fails "GOCWORK, a relative path" "must be \`off\` or the absolute path" env GOCWORK=goc.work "$GOC" -check "$w"
# Without GOCMODCACHE the module cache is `mod` in the directory of goc's caches.
mkdir -p "$out/modhome/.cache/goc" "$out/modgoc"
ln -s "$GOCMODCACHE" "$out/modhome/.cache/goc/mod"
ln -s "$GOCMODCACHE" "$out/modgoc/mod"
work_step "module cache under HOME" env -u GOCMODCACHE -u GOCCACHE HOME="$out/modhome" "$GOC" -check tests/modules/semver
work_step "module cache under GOCCACHE" env -u GOCMODCACHE GOCCACHE="$out/modgoc" "$GOC" -check tests/modules/semver
work_fails "no module cache" "there is no module cache" env -u GOCMODCACHE -u GOCCACHE -u HOME "$GOC" -check tests/modules/semver
if [ $work_ok = 1 ]; then
  echo "goc workspace and module cache: ok"
else
  echo "goc workspace and module cache: FAILED"; status=1
fi
wait $mod_get_pid || status=1
cat "$out/mod_get.out"
# An external test that reaches its package's C file through another
# package: the file is linked once.
if guarded "$GOC" test -O "$O" -v tests/modules/csources/lib >"$out/csources_test.out" 2>&1 &&
   grep -q "^--- PASS: TestThroughQ" "$out/csources_test.out"; then
  echo "goc test tests/modules/csources/lib (C source, external test): ok"
else
  echo "goc test tests/modules/csources/lib (C source, external test): FAILED"; grep -v warning "$out/csources_test.out" | head -10; status=1
fi
# A C file and a .S file without code: panics are still caught, and on macOS no
# two unwind entries have the same address (which one is found is chance, so the
# test alone may pass). See runtime/asm/goc_macho_text.h, TODO(lld-empty-text).
et_ok=1
guarded "$GOC" test -O "$O" tests/modules/emptytext >"$out/emptytext.out" 2>&1 || et_ok=0
if [ $et_ok = 1 ] && [ "$(uname -s)" = Darwin ]; then
  guarded "$GOC" test -O "$O" -run '^$' -o "$out/emptytext.test" tests/modules/emptytext >>"$out/emptytext.out" 2>&1 &&
    xcrun llvm-objdump --unwind-info "$out/emptytext.test" >"$out/emptytext.unwind" 2>>"$out/emptytext.out" || et_ok=0
  grep -q "function offset=.*encoding" "$out/emptytext.unwind" || et_ok=0
  sed -n 's/.*\]: function offset=\(0x[0-9a-f]*\), encoding.*/two unwind entries at \1/p' "$out/emptytext.unwind" | uniq -d >>"$out/emptytext.out"
  ! grep -q "^two unwind entries" "$out/emptytext.out" || et_ok=0
fi
if [ $et_ok = 1 ]; then
  echo "goc test tests/modules/emptytext (C and .S files without code): ok"
else
  echo "goc test tests/modules/emptytext (C and .S files without code): FAILED"; grep -v warning "$out/emptytext.out" | head -10; status=1
fi
# goc test of a package with //go:embed: the test copy sits in a
# .goc-test-* directory inside the package, patterns still name its files.
if guarded "$GOC" test -O "$O" tests/modules/goembed >"$out/goembed_test.out" 2>&1 &&
   grep -q "^ok" "$out/goembed_test.out"; then
  echo "goc test tests/modules/goembed: ok"
else
  echo "goc test tests/modules/goembed: FAILED"; grep -v warning "$out/goembed_test.out" | head -10; status=1
fi

# B.Skip ends the benchmark (the runner runs it on a thread of its own);
# the benchmarks after it still run.
if guarded "$GOC" bench -v -benchtime 10x tests/benchskip >"$out/benchskip.out" 2>&1 &&
   grep -q -- "--- SKIP: BenchmarkSkipped" "$out/benchskip.out" &&
   grep -q "^BenchmarkRuns" "$out/benchskip.out" &&
   ! grep -q "still running" "$out/benchskip.out"; then
  echo "goc bench tests/benchskip: ok"
else
  echo "goc bench tests/benchskip: FAILED"; head -10 "$out/benchskip.out"; status=1
fi

# fail_*.goc: each line marked ERROR or GOC-ERROR is reported (on that line).
# A fail_x.goc that imports a C header finds it in tests/lang/x/.
fails=""
for t in tests/lang/fail_*.goc tests/goc/fail_*.goc tests/goc/r3/fail_*.goc tests/goc/spec/fail_*.goc; do
  [ -e "$t" ] && fails="$fails $t"
done
# shellcheck disable=SC2086
run_pool fail $fails

# tests/goc/open/x.goc: a correct program (it should print x.out) that the
# compiler does not take yet, one bug each, described at its top. When one
# works it moves to tests/goc.
for t in tests/goc/open/*.goc; do
  [ -e "$t" ] || continue
  if "$GOC" build -o "$out/open.bin" "$t" >"$out/open.build" 2>&1 &&
     guarded "$out/open.bin" >"$out/open.out" 2>&1 && diff -q "$out/open.out" "${t%.goc}.out" >/dev/null; then
    echo "goc $t: FAILED (it works now: move it and its .out to tests/goc)"; status=1
  else
    echo "goc $t: ok (still open)"
  fi
done

}
side_debug() {
# tests/debug: what lldb shows of a goc -debug build (macOS, lldb).
if [ "$(uname -s)" = Darwin ] && command -v lldb >/dev/null 2>&1; then
  # lldb's status is checked, not lost in a pipe into sed.
  if "$GOC" build -debug -o "$out/debug" tests/debug >"$out/debug.build" 2>&1 &&
     (cd tests/debug && guarded lldb --batch -o "command script import ../../runtime/goc_lldb.py" \
        -s show.lldb "$out/debug") >"$out/debug.raw" 2>&1 &&
     sed -n '/^(lldb) frame variable/,/^(lldb) quit/p' "$out/debug.raw" >"$out/debug.out" &&
     diff -q "$out/debug.out" tests/debug/want.out >/dev/null; then
    echo "goc tests/debug: ok"
  else
    echo "goc tests/debug: FAILED"; diff "$out/debug.out" tests/debug/want.out | head -10; status=1
  fi
fi

# `goc debug` (the same golden through the command) and `goc lsp` hovers
# (tests/lsp). The Stage-0 seed has no
# stdin to serve LSP on; the self-hosted stages (scripts/selfhost.sh) do.
if [ "$(uname -s)" = Darwin ] && command -v lldb >/dev/null 2>&1; then
  if (cd tests/debug && guarded "$GOC" debug -script show.lldb .) >"$out/gdebug.raw" 2>&1 &&
     sed -n '/^(lldb) frame variable/,/^(lldb) quit/p' "$out/gdebug.raw" >"$out/gdebug.out" &&
     diff -q "$out/gdebug.out" tests/debug/want.out >/dev/null; then
    echo "goc debug: ok"
  else
    echo "goc debug: FAILED"; diff "$out/gdebug.out" tests/debug/want.out | head -10; status=1
  fi
fi
# `goc debug` refuses a formatter path that would end lldb's quoted -o
# argument (and run the rest as lldb commands), and unknown flags.
if ! GOC_ROOT="$out/x\"; platform shell touch $out/pwned; \"" "$GOC" debug tests/debug >"$out/gdebug_q.out" 2>&1 &&
   grep -q "cannot take in a quoted argument" "$out/gdebug_q.out" && [ ! -e "$out/pwned" ] &&
   ! "$GOC" debug -bogus tests/debug >"$out/gdebug_f.out" 2>&1 &&
   grep -q "unknown flag -bogus" "$out/gdebug_f.out"; then
  echo "goc debug argument checks: ok"
else
  echo "goc debug argument checks: FAILED"; head -3 "$out/gdebug_q.out" "$out/gdebug_f.out"; status=1
fi
# A Stage-0 seed has no stdin to serve LSP on: the check then builds the
# self-hosted stage 1 from compiler/ and asks that one, so it always runs.
LSP_GOC="$GOC"
if "$GOC" lsp </dev/null 2>&1 | grep -q "needs the self-hosted"; then
  LSP_GOC="$out/goc-stage1"
  if ! "$GOC" build -o "$LSP_GOC" compiler >"$out/stage1.build" 2>&1; then
    echo "goc lsp: FAILED (building the self-hosted stage 1)"; grep -v warning "$out/stage1.build" | head -10; status=1
  fi
fi
if guarded python3 -I tests/lsp/probe.py "$LSP_GOC" tests/lsp/main.goc \
       10:6 14:6 19:2 20:2 21:2 22:2 23:15 26:17 30:16 34:6 >"$out/lsp.out" 2>&1 &&
     diff -q "$out/lsp.out" tests/lsp/want.out >/dev/null; then
  echo "goc lsp: ok"
else
  echo "goc lsp: FAILED"; diff "$out/lsp.out" tests/lsp/want.out | head -10; status=1
fi
# An editor-style session over pipes (replies awaited with stdin open),
# hovers on `true`, a local const and an @extern func, an unsaved buffer,
# string ids, percent-encoded URIs and the Content-Length limit.
if guarded python3 -I tests/lsp/session.py "$LSP_GOC" tests/lsp/session >"$out/lsp_session.out" 2>&1 &&
   diff -q "$out/lsp_session.out" tests/lsp/session.want >/dev/null; then
  echo "goc lsp session: ok"
else
  echo "goc lsp session: FAILED"; diff "$out/lsp_session.out" tests/lsp/session.want | head -10; status=1
fi
# Every feature over a two-file package with Chinese text (UTF-16
# columns), edits that break and restore it, completion in context, code
# actions and refactorings, selection ranges, formatting, call and type
# hierarchy.
if guarded python3 -I tests/lsp/features.py "$LSP_GOC" tests/lsp/features >"$out/lsp_features.out" 2>&1 &&
   diff -q "$out/lsp_features.out" tests/lsp/features.want >/dev/null; then
  echo "goc lsp features: ok"
else
  echo "goc lsp features: FAILED"; diff "$out/lsp_features.out" tests/lsp/features.want | head -10; status=1
fi
# A directory with a package, its own tests and its external tests
# (`package x_test`): three packages to the server, as to `goc test`.
if guarded python3 -I tests/lsp/mixed.py "$LSP_GOC" >"$out/lsp_mixed.out" 2>&1 &&
   diff -q "$out/lsp_mixed.out" tests/lsp/mixed.want >/dev/null; then
  echo "goc lsp mixed: ok"
else
  echo "goc lsp mixed: FAILED"; diff "$out/lsp_mixed.out" tests/lsp/mixed.want | head -10; status=1
fi
# goc vet's findings on an open file, token and typed ones.
if guarded python3 -I tests/lsp/vet.py "$LSP_GOC" >"$out/lsp_vet.out" 2>&1 &&
   diff -q "$out/lsp_vet.out" tests/lsp/vet.want >/dev/null; then
  echo "goc lsp vet: ok"
else
  echo "goc lsp vet: FAILED"; diff "$out/lsp_vet.out" tests/lsp/vet.want | head -10; status=1
fi
# Answers while packages are being checked: definitions from the last index
# after an edit, unsaved edits reaching importers, unreported disk changes,
# cancelled requests, the order at shutdown; references and rename through
# importers and test files, stale importers after an edit, answers from the
# last index while a long check runs, progress, diagnostics sent.
if guarded python3 -I tests/lsp/sched.py "$LSP_GOC" >"$out/lsp_sched.out" 2>&1 &&
   diff -q "$out/lsp_sched.out" tests/lsp/sched.want >/dev/null; then
  echo "goc lsp sched: ok"
else
  echo "goc lsp sched: FAILED"; diff "$out/lsp_sched.out" tests/lsp/sched.want | head -10; status=1
fi

# The async database packages (Spec27): database/sql and its driver
# contract against fake drivers, database/redis against a fake server in
# the test, database/mysql's DSN parsing (the driver itself runs against a
# real server in examples/22-shop/run.sh).
for p in std/database/sql std/database/sql/driver std/database/redis std/database/mysql; do
  key=$(echo "$p" | tr / _)
  if guarded "$GOC" test -O "$O" "$p" >"$out/$key.out" 2>&1 && grep -q "^ok" "$out/$key.out"; then
    echo "goc test $p: ok"
  else
    echo "goc test $p: FAILED"; grep -v warning "$out/$key.out" | head -10; status=1
  fi
done

}
core_testmode() {
# tests/goc/testmode: `goc test` and `goc bench`. A passing
# test, a failing test (non-zero status), and a benchmark through testing.M.
if guarded "$GOC" test -O "$O" -v tests/goc/testmode >"$out/testmode.out" 2>&1 &&
   grep -q "^--- PASS: TestAdd" "$out/testmode.out" &&
   grep -q "^PASS$" "$out/testmode.out" &&
   grep -q "^ok" "$out/testmode.out"; then
  echo "goc test: ok"
else
  echo "goc test: FAILED"; head -10 "$out/testmode.out"; status=1
fi
if guarded "$GOC" test -O "$O" tests/goc/testfail >"$out/testfail.out" 2>&1; then
  echo "goc test failure status: FAILED (exit 0)"; status=1
elif grep -q "^--- FAIL: TestAnswer" "$out/testfail.out" &&
     grep -q "^FAIL$" "$out/testfail.out"; then
  echo "goc test failure: ok"
else
  echo "goc test failure: FAILED"; head -10 "$out/testfail.out"; status=1
fi
# A package one of whose two test binaries does not compile: the error names
# the source file, the last line says what failed, and nothing says PASS.
if guarded "$GOC" test -O "$O" tests/goc/testnobuild >"$out/testnobuild.out" 2>"$out/testnobuild.err"; then
  echo "goc test build failure: FAILED (exit 0)"; status=1
elif [ "$(cat "$out/testnobuild.out")" = "$(printf 'FAIL\ttests/goc/testnobuild [build failed]')" ] &&
     grep -q "^tests/goc/testnobuild/in_test.goc:6:18: " "$out/testnobuild.err"; then
  echo "goc test build failure: ok"
else
  echo "goc test build failure: FAILED"; cat "$out/testnobuild.out" "$out/testnobuild.err" | head -10; status=1
fi
# goc test builds inside the package's directory: a signal that ends goc
# there (a timeout), or a reader that goes away (| head -1), leaves nothing
# behind, and a stage whose goc was killed outright goes with the next test.
stg="$out/teststage"
mkdir -p "$stg"
{ printf 'package p\n'; awk 'BEGIN { for (i = 0; i < 3000; i++) printf "\nfunc F%d(a int) int { return a*%d + 1 }\n", i, i }'; } >"$stg/p.goc"
printf 'package p\n\nimport "testing"\n\nfunc TestF(t *testing.T) {\n\tif F1(1) != 2 {\n\t\tt.Fatal("F1")\n\t}\n}\n' >"$stg/p_test.goc"
stages() { find "$stg" -name '.goc-test-*' | wc -l | tr -d ' '; }
"$GOC" test -O "$O" "$stg" >"$out/teststage.out" 2>&1 &
spid=$!
n=0
while [ "$(stages)" = 0 ] && kill -0 $spid 2>/dev/null && [ $n -lt 1000 ]; do n=$((n + 1)); sleep 0.01; done
kill -TERM $spid 2>/dev/null
wait $spid 2>/dev/null
src=$?
term=$(stages)
mkdir -p "$stg/.goc-test-99999999-1"
touch -t 202001010000 "$stg/.goc-test-99999999-1"
guarded "$GOC" test -O "$O" "$stg" >"$out/teststage.out" 2>&1
okrc=$?
stale=$(stages)
awk 'BEGIN { for (i = 0; i < 3000; i++) printf "\nfunc B%d() int { return \"x\" }\n", i }' >>"$stg/p.goc"
"$GOC" test -O "$O" "$stg" 2>&1 | head -1 >"$out/teststage.head"
if [ $src = 143 ] && [ "$term" = 0 ] && [ $okrc = 0 ] && [ "$stale" = 0 ] &&
   [ -s "$out/teststage.head" ] && [ "$(stages)" = 0 ]; then
  echo "goc test leaves no .goc-test-*: ok"
else
  echo "goc test leaves no .goc-test-*: FAILED (SIGTERM: exit $src, $term left; next test: exit $okrc, $stale left; head: $(stages) left)"; status=1
fi
# `goc run -o name` runs./name, not a `name` found on $PATH.
mkdir -p "$out/fakebin" "$out/runo"
printf '#!/bin/sh\necho HIJACKED\n' >"$out/fakebin/gocrun_o"
chmod +x "$out/fakebin/gocrun_o"
ctl="$PWD/tests/goc/control.goc"
if (cd "$out/runo" && PATH="$out/fakebin:$PATH" guarded "$GOC" run -O "$O" -o gocrun_o "$ctl") >"$out/runo.out" 2>&1 &&
   diff -q "$out/runo.out" tests/goc/control.out >/dev/null; then
  echo "goc run -o name: ok"
else
  echo "goc run -o name: FAILED"; head -5 "$out/runo.out"; status=1
fi
# Test functions found by the parser, not by lines (raw strings, block
# comments, a CRLF example with a blank line before its brace), and
# -count.
if guarded "$GOC" test -O "$O" -v -count 2 tests/goc/testmode2 >"$out/testmode2.out" 2>&1 &&
   [ "$(grep -c '^--- PASS: TestReal' "$out/testmode2.out")" = 2 ] &&
   [ "$(grep -c '^--- PASS: ExampleAdd ' "$out/testmode2.out")" = 2 ] &&
   [ "$(grep -c '^--- PASS: ExampleAdd_second' "$out/testmode2.out")" = 2 ] &&
   ! grep -q "InString\|InComment\|ExampleBad\|Example (" "$out/testmode2.out"; then
  echo "goc test (parsed test functions, -count): ok"
else
  echo "goc test (parsed test functions, -count): FAILED"; head -20 "$out/testmode2.out"; status=1
fi
# -run and -bench split their pattern at `/` for subtests (HC8), and a
# pattern that names no test says so.
if guarded "$GOC" test -O "$O" -v -run 'TestA/one/x|TestB/one' tests/goc/testsub >"$out/testsub.out" 2>&1 &&
   [ "$(sed -n 's/^=== RUN *//p' "$out/testsub.out" | tr '\n' ' ')" = "TestA TestA/one TestA/one/x TestB TestB/one " ] &&
   guarded "$GOC" test -O "$O" -isolate -run '/one' tests/goc/testsub >"$out/testsub2.out" 2>&1 &&
   guarded "$GOC" test -O "$O" -run 'TestA/none' tests/goc/testsub >"$out/testsub3.out" 2>&1 &&
   grep -q "no tests to run" "$out/testsub3.out" &&
   guarded "$GOC" bench -O "$O" -benchtime=5x -bench 'S/q' tests/goc/testsub >"$out/testsub4.out" 2>&1 &&
   [ "$(grep -c '^BenchmarkS/' "$out/testsub4.out")" = 1 ]; then
  echo "goc test (-run and -bench with subtests): ok"
else
  echo "goc test (-run and -bench with subtests): FAILED"; head -20 "$out"/testsub*.out; status=1
fi
if guarded "$GOC" test -O "$O" -v tests/goc/testmixed >"$out/testmixed.out" 2>&1 &&
   grep -q '^--- PASS: TestTwo' "$out/testmixed.out" &&
   grep -q '^--- PASS: TestOutside' "$out/testmixed.out"; then
  echo "goc test (mixed internal/external tests, two binaries): ok"
else
  echo "goc test (mixed internal/external tests, two binaries): FAILED"; head -5 "$out/testmixed.out"; status=1
fi
}
side_sanitize() {
# -sanitize reaches the test build: a deliberate heap use-after-free that
# passes without ASan is reported with it.
if [ -f runtime/cabi/libgoc_rt_asan.a ]; then
  if guarded "$GOC" test -O "$O" tests/goc/sanitize_uaf >"$out/uaf_plain.out" 2>&1 &&
     ! guarded "$GOC" test -O "$O" -sanitize=address tests/goc/sanitize_uaf >"$out/uaf_asan.out" 2>&1 &&
     grep -q "AddressSanitizer: heap-use-after-free" "$out/uaf_asan.out"; then
    echo "goc test -sanitize=address: ok"
  else
    echo "goc test -sanitize=address: FAILED"; cat "$out/uaf_plain.out" "$out/uaf_asan.out" | tail -10; status=1
  fi
else
  echo "goc test -sanitize=address: skipped (no runtime/cabi/libgoc_rt_asan.a)"
fi
if ! "$GOC" test -O "$O" -sanitize=memory tests/goc/testmode >"$out/san_missing.out" 2>&1 &&
   grep -q "no runtime build" "$out/san_missing.out"; then
  echo "goc -sanitize without its runtime: ok (an error)"
else
  echo "goc -sanitize without its runtime: FAILED (silent fallback?)"; head -5 "$out/san_missing.out"; status=1
fi
}
core_cmds() {
if guarded "$GOC" bench -O "$O" -benchtime=10x tests/goc/testmode >"$out/bench.out" 2>&1 &&
   grep -q "^BenchmarkTiny" "$out/bench.out" &&
   grep -q "ns/op" "$out/bench.out"; then
  echo "goc bench: ok"
else
  echo "goc bench: FAILED"; head -10 "$out/bench.out"; status=1
fi

# The compiler's own fmt and vet subcommands (one binary for every
# subcommand): the same goldens.
mkdir -p "$out/gfmt" "$out/gvet"
cp tests/fmt/goc.in "$out/gfmt/x.goc"
if guarded "$GOC" fmt "$out/gfmt/x.goc" >/dev/null 2>&1 &&
   diff -q "$out/gfmt/x.goc" tests/fmt/goc.golden >/dev/null; then
  echo "goc fmt: ok"
else
  echo "goc fmt: FAILED"; status=1
fi
# A CRLF file with blank lines; the file keeps
# its mode (0600) when rewritten.
cp tests/fmt/crlf.in "$out/gfmt/crlf.goc"
chmod 600 "$out/gfmt/crlf.goc"
if guarded "$GOC" fmt "$out/gfmt/crlf.goc" >/dev/null 2>"$out/gfmt/crlf.err" &&
   diff -q "$out/gfmt/crlf.goc" tests/fmt/crlf.golden >/dev/null &&
   [ "$(ls -l "$out/gfmt/crlf.goc" | cut -c1-10)" = "-rw-------" ]; then
  echo "goc fmt CRLF: ok"
else
  echo "goc fmt CRLF: FAILED"; head -5 "$out/gfmt/crlf.err"; ls -l "$out/gfmt/crlf.goc"; status=1
fi
cp tests/vet/bad.in "$out/gvet/bad.goc"
(cd "$out/gvet" && guarded "$GOC" vet bad.goc && echo "exit 0" || echo "exit $?") >"$out/gvet/bad.out" 2>&1
if diff -q "$out/gvet/bad.out" tests/vet/bad.golden >/dev/null; then
  echo "goc vet: ok"
else
  echo "goc vet: FAILED"; diff "$out/gvet/bad.out" tests/vet/bad.golden | head -10; status=1
fi
# The typed checks and //goc:nolint, on a directory (a package): the text,
# the same findings as JSON, and one check alone.
mkdir -p "$out/gvet/typed" "$out/gvet/props" "$out/gvet/tests"
cp tests/vet/typed.in "$out/gvet/typed/typed.goc"
cp tests/vet/props.in "$out/gvet/props/props.goc"
cp tests/vet/tests_a.in "$out/gvet/tests/a.goc"
cp tests/vet/tests_in.in "$out/gvet/tests/a_test.goc"
cp tests/vet/tests_ext.in "$out/gvet/tests/x_test.goc"
printf 'module example.com/tests\n' >"$out/gvet/tests/goc.mod"
(cd "$out/gvet"
 vet() { echo "\$ goc vet $*"; guarded "$GOC" vet "$@" 2>&1; echo "exit $?"; }
 vet typed
 vet -checks=nosuch typed
 vet -json -checks=doubleoptional typed
 vet -checks=redundantmove -disable=redundantmove typed
 vet props
 vet -checks=unassertedprops props
 cd tests; vet .) >"$out/gvet/typed.out"
if diff -q "$out/gvet/typed.out" tests/vet/typed.golden >/dev/null; then
  echo "goc vet typed: ok"
else
  echo "goc vet typed: FAILED"; diff "$out/gvet/typed.out" tests/vet/typed.golden | head -10; status=1
fi
# goc vet on a package type- and borrow-checks it; goc build on a library
# package only checks it (and -S gives its assembly); goc test runs every
# path given and dir/..., failing if any package fails.
mkdir -p "$out/gtool/m/lib" "$out/gtool/m/a" "$out/gtool/m/b"
printf 'module example.com/m\n' > "$out/gtool/m/goc.mod"
printf 'package lib\n\nfunc F() int {\n\tvar x string = 3\n\treturn x\n}\n' > "$out/gtool/m/lib/l.goc"
printf 'package a\n\nimport "testing"\n\nfunc TestA(t *testing.T) {}\n' > "$out/gtool/m/a/a_test.goc"
printf 'package b\n\nimport "testing"\n\nfunc TestB(t *testing.T) { t.Fatal("b ran") }\n' > "$out/gtool/m/b/b_test.goc"
tool_ok=1
(cd "$out/gtool/m" && guarded "$GOC" vet ./lib >/dev/null 2>&1) && tool_ok=0
printf 'package lib\n\nfunc F() int { return 1 }\n' > "$out/gtool/m/lib/l.goc"
(cd "$out/gtool/m" && guarded "$GOC" vet ./... && guarded "$GOC" build ./lib && guarded "$GOC" build -S -o "$out/gtool/lib.s" ./lib) >/dev/null 2>&1 || tool_ok=0
grep -q '__F:' "$out/gtool/lib.s" 2>/dev/null || tool_ok=0
(cd "$out/gtool/m" && guarded "$GOC" build -o x ./lib) >/dev/null 2>&1 && tool_ok=0
(cd "$out/gtool/m" && guarded "$GOC" test ./a ./b) >"$out/gtool/multi.out" 2>&1 && tool_ok=0
grep -q 'b ran' "$out/gtool/multi.out" || tool_ok=0
(cd "$out/gtool/m" && guarded "$GOC" test ./...) >"$out/gtool/dots.out" 2>&1 && tool_ok=0
grep -q 'ok.*\./a' "$out/gtool/dots.out" && grep -q 'FAIL.*\./b' "$out/gtool/dots.out" || tool_ok=0
# goc build dir/...: every package but tests, testdata and other modules; what
# one reports makes it fail. Several paths; no output file.
mkdir -p "$out/gtool/m/testdata" "$out/gtool/m/other" "$out/gtool/m/lib/deep"
printf 'package bad\n\nvar X string = 1\n' | tee "$out/gtool/m/testdata/x.goc" > "$out/gtool/m/other/x.goc"
printf 'module example.com/other\n' > "$out/gtool/m/other/goc.mod"
printf 'package deep\n\nfunc G() int { return 2 }\n' > "$out/gtool/m/lib/deep/d.goc"
(cd "$out/gtool/m" && guarded "$GOC" build ./... && guarded "$GOC" build -check ./... && guarded "$GOC" build ./lib ./lib/deep) >"$out/gtool/build.out" 2>&1 || tool_ok=0
grep -q 'checked ok: 2 packages' "$out/gtool/build.out" || tool_ok=0
(cd "$out/gtool/m" && guarded "$GOC" build -o x ./...) >/dev/null 2>&1 && tool_ok=0
printf 'package deep\n\nfunc G() int { return "" }\n' > "$out/gtool/m/lib/deep/d.goc"
(cd "$out/gtool/m" && guarded "$GOC" build ./lib ./lib/deep) >/dev/null 2>&1 && tool_ok=0
(cd "$out/gtool/m" && guarded "$GOC" build -check ./...) >"$out/gtool/build.out" 2>&1 && tool_ok=0
grep -q 'd.goc:3:' "$out/gtool/build.out" || tool_ok=0
if [ $tool_ok = 1 ]; then
  echo "goc vet/build/test on packages: ok"
else
  echo "goc vet/build/test on packages: FAILED"; head -5 "$out/gtool/multi.out" "$out/gtool/dots.out"; status=1
fi

}
side_scripts() {
# The scripts' own regression tests: guard.sh kills the
# whole process group, example_output.py keeps `Unordered output`.
if sh tests/scripts/guard_test.sh >"$out/guard_test.out" 2>&1; then
  echo "scripts guard.sh: ok"
else
  echo "scripts guard.sh: FAILED"; tail -5 "$out/guard_test.out"; status=1
fi
# ASan is live: the use-after-free canary is reported with the real goc,
# and sanitize.sh goes red with a goc that drops -sanitize.
if GOC="$GOC" scripts/sanitize_selftest.sh >"$out/san_selftest.out" 2>&1; then
  echo "scripts sanitize canary: ok"
else
  echo "scripts sanitize canary: FAILED"; tail -10 "$out/san_selftest.out"; status=1
fi
# The runtime's C++ stress tests (runtime/cabi/tests) under ASan.
if scripts/rt_stress.sh >"$out/rt_stress.out" 2>&1; then
  sed 's/^/goc /' "$out/rt_stress.out"
else
  echo "goc rt_stress: FAILED"; grep -v "^    #" "$out/rt_stress.out" | tail -40; status=1
fi
# tools/stdcov's counting rules.
if command -v go >/dev/null 2>&1; then
  if (cd tools/stdcov && go test ./... >"$out/stdcov_test.out" 2>&1); then
    echo "scripts tools/stdcov: ok"
  else
    echo "scripts tools/stdcov: FAILED"; tail -10 "$out/stdcov_test.out"; status=1
  fi
fi
for t in tests/scripts/test_*.py; do
  if python3 -I "$t" >"$out/pytest.out" 2>&1; then
    echo "scripts $t: ok"
  else
    echo "scripts $t: FAILED"; tail -10 "$out/pytest.out"; status=1
  fi
done
}


# GOC_CHECK_PART chooses what runs (default `all`): `core` is what
# every change has to pass before anything else, and fast: tests/lang,
# tests/goc, r3 and spec run and fail cases, the borrow and MIR goldens,
# tests/modules, `goc test`/`bench`, fmt, vet and the package commands.
# `side` is the rest: the examples (against Go, C and C++ libraries,
# audits, benchmarks), reports and tracebacks, profiling, native and
# wasm targets, C/C++ directories, lldb/`goc debug`/LSP, the database
# packages, -sanitize, and the scripts' own tests. scripts/check.sh runs
# the core and leaves the side to the background. `all` runs both; a
# comma-separated list of the names below runs those parts.
CORE_PARTS="runs goldens testmode cmds"
SIDE_PARTS="examples cexamples reports profiling native wasm cxx debug sanitize scripts"
core_sel=""
side_sel=""
for w in $(echo "${GOC_CHECK_PART:-all}" | tr ',' ' '); do
  case " $w " in
    " all ") core_sel="$CORE_PARTS"; side_sel="$SIDE_PARTS" ;;
    " core ") core_sel="$CORE_PARTS" ;;
    " side ") side_sel="$SIDE_PARTS" ;;
    *)
      if echo " $CORE_PARTS " | grep -q " $w "; then core_sel="$core_sel $w"
      elif echo " $SIDE_PARTS " | grep -q " $w "; then side_sel="$side_sel $w"
      else echo "goc_check: unknown part $w (core, side, all, or one of: $CORE_PARTS $SIDE_PARTS)" >&2; exit 2
      fi ;;
  esac
done

for g in $core_sel; do
  t0=$(date +%s)
  "core_$g"
  echo "goc_check part $g ($(($(date +%s) - t0))s): done"
done

# The side parts depend neither on each other nor on the core: they run at
# the same time, each in a subshell with its output in a file, and are
# reported in the order above with the time each took.
for g in $side_sel; do
  (
    status=0
    t0=$(date +%s)
    "side_$g"
    if [ $status = 0 ]; then r=ok; else r=FAILED; fi
    echo "goc_check part $g ($(($(date +%s) - t0))s): $r"
    exit $status
  ) >"$out/part_$g.log" 2>&1 &
  eval "pid_$g=$!"
done
for g in $side_sel; do
  eval "wait \$pid_$g" || status=1
  cat "$out/part_$g.log"
done

exit $status
