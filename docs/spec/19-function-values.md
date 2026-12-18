# Spec19. Function Values: Callbacks, Boxed Functions, and Captures

Function values have only two uses, each with its own syntax:

| Use | Syntax | What it can do |
|---|---|---|
| **Callback**: borrowed for a call | Parameter `f func(A) R` | Call it, or pass it down as another callback. Cannot be stored or returned |
| **Boxed function**: owned | `Box[func(A) R]` | Store in fields and containers, return, send to other threads, call |

There is only one function type `func(A) R`—no distinction between "read-only call", "writable call", and "once-only call".
That simplicity is bought with four restrictions: callbacks cannot be stored; callbacks are exclusive, so only one place can call one at a time; function values cannot take another callback as a parameter;
and captures of `move func` are read-only inside the body. All four are compile errors and can be relaxed later.

## 1. Syntax

```
FunctionType = "func" Signature [ ConstraintSuffix ] .
FunctionLit  = [ "move" ] "func" Signature FunctionBody .
```

When the token `move` is immediately followed by `func`, it is always the capture modifier here, not a `move` expression (`Spec14.1.2`): `move func() { … }()` immediately calls a by-value-capturing literal.

`Signature` includes the `move` modifier of each parameter (`Spec15.2.5`) and whether it is variadic. See `Spec24.2.8` for `ConstraintSuffix`.
`from` cannot be written in function types; result borrows follow the elision rules (`Spec12.2.7`). A function type whose origins cannot be determined by the elision rules
(a result carries borrows and more than one parameter carries borrows) is a compile error.

## 2. Rules

### 2.1 Where Function Types Can Appear

A bare function type is not a value type (same as `Spec23.2.2`). It may appear only in the positions in the table below. A function type may carry `async` (`async func(A) R`, `Spec27.3.4`),
appearing in the same positions; `async` and synchronous function types are distinct types and cannot substitute for each other.

| Position | Syntax | Meaning |
|---|---|---|
| Parameter type | `f func(A) R`, `f ?func(A) R` | Callback (see 2.2). `?` means optional; call after narrowing |
| Type argument to `Box` | `Box[func(A) R]` | Boxed function (see 2.3): an ordinary type usable in any type position |
| Type declaration | `type Handler func(Req) Resp` | Names a function type for use in the two positions above. Cannot declare methods on it in v0.1 |
| Type arguments to two `unsafe` types | `unsafe.Ptr[func(A) R]`, `unsafe.Closure[func(A) R]` | C function pointers and raw function values (`Spec31.1.1`, `Spec31.1.5`) |

All other positions are compile errors: fields `h func(Req)`, local variables `var f func()`, results `func mk() func() int`, `Vec[func()]`, `map[string]func()`,
`*func()`, `*const func()`, constraints `[F func()]`, and variadics `fs ...func()`. Diagnostics suggest writing `Box[func(…)]`.

- Function types are not comparable and have no zero value (`Spec7.1.1`, `Spec7.1.2`).
- Type identity is structural (same as Go); each parameter's `move` modifier in the signature is part of the signature.
- **A function type's parameters cannot contain callbacks**: `func(g func())` is invalid as a function type (see item 2 of 2.5). Parameters may contain `Box[func(…)]`.

### 2.2 Callbacks

A callback parameter `f func(A) R` can only be used in the function body to:

- Call it: `f(args)`;
- Pass it as an argument to another callback parameter;
- Capture it by reference in a function literal inside the body (that literal can therefore also only be used as a callback).

It cannot be: assigned to a variable or field, put in a container, returned, boxed in `Box`, or carried out by a `move func` capture.

**Callbacks are exclusive.** A callback parameter is an exclusive borrow of a function value, following the same rules as `*T` (`Spec11.1.1`):

- Calling it or passing it to another callback parameter is a reborrow: the current function cannot use it during that call, and regains it afterward.
- The same callback cannot be passed to two parameters in the same call: `g(f, f)` is a compile error.
- Handing it to a `move` callback parameter (see below) must write `move f`, after which `f` is unusable.
- Local variables bound to function literals (see 2.4) behave the same way: passing as a callback argument is a reborrow; handing to a `move` parameter or `new` writes `move f`.

Rationale: a closure capturing by reference can mutate outer variables, so it is effectively a writable borrow. Being callable from two places at once would mean two writable borrows.

Arguments that can be passed to a callback parameter:

