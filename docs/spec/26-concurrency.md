# Spec26. Concurrency: No `go`, `chan`, or `select` in the Language

The language provides no built-in concurrency syntax: there is no `go` statement, no `chan` type, no `select` statement, and no `<-`. Nor does the language prescribe a layer of tasks, coroutines, or schedulers; the only execution unit it recognizes is the **thread**. How concurrency is structured (thread pools, event loops, coroutines, actors, message queues) is left to libraries and frameworks, chosen by the user for the problem at hand.

Go's `go f(x)` relies on growable small stacks, preemption, and a multi-threaded scheduler in the runtime, along with an integrated garbage collector, network poller, and blocking syscall handling. This language's runtime aligns with C/C++ (`Spec0.5.1`: platform stacks, no mandatory runtime) and cannot provide equivalent semantics; by the principle of not sharing Go's syntax with different semantics (`Spec0.2.3`), it does not claim these constructs.

## 1. Rules

### 1.1 Absent Syntax

| Go syntax | Here |
|---|---|
| `go f(x)` | Compile-time error |
| `chan T`, `<-chan T`, `chan<- T`, `make(chan T)` | Compile-time error |
| `c <- v`, `<-c`, `v, ok := <-c` | Compile-time error |
| `select { … }` | Compile-time error |
| `close(c)`, `for v := range c`, `len(c)`, `cap(c)` | No channel type to apply them to; `close` is not a predeclared identifier (`Spec2.1.3`) |

- `go`, `chan`, and `select` remain reserved words (`Spec2.1.1`) and cannot be used as identifiers. `<-` remains a single token, lexed by longest match (same as Go): `x<-1` is not `x < -1`. They have no grammar productions.
- Encountering them produces a dedicated diagnostic (such as "this language has no `go` statement; concurrency is provided by libraries") rather than "expected expression".
- This adheres to `Spec0.2.3`: Go concurrency code fails to compile rather than silently taking on a different meaning.

### 1.2 The Language Only Recognizes Threads

The only rules in the specification related to concurrency are the following, all in terms of threads and none depending on a scheduler:

| Topic | Location |
|---|---|
| Type properties `Sendable` (can be transferred whole to another thread) and `Shareable` (can be read concurrently by multiple threads) | `Spec11.1.1`, `Spec24.2.3` |
| Data races are undefined behavior; memory model and happens-before | `Spec29.1.1`, `Spec29.2.5` |
| Package-level variables: read-only in safe code after initialization; non-shareable ones require `unsafe` | `Spec17` |
| `panic`, `main` return, and `os.Exit` terminate the entire process | `Spec22` |
| Synchronization types recognized by the language: types in `sync/atomic`, `sync.Mutex[T]` | `Spec10.1.5` |
| C calling back on another thread | `Spec31.1.3` |

- "Thread" means an operating-system thread. On bare metal where there are no threads, the equivalents are interrupt handlers and other cores (`Spec3.1.4`).
- The language has no scheduler and no task stacks. There is only one kind of yield point: `await` inside an `async` function (`Spec27.3.3`); and only one kind of cancellation: destroying the frame of an `async` call (`Spec27.3.7`). Who drives a frame and on which thread is up to the library's executor; once started, a frame is driven only on a single thread (`Spec27.3.10`). Synchronous code has no yield points: the specification never speaks of "yielding the thread when blocking"; when `sync.Mutex` waits for a lock, it waits on the thread (`Spec10.1.5`).
- Functions execute on the stack of the calling thread, and calling C is an ordinary function call (`Spec0.5.1`).

### 1.3 Thread Boundaries Are Written in Signatures

The language has no built-in syntax for "spawning a thread". Threads are created by libraries through system interfaces (such as `pthread_create`, `Spec30`), using `unsafe` internally. Library functions that pass values to another thread express their requirements in their signatures using constraints (`Spec24.2.3`, `Spec24.2.8`); the compiler checks them as ordinary constraints and recognizes no specific entry point. There are three shapes:

| Shape | How it is written in the signature | Can the closure borrow caller variables? |
|---|---|---|
| Retains the closure, hands it to another thread to run without waiting | `move f Box[func() & Sendable]` | No: boxed functions require `Owned` (`Spec19.2.3`) |
| Runs on other threads during the call, waits for all of them to finish before returning | Callback parameter: `f func() & Sendable` (called by one thread only), `f func(i int) & Shareable` (called concurrently by multiple threads) | Yes: like ordinary callbacks, borrows end when the call returns (`Spec19.2.2`) |
| Scope object: handed closures multiple times, waits for all of them at the end of the scope | Same as the first row when closures carry no borrows; to retain closures carrying borrows, the method must be `unsafe func` | Caller writes `unsafe(…)` to vouch for it |

```go
// Illustrative, not part of the specification
func Spawn(move f Box[func() & Sendable]) Handle
func Parallel(n int, body func(i int) & Shareable)
func (q *const Queue[T]) Send(move v T)            // type Queue[T Sendable & Owned]
```

- The second shape is how safe code lets other threads borrow local variables: `Parallel(len(xs), func(i int) { sums[i].Add(work(xs[i])) })`. The callback is not retained, so checking is identical to single-threaded callbacks; the library guarantees no thread is still executing it before returning.
- Why the third shape requires `unsafe`: a method that retains a callback (`Spec15.2.2`) can only be called on a receiver of known lifetime (`Spec15.2.4`), whereas a scope object is a pointer passed to a callback with unknown lifetime; letting the user own the scope object and wait in its `drop` does not work because memory safety cannot rely on destructors always running (`Spec16.2.2`). Without lifetime parameters, "this object ends before what the callback captures" cannot be expressed in the signature; this may be relaxed later with parameter annotations (`Spec15.6`). Such an `unsafe func` takes an ordinary callback parameter and retains it internally via `unsafe.Closure` (`Spec31.1.5`).

