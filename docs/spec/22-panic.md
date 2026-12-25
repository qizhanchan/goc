# Spec22. Panic, Recovery, and Process Termination

When a panic occurs, its behavior depends on whether an active recovery boundary (`runtime.Catch` or `future.Catch`) is present on the current thread:

- **Uncaught**: the process terminates permanently with exit code 2, without unwinding the stack and without executing deferred calls or destructors (1.1–1.3).
- **Caught** (host targets): the stack unwinds to the nearest recovery boundary, executing destructors (`drop`) and registered deferred calls (`defer`) in reverse order, releasing held `sync.Mutex` locks and `cell.Var` borrows, and returning an `error` carrying the panic message, stack trace, and (if any) wrapped original `error` (1.5).

## 1. Rules

### 1.1 Uncaught Panic

When no recovery boundary is active on the current thread, or on non-host targets (`wasm32`, bare metal), the panicking thread executes no further code of this language from that moment on:

- No stack unwinding: deferred calls do not execute (`Spec20.2.7`), and no values are destroyed (`Spec16.2.2`).
- Nothing it holds is released: `sync.Mutex` locks, values borrowed out of `cell.Var`, or borrows.
- Other code interleaved by a library on this thread (coroutines, queued callbacks in an event loop, `Spec26.1.4`) also stops running.

The moment of "entering panic" is after `panic`'s argument has been evaluated and converted into a message (see 1.2). Converting the argument to a message (calling `Error()`) is ordinary code and happens before entering panic; if it panics itself, that panic is the one reported.

### 1.2 What the Runtime Does on Uncaught Panic

After an uncaught panic enters the termination sequence, the runtime performs the following three steps in order, without executing any user-visible code. The principle is **accurate information, best-effort delivery**:
output already written by the program appears before the report and is preserved if possible; if anything is dropped, the report states what was dropped and why; every write has a deadline so the process never hangs because no one is reading.

