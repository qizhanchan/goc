# Spec22. Panic and Process Termination

When a panic occurs, the process terminates permanently with exit code 2, without unwinding the stack and without executing deferred calls or destructors.

## 1. Rules

### 1.1 The Thread After Panic

From the moment a thread panics, it executes no further code of this language.

- No stack unwinding: deferred calls do not execute (`Spec20.2.7`), and no values are destroyed (`Spec16.2.2`).
- Nothing it holds is released: `sync.Mutex` locks, values borrowed out of `cell.RefCell`, or borrows.
- Other code interleaved by a library on this thread (coroutines, queued callbacks in an event loop, `Spec26.1.4`) also stops running: the language does not recognize them; they are simply code on this thread that has not run yet.

The moment of "entering panic" is after `panic`'s argument has been evaluated and converted into a message (see 1.2). Converting the argument to a message (calling `Error()`) is ordinary code and happens before entering panic; if it panics itself, that panic is the one reported.

### 1.2 What the Runtime Does

After entering panic, the runtime performs the following three steps in order, without executing any user-visible code. The principle is **accurate information, best-effort delivery**:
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

- Before the process exits, other threads may continue running for a brief moment. They see locks held by the panicking thread as still held, and any thread waiting on them will wait indefinitely.
  Therefore, `sync.Mutex` does not need "poisoning" semantics, and neither does `cell.RefCell`.
- If two threads panic nearly simultaneously, only one message is guaranteed to be printed. The second thread also stops per 1.1.
- Other threads will not observe memory-unsafe state during this window: anything the panicking thread was modifying is either guarded by a lock (see 1.6) or unreachable by other threads in the first place (types that are not `Shareable` cannot be shared across threads, `Spec11.1.1`).

### 1.4 Foreign Frames

- When a panic occurs above C/C++ stack frames (C calling an exported function or callback of this language, `Spec31`), it likewise terminates the process per 1.2, **without returning to C**, and without running C++ destructors or `catch` blocks.
- When a C++ exception reaches the boundary between C++ and this language, it is equivalent to a panic, with the exception's `what()` as the message (`Spec32.2.11`).
- This language does not define what happens when C code terminates the process on its own (`abort()`, `exit()`, unhandled signals): that belongs to C.

### 1.5 Permanence

- There is no `recover` (`Spec2.1.3`).
- No mechanism will be added in the future that allows either of the following to continue running after a panic: code on the panicking thread, or code that can observe, through a shared handle or borrow, an object that the panicking thread may have been modifying at the time.
- The only thing that may be added later is an isolated spawn entry point as described in Section 3, which does not alter any guarantee of this spec for other code.

### 1.6 What `unsafe` Code May Rely On

This is the full statement of the "may rely on" clause in `Spec29.1.3`:

- Before `unsafe` code calls code that may panic (callbacks, trait/constraint methods, element `drop`, allocations), it **does not** need to restore the object to a valid state, provided no other thread can observe that state in the meantime: either the object is not shared across threads, or accessing it requires acquiring a lock that is currently held.
- No further code will run on the same thread (1.1), so only other threads need to be considered.

Swap assignment (`Spec14.1.3`), take-and-write-back (`Spec14.1.4`), and temporary gaps left mid-operation by `unsafe`-written containers all rely on this rule.

### 1.7 Normal Termination

Returning from `main` and calling `os.Exit(code)` follow the same termination sequence:

1. **When `main` returns, finish `main`'s own cleanup first.** This is an ordinary return: execute `main`'s deferred calls and destroy `main`'s local variables (`Spec16.2.2`).
   `os.Exit` skips this step (same as Go, `Spec20.2.7`).
   Destroying `main`'s local variables is safe: other threads cannot borrow them—thread entry points that retain closures only accept `Owned` values, and entry points that borrow the caller's variables have already finished waiting before returning (`Spec26.1.3`).
2. **Do not wait for other threads.** Their unexecuted deferred calls and destructors do not run, and values they own are not destroyed (same as Go not waiting for other goroutines). Package-level variables are not destroyed (`Spec17.2.1`).
3. **Flush all C stdio streams**, with the effect of `fflush(NULL)`; the runtime's stdout buffer is among them (1.2). This step may wait for locks: unlike panic, there is no half-modified state here. Other buffers (`bufio.Writer`, C++ `std::ofstream`) are not flushed and must be `Flush`ed or `Close`d explicitly beforehand.
4. **Terminate the process**: with the effect of `_exit(code)`; when `main` returns, the exit code is 0. C `atexit` handlers, C++ static destructors, and `thread_local` destructors do not run.
   Other threads may continue running for a brief moment before this takes effect (same as 1.3).
5. **Concurrent termination**: if two threads terminate the process nearly simultaneously (`os.Exit` and `os.Exit`, or with a panic), whichever enters step 4 first determines the exit code, and the other stops in place.
   If another thread panics while step 3 is waiting on a lock, it fails to acquire the stdout lock per 1.2, discards the buffer, and terminates with exit code 2.

Exit codes are propagated within the range reportable by the host. On `wasm32-unknown-unknown`, a panic is a trap whose message is read by the host (`Spec33.2.2`); on WASI 0.2, any non-zero exit code appears to the host as 1 (`Spec33.7`).