| Argument | Condition |
|---|---|
| Function literals `func(…) {…}`, `move func(…) {…}` | Identical signature |
| Local variable bound to a function literal (see 2.4) | Same; borrowed, variable remains usable afterward |
| Named functions `f`, `pkg.F`, method expressions `T.M` | Same (including identical borrow origins, or narrower such as `from *p`, `Spec15.2.5`), and its own signature has no callback parameters |
| Another callback parameter | Same |
| Value of type `Box[func(A) R]` | Implicitly borrows the inner function |

The argument is borrowed for the duration of the call and released when it ends: a callback cannot be retained, so any borrows it captures are guaranteed to be unused when the call finishes.

The sole exception is a method's `move f func(A) R` parameter (`Spec15.2.2`): it means the receiver will retain the callback,
and any borrows captured by the callback are considered held by the receiver until the receiver's lifetime ends. Library entry points that register callbacks use this (event tables, deferred-execution queues);
the code that stores the callback in the library is implemented with `unsafe` (`unsafe.Closure` in `Spec31.1.5`), as safe code has nowhere to store a callback.

- When the argument is a literal, write it directly; when it is a callback parameter or a local variable bound to a literal, write `move f`, after which it cannot be called again.
  Thus a callback can be retained at most once, and the party retaining it is the only one that can call it thereafter.
- On the caller side, checked per `Spec15.2.4`: if the lifetime of the object pointed to by the receiver is unknown, it is a compile error, with no exceptions for any library types.
  How concurrency entry points accept closures is in `Spec26.1.3`.

```go
func twice(f func()) {
	var q Deferred       // library type: Later retains the callback, Run calls it
	q.Later(move f)
	f()                  // Error: f has been handed to q
	q.Run()
}
```

### 2.3 Boxed Functions

`Box[func(A) R]` owns a function value and is an ordinary move-only value (`Spec10.1.1`).

- Obtaining one: `new(e)`, where `e` is a function literal, a local variable bound to a literal (write `move f`), a named function or method expression,
  or a method's `move` callback parameter (write `new(move f)`: the receiver is retaining it, 2.2). When the last of these lacks `& Owned` on its type,
  the boxed result also does not satisfy `Owned`: whatever the callback borrows remains borrowed along with the receiver (`Spec15.2.4`).
  The resulting `Box[closure type]` converts implicitly to `Box[func(A) R]` in assignable contexts (same as `Spec23.2.5`), provided that:
  the closure type satisfies `Owned` (it borrows nothing) and the signatures match. Boxing a named function does not allocate.
- Calling: `b(args)`, allowed along any path (including read-only paths).
- `Box[func() & Sendable]` with constraint suffixes is additionally checked per `Spec24.2.8`.
- v0.1 does not support shared-ownership function values (`rc.Rc[func()]`), same as `Spec23.2.1`.

### 2.4 Function Literals and Captures

Each function literal has a unique, unnameable type (its closure type), whose value is its captures. A literal may appear in only three places:

1. Directly as a callback argument or as the argument to `new(…)`;
2. Immediately invoked: `func() {…}()`, `defer func() {…}()`, `move func() {…}()`;
3. Initializing a local variable: `f := func(x int) int {…}`. This variable can only be called, passed as a callback argument (reborrowed),
   or handed to `new` or a `move` callback parameter via `move f`. It cannot be reassigned or copied.

Literals may be `async` (`async func(…) {…}`, `move async func(…) {…}`, `Spec27.3.4`), with the same capture rules below.

**Capture mode** is determined by whether `move` precedes the literal, applying uniformly to every outer local variable (including parameters) it uses:

| | `func(…) {…}` | `move func(…) {…}` |
|---|---|---|
| What is captured | A borrow of the place: read-only if the body only reads it, writable if it modifies it | The variable's value: copyable ones are copied in, move-only ones are moved in (`move` on the literal is the marker for this move) |
| Captures inside the body | Can be read and modified (modifying the outer variable) | **Read-only**. Cannot be assigned, writably borrowed, have pointer-receiver methods called on them, or be `move`d out |
| Outer variable | Borrowed per `Spec12.2.1` while the closure is alive | Move-only ones are unusable from then on |
| Whether `Owned` | No when it has captures | Yes when all captured values satisfy `Owned` |
| Uses | Callbacks, immediate invocation | Boxing; can also serve as a callback |

