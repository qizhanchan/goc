# Verification

A compiler that builds itself can hide its own bugs: a miscompiled compiler
can miscompile its successor in a way that still looks fine. goc's checks are
built so that each layer is compared with something independent of it: the
previous stage of the compiler, Go, C/C++, or a sanitizer.

## 1. The layers

| Check | Compared against | Script |
|---|---|---|
| Self-host fixed point | The compiler's own previous stage, built from different paths | `scripts/selfhost.sh` |
| Examples and language tests | Expected output, and the Go version of the same program | `scripts/goc_check.sh` |
| Spec conformance | Accepted and rejected programs per spec rule | `scripts/spec_check.sh` |
| Standard library | Go's own standard library, example by example | `scripts/stdlib_check.sh` |
| Memory safety of the implementation | AddressSanitizer, UBSan, ThreadSanitizer | `scripts/sanitize.sh`, `scripts/rt_stress.sh` |
| The checks themselves | A build that must fail | `scripts/sanitize_selftest.sh` |
| `fmt` and `vet` | `gofmt` and `go vet` on Go's source tree | `scripts/fmt_check.sh`, `scripts/vet_check.sh` |
| Other targets | wasmtime; Linux (arm64, x86-64) in a container | `scripts/wasm_std_check.sh`, `scripts/linux/test.sh` |
| Performance | Go and C/C++ versions of the same benchmarks | `scripts/bench_compare.py`, `bench/`, `scripts/quantify.sh` |

## 2. Self-host

`scripts/selfhost.sh` ([02](02-from-llvm-to-self-hosting.md), section 5.4)
builds stage 1 from the current `bin/goc`, stage 2 from stage 1, and stage 3
from stage 2 in another directory, under another name, from a copy of the
source at another absolute path. It requires:

- stage 2 and stage 3 binaries byte-identical;
- their `-emit-ir` output for the compiler byte-identical;
- a `-debug` build of `tests/debug` byte-identical from both.

Stage 3 then runs `goc_check.sh`, the sanitizer runs and `stdlib_check.sh`.
After a compiler change, `bin/goc` is rebuilt until it reaches this fixed
point. Only then is the seed updated, and only if needed.

## 3. Regression suites

- **`tests/lang/`**: `x.goc` must print `x.out`. Every line marked
  `// ERROR` in a `fail_x.goc` must produce an error, and no other line may.
- **`tests/goc/`**: compiler-specific cases. Its `spec/` subdirectory names
  each test after the spec rule it covers (`AC_c_callbacks.goc`,
  `fail_AC_c_callbacks.goc`). Every safety rule needs at least one program
  that must be rejected (`Spec0.3.3`).
- **`tests/goc/open/`**: compiler bugs that are known and not fixed. Each file
  is a correct program with what it should print, and says at its top what
  happens today. The check fails when one starts to work, so that it moves to
  `tests/goc/`.
- **`tests/mir/`, `tests/fmt/`, `tests/vet/`, `tests/lsp/`, `tests/debug/`**:
  golden files for MIR dumps, formatting, vet findings, language-server
  sessions and lldb output.
- **`tests/diag/`**: the diagnostics evaluation set (`Spec34`). It has seven
  small programs, each with one bug: a bad index, a division by zero, an error
  chain, a stack overflow, a thread, a `Var` conflict, a CPU hot spot.
  `tests/diag/run.sh` builds each at `-O2`, runs it and collects what a
  maintainer would see: the panic report, the traceback, the profile. Those
  are judged on whether they lead to the bug.
- **`scripts/mod_get_check.sh`**: `goc get`, `goc mod`, `goc clean -modcache`
  and builds that fetch modules, from git repositories it makes in a temporary
  directory (no network): hashes against another implementation, tampering,
  hostile repositories and arguments, processes at the same time.
- **`examples/`**: the examples' output against `want.out` or the Go
  version, the textstat package's tests, and build checks of the C/C++
  examples whose libraries are installed.

