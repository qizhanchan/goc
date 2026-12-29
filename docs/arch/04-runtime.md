# The runtime

goc's runtime is deliberately small. There is no garbage collector, no
scheduler and no stack switching. A goc program runs on the platform's
threads and stacks and uses the platform's C calling convention, as a C
program does (`Spec0.5.1`). What the runtime does provide is a C-ABI library
that compiled code calls for allocation, strings, maps, panics, threads, I/O
and diagnostics.

## 1. Layers

| Layer | Where | Needs | Provides |
|---|---|---|---|
| Core | `runtime/goc_core.h`, `runtime/bare/` | Nothing: no heap, threads, system calls or C library | What the language itself needs; Cortex-M vector table, reset handler, semihosting exit |
| Hosted | `runtime/cabi/` → `libgoc_rt.a` | libc and the platform C++ library | Allocation, strings, `Vec`, `map`, errors, panics and tracebacks, threads, time, sockets, the event loop, `os`/`exec`, profiling |
| WASI | `runtime/cabi/rt_wasi*.cpp` → `libgoc_rt_wasip{1,2}.a` | wasi-libc | The hosted layer for a single-threaded module |
| JS loader | `runtime/wasm/goc.mjs` | A browser or Node.js | Runs WASI 0.1 programs and bare wasm modules without other packages |

The standard library follows the same three layers (core, allocation,
system; [`docs/std/00-overview.md`](../std/00-overview.md)), and bare-metal
programs can use only the core-layer packages.

The hosted runtime is written in C++ but exports only C functions
(`runtime/cabi/goc_rt.h`). Compiled code never includes a C++ header or
instantiates a template. The same source is also built as ASan, UBSan and
TSan variants for sanitizer builds.

## 2. Value layouts

The built-in types have fixed layouts, shared by the compiler (`types.goc`),
the runtime header and the lldb formatters:

| Type | Layout (64-bit host) | Notes |
|---|---|---|
| `int`, `uint` | 64 bits | Pointer-sized on bare metal (32 bits on Cortex-M). 64 bits on wasm32, where pointers are 32 bits |
| `string` | `{ owner, data, len }`, 24 bytes | Immutable and reference-counted. `owner == nil` for literals, so retain/release on them cost nothing |
| `[]T`, `[]const T` | `{ data, len }`, 16 bytes | A view; it owns nothing |
| `Vec[T]` | `{ data, len, cap }`, 24 bytes | Owns its elements, which are dropped with it |
| `error` | One word | `0` is nil. A low bit of 1 marks a static error (a pointer to a constant descriptor); 0 marks a reference-counted heap error. A sentinel error costs no allocation |
| Interface pointers, function values | `{ data or environment, vtable or code }` | `*const I`, `*I`, `Box[I]` and boxed closures share the shape |
| `map[K]V` | A pointer to a runtime hash table | Per instance, the compiler emits a descriptor with key and value sizes, hash, equality, copy and drop functions |
| `?T` | `{ flag, T }` | `?*T` and `?Box[T]` are a single nullable pointer |
| `enum` | A tag plus the largest payload | Payloads share storage, as in Rust |

The runtime has no generic code of its own. It handles element types through
sizes, alignments and function pointers that the compiler passes in.

## 3. Memory

- `goc_alloc`/`goc_free` wrap the system allocator. Every implicit heap
  allocation is visible in a type, so a reader can find them all.
- Ownership decides when memory is freed: at the end of scope, in reverse
  order of declaration, or when the owner is moved somewhere that drops it.
  `shared.Ptr[T]` adds reference counting and `shared.Weak[H]` breaks cycles. Plain
  values and borrows cost nothing at run time.
- **Heap sampling is always on**, as in Go: about one allocation per sampling
  interval of bytes records its stack. That makes `goc` heap profiles
  available in production without a special build.
- **Memory follows the live objects, not the number of threads.** Each thread
  allocates small objects from pages of its own, one or more for every size it
  uses, without locks. A thread that has slept for a second gives its empty pages
  back to the system. Up to 32 MB of other free pages stay with the process
  for the next allocations, which `runtime.ReleaseMemory()` gives back too.
  See [07-allocator.md](07-allocator.md).

- **Reads do not count references where they need not.** An operand or argument
  is read in place, and a substring borrows the buffer of the string it is cut
  from, unless something evaluated beside it, or the callee, could assign the
  place it was read from (`t.set(t.s)`, `f(&x, x)`): then a reference is taken
  for the duration. `rivalsMayChange` in `compiler/codegen_expr.goc` decides;
  `tests/goc/spec/S05_read_beside_change.goc` holds the cases.