- When a `move func` needs mutable state, capture an internally mutable type (`cell.Cell`, `cell.RefCell`, atomic types, `sync.Mutex`); mutating through them does not count as mutating the capture.
- **Immediately invoked literals** (item 2 above) are exempt from the "read-only" restriction: they execute only once and have no other entry point.
  `move func() { serve(move conn) }()` can move captured `conn` into `serve`.
- By-reference capture operates at the granularity of **field paths**: if the body only uses `x.f.g` (paths as in `Spec14.1.1`: no indexing; auto-dereferencing through pointers and `Box`),
  only `x.f.g` is borrowed, without blocking concurrent use of other fields of `x`. Multiple paths into the same variable are borrowed separately; when one is a prefix of another, the shorter one is taken.
  `slices.SortFunc(s.items[:], func(a, b Item) int { return cmp.Compare(s.weights[a.id], s.weights[b.id]) })`
  can therefore be written: the literal read-only borrows `s.weights`, while the argument writably borrows `s.items`.
- Capturing in `move func` still operates on whole variables: even if the body only uses `x.f`, the whole `x` is copied or moved in.
- A value parameter of a move-only type is a read-only borrow and cannot be moved into `move func`: compile error.
- Package-level variables and functions are not captures and are accessed directly. Captured variables lose their narrowing inside the body, unless the variable never changes after its declaration or the capture is a copy (`Spec6.2.4` item 5).
- A literal cannot refer to itself inside its own body: closures cannot be recursive.

### 2.5 Why This Is Safe

A closure capturing by reference can modify outer variables (`total += x`, `out = append(out, x)`). Borrow checking guarantees nothing else can touch those variables while it is alive;
the sole remaining danger is **being called again while it is already executing**: the outer invocation is iterating over `v` while the inner one appends to `v`.
Together, the following four rules ensure that a closure cannot obtain a handle to itself while executing:

1. **Callbacks cannot be stored** (2.2). There are no callbacks in data, so a closure cannot find itself through data it captures or receives.
2. **Function values do not take callback parameters** (2.1). Thus a closure cannot be passed as an argument to itself, or to another closure that might call it.
3. **Captures can only point to earlier things**. Variables captured by a closure are declared before it; any other closure it captures likewise cannot capture it back.
4. **Callbacks are exclusive** (2.2). Rule 1 has one exception: a method's `move` callback parameter can retain a callback (`q.Later`).
   The retained callback has been taken away from the party that handed it over, so it cannot happen that "the retaining object is calling it while the handing-over function also calls it directly";
   nor can the same callback be retained by two objects. Nobody outside the retaining object has access to that closure or can touch the variables it writably captures
   (those variables are borrowed by the retaining object). When a library calls a callback on another thread, constraint suffixes govern the captures (`Spec24.2.8`, `Spec26.1.3`).

Boxed functions can be stored and called from multiple places, so they cannot have mutable captures ("read-only" in 2.4):
reentering a read-only closure is harmless, and reentering while mutating through `cell.RefCell` panics at runtime rather than causing a memory error.

### 2.6 Method Values

`x.M` without a call (a method value) is a compile error in v0.1; the diagnostic suggests writing a literal: `func(a A) R { return x.M(a) }`.
Method expressions `T.M` capture nothing and work as usual.

## 3. Examples

```go
func each(xs []const int, f func(int))             // callback
func sortBy(xs []int, less func(a, b int) bool)

total := 0
each(xs, func(x int) { total += x })               // same as Go: closure mutates outer total
sortBy(xs, func(a, b int) bool { return a < b })

type Server struct {
	routes map[string]Box[func(Req) Resp]          // boxed function
}

srv.routes["/"] = new(home)                        // named function, does not allocate
limit := cfg.Limit
srv.routes["/list"] = new(move func(r Req) Resp { return list(r, limit) })

func counter() Box[func() int] {
	n := cell.New(0)                               // mutable state placed in Cell
	return new(move func() int { n.Set(n.Get() + 1); return n.Get() })
}

conn := accept()
move func() { serve(move conn) }()                 // immediate invocation: can move captures out

func (s *Server) Handle(path string, h func(Req) Resp) {
	s.routes[path] = new(h)                        // Error: callbacks cannot be stored; write parameter as move h Box[func(Req) Resp]
}
```

## 4. Differences from Go

