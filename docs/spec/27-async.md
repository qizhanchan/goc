# Spec27. `async` and `await`: Compiler-Transformed Stackless Coroutines

In a concurrency model with one event loop per core and no cross-core sharing, I/O-waiting code is transformed by the compiler into stackless coroutines: users write sequential code, and the compiler splits `async` functions into "a frame plus a state machine", turning waiting points into suspension points.

This specification upholds `Spec26`'s stance: **the language includes no scheduler; executors are libraries.** The language specifies only three things:

1. How `async` functions are written and where they can suspend (`await`);
2. How items in a frame are checked across suspensions: borrows, destruction, cancellation;
3. The protocol between executors / lowest-level waits ("leaves") and compiler-generated frames: a few language-recognized types in the `future` package.

Who resumes a frame, on which thread it is resumed, and how I/O is waited on are all library matters.

## 1. Design Axis: No Future Values

There are only two ways to call an `async` function: `await f(x)` (wait for it to complete) and `future.New(f(x))` (turn it into a task handed to an executor). **Ordinary code has no value representing "an in-progress call"**: you cannot store `f(x)` in a variable, put it in a container, or await it later.

In exchange for this:

- **Borrow checking needs no changes.** `await f(&x)` works just like a synchronous call `f(&x)`: the borrow takes effect at the call and ends when the call (including any suspensions within it) finishes (`Spec12.2.6`). The caller's frame never ends before the callee's, so neither lifetime parameters nor Rust's `Pin` are needed.
- **Frames do not move.** The frame of an `await`ed `async` function is inlined into the caller's frame, with its size known at compile time; a task's frame is allocated once at `future.New` and never moves thereafter. Local variables in a frame can borrow other local variables in the same frame and remain valid across `await`.
- **Executors can be written in safe code.** An executor receives a handle `future.Frame[T]` that owns the frame; moving the handle does not move the frame.

The trade-off is that concurrent combinators (waiting on two calls simultaneously, timeouts) cannot be assembled by users manipulating future values themselves; they must use combinator functions from a library (see 3.13).

## 2. Syntax

```
FunctionDecl = [ "async" ] "func" FunctionName [ TypeParameters ] Signature [ FunctionBody ] .
MethodDecl   = [ "async" ] "func" Receiver MethodName Signature [ FunctionBody ] .
FunctionLit  = [ "move" ] [ "async" ] "func" Signature FunctionBody .
FunctionType = [ "async" ] "func" Signature [ ConstraintSuffix ] .
MethodElem   = [ "async" ] MethodName Signature .
UnaryExpr    = PrimaryExpr | unary_op UnaryExpr | "await" UnaryExpr .
```