1. **Standard output buffer.** If the single buffer maintained by the runtime for standard output (used by `fmt` etc. when writing to stdout; implementations may simply use C's `stdout`) **is not being used by another thread**, flush its contents.
   - If another thread is using it, the runtime may wait for a bounded time (the implementation waits up to ~100 ms) and discard it if it cannot acquire it in time. It must not wait unboundedly.
   - Flushing also has a deadline (1 second in the implementation): if stdout is a full pipe with no reader, abandon the remainder. If the reader is already gone (`EPIPE`), abandon immediately without terminating the process due to `SIGPIPE`.
   - Other buffers (`bufio.Writer`, other C `FILE`s) are not flushed.
2. **Write the report.** The report is written to stderr using direct system calls (`write(2)` or the target platform's equivalent), bypassing the `os.Stderr` object and C's `stdio`, taking no locks, and allocating no memory.
   - The first line is `panic: ` followed by the message; the format of this line is fixed. Subsequent content (location, stack trace, `Spec34.4`) is not fixed.
   - If the buffer was discarded in step 1, the report notes this, e.g. `(buffered standard output was dropped: another thread was writing it)`.
   - Writing the report also has a deadline (2 seconds in the implementation); if it cannot be written, abandon it and proceed to the next step as usual.
3. **Terminate the process.** Exit code 2, with the effect of `_exit(2)`: C `atexit` handlers do not run, C++ static destructors and `thread_local` destructors do not run, and no buffers other than step 1 are flushed.

If the runtime itself faults during step 1 (for example, receiving a signal while flushing because the buffer was already corrupted), it still writes the report and notes that stdout was lost for that reason; if it faults during step 2, it terminates the process directly, still with exit code 2.

Fatal signals (`SIGSEGV`, etc., `Spec34.5`) follow the same sequence, with one exception: if the fault occurred inside C code, that may be `stdio` itself while the buffer was half-modified, so in that case the report is written first and step 1 is attempted afterward, appending a note after the report if discarded.

### 1.3 Other Threads

- Before the process exits on an uncaught panic, other threads may continue running for a brief moment. They see locks held by the panicking thread as still held, and any thread waiting on them will wait indefinitely.
- If two threads trigger uncaught panics nearly simultaneously, only one message is guaranteed to be printed. The second thread also stops per 1.1.
- Recovery boundaries apply only to the **current thread**: a panic on another thread is never caught by a `Catch` on this thread.

### 1.4 Foreign Frames

- **C callbacks and exported functions (`Spec31`)**: when C/C++ code calls a function exported by this language (`@export`) or a callback created via `unsafe.FuncOf`, that entry point hides any enclosing outer recovery boundary. If a panic occurs inside the callback without a nested `Catch` inside the callback itself, it terminates the process per 1.2, **never unwinding across C/C++ stack frames**, and without running C++ destructors or `catch` blocks. Catching a panic inside the callback with its own `Catch` and returning normally to C is permitted.
- **Calling C++ (`Spec32.2.11`)**: when a C++ exception reaches the boundary between C++ and this language, it is intercepted and converted into a goc panic (carrying `what()`). If an enclosing goc `Catch` is active, it may be caught as an `error` like any other panic; it never propagates into outer C++ frames.
- This language does not define what happens when C code terminates the process on its own (`abort()`, `exit()`, unhandled signals): that belongs to C.

### 1.5 Controlled Recovery and Stack Unwinding (`runtime.Catch`, `future.Catch`)

This language has no built-in `recover()` (`Spec2.1.3`). Instead, panics are caught at explicit boundaries:

- **Synchronous recovery**: `runtime.Catch(f func()) error`. Returns `nil` on normal completion; if `f` panics, unwinds the current thread's stack to `Catch` and returns a non-`nil` `error` carrying `panic: <message>` and the stack trace. If the panic argument was an `error`, the returned `error` wraps it so `errors.Is` and `errors.As` match.
- **Asynchronous recovery**: `future.Catch(f async func()) error` and `future.CatchValue[T Owned](f async func() T) (?T, error)`. Catches any panic across all polls of `f` (including nested `await`ed tasks), cleans up all interrupted coroutine frames and locals, and leaves other tasks running on the same executor (`exec.Rt`) unaffected. The standard web servers (`net/http`, `exec/web`) wrap each request in `future.Catch` by default.
- **What runs during unwinding**:
  1. Held `sync.Mutex.With` locks and `cell.Var.With` borrows are released, and guards (`Spec10.1.4`) as the locals and temporaries they are (without "poisoning"; the lock/cell remains usable, and application-level data consistency is the caller's responsibility).
  2. Local destructors (`drop`, `Spec16.2.2`) and registered deferred calls (`defer`, `Spec20.2.6`) execute in reverse declaration/registration order, along with expression temporaries and coroutine frames.
  3. When a branch of an async combinator (`future.Join`, `future.Race`) panics, its unfinished sibling branches are cancelled and cleaned up.
- **Double panic during unwinding**: if an uncaught panic occurs while executing a `drop` or `defer` during unwinding, the runtime does not nest unwinds; it immediately terminates the process per 1.2 (exit code 2), reporting both the secondary panic and the original panic message. Starting a fresh nested `runtime.Catch` inside a `defer` to catch an inner panic is permitted.
- **Not guaranteed to be destroyed**: when a panic cuts an expression off, operands already evaluated but not yet stored in a variable (`mk()` in `Pair{a: mk(), b: boom()}`) may not be dropped; nor are the fields of a value whose own `drop` panics. Both only leak (`Spec16.2.2`).
- **`sync.Once`**: when a panic in `Do` is caught, the `Once` counts as done, as in Go.
- **Target platforms**: host targets (macOS, Linux) support unwinding and recovery. `wasm32` and bare-metal targets do not provide stack unwinding; panics terminate or trap per 1.1 and `Spec33`.

### 1.6 Unwind-Safety Obligation for `unsafe` Code

Because panics on host targets can be caught and unwind the stack, this is the unwind-safety requirement referenced in `Spec29.1.3`:

- Before `unsafe` code invokes any code that **may panic** (user callbacks, constraint methods, element `drop` that may invoke user code, fallible allocations or bounds checks), it **must** leave data structures in a valid state (no uninitialized gaps, dangling pointers, or broken length/capacity invariants), or restore invariants on unwind; otherwise destructors run during unwinding or code continuing after `Catch` could trigger undefined behavior.
- Where other threads borrow this function's variables (fork-join, `Spec26.1.3`), the code that waits for them goes in a `defer`: otherwise unwinding would release the variables while the threads still run.
- Swap assignment (`Spec14.1.3`) evaluates all right-hand operands before writing, and take-and-write-back (`Spec14.1.4`) requires `Zero` and leaves a zero value in place; both are unwind-safe by construction.

### 1.7 Normal Termination

Returning from `main` and calling `os.Exit(code)` follow the same termination sequence:

1. **When `main` returns, finish `main`'s own cleanup first.** This is an ordinary return: execute `main`'s deferred calls and destroy `main`'s local variables (`Spec16.2.2`).
   `os.Exit` skips this step (same as Go, `Spec20.2.7`).
   Destroying `main`'s local variables is safe: other threads cannot borrow them—thread entry points that retain closures only accept `Owned` values, and entry points that borrow the caller's variables have already finished waiting before returning (`Spec26.1.3`).
2. **Do not wait for other threads.** Their unexecuted deferred calls and destructors do not run, and values they own are not destroyed (same as Go not waiting for other goroutines). Package-level variables are not destroyed (`Spec17.2.1`).
3. **Flush all C stdio streams**, with the effect of `fflush(NULL)`; the runtime's stdout buffer is among them (1.2). This step may wait for locks: unlike panic, there is no half-modified state here. Other buffers (`bufio.Writer`, C++ `std::ofstream`) are not flushed and must be `Flush`ed or `Close`d explicitly beforehand.
4. **Terminate the process**: with the effect of `_exit(code)`; when `main` returns, the exit code is 0. C `atexit` handlers, C++ static destructors, and `thread_local` destructors do not run.
   Other threads may continue running for a brief moment before this takes effect (same as 1.3).
5. **Concurrent termination**: if two threads terminate the process nearly simultaneously (`os.Exit` and `os.Exit`, or with an uncaught panic), whichever enters step 4 first determines the exit code, and the other stops in place.
   If another thread triggers an uncaught panic while step 3 is waiting on a lock, it fails to acquire the stdout lock per 1.2, discards the buffer, and terminates with exit code 2.

Exit codes are propagated within the range reportable by the host. On `wasm32-unknown-unknown`, a panic is a trap whose message is read by the host (`Spec33.2.2`); on WASI 0.2, any non-zero exit code appears to the host as 1 (`Spec33.7`).

Libraries that rely on C++ static destructors for cleanup (such as async loggers) must have their shutdown functions called explicitly before `main` returns (e.g., `spdlog::shutdown()`, glog's `ShutdownGoogleLogging()`). Resource-owning objects (database handles, etc.) should be placed in `main`'s local variables so they are destroyed in step 1.

## 2. Rejected Alternatives

See the section for Spec22 in [Spec35](35-rationale.md).

## 3. Forward Compatibility

Can be added later without breaking existing code:

- `unsafe func os.ExitC(code int)`: caller guarantees no other threads are running, and invokes C's `exit()` to run `atexit` and static destructors.
- `os.AtExit`. Neither changes the default behavior in 1.7.
- An explicit `panic=abort` build flag for minimal-size / embedded deployments.

Frozen upon release:

- Uncaught panic terminates the entire process with exit code 2 without unwinding, deferred calls, or destructors
- On host targets, a panic caught by `runtime.Catch` / `future.Catch` unwinds the stack, runs `drop` and registered `defer` calls in reverse order, releases `sync.Mutex` / `cell.Var`, and returns an `error` with message and stack trace
- Double panic during unwinding and uncaught panics at C callback boundaries terminate the process directly (exit code 2)
- No built-in `recover()`; `sync.Mutex` and `cell.Var` do not poison
- The unwind-safety obligation for `unsafe` code in 1.6
- `main` return and `os.Exit` do not run C `atexit` handlers or C++ static destructors; C stdio is flushed before exit (1.7)
- On uncaught panic, stdout is flushed before writing the report, every step has a deadline, and dropped output is noted in the report (1.2). The first line of the report is `panic: <message>`