| Form | Go | Here |
|---|---|---|
| Parameter `f func(int)`, argument is a literal or function name | Allowed | Same |
| Closure mutating outer variable `func() { n++ }` | Allowed | Same (capture by reference) |
| Type of field, variable, result, or container element is `func(…)` | Allowed | Compile error; write `Box[func(…)]` |
| Storing a function from a parameter | Allowed | Compile error; change parameter type to `Box[func(…)]` |
| Returning a closure that captures local variables | Variables escape to the heap | Compile error; write `new(move func…)`, put state in `cell.Cell` |
| Function types taking callbacks like `func(yield func(T) bool)` | Allowed | Compile error (2.1); see `Spec21.2.6` for iteration |
| Recursive closures, method values `x.M`, `f == nil` | Allowed | Compile error |

Every difference is a compile error. The first two rows are the most common patterns and are identical to Go.

## 5. Rejected Alternatives

| Alternative | Reason for rejection |
|---|---|
| Three function types `func`, `func*`, `move func` corresponding to read-only, exclusive, and once-only calls (Rust's `Fn`/`FnMut`/`FnOnce`) | Designed for "callbacks can be freely passed and stored", whose heaviest use case was callback-based iteration. Once callback-based iteration is removed, function types taking callbacks are no longer needed, reentrancy can be blocked by the simple rules above, and we avoid splitting calling modes into three types, four literal forms, a ten-row conversion table, and extra markers on common code (`func*(x int) { total += x }`) |
| Reference-counted handle function values that can be copied and share captures (like Go's semantics) | Unsound: a closure iterating over `v` could reenter itself via another copy stored in a `Cell`, appending to `v` and leaving the outer call reading freed memory; a capture-consuming closure could be called twice and segfault |
| Allow storing callbacks in fields (`*const func(A) R`) | Anything storable can be passed out, breaking item 1 of 2.5. Algorithms that temporarily carry a callback along pass it as a parameter |
| Allow `move func` to mutate its own captures (even if such closures are forbidden from being boxed) | Boxed functions can be called from multiple places, so mutable captures plus reentrancy would be a memory error; making them safe would require exclusive calling, bringing back the three types |
| Allow method values | `s.handle` hides a borrow of `s`; writing it as a literal makes the capture visible |
| Allow callbacks to be copied and held in multiple places concurrently like `*const T` | `q.Later(f); f()`: `q`'s `f` and the directly called `f` would be two copies of the same writable borrow. While `q` is mid-execution (iterating over `v`), another path could invoke the other copy to append to `v`; if the library runs it on another thread, it is a data race. The argument in 2.5 rests on "callbacks cannot be stored", and `move` callback parameters are the exception to it |
| Capture by reference at whole-variable granularity | Iterating or sorting one field while using another field of the same object in the callback is the most common callback pattern, and whole-variable capture would make them all conflict; `Spec9.2.3` already borrows by field path |

## 6. Forward Compatibility

Disallowed in v0.1, can be opened later without breaking existing code:

- Once-only function types (allowing captures to be moved out even after boxing) and writable function types: the first alternative above, which can be added back as new types later
- Storing callbacks in fields; function values taking callback parameters
- Type parameters constrained by function types (`[F func(A) R]`, static dispatch)
- Method values; declaring methods on named function types; recursive closures
- Shared-ownership function values; `move func` capturing by field path; writing `from` in function types
- Read-only callbacks holdable in multiple places concurrently (closures whose captures are all read-only)

Fixed at release: function types have only two ownership forms—callback parameters and `Box`; capture modes are only by-reference and `move`;
by-reference closures may mutate outer variables while `move func` captures are read-only; by-reference capture is at field-path granularity.

## 7. Implementation Gaps

There are currently no known implementation gaps. Positions where function types can appear (2.1: erroring on declaring methods on named function types or using function types as constraints), exclusivity of callbacks (`g(f, f)`, requiring `move f` when handing to a `move` callback parameter and disallowing use afterward, 2.2), disallowing boxing callback parameters or capturing them in `move func` (2.2), requiring closures to satisfy `Owned` when boxing (erroring on non-`move` literals with captures, requiring `move func` captures to satisfy `Owned`, requiring `move f` when boxing a local variable bound to a literal, 2.3), disallowing copying local variables bound to literals (2.4), field-path granularity for by-reference captures (2.4), read-only captures in `move func` (except immediately invoked ones), disallowing moving move-only value parameters into `move func`, and disallowing recursive closures (the name is not visible in its own initializer) are all implemented. A function value is an (environment pointer, code pointer) pair: boxing a named function does not allocate, and boxing a closure allocates once only for its captures (or does not allocate when there are no captures, 2.3); the reference count on the environment block is merely an implementation detail—closures cannot be copied, so the count is always 1.