- `async` appears only before `func`; `move` precedes `async` (`move async func() { … }`).
- `await` has the same precedence as unary operators and applies to the unary expression following it: `!await c.Ok()` is `!(await (c.Ok()))`, and `(await f()).x` requires parentheses (same as Go's `<-`).
- Methods in interface types (constraints in `Spec24` and interfaces in `Spec23`) may carry `async`, written before the method name: `async Read(b []byte) (int, error)`; where they are allowed is specified in 3.1.
- `async` and `await` are reserved words (`Spec2.1.1`).

## 3. Rules

### 3.1 `async` Functions

- Functions, methods, and function literals may all be declared `async`, as may generic functions and methods on generic types.
- `async` is part of the function **type**: `async func(A) R` and `func(A) R` are distinct types and cannot be assigned to or substituted for each other (see 3.4).
- Cannot be `async`: `main`, `init`, and `@extern`, `@export`, or `@runtime` functions.
- **Constraints may have `async` methods; dynamic interfaces may not** (v0.1):
  - Interfaces used as constraints (`Spec24`) may declare `async` methods. When a type argument satisfies the constraint, `async` must match: an `async` method in the constraint requires an `async` implementation, and vice versa. After instantiation, the callee is a known function, so its frame is still inlined (3.5) with no allocation; borrow checking is done at the definition site against the constraint's signature (`Spec12.2.11`).
  - Interfaces used as dynamic interfaces (`*I`, `*const I`, `Box[I]` in `Spec23`) cannot have `async` methods, nor can a method in a dynamic interface be implemented by an `async` method: at a dynamic call, the callee is unknown and its frame size is unknown. Where dynamic dispatch is needed (handler tables, middleware), use `Box[async func(…)]` (3.4).
- The function body is checked as an ordinary function, plus 3.3–3.7. It can call synchronous functions, `return`, and `defer` (3.7).

### 3.2 Two Ways to Call an `async` Function

A call `f(args)` to an `async` function (including methods, `async` callback parameters, and `Box[async func(…) R]`) may only appear in two places:

| Form | Where allowed | Meaning |
|---|---|---|
| `await f(args)` | Inside an `async` function body (3.3) | Executes it, suspending until completion, and yields its result |
| `future.New(f(args))` | Inside any function; `f` is a named `async` function or method | Evaluates arguments, allocates the frame, and produces an unstarted task `future.Task[R]` (3.8) |

Appearing anywhere else (expression statement `f(args)`, assigned to a variable, as an argument) is a compile-time error, with a diagnostic suggesting adding `await` or `future.New`. "Called without awaiting" (where the result is discarded and the function never runs) cannot be written here.

- Evaluation of arguments and receiver, and reservation/activation of borrows follow synchronous calls (`Spec12.2.6`, `Spec1.1.2`). Borrows for `await` end when that call completes.
- Multiple results, conditional results (`Spec7.1.10`), and `from` (`Spec12.2.7`) all work the same as for synchronous functions: `n, err := await c.Read(buf[:])`.

### 3.3 Where `await` May Appear

- Only inside the body of an `async` function (including `async` function literals). It is not allowed inside a **synchronous** function literal within an `async` function body, even if immediately invoked: suspension suspends the `async` function's frame, whereas a synchronous literal's call runs on the thread's stack.
- Its operand (after stripping parentheses) must be a call: a call to an `async` function (3.2), or a synchronous call returning an **awaitable** value (3.9). `await x` (where `x` is a variable) is a compile-time error: there are no future values, so a variable cannot hold an in-progress call.
- It may appear in any expression position: conditions, the right-hand side of `&&`, `||`, or `??`, composite literal elements, and arguments. `if !await kv.Get(…) || !await kv.Get(…)` is valid. Evaluation remains strictly left-to-right (`Spec1.1.2`); `&&`, `||`, and `??` short-circuit as usual, so if the right-hand side is not evaluated, it does not suspend.
- It cannot appear in: operands of `defer` or deferred function literals (deferred calls run at return points and on cancellation, where further suspension is impossible, 3.7); constant expressions or conditions of `const if`, `const switch`, or `const for` (`Spec25`); initializers of package-level variables.
- A **suspension point** is the moment `await` evaluates its call. A single `await` may suspend zero times (if the callee completes without waiting), once, or multiple times.

### 3.4 `async` Function Types

`async func(A) R` may appear in the same positions as `Spec19.2.1`: callback parameters, type arguments to `Box`, type declarations, and `?` callback parameters.

- **Callback parameters** `f async func(A) R`: as in `Spec19.2.2`, exclusive and cannot be stored. Calling it requires `await f(a)`; it can also be passed as an argument to another `async` callback parameter.
- **Boxed** `Box[async func(A) R]`: as in `Spec19.2.3`. `new(move async func(…) {…})`, captureless `async` literals, and named `async` functions can be boxed (boxing requires `Owned`, `Spec19.2.3`). Calling it requires `await b(a)` and may be done multiple times. Captures of `move async func` are read-only inside its body (`Spec19.2.4`). Constraint suffixes follow `Spec24.2.8`: `Box[async func() & Sendable]` requires transferable captures.
- Synchronous and asynchronous functions are not interchangeable: an `async func` value cannot be passed to a `func` parameter, or vice versa. To use one in a synchronous callback, go through an executor (3.8).
- When `await`ing through a callback parameter or a boxed function, the callee's frame size is unknown at compile time and **is allocated on the heap**, freed when the call completes or is cancelled. This is the only implicit allocation in `async`; directly `await`ing a named `async` function does not allocate.

### 3.5 Frames: Local Variables and Borrows Across Suspension Points

- Each call to an `async` function has a **frame**. Local variables, parameters, temporaries, and deferred-call snapshots (`Spec20.2.5`) that are still needed after some suspension point are placed in the frame; everything else may reside on the thread's stack. What goes into the frame is an implementation detail and not observable.
- The frame of a directly `await`ed named `async` function is inlined into the caller's frame (except as noted in 3.4). Therefore, **direct or indirect recursion of `async` functions is a compile-time error**: the frame would be infinite. The diagnostic identifies the cycle and suggests calling through a boxed function: `w := new(walk)` followed by `await w(n.left)`, where the callee's frame is on the heap (3.4), breaking the cycle. The compiler does not box automatically: heap allocations must be visible in source (`Spec0.2.4`). Generic `async` functions are checked for cycles at instantiation (when frame sizes become known); since packages cannot import each other cyclically, cycles only occur within a single package.
- **Frames do not move.** A frame lives either inside its caller's frame or in memory allocated by `future.New` (3.8) until the call completes or is cancelled. Consequently:
  - Borrows across suspension points are checked by ordinary rules, with lifetimes computed to their last use per `Spec12.2.3`. Borrowing a local variable in the same frame across an `await` (`id := buf[lo:hi]` followed by `await`) is valid;
  - No `Pin`-like concept is needed, and there is no rule about "self-referential frames cannot move" for users to worry about.
- **Other code cannot access the frame while suspended.** Other tasks on the same thread may run during suspension, but they cannot obtain places inside this frame: borrows can only enter via parameters and exit via returns (`Spec12`), and the only things visible to other tasks are shared handles (`rc.Rc`, `sync.Mutex`), which can only hold borrow-free values (`Spec11.1.5`). Concurrent mutations through shared handles are checked at runtime by `cell.RefCell`, just like reentrancy in synchronous code.
- Suspension and resumption happen on the same thread (3.10), so items in a frame need not be `Sendable`: `rc.Rc` and `cell.RefCell` can be used as usual in `async` functions.

### 3.6 Things That Cannot Stay Alive Across Suspension Points

- Keeping a `cell.RefCell` borrow guard (result of `Borrow` or `BorrowMut`) alive across a suspension point is a **compile-time error**. If a guard stays alive across a suspension point, another task on the same thread borrowing it would panic, and whether it fails would depend on scheduling order; it is rejected outright here. The diagnostic suggests ending the guard before `await` (per `Spec12.2.3`, guards have `drop` and destruction counts as a use, so they live until the end of their enclosing block; use them as temporaries, place them in an inner block, or take an owned value before `await`).
- `sync.Mutex` is already impossible to hold across `await`: the callback to `m.With(func(v *T) { … })` is synchronous and cannot contain `await` (3.3).
- If other library types need the same restriction in the future, it will be done via an attribute (like 3.11) rather than extending this list.

### 3.7 Cancellation

**Cancelling a task means destroying its frame** (destroying `future.Frame`, 3.8). The effect is: **the call returns at the suspension point where it was suspended**, without a result.

- Starting from the innermost frame, at each layer: registered deferred calls execute in reverse order of registration, and live local variables and temporaries are destroyed per `Spec16.2.2` (ordered together with deferred calls per `Spec20.2.6`); then its caller likewise returns at the `await` waiting on it, all the way out to the task's outermost layer.
- Results are not assigned: the caller receives no result from the cancelled call, and code after the cancelled call does not execute.
- **Checking: every suspension point is treated as a return point** for checking deferred calls per `Spec20.2.5`: deferred borrows must hold at that point, captured variables must not have been moved out, and deferred calls cannot read named results not yet assigned at that point (same as `return _, err`, `Spec7.1.10`).
- Deferred calls and `drop` cannot suspend (3.3), so cancellation completes in a single synchronous execution.
- Cancellation only occurs at suspension points and never interrupts a stretch of synchronous code: code between two suspension points either runs completely or not at all. Code written with `unsafe` must restore its invariants before any suspension point (`Spec29.1.3`).
- Per `Spec16.2.2`, **cancellation is not guaranteed to happen**: an executor may `mem.Forget` a frame. Safe interfaces must not rely on "a task will definitely be cancelled or completed" for memory safety; anything registered outside by a leaf (3.9) can only leak when an executor drops a frame without running `drop`, and must never become a dangling pointer (this is the obligation of leaf and executor authors, 3.9, 3.8).

### 3.8 The Executor Protocol: `future.Task` and `future.Frame`

The following items in package `future` are recognized by the language (`Spec10.1.5`, used by compiler-generated code); everything else is an ordinary library:

| Name | What it is |
|---|---|
| `future.New(f(args)) Task[R]` | Compiler-handled form: `f(args)` must be a call to a named `async` function or method (3.2). Evaluates arguments, allocates `f`'s frame, places arguments inside, and does not start execution |
| `Task[R]` | An unstarted task owning its frame (containing only arguments). Move-only; `Owned`; see below for `Sendable` |
| `(move t Task[R]) Start() Frame[R]` | Pins the task to the current thread so it can be driven thereafter |
| `Frame[R]` | A started task owning its frame. Move-only; `Owned`; **does not satisfy `Sendable` or `Shareable`** |
| `(fr *Frame[R]) Poll(cx *Context) Poll[R]` | Advances to the next suspension point or completion. Calling again after completion panics |
| `Poll[R]` | Enum: `Ready(R)`, `Pending` |
| `Context` | Passed into `Poll` and forwarded by the compiler to each layer of awaited calls and leaves. Constructed with `future.NewContext(w Waker) Context`; a copy is retrieved with `cx.Waker() Waker` |
| `Waker` | Used by leaves to notify "ready to be polled again". Handle, copyable, does not satisfy `Sendable`; constructed by executors via `future.NewWaker(move f Box[func()])` |

- The operand to `future.New` cannot be a call to a callback parameter or a boxed function: the frame size is unknown there, and the function value itself would have to be moved in. Wrap it when needed: `async func run(move b Box[async func() R]) R { return await b() }`, then `future.New(run(move b))`.
- Arguments and the receiver of `future.New` must all satisfy `Owned` (the task outlives the statement), and `R` must satisfy `Owned` (same as `Spec19.2.3` for boxed functions). To hand over a variable, write `move`: `future.New(serve(move conn))`. Methods with pointer receivers cannot be used this way.
  - Arguments may be the expansion of a multi-value call: `future.New(f(g()))`, where `g`'s results become `f`'s arguments in order.
  - Variadic functions cannot be the operand of `future.New`: a `...` parameter is a view into storage created at the call site for that call, and since the task outlives the statement, a borrow would remain in the frame. To pass multiple values, have the function take a `Vec`.
- **When `Task[R]` satisfies `Sendable`:** when all arguments satisfy `Sendable`, the result type of `future.New` carries the `& Sendable` suffix (following `Spec24.2.8` for function types, the suffix is part of the type). An unstarted task's frame contains only its arguments, so it can be handed to another thread; once started (`Frame`), the frame may contain non-sendable local variables, so `Frame` can never be transferred.
- Destroying a `Task` destroys only its arguments; destroying a `Frame` cancels it (3.7), and destroying a completed `Frame` does nothing.
- **`Frame` does not move the frame:** it is an owning pointer to the frame, so moving it, storing it in a `Vec`, or passing it to other functions only moves the pointer. Thus an executor (task table, ready queue, waking) can be written in safe code: `Vec[?future.Frame[struct{}]]` with a ready queue in `rc.Rc[cell.RefCell[…]]`, where `Waker` closures capture the queue handle and task index.
- Frame memory comes from the default allocator. Per-core slab or similar allocation strategies are left for the future (see 7).
- Contract of `Poll` (for executors): when `Pending` is returned, some leaf has retained a copy of the `Waker` in `cx` and will call it later; the executor drives it again after it is called. Violating this contract (never waking) only stalls the task forever and is not a memory error.

### 3.9 Awaitable Values: Leaves

The lowest-level waits (socket readable, timer expiry, another task completing) are not `async` functions, they are **leaves**: a type `L` with a method

```go
func (x *L) Poll(cx *future.Context) future.Poll[R]
```

is **awaitable**, and `await e` (where `e` is a synchronous call returning `L`, 3.3) waits for it to produce an `R`.

- The result of `e` is a temporary placed in the frame, living until that `await` completes or is cancelled (this is the meaning of `Spec16.2.2`'s rule for temporaries here). It may carry borrows and is checked like any temporary: during `await conn.Readable()` (whose result borrows from `conn`), `conn` is borrowed.
- `await` calls `x.Poll(cx)` initially and on each resumption until `Ready(r)`, where `r` is the result of `await`.
- Writing a leaf is safe code: violating the contract (saving a copy of `cx`'s `Waker` before returning `Pending` with a party that will call it when ready) only causes the task to stop advancing. When a leaf value is destroyed (after completion or task cancellation), it must withdraw whatever it registered externally; anything that cannot be withdrawn (since `drop` is not guaranteed to run, 3.7) can only be a `Waker` (a handle that does nothing when called after the task is gone), never a pointer to the frame.
- **A leaf's `drop` is guaranteed to run before its memory is reused.** A leaf value is a temporary of `await`, inaccessible to user code—it cannot be `move`d or passed to `mem.Forget`; frame memory is freed only when the frame is destroyed, and destruction runs all `drop`s in the frame per 3.7; an abandoned frame (`mem.Forget` on a `Frame`) leaks along with its memory and is never reused. This is an exception here to `Spec16.2.2`'s "destruction is not guaranteed to occur", and applies only to leaves. It allows completion-based I/O (such as `io_uring`: lending a buffer in the frame to the kernel, completing only when the kernel finishes writing) to be written as safe leaves: when the task is cancelled, the leaf's `drop` cancels the request and waits for the kernel to release the buffer before the buffer itself is destroyed (since the buffer was declared before the leaf, it is destroyed after). The differing buffer ownership requirements of readiness-based and completion-based I/O thus have a unified answer at the language level.
- Leaves have no special syntax: they are simply ordinary types with such a method.

### 3.10 Threads

- From `Start` onward, all polling of a task happens on the same thread (`Frame` cannot be transferred). Therefore, items in the frame, leaves, and `Waker` need not be `Sendable`.
- To run a task on another thread, pass an unstarted `Task[R] & Sendable` (3.8) or a `Box[async func() R & Sendable]`, and start it on that thread.
- Moving an already-started task to another thread to resume (work stealing) cannot be written in safe language code: `Frame` cannot be transferred. Such an executor can only be written with `unsafe`, with an `unsafe func` entry point (same as `Spec26.1.4` for stackful coroutines).
- Cross-thread waking does not go through `future.Waker` (which is not transferable): another thread wakes an event loop using the loop's own waker, and the executor on that thread forwards it to the task.

### 3.11 Blocking Calls

Calling a thread-blocking function inside an `async` function stalls not only that task, but all tasks on that thread.

- The `@blocking` attribute marks thread-blocking functions (`Spec3.1.2`). In the standard library: `time.Sleep`, blocking reads/writes/dials in `net`, blocking send/receive in `queue`, `thread.Join`, `Parallel`, `sync.WaitGroup.Wait`, file I/O in `os`, etc., maintained alongside the standard library.
- **Directly** calling a `@blocking` function inside an `async` function body is a compile-time error, with a diagnostic suggesting the corresponding async version or offloading to a helper thread via an executor.
- This check is non-transitive: if a synchronous function `g` calls a `@blocking` function, calling `g` from an `async` function does not error (the compiler does not know `g` blocks). `goc vet` can perform transitive checking.
- `sync.Mutex`'s `With` and `Get` are not marked: critical sections are short and lock contention is between threads; marking them would make the most common shared-state patterns impossible to write.

### 3.12 Interaction with Other Rules

| Rule | Inside `async` functions |
|---|---|
| `panic` (`Spec22`) | Same as synchronous code: terminates the entire process without unwinding or cancelling tasks |
| `defer` (`Spec20`) | As usual; execution points include "cancellation" (3.7), and each suspension point counts as a return point when checking |
| Destruction (`Spec16`) | As usual; order on cancellation is in 3.7 |
| Narrowing (`Spec6`), conditional results (`Spec7`), moves (`Spec14`) | As usual along the control-flow graph; suspension points do not invalidate narrowing (nothing else can access places in the frame during suspension, 3.5) |
| Generics (`Spec24`) | `async` generic functions generate frames per instantiation; constraints may include `async` methods (3.1) |
| Evaluation order (`Spec1.1.2`) | As usual; `await` is a call at its position |
| `unsafe` (`Spec29`) | Code between suspension points is never interrupted; tasks may be cancelled at suspension points (3.7), so invariants must be restored before `await` |

### 3.13 Combinators

Without future values, user code cannot assemble "wait for several calls at once". The `future` package provides combinator functions, implemented with `unsafe` behind safe signatures:

```go
async func Join[A, B](a async func() A, b async func() B) (A, B)   // completes when both complete
async func Race[T](a, b async func() T) T                          // result of whichever completes first; the other is cancelled in place (3.7)
```

Three- and four-way versions are `Join3`, `Join4`, `Race3`, `Race4`, with the same shape. `Race` alternates which branch it polls first on each poll: when multiple branches can complete in the same poll, the same branch does not always win.

Timeouts use timers provided by the executor (a library matter), with the same shape as `Race`.

- Safety relies on existing rules: each callback is a separate parameter, checked per `Spec19.2.2` and `Spec12.2.6`. If two literals both mutate the same variable, the call site has two writable borrows of the same place and fails to compile; thus alternating polls of two branches cannot create aliasing.
- Fixed arities only: callbacks cannot be variadic (`Spec19.2.1`). "Spawning one branch per element for `n` elements" would require polling the same callback `n` times interleaved; since callbacks are exclusive, interleaved execution would mean multiple simultaneous writable borrows, which v0.1 does not provide; when needed, spawn `n` tasks with `future.New` and collect their results.
- Implementation obligations (`Spec29.1.3`): child frames are stored inside the combinator's own frame; each poll drives child frames with the current `Context`; `Race` destroys unfinished child frames before returning; when the combinator itself is cancelled, child frames are destroyed with its frame per 3.7. Thus, 3.9's guarantee that "a leaf's `drop` runs before its memory is reused" also holds inside child frames.
- Form for implementations: inside `unsafe(…)`, the operand of `future.New` may also be a call to a **local** `async` function value (a callback parameter or local variable), `unsafe(future.New(a()))`. The resulting task borrows `a`'s captures, bypassing 3.8's `Owned` requirement; the `unsafe` code writing it guarantees the task is destroyed before `a` (previous bullet). Outside `unsafe`, this still errors per 3.8.
- Safe primitives for users to write their own combinators are left for the future (see 7).

## 4. Examples

```go
// Handling a connection: written sequentially, await where waiting on I/O
async func serve(move conn exec.TCPConn, kv *KVConn) {
	defer conn.Close()                      // runs on both normal return and cancellation
	buf := make(Vec[byte], 8192)
	n := 0
	for {
		used, lo, hi := parseRequest(buf[:n])
		if used == 0 {
			r, err := await conn.Read(buf[n:])
			if err != nil || r == 0 {
				return
			}
			n += r
			continue
		}
		id := buf[lo:hi]                    // borrows from buf; still valid across the await below (3.5)
		user, ok := await kv.Get("user:", id)
		if !ok {
			return
		}
		…
	}
}

// Tasks: future.New turns an async call into a task handed to an executor (executor APIs are library-defined, not part of the spec)
// pool is a per-core downstream connection pool: rc.Rc handle, internally using cell.RefCell; each checkout and return is a short synchronous operation
async func acceptLoop(ln *exec.TCPListener, ex *exec.Executor, pool rc.Rc[KVPool]) {
	for {
		conn, err := await ln.Accept()
		if err != nil {
			return
		}
		ex.Spawn(future.New(handle(move conn, pool)))  // copies the handle into the task
	}
}

async func handle(move conn exec.TCPConn, pool rc.Rc[KVPool]) {
	kv := await pool.Get().Checkout()        // checks out a connection owned by this task (pool's guard does not cross await, 3.6)
	await serve(move conn, &kv)              // borrows kv from the task's frame
	pool.Get().Return(move kv)               // skipped on cancellation; kv is destroyed with the frame (3.7)
}

// Invalid examples
ex.Spawn(future.New(serve(move conn, &kv)))  // Error: &kv is a borrow; task arguments must be Owned (3.8)
handle(move conn, pool)               // Error: async call is neither awaited nor the operand of future.New (3.2)
f := fetch(url)                       // Error: same as above; no future values
await x                               // Error: operand is not a call (3.3)
func() { await tick() }()             // Error: cannot await inside a synchronous literal (3.3)
defer await flush()                   // Error (3.3)
g := pool.Get().BorrowMut()           // if pool is rc.Rc[cell.RefCell[…]]
c := await g.Dial()                   // Error: guard g is alive across a suspension point (3.6); see Checkout above for the right pattern
async func walk(n *Node) { await walk(n.left) }   // Error: recursive async function (3.5)
```

## 5. Differences from Go

Go has no `async` or `await`, and no identically shaped syntax. Go achieves the same effect with goroutines plus blocking calls, whereas this language has no `go` (`Spec26`); here the same program is written as `async` functions on a per-core event loop. `async` and `await` are ordinary identifiers in Go, but reserved words here (`Spec2.1.1`).

## 6. Rejected Alternatives

| Alternative | Reason for Rejection |
|---|---|
| Defer until v0.2, providing only event loops and callbacks in v0.1 | v0.1's `net`, `net/http`, and `database/sql` would solidify around blocking APIs, and adding an async API in v0.2 would split the ecosystem into two generations of APIs |
| Rust's approach: calling an `async` function returns a future value that can be stored and combined, with `await` as an operation on values | A future value borrows its arguments, so storing it requires stating who it borrows from and how long it lives; without lifetime parameters, `Spec12.2.9` would treat it as a borrow-containing value that is nearly unusable in structs. Future values would also move, requiring `Pin` for self-referential frames |
| Stackful coroutines (a stack per task, `await` switches stacks) | As explained in `Spec26`, stack sizes, C call stack usage on coroutine stacks, and migration cannot be checked by the language; context-switch overhead and per-task memory are also higher than frames |
| Omit the `await` keyword and implicitly await when calling an `async` function inside an `async` function (Kotlin's `suspend`) | Suspension points would be invisible at call sites, violating `Spec0.2.4`: readers must know where the thread can be yielded and where cancellation can occur |
| Allow `await` only at the top level of statements (`x := await f()`, `await f()`) | Natural expressions (`if !await a() \|\| !await b()`, `await` in composite literals) would all have to be split into temporary variables; the complexity of mid-expression suspension is inside the compiler, and the rules (evaluation order, temporary lifetimes) are already fixed |
| Only destroy locals on cancellation without running `defer`; or omit cancellation in v0.1 | Only destroying locals would skip `defer conn.Close()` on timeout cancellation; adding cancellation after v0.1 would silently change the existing semantics of "code after `await` always runs", violating `Spec0.2.2` |
| Make `RefCell` guards across suspension points a runtime panic only, hinted by `goc vet` | Whether it fails depends on scheduling order—flaky under load and hard to reproduce in unit tests; it can be caught directly at compile time |
| Construct tasks only via `Box[move async func]`, or add prefix syntax `async f(x)` | `move async func`'s captures are read-only (`Spec19.2.4`), so captured variables cannot be moved out, and it would require a "call-once boxed function"; `async f(x)` adds extra syntax so `async` is no longer just a declaration modifier |
| Have the compiler automatically box recursive `async` functions on cycles | Heap allocations would be invisible in source, and changing call graphs could silently move allocations, violating `Spec0.2.4` |
| Support `async` methods in dynamic interfaces as well, or forbid them in both constraints and dynamic interfaces | Forbidding them in both prevents the standard library from expressing static stream abstractions; dynamic interface support requires specifying frame allocation on dynamic calls and interface value transferability, left for later |
| Allow tasks to migrate after starting (`Frame` satisfies `Sendable`) | Every local variable in the frame would have to be sendable, making `rc.Rc` and `cell.RefCell` unusable in `async` functions |
| `async func main()` with a default executor built into the language | Would effectively mandate an executor in the language, violating `Spec26.1.5`; calling a library entry point from `main` suffices |
| Only warn on blocking calls in `goc vet` rather than in the language | Calling `time.Sleep` directly in an `async` function and stalling all tasks on the thread is the most common mistake, and promoting it to a compile error later breaks existing code; catch direct calls at compile time and leave transitive checking to `goc vet` |
| Provide safe primitives in v0.1 for users to write their own combinators | Requires separate rules for child frames borrowing callbacks; provide fixed-arity `Join` and `Race` in the standard library first, and leave safe primitives for later |

## 7. Forward Compatibility

Can be added later without breaking existing code:

- `async` methods in dynamic interfaces (requires specifying frame allocation on dynamic calls, like boxed calls in 3.4, and whether such interface values are sendable)
- Un-awaited `async` calls as values (future values), provided borrow rules can be given; and safe primitives for writing combinators (placing multiple child frames in the caller's frame and polling them together)
- `async` iteration (such as `for x := range await …`)
- Frame allocator parameters (per-core slabs), `meta.FrameSize`
- Relaxing or extending the cross-suspension guard restriction (3.6) to other types (via an attribute)
- Moving transitive `@blocking` checking into the language
- A transferable version of `Waker` (waking tasks directly across threads)

Frozen upon release:

- Semantics without future values: `async` calls can only be `await`ed or passed to `future.New`
- `await` is a prefix unary operator whose operand is a call
- Frames do not move, suspension and resumption happen on the same thread, and started tasks cannot be transferred
- Frame memory is freed only on destruction, and a leaf's `drop` always runs before its memory is reused (3.9)
- Cancellation returns at the suspension point: deferred calls and destructors run as usual
- The language includes no executor

## 8. Implementation Gaps

There are currently no known implementation gaps. Implemented and verified:

- 3.4, 3.5: when directly `await`ing a named `async` function, the callee's frame is placed inside the caller's frame regardless of optimization level (the `-O0` pipeline likewise runs frame elision after coroutine splitting); method expressions `T.M` on `async` methods are `async` function values with the receiver first (method values `x.M` are compile-time errors per `Spec19.2.6`, same as synchronous methods); type inference for generic functions works through `unsafe.Ptr[G[T]]`.
- 3.7: on cancellation, arguments already evaluated before `await` in the same statement (including those passed by `move`) and fields already evaluated in composite literals are destroyed.
- 3.8, 3.10: when all arguments satisfy `Sendable`, `future.New` returns `Task[R] & Sendable`, which can be handed to another thread to start; it is also a `Task[R]`. Arguments may be the expansion of a multi-value call; variadic functions cannot be the operand (`...` parameters are borrowed views).
- 3.9: a leaf's result is a single type `R` (`Poll[R]`); returning multiple values uses a struct or a wrapper `async` function, which is part of the rule itself.
- 3.13: `Join3`, `Join4`, `Race3`, `Race4`; `Race` alternates which branch it polls first on each poll.
- Debugging: under `-debug`, when stopped after a suspension point, the debugger can inspect parameters and local variables in the frame (`__coro_frame` and each name).
