# Spec31. C Callbacks and Exports

C function pointers require no new type syntax: they are simply raw pointers to functions, `unsafe.Ptr[func(A) R]`. Any named function whose signature is C-representable can have such a pointer taken and handed to C; holding it is safe, while calling through it is an unsafe operation. To let C call a function by name, use `unsafe @export("sym")`. Closures cannot be handed directly to C: the C callback convention is "a function pointer plus a `void*`," which is written explicitly following that convention, while the language provides only a few functions to convert borrows, `Box`, and function values into raw forms.

## 1. Rules

### 1.1 C Function Pointers: `unsafe.Ptr[func(A) R]`

- `unsafe.Ptr[F]` (where `F` is a function type) is a C function pointer `R (*)(A)`: a single machine word containing only a code address, with no captures.
- The signature of `F` satisfies `Spec30.3.2` (parameters and result are C-representable types, at most one result, not variadic). `unsafe.Ptr[func(…) …]` may appear inside `A`.
- Like other raw pointers (`Spec28.2.4`): copyable, has a zero value (null pointer), comparable with `==`, and does not participate in borrow checking. It always satisfies `Owned` (code carries no borrows). One difference from raw pointers to data: it points to code, so it satisfies `Sendable` and `Shareable` (`Spec11.1.1`).
- It may appear in any type position, including struct fields and `@extern` signatures (`Spec30.3.2`).
- **Calling through it** `p(args)` is an unsafe operation (`Spec28.2.2`): the caller guarantees it is non-null, actually points to a function of this signature, and the arguments satisfy that function's requirements. Called using the C calling convention.

### 1.2 Obtaining a Function Pointer: `unsafe.FuncOf(f)`

```go
func FuncOf[F](f F) unsafe.Ptr[F's signature]      // compiler builtin, illustrative
```

- The argument must be a **named function**: a package-level function `f`, `pkg.F`, a method expression `T.M`, or an instantiated generic form of one (`tramp[int]`). It cannot be a function literal, a closure variable, or any function value.
- The function's signature must satisfy `Spec30.3.2`, without type packs. It may be an `unsafe func`.
- The result points to the function's entry point using the C calling convention (the compiler generates a thunk when needed).
- Taking the pointer itself is safe and does not require `unsafe(…)` (like `unsafe.Of`, `Spec28.2.2`).
- The function whose pointer is taken needs no attribute.

Passing this pointer to C happens in a call to some `@extern` or contract function, which is already inside `unsafe(…)`. Its guarantee (`Spec30.3.6`) includes one more item: **the C side only calls it under the assumptions expressed by this signature**—`*T` parameters are non-null, pointers remain valid for the duration of the call, and `[]T` is a valid pointer and length. When the C side cannot be trusted, write callback parameters as `unsafe.Ptr[T]` or `?*T` and check them in the function body.

### 1.3 During Callback Execution

A function called by C (via a pointer from 1.2 or a symbol exported via 1.4) is an ordinary function body; the usual rules are unchanged. Additionally:

- **panic**: does not unwind the stack and terminates the process directly (`Spec22.1.4`), so it will not unwind across C stack frames. Conversely, C++ exceptions will not unwind across goc stack frames either (`Spec32.2.11`).
- **Threads**: C may call it on any thread, including threads not created by goc libraries. The language has no scheduler and no per-thread runtime state (`Spec26.1.2`), so all language features work as usual on such threads: allocation, atomics, `sync.Mutex`, and panic. How a library that depends on "the current thread belongs to me" (event loops, coroutine frameworks) behaves on foreign threads is defined by that library.
- Package-level variables follow `Spec17.2.3` as usual: those whose type does not satisfy `Shareable` can only be accessed inside `unsafe(…)`. When C calls back on another thread, this is something the author must account for.

### 1.4 Exporting: `unsafe @export("sym")`

```go
unsafe @export("plugin_init")
func pluginInit(host unsafe.Ptr[Cpp.host_api], flags uint32) int32 { … }
```

