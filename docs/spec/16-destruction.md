# Spec16. Destruction: When Values Are Destroyed and How User Types Participate

Every value is destroyed once when its owner no longer holds it. This specification first lists every "when" (2.1–2.3),
and then gives user types a way to participate: `drop` declarations (2.4–2.6). Types with a `drop` declaration are move-only and have no zero value.
User types cannot define "code to run on copy": to share, wrap the value in a handle type already known to the language (`Spec10.1.5`).

## 1. Syntax

```
DropDecl = "drop" "(" identifier "*" TypeName [ TypeParams ] ")" Block .
```

`drop` is a contextual keyword: it has special meaning only at the start of a package-level declaration (`Spec2.1.2`).

```go
type File struct{ fd int32 }

drop (f *File) {
	closefd(f.fd)
}
```

## 2. Rules

### 2.1 What Destroying a Value Means

By type:

| Type | What happens on destruction |
|---|---|
| Numbers, `bool`, pointers, views, `unsafe.Ptr` | Nothing |
| `string`, `error`, `rc.Rc[T]`, `sync.Mutex[T]`, and other handles (`Spec10.1.5`) | Decrement reference count; when it reaches zero, destroy what it points to |
| `Box[T]` | Destroy the inner `T` and free the memory |
| `Vec[T]`, `map[K]V` | Destroy each element in order (order for `map` is unspecified) and free the memory |
| Array | Destroy each element in index order |
| Struct | If it has a `drop` declaration, run it first (2.4), then destroy each field in declaration order |
| Enum | If it has a `drop` declaration, run it first, then destroy the current variant's payload |
| Named type `type N U` | If it has a `drop` declaration, run it first, then destroy according to `U` |
| `?T` | If not `nil`, destroy the inner value |
| Closure | Destroy its owned captures (for `move func`) |
| Imported C++ type | Call its destructor |

### 2.2 When Destruction Happens

A value is destroyed at the following moments, each value exactly once:

| Where the value is | Moment |
|---|---|
| Local variables, `move` parameters, value parameters of copyable types | When leaving their enclosing block, in reverse order of declaration; relative order with `defer` is in `Spec20.2.6` |
| Variables declared in a loop body, `:=` loop variables | At the end of each iteration |
| Temporaries (unnamed intermediate results) | At the end of the enclosing full statement (`Spec18.2.3`); those produced on the RHS of `&&`, `||`, or `??` when the RHS finishes evaluating |
| Temporaries in the condition of `if` or `for` | After evaluating the condition and before entering the branch or loop body; `for` conditions evaluate fresh each iteration |
| Temporaries in the simple statement of an `if`, `switch`, or `for` header (`if v := f(); …`) | At the end of that simple statement |
| Temporaries in the operand of `switch` or `range` | At the end of the entire `switch` or `for` statement: bound variables in branches or loop variables may be borrowing them |
| Conditional results (`Spec7.1.10`) | When present, same as local variables; when absent, not destroyed |
| Discarded values: result of an expression statement, value assigned to `_` | Immediately |
| Everything in an `async` call's frame (locals, temporaries, awaited leaf, subframes) | When the call completes, same as the rows above; when the task is cancelled (`future.Frame` destroyed), from the innermost frame outward, each layer destroys at its suspension point as if leaving the block, and deferred calls run as usual (`Spec27.3.7`) |
| Old value overwritten by assignment (`x = e`, `x.f = e`, `v[i] = e`, `m[k] = e`) | After evaluating the new value and before writing it in |
| Container elements | When the container is destroyed; when removed, truncated, or cleared (`Spec14.1.6`) |
| Fields, array elements, payloads | Together with their enclosing value |
| Values handed off to another thread (closures retained by thread entry points and their captures) | Same as local variables: when the function holding them on that thread returns |

Cases that are **not destroyed**:

- Variables that have already been `move`d away (`Spec14.1.1`). For variables moved only on some paths, the compiler tracks a flag and decides when leaving the block.
- Package-level variables: not destroyed at process exit.
- Other threads still running when `main` returns: values owned by those threads are not destroyed. `main`'s own local variables are destroyed as usual when it returns (`Spec22.1.7`).
- `os.Exit`: nothing is destroyed, and C++ static objects are not destructed either (`Spec22.1.7`).
- Panic: the process terminates directly and nothing is destroyed (`Spec22.1.1`).
- Values abandoned via `unsafe.Leak` or `mem.Forget`.

Therefore **destruction is not guaranteed to happen**. This is a constraint on libraries, not merely a remark:

- **Safe interfaces cannot rely on "some value's `drop` will definitely run" for memory safety.** `mem.Forget` is a safe function, so anyone who owns a value can prevent its `drop` from running.
  Cleanup like "wait for other threads to finish", "unregister a callback", or "return a borrowed buffer" that would leave dangling borrows if skipped cannot be hung on the `drop` of a user-owned value.
  The way to do it is to place the cleanup in the library's own stack frame (take a callback parameter and finish before returning, `Spec26.1.3`), or declare the interface `unsafe func`.
- Failing to run `drop` may only cause leaks (memory, file descriptors, unreleased locks), never memory errors.

**Panics never unwind the stack.** This is a language guarantee, not a temporary implementation state: panic terminates the entire process with no deferred calls and no destruction, and this will not change (`Spec22.1.1`, `Spec22.1.5`).
Swap assignment (`Spec14.1.3`), take-and-write-back (`Spec14.1.4`), and gaps left mid-operation in containers written with `unsafe` all depend on this (`Spec22.1.6`).

### 2.3 Relocation

Values of types in this language can be moved bitwise to another address, after which the bytes at the old location have no meaning. Moves (`move`), function returns, and container growth all relocate this way.
There is no "code that runs on move", and a type cannot require its address to remain fixed. Code written with `unsafe` may assume this for any type that can be a type argument.
Libraries retaining closures past the end of a call (`move` callback parameters in `Spec19.2.2`, `unsafe.Closure` in `Spec31.1.5`) rely on this as well: closure objects can be moved bitwise into the library's own storage.

Among imported C++ types, some cannot be moved bitwise (self-referential `std::string`, `std::mutex`). They are not exceptions, but are kept out:
non-relocatable types cannot be `move`d, cannot be container elements or type arguments, and can only be constructed in place in local variables or `Box` (`Spec11.1.6`, `Spec32.2.9`).

Destroying a value nested deeper than the thread's stack can recurse (a list or tree of a type that holds `Vec`s, `Box`es or `rc.Rc`s of itself, a `Box` of an interface) relies on it too: once the stack is nearly used up, the implementation relocates the value to a queue instead of destroying it there, and the outermost destruction on that thread destroys the queued values after its own, the last queued first. Destroying a value of any depth thus takes bounded stack; shallower values are destroyed in the order of 2.2, and only those past that depth later than it says.

### 2.4 `drop` Declarations

`drop (x *T) { … }` declares code that runs first when a value of type `T` is destroyed.

- `T` is a struct or enum declared in the current package; it cannot be an interface, an alias, or a type from another package. For generic types, write `drop (l *List[T]) { … }`.
- Named types whose underlying type is another type (`type Fd int`) cannot declare `drop`: types with `drop` have no zero value and cannot be obtained by conversion (2.5), so there would be no way to construct a value of such a type. Wrap it in a struct when needed: `type Fd struct { n int }`.
- At most one `drop` per type, written in the package that declares the type.
- Inside the body, `x` has type `*T`, pointing to the value about to be destroyed, with all its fields still intact. After the body finishes, fields are destroyed automatically per 2.1—no manual cleanup needed.
- The body is ordinary code: it can call methods, read and write fields, and `mem.Take` fields. It cannot return a value, and cannot let `x` escape the body (it is a borrow, `Spec15.2.4`).
- It cannot be called directly and has no name. It is not a method and does not participate in interface satisfaction.
- A panic inside the body is a panic (process terminates, `Spec22`).

