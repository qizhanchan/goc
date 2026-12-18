# Spec20. `defer`

`defer` is written identically to Go, so it must obey the "same syntax, same semantics" principle: any `defer` that compiles behaves the same as in Go; forms that cannot achieve the same behavior are compile-time errors. There are two exceptions that cannot be caught as errors: deferred calls do not execute on panic (see 2.7), and a called method may internally replace a segment along the path of a deferred place (see 2.4).

## 1. Syntax

```
DeferStmt = "defer" ( CallExpr | "unsafe" "(" CallExpr ")" ) .
```

## 2. Rules

### 2.1 Placement

`defer` may only appear directly in the outermost block of a function body (the body of a function declaration, method, or function literal).
Writing it inside a branch of `if`, `for`, `switch`, a bare block `{ }`, `const if`, or `const for` is a compile-time error.

- In this position, "the enclosing block ends" and "the function returns" (Go) are the exact same moment, so there is no difference between the two semantics.
- A `defer` statement must not lie on any cycle in the function's control-flow graph: a backward `goto` jumping to before a `defer` and later reaching that `defer` again is a compile-time error.
  Therefore, each `defer` executes at most once per call, and registration requires no allocation (`Spec0.5.1`). This rule also covers any control-flow constructs that may be added in the future.
- A forward `goto` skipping over a `defer` is valid: on that path it is not registered (see 2.6 "only registered ones execute").
- To clean up on every iteration of a loop, wrap the body in a function literal, just as in Go, with the same meaning:

  ```go
  for _, name := range names {
  	func() {
  		mu.Lock()
  		defer mu.Unlock()
  		process(name)
  	}()
  }
  ```

### 2.2 Form

`defer` must be followed by a call:

- A function call, method call, call to a function value, or call to a function literal.
- Among built-in functions, only `panic`, `delete`, and `copy` are allowed.
- It may be wrapped in `unsafe(…)`: `defer unsafe(cfree(p))`.
- Non-calls (`defer f`, `defer func() { … }`), parenthesized calls (`defer (f())`), and type conversions are compile-time errors.
- The result of the call is discarded.

### 2.3 Registration: What Happens When the `defer` Statement Executes

Operands are handled according to how they are passed. "Operands" include arguments and the method receiver.

| Operand | At the `defer` statement | When the deferred call executes |
|---|---|---|
| Called function value (function name, function-value expression) | Evaluated and saved | Called |
| Value operand of a copyable type (including value receiver) | Evaluated and copied to obtain a snapshot | Uses the snapshot |
| Argument to a `move` parameter | Evaluated; move-only types are moved here (written `move x`), after which the original variable cannot be used | Uses the saved value |
| Receiver of a pointer-receiver method, or explicit `&x` | Not evaluated; only requires `x` to be a stable place (see 2.4) | Borrows `x` at this time |
| Variable of type `*T` or `[]T` (exclusive borrow) | Not evaluated; requires it to be a stable place | Reborrows at this time |
| Function literal | Creates the closure; captures of `move func` are copied or moved here (`Spec19.2.4`) | Called; variables captured by reference are borrowed at this time (see 2.5) |

The following operands cannot match Go's behavior and are compile-time errors, with a diagnostic suggesting rewriting as `defer func() { … }()`:

- Value operands of a move-only type (not an argument to a `move` parameter): Go copies a snapshot here, which cannot be copied here. This includes value-receiver methods called on a move-only type.
- Implicit borrows and view conversions: `Vec` to `[]const T`, implicit borrowing of a value as `*const T` (`Spec13.1.5`), and `x[:]`. Go saves a snapshot of the slice header here.
- Borrows of places that are not stable (see 2.4).

### 2.4 Stable Places

A stable place is a local variable name or parameter name, followed by zero or more field selections (which may auto-dereference through pointers or `Box`).
Indexing `v[i]`, map elements `m[k]`, slice expressions, and results of function calls are not stable places.