### 1.4 Obligations of Concurrency Library Authors

Thread entry points are library code written with `unsafe`, subject to `Spec29.1.3`. Specifically for concurrency, libraries exposing safe interfaces guarantee:

1. Values handed to another thread require `Sendable` in their signature; values accessed concurrently by multiple threads require `Shareable`.
2. Values and closures retained past the call's return require `Owned` in their signature; those without it are genuinely no longer used before returning, without relying on `drop`.
3. Spawning a thread happens-before it begins executing, and thread termination happens-before a call waiting on it returns (`Spec29.2.5`).
4. Frameworks that interleave multiple pieces of code on a single thread (stackful coroutines, fibers, event loops) are likewise library matters; the language neither checks them nor alters its rules for them:
   - Each piece of code has its own stack and can only share handles; aliasing among them is governed as usual by borrow rules and `cell.RefCell`'s runtime checks.
   - Resuming suspended code on a different thread effectively transfers everything on its stack to that thread, which the language cannot check: entry points that migrate must be `unsafe func`.
   - Stack usage when calling C/C++ on a self-allocated stack (`Spec29.1.1` item 10) is the framework's responsibility.
   - On such a thread, synchronous code cannot express "write sequentially, wait mid-way": waiting either blocks the thread or requires the framework to switch stacks. This is filled in by `async` and `await` (`Spec27`): the compiler transforms `async` functions into frames, executors are libraries, and frames do not move or switch threads once started.
   - `sync.Mutex` tracks threads (`Spec10.1.5`): if code switches to another piece of code on the same thread while holding a lock and that code tries to lock the same mutex, it panics rather than waiting. A framework that needs task-level locks provides its own.

### 1.5 Standard Library

Which concurrency facilities the standard library provides (threads, thread pools, queues, event loops) is a library decision, not part of the language specification. They are ordinary library types (`Spec10.1.8`) with no special syntax or checking, and user frameworks can achieve the same things.

## 2. Examples

```go
// Go
jobs := make(chan Job, 100)
for w := 0; w < 4; w++ {
	go worker(w, jobs)
}
jobs <- j
close(jobs)

// Here: use a chosen library. Below uses the standard library's thread and queue; their APIs are library-defined, not part of the spec
jobs := queue.New[Job](100)                           // handle, copyable; Job satisfies Sendable and Owned
for w := 0; w < 4; w++ {
	thread.Spawn(new(move func() { worker(w, jobs) }))  // captures w and handle jobs by value
}
jobs.Send(move j)
jobs.Close()
```

## 3. Differences from Go

| Construct | Go | Here |
|---|---|---|
| `go f(x)` | Launches a goroutine | Compile-time error; use a library |
| `chan T`, `<-`, `select` | Built-in | Compile-time error; use a library |
| `go`, `chan`, `select` as identifiers | Disallowed | Same |
| `close` | Predeclared function | Undefined identifier |

Every difference is a compile-time error.

## 4. Rejected Alternatives

| Alternative | Reason for Rejection |
|---|---|
| Keep `go`, `chan`, `select`, `<-` as syntax; single-threaded cooperative tasks, thread-safe `chan T`, implemented in a library | Same syntax as Go, but without preemption, parallelism, or growable task stacks: an infinite loop stalls all tasks on the thread, a blocking C call stalls the thread, and stack-heavy C calls must be offloaded manually—none of which can be caught as errors. Once the syntax belongs to the language, rules for locks, blocking calls, C wrappers, panic, and process exit would all have to revolve around that single task model |
| Run `go` tasks on a multi-threaded preemptive scheduler (matching Go) | Requires growable stacks, preemption points, and scheduler-coordinated allocators and syscall handling, violating `Spec0.5.1`; everything passed to a task would have to satisfy `Sendable`, making thread-bound C libraries unusable |
| Omit `go` and `chan`, but still specify a task runtime in the spec (special-cased scoped entry points with borrows, `sync.Mutex` waiting per task, C-call obligations on task stacks) | Effectively still mandates a concurrency model in the language, just with library syntax; programs that do not use it would still bear its rules |
| Remove only `go`, keeping `chan T` as a built-in type | Blocking send/receive on a channel must suspend the "current task", which requires a scheduler; a channel without a scheduler is just a locked queue, for which a library type suffices |
| Keep `<-` and `select` as syntax operating on types implementing library interfaces | Syntax semantics would be library-defined, yet blocking and waking would still require a scheduler convention recognized by the language |
| Return `go`, `chan`, `select` to ordinary identifiers | Re-introducing syntax later would break code using them as names; ported Go code would get cryptic syntax errors |

## 5. Forward Compatibility

Can be added later without breaking existing code:

- Syntax for `go`, `chan`, `select`, `<-` (both reserved words and the token are kept), provided semantics independent of a specific runtime can be given
- Parameter annotations stating "the object pointed to by this parameter ends before the call returns", allowing scoped entry points without `unsafe` (`Spec15.6`)
- Thread-local package-level variables (`Spec17.6`)

Frozen upon release:

- The language includes no scheduler or executor, and all concurrency rules are in terms of threads; once started, an `async` function's frame is driven on a single thread (`Spec27`)
- `go`, `chan`, and `select` are reserved words with no syntax, and `<-` is a token
- Thread safety is expressed in signatures via `Sendable`, `Shareable`, and `Owned`, and the compiler recognizes no specific thread entry points

## 6. Implementation Gaps

All rules of this specification have been implemented; there are currently no known implementation gaps.