Libraries that rely on C++ static destructors for cleanup (such as async loggers) must have their shutdown functions called explicitly before `main` returns (e.g., `spdlog::shutdown()`, glog's `ShutdownGoogleLogging()`). Resource-owning objects (database handles, etc.) should be placed in `main`'s local variables so they are destroyed in step 1.

## 2. Rejected Alternatives

| Alternative | Reason for Rejection |
|---|---|
| `Catch`: terminate only the failing piece of code (a thread, or a task in a library); `sync.Mutex` and `RefCell` it exclusively held become inaccessible, and the process continues | Terminating only one piece of code safely requires ensuring nobody can ever touch anything it was modifying. There are three leaks: (1) when it borrows someone else's local variables (fork-join callbacks borrowing caller variables, `Spec26.1.3`), gaps left by `Spec14.1.3` and `Spec14.1.4` sit on the caller's stack, so the caller would also have to terminate, cascading upward; (2) `unsafe`-written objects shared via `rc.Rc` have no lock, so subsequent code on the same thread could use a half-modified object without any way to mark it "poisoned" automatically; (3) panics in C callbacks, where the C library may hold locks or have half-modified global structures, making further calls into it undefined behavior. Plugging (2) would impose an obligation on every interior-mutable `unsafe` type to set a poison flag before calling user code—an obligation that constrains code written **now**, so leaving it as "maybe later" forces everyone to follow it today |
| Unwind the stack, run deferred calls and destructors on panic | Already rejected in `Spec16.2.2` |
| Unconditionally flush stdout on panic | Flushing runs library code after a panic and takes the stdout lock: if the panic occurred inside stdout's implementation or another thread is writing, it would deadlock or read a half-modified buffer |
| Write the message first, then try to flush stdout non-blockingly | Program output appears after the panic report in terminals and logs, making it look like the program kept running after panicking; if another thread merely happened to be writing a line, the entire buffer is dropped silently. Changed to flush first (with bounded wait and deadline) then write the report, noting if dropped, per "accurate information, best-effort delivery" |
| Terminate via C's `exit()` (running `atexit` and C++ static destructors) | Running C++ static destructors while other threads are still running is a notorious source of crashes; `atexit` handlers are arbitrary C code that can call back into this language |
| Terminate via C's `exit()` on normal exit | Running C++ static destructors while other threads are still running allows safe code to use already-destroyed global objects; `atexit` handlers can call back into this language |
| Call `_exit()` directly on normal exit without flushing | Content written to `stdout` by C libraries would be lost, which is the most common case |
| Run static destructors only when no other threads exist | Outcome depends on timing, making the same program behave nondeterministically |
| `os.AtExit` to register code to run on exit | Runs user code while other threads are still running; omitted for now, as explicit library shutdown calls suffice |
| `sync.Mutex` with "poisoning" semantics (Rust's approach) | Poisoning exists for "code running after a panic". When the process terminates, no such code exists |

## 3. Forward Compatibility

Can be added later without breaking existing code:

- **Isolated spawn entry point**: executes code on a new thread such that if it panics, only that thread terminates, the process continues, and the spawner receives a result indicating "it panicked". Conditions:
  - Values passed to it must satisfy `Owned`, and except for `string`, `error`, and handles allowed by the last bullet below, must not contain shared handles (`rc.Rc`, `sync.Mutex`, `unsafe.Ptr` are all disallowed).
    Thus, everything it exclusively mutates belongs solely to it, and nothing else can observe it after it stops.
  - On termination, deferred calls do not run and values are not destroyed; its stack and owned values are leaked (`Spec16.2.2`: destruction is not guaranteed anyway).
  - Other threads borrowing its stack (started by fork-join entry points it called) continue running to completion as usual, since the unfreed stack remains valid.
  - A panic occurring above C/C++ frames still terminates the process (1.4).
  - To allow passing a shared handle (such as a library queue), that type's implementation must guarantee that if one thread stops mid-operation, other threads see either the pre-operation state, the post-operation state, or block indefinitely.
  - It does not alter any guarantees of 1.1–1.6 for other code.
- `unsafe func os.ExitC(code int)`: caller guarantees no other threads are running, and invokes C's `exit()` to run `atexit` and static destructors.
- `os.AtExit`. Neither changes the default behavior in 1.7.

Frozen upon release:

- Panic terminates the entire process with exit code 2
- No stack unwinding, no deferred calls or destructors, no lock release
- No C `atexit` handlers or C++ static destructors
- No `recover`, and no mechanism allowing the code described in 1.5 to continue running
- The guarantees for `unsafe` code in 1.6
- `main` return and `os.Exit` do not run C `atexit` handlers or C++ static destructors; C stdio is flushed before exit (1.7)
- On panic, stdout is flushed before writing the report, every step has a deadline, and dropped output is noted in the report (1.2). The first line of the report is `panic: <message>`

## 4. Implementation Gaps

There are currently no known implementation gaps. Bounded stdout flushing on panic, direct syscall report writing and `_exit(2)` (`runtime/cabi/rt_trace.cpp`), and the unified termination sequence for `main` return and `os.Exit` in 1.7 are all implemented.