**The deferred place at execution time is the same one as at registration time.** From the `defer` statement to every return point reachable through it, no segment along the path of the deferred place (the root variable and every level of field) may be replaced as a whole:

- It cannot be assigned to (including `op=`, multiple assignment, swap assignment in `Spec14.1.3`, and take-and-write-back in `Spec14.1.4`);
- It cannot be moved out of (appearing in a `move` expression, `Spec14.1.1`).

Because `defer` only appears in the outermost block of a function body and cannot lie on a control-flow cycle (see 2.1), this check proceeds in source order within the outer function body, matching by syntactic path (such as `c`, `c.conn`) without tracking aliases.

Mutating the interior of the object is allowed as usual: calling its methods (`f.Read(…)`) or assigning to deeper fields outside the path. Those still modify the same object.

Thus, "taking the address at `defer`" (Go) and "taking the address at execution time" (here) refer to the same object:

```go
defer f.Close()            // OK: f is a local variable
n, err := f.Read(buf[:])   // OK: mutates the same object
f, err = os.Open(b)        // Error: f is assigned as a whole. In Go f is *File and the old one is closed on return; here the new one would be closed
defer c.conn.Close()       // OK: c is a pointer parameter
c.conn = dial()            // Error: c.conn is assigned as a whole; reassigning c is also an error
defer release(&buf)        // OK
defer conns[i].Close()     // Error: indexing. Write defer func() { conns[i].Close() }(), or take c := &conns[i] first
defer show(v)              // Error: v is a Vec, implicitly converted to a view (2.3)
```

Variables captured by reference (outer variables used inside `defer func() { … }()`) are not subject to this restriction: Go's closures also read the variable at execution time, so assigning to it in between shows the new value on both sides. Moving it out is still an error (see 2.5).

**Difference that cannot be caught.** A called function or method may internally replace a segment along the path: calling `c.Reconnect()` after `defer c.conn.Close()`, where `Reconnect` assigns a new connection to `c.conn`; similarly `mem.Replace(&c.conn, d)` or `mem.Take(&c.conn)` (which are ordinary library functions, `Spec14.1.5`). Go closes the old connection, whereas here the new connection is closed. The replacement is not visible at the call site; blocking it would require forbidding any `*T` method call on prefixes of the path after `defer`, which would outlaw even the most common pattern `c.handle()`. This is the second "same syntax, different semantics" exception acknowledged by this spec.

### 2.5 Checking: Treated as Written at Each Return Point

A deferred call is checked in two halves.

**Registration, at the `defer` statement.** Evaluate the called function value; evaluate copyable value operands to obtain snapshots; move `move` arguments; evaluate function literals, copying or moving `move func` captures here. These are ordinary operations at the `defer` site and are checked as usual.

**Execution, at return points.** For every path that passes through this `defer` statement and reaches a return point (a `return` statement, or falling off the end of the function body), at that return point—after results have been stored—check the call in reverse order of registration as if it were an ordinary call written there:

- **Snapshots** are hidden local variables: initialized at `defer`, used at the return point. By `Spec12.2.3`, any borrow carried by a snapshot remains alive from the `defer` statement until the return point.
- **Deferred places** (those marked "borrows at this time" or "reborrows at this time" in the table in 2.3) and **variables captured by reference** are borrowed only at the return point; the body of a function literal is treated as executing at the return point (an exception to `Spec12.2.8`).
- What is checked at that point is the same as if the call were literally written there:
  1. **Borrow conflicts**: any borrow still alive at that point that conflicts with it is an error, including borrows carried by the `return` results (see 2.6).
  2. **Moves**: deferred places and captured variables must not have been moved out by that point (`Spec14.1.1`).
  3. **Definite assignment**: variables and named results read or borrowed by the deferred call must already be assigned there. Named results left unassigned by `return _, err` or a bare `return` (`Spec7.1.10`) cannot be touched by the deferred call.
  4. **Narrowing**: the call must be valid there with the same types as at the `defer` site and resolve to the same method (`Spec6.2.4`). As usual, the body of a function literal does not inherit outer narrowing (except as `Spec6.2.4` item 5 allows).
  5. **Conditional results**: unconfirmed conditional result variables (`Spec7.1.10`) cannot be used there.