`goc_check.sh` builds test programs at `-O0` by default (`CHECK_O`). That is
several times faster to compile than the default `-O2`, and it exercises the
path optimization can hide: the `-O0` coroutine bug in
[02](02-from-llvm-to-self-hosting.md), section 7, was found this way.

## 4. Comparing with Go

goc's standard library is mostly ported from Go's, and the examples first
existed as Go programs. Go is therefore the reference for behaviour:

- Each `std/<pkg>/example_test.goc` sits next to an `example_test.go` with
  the same examples, both ending in `// Output:` comments. `go test` shows the
  output is Go's behaviour, and `stdlib_check.sh` shows goc prints the same.
  It also compares CPU time and peak memory with Go.
- `tools/stdcov` measures how much of Go's API each package covers
  ([`docs/STDCOV.md`](../STDCOV.md)).

## 5. Sanitizers

`scripts/sanitize.sh` builds the examples, the SQLite example **and the
compiler itself** with ASan and UBSan. It checks that they run cleanly with
unchanged output, then has the sanitized compiler compile a program.
Multithreaded programs also run under TSan. `rt_stress.sh` runs the C++
runtime's own tests against the ASan runtime. `sanitize_selftest.sh` guards
against a false green: with a compiler that silently drops `-sanitize`, the
address run must fail on a planted use-after-free.

## 6. Guarding experiments

A miscompiled program can loop or allocate without end, and a miscompiled
compiler more so. Every check runs its programs through `scripts/guard.sh`.
It puts the program in its own process group and kills the group past a time
limit (`GUARD_SECS`) or a total memory limit (`GUARD_MB`). Run any
freshly built goc program the same way:

```bash
GUARD_SECS=30 GUARD_MB=1024 scripts/guard.sh ./a.out
```

## 7. Tiers: what to wait for

All of the above takes ten minutes or more; most of it is rarely the first to
break. `scripts/check.sh` splits it in two:

| Tier | What | Waited for |
|---|---|---|
| core | `goc_check.sh`'s core part (`GOC_CHECK_PART=core`): `tests/lang`, `tests/goc`, r3 and spec cases, the `fail_*` cases, the borrow and MIR goldens, `tests/modules`, `goc test`/`bench`, `fmt`, `vet` and the package commands | yes |
| side | `goc_check.sh`'s side part: the examples (against Go, with C and C++ libraries, audits, benchmarks), reports and tracebacks, profiling, native and wasm targets, C/C++ directories, lldb, `goc debug`, LSP, database packages, `-sanitize`, the scripts' own tests; `sanitize.sh`; `stdlib_check.sh` under ASan | no: in the background |

```bash
scripts/check.sh            # fast: bin/goc if stale, the core, stdlib_check.sh
                            # on the std packages changed since the merge base
                            # with dev; then the side (and all of stdlib_check.sh)
                            # in the background
scripts/check.sh gate       # before merging: selfhost.sh with the core and all
                            # of stdlib_check.sh; then the side, on stage 3
scripts/check.sh status     # the background run: running, ok, or what failed
scripts/check.sh wait       # wait for it
scripts/check.sh side       # the side, in the foreground
```

The side part of `goc_check.sh` is ten groups that do not depend on each other
and run at the same time (`GOC_CHECK_PART=profiling,debug` runs two of them;
`scripts/goc_check.sh` with no setting still runs everything). The background
run works on a copy of the tree (in `$TMPDIR/goc-check-*`, with the compiler
under test as its `bin/goc`), so edits and rebuilds made meanwhile do not
reach it; its results stay in `.check/`. A new background run stops the
previous one.

On macOS, the first run of every newly built binary is scanned (XProtect,
about 0.1-0.2 s, one binary at a time across the machine): the core part runs
some 300 new binaries, so this is a large part of its time. Adding the
terminal (and any app that runs the checks) under System Settings > Privacy &
Security > Developer Tools exempts the programs it starts.
