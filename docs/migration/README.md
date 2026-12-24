# Migrating from Go to goc: Complete Guideline

> **Language**: English | [中文](README.zh.md)

This directory provides an end-to-end guideline for **engineers and coding agents** porting Go code and
ecosystem libraries to goc safely and with predictable performance.

## Documentation Map

| Document | Purpose | When to read |
|---|---|---|
| **[README.md](README.md)** (this file) | Entry point, **top-down execution model (Go M:N vs goc)**, porting SOP, and Definition of Done | Before starting any migration |
| **[from-go.md](from-go.md)** | Core language differences, ownership/borrowing, tooling, and compiler diagnostic rewrites | When rewriting Go syntax or fixing compiler errors |
| **[ecosystem.md](ecosystem.md)** | Go ecosystem ↔ goc `std` matrix, recurring patterns, and benchmark snapshots | When choosing packages and avoiding duplication |
| **[recipes.md](recipes.md)** | Compile-time `meta` reflection guide, real-world gotchas, reusable code templates, and safe performance rules | When porting libraries, generics, codecs, concurrency, or hot paths |

See also: [docs/std/00-overview.md](../std/00-overview.md), [docs/std/02-concurrency-and-async.md](../std/02-concurrency-and-async.md), [docs/STDCOV.md](../STDCOV.md), [docs/spec/00-overview.md](../spec/00-overview.md).

---

## 1. Top-Down Model: Process, Thread, Concurrency & Panic

Understanding the runtime model first explains **why** most architectural rewrites happen during a Go → goc port.

| Dimension | Go (M:N preemptive runtime) | goc (OS threads + per-core async event loops) |
|---|---|---|
| **Process & memory** | Single managed heap with concurrent GC (write barriers, collector latency) | No GC; single owner per value, freed via `drop` at scope exit; no global STW |
| **Scheduling** | **M:N**: many lightweight goroutines (M) preemptively multiplexed onto N OS threads (`GOMAXPROCS`) with cross-core work stealing | **Two explicit layers**: (1) **1:1 OS threads** (`std/thread`) for blocking/CPU/background work; (2) **per-core single-thread event loops** (`std/eventloop` + `std/exec` + `std/future`) for high-concurrency I/O |
| **I/O & blocking** | Blocking-style calls suspended transparently by the netpoller | `async func` runs on its thread's event loop — **never block or run heavy CPU work inside `async`**; hand it to `exec.Offload` and `await` |
| **Sharing & races** | Goroutines migrate freely; races checked at runtime via `-race` | **Compile-time race safety**: `Task` stays pinned to its thread (currently not `Sendable`); cross-thread moves require `Sendable`, sharing requires `Shareable` |
| **Primitives** | Built-in `go` / `chan` / `select` | Library primitives: `thread.Spawn`, `queue.Queue[T]`, `sync.Mutex[T]`, `sync/{errgroup,singleflight,semaphore}`, `context.AfterFunc` + futex |
| **Panic & recovery** | `defer` + `recover()` inside a goroutine stack | **Supported on host targets**: `runtime.Catch(f func()) error` for sync code; `future.Catch(f async func()) error` and `future.CatchValue[T Owned](f async func() T) (?T, error)` for async code. Unwinds stack, runs `drop` and `defer`, releases held `sync.Mutex`/`cell.Var` guards, and returns an `error` with message and stack trace. **Unsupported on WASM / bare metal** |

```mermaid
flowchart LR
  subgraph Go["Go Process (M:N Scheduler)"]
    G1["Goroutines 1..M"] --> Sched["Global Scheduler + Netpoller + GC"]
    Sched --> T1["OS Threads 1..N (work stealing)"]
  end
  subgraph GOC["goc Process (No GC)"]
    EL["Per-Core Event Loop (std/eventloop + std/exec)"] --> Coro["async Task (pinned thread, cooperative await)"]
    Coro -->|exec.Offload| Pool["Worker / Blocking OS Threads (std/thread)"]
    Pool -->|queue / Mutex / Waker| Coro
  end
```

### Choosing the Right Concurrency Model

1. **Pure algorithms, data structures, codecs**: stay synchronous, thread-free, and free of mutable globals (`Spec17.2.1`).
2. **Background-thread libraries** (`os/fsnotify`, `time/cron`, `log/slog.AsyncWriter`, `net/jsonrpc2`): use `thread.Spawn` + `queue.Queue` / `sync.Mutex[T]`, with an **idempotent `Close()` that wakes and joins the worker thread**.
3. **High-concurrency network/database services** (`net/http`, `database/sql`, `database/postgres`): follow `async`/`await` + `exec` executor contracts; bridge sync ergonomics at the edge when appropriate (as `net/http/router.Engine.Handler()` does).
4. **Fault boundaries**: return `error` for expected failures; use `runtime.Catch` / `future.Catch` only at request, task, or plugin boundaries.

---

## 2. End-to-End Porting SOP (Engineers & Agents)

1. **Check the ecosystem first — do not duplicate**
   - Consult [ecosystem.md](ecosystem.md) and [docs/STDCOV.md](../STDCOV.md) before creating a new package.
   - Use **domain-grouped, neutral names** (`database/orm`, `net/http/router`, `net/http/client`, `flag/cli`, `expvar/metrics`).
2. **Read the real local `std/` signatures**
   - Never assume Go signatures match verbatim. Inspect `std/<pkg>/*.goc` for `[]const T` vs `Vec[T]`, `*T` vs `move T`, `Box[I]`, `?T`, and `async` requirements.
3. **Design for goc invariants**
   - Global singletons → explicit instances (`New(...)`, `Config`, `Registry`, `Command`);
   - Runtime reflection / `any` → compile-time `meta.Fields` / `meta.Variants` + `const for` (see [recipes.md](recipes.md));
   - `sql.Null*` / nullable pointers → `?T`;
   - `chan` / `select` → `queue.Queue[T]` + `context.AfterFunc`;
   - Keep core/codec/compression packages **pure goc with zero external C dependencies** whenever practical.
4. **Implement and test**
   - Follow [from-go.md](from-go.md) and [recipes.md](recipes.md).
   - For codecs, compression, crypto, and wire protocols, verify **byte-exact interoperability** against Go reference golden vectors.
   - Gate platform backends with `const if meta.OS == ...` / `meta.Arch == "wasm"` (`Spec33.2`) rather than build-tag file splits.
5. **Run the full verification loop** (flags go **before** the package path):
   ```bash
   bin/goc fmt std/<pkg>
   bin/goc test -v std/<pkg>
   bin/goc vet std/<pkg>
   bin/goc bench -benchmem std/<pkg>
   ```
   - When platform branches exist, also check `bin/goc test -target wasm32-wasip1 std/<pkg>` (or the Linux `const if` branch).
6. **Performance & risk review**
   - Report `ns/op`, `MB/s`, `B/op`, and `allocs/op` (with same-machine Go reference numbers when available).
   - Flag hot-path risks: per-call table/buffer allocations, reusable compressor/plan opportunities, LLVM loop-idiom pitfalls.
   - Preserve upstream attribution (`LICENSE` / `NOTICE`).

---

## 3. Definition of Done

A port is complete only when:

- [ ] `bin/goc fmt` is clean and `bin/goc vet` reports zero diagnostics;
- [ ] `bin/goc test -v` passes (run multiple iterations for concurrent packages; use loopback or in-process mocks for network/DB protocols);
- [ ] No unexplained `unsafe`, no mutable package-level globals, no silent stubs;
- [ ] `bench -benchmem` numbers and explicit performance/allocation risks are reported;
- [ ] Upstream license files and intentional deviations from Go are documented.