- Deferred calls and local variable destruction are ordered together as specified in 2.6 and checked in that order.

Thus, between registration and execution, those places may be used and modified as usual:

```go
f, err := os.Open(path)
if err != nil {
	return err
}
defer f.Close()
n, err := f.Read(buf[:])   // OK: Close's borrow does not happen until the function returns
```

The following fail at the return point and are compile-time errors:

```go
func (c *Cache) First() *const Entry {
	defer c.Compact()        // Error: the result borrows c, and Compact needs a writable borrow of c (Rule 1)
	return &c.entries[0]
}

defer f.Close()
consume(move f)            // Error: f has been moved out by the return (Rule 2; also forbidden by 2.4)

var s []const int = v[:]
defer show(s)              // Snapshot carries a borrow of v, alive until the return point
v = append(v, x)           // Error: v is read-only borrowed (Rule 1)

if u.Manager == nil {
	return
}
defer u.Manager.Close()    // Here u.Manager is narrowed
u.Manager = nil            // Error: a segment on the path is assigned as a whole (2.4); even without 2.4, narrowing does not hold at the return point (Rule 4)

func open() (f File, err error) {
	defer func() { log(f.Fd()) }()
	…
	return _, err            // Error: f has no value on this path, and the deferred call reads it (Rule 3)
}
```

### 2.6 Execution

- **Timing**: when the function body reaches its end normally, or when `return` executes. `return` first evaluates the results and stores them into the result locations, then executes the deferred calls, and finally returns.
  `async` functions have a third case: the task is cancelled at a suspension point (`Spec27.3.7`), in which case no results are stored and deferred calls execute directly. Therefore, the check in 2.5 also treats every suspension point in an `async` function as a return point, where named results are treated as unassigned (same as `return _, err`). Deferred calls cannot `await` (`Spec27.3.3`).
- **Order**: only registered deferred calls (whose `defer` statement was executed) run, in reverse order of registration.
- Deferred calls may read and write named results (same as Go).
- Deferred calls and local variable destruction are queued together in reverse order: a deferred call runs before the destruction of variables declared before it, and after the destruction of variables declared after it.

### 2.7 Cases Where Deferred Calls Do Not Execute

- **panic**: after printing the message, the process terminates with exit code 2 without unwinding the stack, and deferred calls do not execute (`Spec22.1.1`, `Spec22.1.2`). There is no `recover`.
  The standard output buffer is flushed only if no other code is using it at that moment; otherwise it is discarded (`Spec22.1.2`).
  This is the only case where goc has the same syntax as Go with different semantics and cannot report a compile error: Go executes deferred calls on panic.
  Code that relies on "clean up even on panic" (deleting temporary files, writing log footers) must be arranged differently.
  No unwinding is a language guarantee and will not be changed to unwinding in the future (`Spec16.2.2`, `Spec22.1.5`).
- `os.Exit`, or process termination by signal: deferred calls do not execute (same as Go). See `Spec22.1.7` for the steps when `os.Exit` terminates the process. When `main` returns normally, its own deferred calls execute as usual.

### 2.8 Summary of Differences from Go

| Construct | Go | goc |
|---|---|---|
| `defer` in the outermost block of a function body | Executes on function return | Same |
| `defer` inside a loop body or `if` | Queued until function return | Compile-time error (2.1) |
| `defer f(x)`, `x` copyable | `x` evaluated at `defer` | Same |
| `defer f(v)`, `v` is a slice or move-only value | Saves a snapshot | Compile-time error (2.3) |
| Continuing to use `f` after `defer f.Close()` | Allowed | Allowed (2.5) |
| Deferred call modifying named results | Allowed | Allowed |
| Whole assignment to or moving `f` after `defer f.Close()` | Closes the original one | Compile-time error (2.4) |
| Called method internally replaces `c.conn` after `defer c.conn.Close()` | Closes the old one | Closes the new one; cannot be caught as an error (2.4) |
| Backward `goto` across `defer` | Registers once per pass | Compile-time error (2.1) |
| On panic | Executes deferred calls; can `recover` | Does not execute; process terminates (2.7) |