### 2.5 Types with `drop`

When type `T` has a `drop` declaration, or contains a field, element, or payload of such a type:

- **Move-only** (`Spec13.1.1`): not copyable, regardless of what its fields are.
- Two additional rules for types directly having a `drop` declaration:
  - **No zero value** (`Spec7.1.2`): `var f File` is disallowed; write `?File` for optional. Its values can only be constructed by composite literals (for enums, variant constructors `E.V(x)`), and cannot be obtained by conversion.
  - **No partial moves** (`Spec14.1.1`): `move x.f` is a compile error. `drop` expects to see a complete value.
- All other properties (`Owned`, `Sendable`, `Shareable`, comparability) are derived from fields as usual.

### 2.6 Early Destruction and Skipping Destruction

No language feature is needed; these are two functions in the `mem` package (`Spec14.1.5`):

```go
// Drop destroys x right now.
func Drop[T any](move x T) {}

// Forget abandons x: neither its drop nor its fields' destruction runs.
func Forget[T any](move x T) { … }      // implemented with unsafe internally
```

`mem.Forget` is a safe function (2.2: destruction is not guaranteed anyway).

Cleanup that can fail (such as an error flushing buffers when closing a file) cannot be reported in `drop`. The idiom is to provide an explicit `Close() error` as in Go,
with `drop` acting as a fallback only if it was not already closed:

```go
type File struct {
	fd     int32
	closed bool
}

func (f *File) Close() error {
	if f.closed {
		return ErrClosed
	}
	f.closed = true
	return closefd(f.fd)
}

drop (f *File) {
	if !f.closed {
		closefd(f.fd)
	}
}
```

When a type does not need to mirror Go's `defer f.Close()` pattern, a better style is a `move` receiver (`Spec15.2.6`): `Close` consumes the value,
"cannot use after close" is enforced by the compiler, and no `closed` flag is needed.

```go
type File struct{ fd int32 }

func (move f File) Close() error {
	fd := f.fd
	mem.Forget(move f)          // cleanup done here; do not let drop close it again
	return closefd(fd)
}

drop (f *File) { closefd(f.fd) }  // fallback if not explicitly closed
```

### 2.7 User Types Cannot Define Code to Run on Copy

- In v0.1, "copy with code" belongs exclusively to the types listed in `Spec10.1.5` and types containing them. User types have no way to attach code to copying.
- To share the same resource across multiple places: put it in `rc.Rc[T]` (single-threaded) or `sync.Mutex[T]` (cross-thread); copying copies the handle, and `T`'s `drop` runs when the last handle is destroyed.
- To make an independent copy: write an ordinary method `Clone() T`, visible at the call site.
- The same applies to imported C++ classes: classes with non-trivial copy constructors are move-only, and the copy constructor is called via a synthesized `Clone()` (`Spec32.2.7`).

## 3. Examples

```go
func load(path string) (Vec[byte], error) {
	f, err := os.Open(path)
	if err != nil {
		return _, err              // Spec7.1.10: no value given on the error path
	}
	return io.ReadAll(&f)          // f is destroyed on return, closing the file; no defer f.Close() needed
}

func save(path string, data []const byte) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		return err                 // f is destroyed; drop closes it as fallback
	}
	return f.Close()               // close explicitly when you need to know if closing succeeded
}

g := f                             // Error: File is move-only, write move f
var h os.File                      // Error: File has no zero value, write ?os.File
tmp, err := os.Create(path)
…
mem.Drop(move tmp)                 // early destruction: close now instead of waiting to leave the block
```

## 4. Differences from Go

| Form | Go | Here |
|---|---|---|
| `f, _ := os.Open(p)` without closing | File descriptor stays open until GC happens to run a finalizer | Closed when leaving the block |
| `defer f.Close()` | Idiomatic | Still valid with the same meaning; closes even if omitted |
| `g := f` (`f` is a file) | Two variables point to the same file | Compile error |
| `runtime.SetFinalizer` | Present | Absent; `drop` runs at deterministic moments |