## 4. Concurrency

The language knows threads, not tasks (`Spec26`). Two mechanisms sit on top:

**Threads.** `rt_thread.cpp` wraps OS threads, timers, mutexes and
wait-on-address. Every wait blocks the calling thread; there is no yield
point. `std/thread` gives safe shapes on top: `Spawn` for an owned, sendable
closure, `Parallel` and `Both` for fork-join over borrowed data, and
`Scope`. The compiler checks thread boundaries through the `Owned`,
`Sendable` and `Shareable` properties of the closure's type.

**`async`/`await`** (`Spec27`). The compiler lowers each `async` function to
an LLVM switched-resume coroutine:

```
ptr @f(ptr ret, i1 lazy, args...)   ; the ramp: returns the coroutine handle
  llvm.coro.id / coro.alloc / coro.begin
  ... body, with llvm.coro.suspend at each await ...
  llvm.coro.end
```

- LLVM's `CoroSplit` pass splits the function into a ramp, a *resume* part
  and a *destroy* part, and moves values that live across a suspension into
  a frame.
- Frames come from `goc_coro_alloc`: a per-thread free list by size class,
  so the common sizes cost about as much as a stack push.
- A directly awaited call is marked `coro_elide_safe`, and LLVM's
  `CoroAnnotationElide` pass places the callee's frame **inside the
  caller's**. A chain of `await`s then makes one allocation per task, not one
  per call.
- Cancellation is a path in the MIR: a cancelled task runs its `defer`s and
  drops from the suspension point it was cancelled at.
- The coroutine's promise records where it is suspended and what it awaits.
  That lets diagnostics print a suspended task's logical stack.

Executors are libraries, not runtime. `std/future` defines the protocol
(`Task`, `Frame`, `Poll`, `Context`, `Waker`). `std/eventloop` wraps kqueue
and epoll (`rt_evloop.cpp`). `std/exec` runs one single-threaded executor per
core, with `Spawn`, `JoinHandle`, `Sleep`, sockets and offloading of blocking
work to threads. `std/exec/web` and `net/http` build an async HTTP server on
it ([`docs/std/02-concurrency-and-async.md`](../std/02-concurrency-and-async.md)).

## 5. Panics and diagnostics

A panic prints a message and a traceback and ends the process. There is no
unwinding and no `recover` (`Spec22`). The diagnostics machinery (`Spec34`)
runs inside a panic or a signal handler, so it allocates nothing and takes
no locks:

- **Tracebacks** walk saved frame pointers (every goc and runtime function
  keeps one) and resolve program counters through **`goc.pcln`**, a compact
  location table the LLVM bridge writes from the object's line tables at
  build time. No DWARF is read at run time.
- **Fatal signals** (segmentation faults, bus errors) get the same report,
  plus the faulting address.
- `@track_caller` functions report their caller's position, as assertion
  helpers should.
- **Profiles** use pprof's protobuf format: CPU (per-thread timers), heap,
  blocking, threads, tasks and `await` sites, plus an execution trace.
  `std/prof` collects them, `std/exec/web/pprof` serves them over HTTP,
  and `go tool pprof` reads them.
- `goc debug` runs a `-debug` build under lldb, and `runtime/goc_lldb.py`
  shows `string`, `Vec`, `map`, `?T` and `enum` values the way goc writes
  them.

## 6. Bare metal and WebAssembly

**Bare metal.** A package with an OS-less `//goc:target`
(`thumbv7m-none-eabi`) links only the core layer. That means no heap, no
threads and no C library. Images are linked statically by `ld.lld` with a
linker script, and run under QEMU through `//goc:runner`. Hardware registers
are `mmio.Reg[T]` (volatile access) and interrupt handlers are
`unsafe @interrupt(Name)` (`Spec0.5.5`, `examples/21-cortexm`).

**WebAssembly.** `wasm32-wasip1` (WASI 0.1) and `wasm32-wasip2` (WASI 0.2
components) use the WASI runtime and run under wasmtime or `goc.mjs`.
`wasm32-unknown-unknown` builds a bare module that imports what its
`unsafe @extern("module", "name")` declarations name. On wasm32, `int` is
64 bits and pointers are 32 bits. A module has one thread, so
`testing.FailNow` returns to the test runner with `longjmp`, implemented with
Wasm exception handling (`Spec33`, `examples/19-webassembly`).