## 3. Rejected Alternatives

| Alternative | Reason for Rejection |
|---|---|
| Execute `defer` at the end of its enclosing block (or only reject `defer` as the last statement of a nested block) | `if err == nil { defer f.Close() }` would close the file at the end of the `if`, causing subsequent reads to fail at runtime; `defer` in loops would also differ from Go. Both silently change semantics |
| Go's function-level semantics, also allowed in nested blocks | A deferred call could outlive block-local variables it borrows; dynamic registration in loops would require implicit allocation (`Spec0.5.1`) |
| Also evaluate borrows at `defer` and hold them until execution | `f` could no longer be used after `defer f.Close()`, breaking the most common idiom |
| Only check borrow conflicts at return points | Other facts relied upon by the deferred call would go unchecked at execution time: closing after move, dangling views in snapshots, calling methods on `nil` after narrowing is invalidated, reading unassigned named results—all would compile |
| Only restrict dereferenced pointer variables and `Box` variables along the path | When a root variable or a value-type field is assigned as a whole, the closed object differs from Go with no diagnostic (see the `f` and `c.conn` examples in 2.4) |
| Forbid calling `*T` methods on prefixes of the deferred place after `defer` to also block internal replacements | Even `defer c.conn.Close()` followed by `c.handle()` could not be written |
| Register on every pass when `goto` crosses `defer` as in Go; or only specifically forbid backward `goto` across `defer` | An unbounded number of registrations requires implicit allocation (`Spec0.5.1`); forbidding cycles in the control-flow graph (2.1) also covers any future control-flow constructs |
| Defer all borrows until execution without restricting places | `defer show(v)` or `defer conns[i].Close()` when `v` or `i` is modified in between would produce different results from Go with no diagnostic |

## 4. Forward Compatibility

Forbidden in v0.1, can be relaxed later without breaking existing code:

- `defer` in nested blocks (to be decided later whether it is block-scoped or another form)
- Move-only values and views as operands to deferred calls
- Borrows of unstable places
- Reading unassigned named results inside a deferred function literal after confirming via `err == nil` (mirroring caller-side confirmation in `Spec7.1.10`)
- Isolated spawn entry points: panic only terminates that thread; it likewise does not execute deferred calls on that thread (`Spec22.3`)

Frozen upon release:

- `defer` in the outermost block of a function body executes on function return, in reverse order
- Copyable operands are evaluated at `defer`
- Deferred calls can modify named results
- Panic does not execute deferred calls, and will not in the future
- Deferred calls are checked as if written at each return point (2.5)
- `defer` cannot lie on a cycle in the control-flow graph (2.1)

## 5. Gaps Not Covered by This Spec

Types that own resources such as files or connections can clean up automatically via user-defined destruction (`drop` declarations in `Spec16`), removing the need to manually write `defer x.Close()`. Standard library types that do not yet define `drop` (such as `os.File`) and ad-hoc cleanup logic unsuitable for destructors still use `defer`.

## 6. Implementation Gaps

There are currently no known implementation gaps. Return-point checking of deferred calls covers all rules in 2.5: borrow conflicts and moves (Rules 1 and 2, borrow checking), definite assignment (Rule 3: named results left empty by `return _, err` and unassigned results cannot be used by deferred calls), narrowing (Rule 4: narrowing used at `defer` must hold at every return point and at the end of the function body), and conditional results (Rule 5: conditional results read by a deferred function literal must be confirmed at the return point).