- Annotates a package-level function with a body. The function has no receiver, no type parameters, is not variadic, and its signature satisfies `Spec30.3.2`.
- Effect: the output object file contains an external symbol named `sym` using the C calling convention pointing to it; it will not be stripped even if not called by goc code. It can still be called normally by its own name from goc code.
- At most one `@export` per function. The symbol name must be a valid C identifier and must not start with `goc_` (`Spec30.3.8`). Two `@export`s using the same name in the same build is a compile error.
- Why it carries `unsafe`: it guarantees two things. The name will not override a same-named symbol in another library or the C runtime (overriding `malloc` is a memory error); and C code calling it by name obeys the signature assumptions in 1.2. `goc audit` lists all exports.
- On WebAssembly targets, `@export` functions are exported from the module under the same name (`Spec33.3.4`).
- `@export` belongs to the attribute list (`Spec3.1.2`). `@interrupt` (`Spec0.5.5`) is the specialized form for bare-metal targets and likewise carries `unsafe` (`Spec3.1.4`).
- v0.1 only guarantees the case where the main program is written in goc: exported functions are only called after `main` starts. Compiling goc code into a library embedded in a C program (and who initializes the runtime) is outside the scope of v0.1.

### 1.5 User Data

C callback interfaces are almost always "a function pointer plus a `void*`." The `void*` side needs no new language feature—just three functions from package `unsafe`:

| Function | Effect | Safe? |
|---|---|---|
| `unsafe.Of(&x)` (existing) | Converts borrow to raw pointer; ownership unchanged | Safe |
| `unsafe.Leak(move b)`, where `b` is `Box[T]` | Gives up `Box`, returns `unsafe.Ptr[T]`; object is no longer automatically freed | Safe (leaks are not memory errors) |
| `unsafe.Adopt[T](p)` | Turns `unsafe.Ptr[T]` back into `Box[T]`, automatically freed thereafter | Unsafe: guarantees `p` came from `Leak` and is adopted only once |

Inside the callback, convert `void*` back: `unsafe.Cast[T](p)` yields `unsafe.Ptr[T]`, then convert to a borrow (`Spec28.2.2`).

Two usage patterns:

- **User data used only during the call** (`qsort_r`, `sqlite3_exec`): pass `unsafe.Of(&state)`; after the call returns, `state` still belongs to the caller as usual.
- **User data handed to C for safekeeping** (registering a callback with a separate destroy callback): pass `unsafe.Leak(move box)`, and `unsafe.Adopt` it back in the destroy callback to let it destruct.

**Passing closures to C.** A closure cannot be used directly as a C callback: a C function pointer has nowhere to store captures. The solution is to pass the function value itself as user data and write a named thunk function. For this, package `unsafe` adds one more type:

| | Effect | Safe? |
|---|---|---|
| `unsafe.Closure[func(A) R]` | Raw function value: two machine words (capture pointer, code pointer). Copyable, does not participate in borrow checking. Does not count as `Owned` (capture types are opaque, `Spec11.1.1`), so types containing it cannot go into `rc.Rc`, `Box[I]`, or package-level variables; to pass to C, cast to `unsafe.Ptr[byte]` | Holding it is safe |
| `unsafe.ClosureOf(f)` | Obtained from a callback parameter, a local variable bound to a literal, or `Box[func(A) R]`; ownership unchanged | Safe |
| Calling `c(args)` | Calls through the raw function value | Unsafe: guarantees the closure and everything it captures are still alive, and this call does not conflict with other uses of them |

It stands to callback parameters as `unsafe.Ptr[T]` stands to `*T`. Libraries that retain callbacks past the end of a call (methods that retain callbacks, `Spec19.2.2`; thread entry points, `Spec26.1.3`) also use it.