## 5. Rejected Alternatives

| Alternative | Reason for rejection |
|---|---|
| No user destructors; always `defer x.Close()` for resources (Go, Zig) | Ownership already knows where every value ends, so forgetting to close can be eliminated; self-managed containers like `list.List` and `arena` would have to be built into the compiler without destructors (`Spec10.1.8`) |
| Use a conventional method name for destruction (e.g., `Drop()`, `Close()`), making any type with that method destructible | Interface satisfaction is structural; a method that happens to share that name would silently change a type's copy and destruction behavior |
| Write as an attribute: `@drop func (f *File) release()` | It would still be a callable method, callable once and then auto-executed again on scope exit |
| Keep zero values for types with `drop` | A zero value is unconstructed, yet `drop` would run on it: a zero `File{fd: 0}` would close standard input. Requiring authors to make all-zeros harmless is an easy-to-forget convention |
| Allow `drop` to return `error` | Destruction happens at scope exit, assignment overwrite, and container shrinkage, where there is nowhere to receive an error |
| Make early destruction and skipping destruction dedicated statements or built-in functions | Ordinary library functions `mem.Drop` and `mem.Forget` are expressive enough without adding keywords |
| Leave destruction timing of statement-header temporaries unspecified | Bound variables in `switch` and `range` may borrow temporaries from the operand, whereas temporaries in conditions must not outlive the branch or loop; this must be pinned down |
| Allow user types to define code to run on copy (C++ copy constructors) | Arbitrary code could hide behind `b := a`; the reference-counting use case is already covered by `rc.Rc` and `sync.Mutex`. Opening it later does not break existing code |
| Logically "pin" values before destruction, allowing self-referential types | All relocations are bitwise (2.3), which is the basis for container growth, `move`, and return-value optimization |
| Unwind the stack and run destructors on panic (or leave the door open for later), or terminate only the failing piece of code | Unwinding would force every piece of `unsafe` code and every swap assignment to stay sound when interrupted mid-flight; leaving the door open would break existing `unsafe` code the moment unwinding were added. `Spec22` explains why panic terminates the process |

## 6. Forward Compatibility

Disallowed in v0.1, can be opened later without breaking existing code:

- Allowing a type with `drop` to declare that it has a zero value (with the author guaranteeing that the all-zero state is safe to destroy)
- Partial moves out of a type with `drop` within its own package (disassembling a value without running its `drop`)
- Declaring `drop` on named types whose underlying type is not a struct (`type Fd int`), together with syntax to construct values of it
- User-defined copy code and user-defined handle types
- Isolated launch entry points where panic terminates only that thread (conditions in `Spec22.3`)

Fixed at release: the destruction moments and order in 2.2; destruction is not guaranteed; panics do not unwind the stack; values can be relocated bitwise; `drop` runs before fields are destroyed.

## 7. Implementation Gaps

`drop` declarations on structs and enums (including generic structs; enums have a liveness byte after the payload, same as structs), `mem.Drop`, `mem.Forget`, deferred calls and variable destruction in the same block running in reverse declaration order (`Spec20.2.6`), types with `drop` not having C layout, having no zero value, being non-copyable, disallowing partial moves (enum payloads cannot be moved out via `switch`), and destruction on block exit, overwrite, `Vec` elements, setting `?T` to `nil`, early return, task cancellation, discarded results (`_ = mk()` and expression statements), remaining fields after partial move, and `cell.NewRefCell` are all implemented and verified. Named types whose underlying type is not a struct cannot declare `drop` (2.4; opening left to 6). Closing `os.File`, `net.Conn`, and `net.Listener` is handled by `drop` declarations in the library, while `arena` and `container/deque` are ordinary library types (`Spec10.1.8`); the compiler only handles copying and destruction by property for the handles listed in `Spec10.1.5` (`rc.Rc`, `rc.Weak`, `sync.Mutex`).

There are currently no known implementation gaps.