```go
// C: void each_row(db *d, void (*cb)(void *user, int32_t id), void *user);
unsafe @extern("each_row")
unsafe func c_each_row(d *Cpp.db, cb unsafe.Ptr[func(unsafe.Ptr[byte], int32)], user unsafe.Ptr[byte])

func rowTramp(user unsafe.Ptr[byte], id int32) {
	c := unsafe(unsafe.Cast[unsafe.Closure[func(int32)]](user).Load())
	unsafe(c(id))
}

// Safe wrapper: f is used only during this call and C will not retain it
func EachRow(d *Cpp.db, f func(int32)) {
	c := unsafe.ClosureOf(f)
	unsafe(c_each_row(d, unsafe.FuncOf(rowTramp), unsafe.Cast[byte](unsafe.Of(&c))))
}

total := 0
EachRow(db, func(id int32) { total += int(id) })
```

For callbacks retained long-term by C (called repeatedly after registration): take `Box[func(A) R]` as the parameter, hand it to C with `unsafe.Leak`, and `unsafe.Adopt` it back in C's destroy callback.

### 1.6 C++

- Callbacks in C++ that take the form of virtual functions (comparators, listeners) use `unsafe @implements(Cpp.X)` (`Spec3.1.2`). It carries `unsafe` for the same reason as 1.4: C++ calls it via virtual dispatch, and the arguments, calling thread, and object lifetime are all controlled by the C++ side. See `Spec3.1.4` for the four guarantees.
- C++ functions taking `std::function`, lambdas, or member function pointers cannot be imported automatically in v0.1; write a C wrapper interface on the C++ side.

## 2. Differences from Go

Go exports functions via cgo `//export` comments and cannot hand Go function pointers directly to C, relying on `cgo.Handle` plus a C wrapper function. Here, taking a function pointer is part of the language, and thunk functions are written in goc. The two have no same-looking syntax, so there is no same-syntax-different-meaning issue.

## 3. Rejected Alternatives

| Alternative | Reason for Rejection |
|---|---|
| Separate type syntax for C function pointers (e.g., `extern func(A) R`) | `unsafe.Ptr[T]` already means "C's `T*`," which is a C function pointer when `T` is a function type; adding another type syntax adds no capability |
| Require functions callable from C to carry an attribute (e.g., `@cabi`) to take their pointer | At `FuncOf` time the compiler already knows whether a thunk entry is needed; an attribute only forces the author to write an extra declaration |
| Automatically turn closures into C function pointers (runtime codegen trampolines) | Requires writable executable memory, which is impossible on bare-metal and hardened systems; C callback conventions already have a `void*` slot |
| Export using comment directives (`//goc:export`, like cgo), or `@export` without `unsafe` | Exporting is a guarantee affecting memory safety, so per `Spec3.1` it must be an attribute carrying `unsafe` |
| Panic on scheduler-using operations during callbacks on foreign threads | The language has no scheduler; foreign threads are no different from other threads (`Spec26.1.2`) |

## 4. Forward Compatibility

Prohibited in v0.1, can be relaxed later without breaking existing code:

- Passing structs by value and returning multiple results in callback and exported function signatures
- Compiling goc code as a library embedded in a C program
- Importing `std::function` and lambda parameters
- C variadic callbacks

Fixed upon release: `unsafe.Ptr[func(A) R]` is a C function pointer; the meanings of `unsafe.FuncOf`, `unsafe.Leak`, `unsafe.Adopt`, and `unsafe.Closure`; `unsafe @export` uses the exact symbol name written and the C calling convention.

## 5. Implementation Gaps

There are currently no known implementation gaps. `unsafe.Ptr[func…]`, `unsafe.FuncOf`, `unsafe @export`, `unsafe.Leak`, `unsafe.Adopt`, `unsafe.Closure`, `unsafe.ClosureOf`, and callbacks on foreign threads (1.1–1.5) are all implemented; view parameters are split into pointer and `size_t` length on the C side (`unsafe.FuncOf` and `@export` generate thunk entry points, 1.1, 1.2, 1.4); `unsafe.FuncOf` accepts method expressions `T.M` (with the receiver as the first C parameter) and instantiated generic functions `f[int]` (1.2); `goc audit` lists `@export` declarations (1.4).
