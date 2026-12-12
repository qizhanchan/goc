# Spec29. Obligations of Unsafe Code

This specification is divided into three parts: what constitutes undefined behavior (1.1–1.2); what a library written with `unsafe` must satisfy when exposing a **safe** interface (1.3–1.7); and raw pointer operations, the address model, and the concurrency memory model (2.1–2.5). The list is conservative: things currently listed as undefined behavior can be made well-defined later, whereas the reverse is not possible.

## 1. Rules

### 1.1 Undefined Behavior

Here is the complete list. Safe code cannot trigger any of them; they can only arise from unsafe operations (`Spec28.2.2`) or unsatisfied guarantees. Once any occurs, the program has no guaranteed behavior.

1. **Invalid memory access.** Memory read or written through a raw pointer does not belong to a live object, or extends past the bounds of the object, or the pointer is not aligned for the type, or it is a null pointer. Pointers created from integers must also satisfy 2.3.
2. **Violating borrow exclusivity.**
   - Reading or writing memory pointed to by a writable borrow (`*T`, `[]T`) through another path while that borrow is live;
   - Writing memory pointed to by a read-only borrow (`*const T`, `[]const T`) while that borrow is live—except through `unsafe.Cell[T]` (1.2).

   "Live" is defined per `Spec12.2.3`. The compiler optimizes based on these two rules (noalias and readonly attributes on parameters), so violating them is not merely "logically wrong."
   **Raw pointers do not alter the lifetime of any borrow.** In `p := unsafe.Of(&x)`, `&x` has its last use at the moment it is passed to `unsafe.Of`, after which `x` becomes usable again and the checker does not track `p`. Anyone who subsequently reads or writes `x` through `p` guarantees that at that moment no other live borrow conflicts with the access. Conversely, deriving a raw pointer from a borrow `q` that continues to be used, and writing to the memory it points to through the raw pointer while `q` is live, also violates this rule.
3. **Invalid values.** Producing, or allowing code to read:
   - a `bool` whose value is neither 0 nor 1;
   - an `enum` whose discriminant is not that of any variant;
   - a null, dangling, or unaligned `*T`, `*const T`, or `Box[T]`; a null function value or one pointing to something else;
   - a view, `Vec`, or `string` whose pointer and length do not match (the length elements do not all lie within a single live object);
   - a `string`, `error`, `rc.Rc`, or `sync.Mutex` whose reference count does not match the actual number of handles;
   - a value outside the invariants specified by a type's author, if safe methods of that type rely on those invariants (such invariants must satisfy 1.4).

   Any bit pattern is a valid value for integers, floating-point numbers, and `unsafe.Ptr[T]`. The contents of a `string` are not required to be valid UTF-8.
4. **Reading uninitialized memory.** Memory from an allocator or padding/uninitialized slots left by `unsafe` cannot be read as a value of any type before being written (not even byte-by-byte).
5. **Data race.** Two threads access the same memory, at least one access is a write, not both are atomic operations, and there is no happens-before relationship between the two accesses (2.5).
6. **Ownership errors.** Destroying a value twice; using a value after destruction; calling `unsafe.Adopt` on a pointer that did not come from `unsafe.Leak` or has already been adopted; bitwise-copying a move-only value and then using or destroying both copies.
7. **Relocating a non-relocatable object** (`Spec11.1.6`).
8. **Violating a contract.** Failing to satisfy the contract when calling an `unsafe func`, `@extern` function, C function pointer, or raw function value; a false guarantee in `unsafe @extern`, `unsafe @contract`, `unsafe @export`, `unsafe @assume`, `unsafe @relocatable`, `unsafe @trust`, `unsafe @implements`, `unsafe @section`, or `unsafe @interrupt` (`Spec3.1.4`); a C/C++ function allowed through by `unsafe @trust` failing to uphold its guarantees (`Spec32.2.3`).
9. **Stack unwinding across a goc stack frame**: `longjmp`, or exception mechanisms of other languages (C++ exceptions are caught at the boundary by the compiler, `Spec32.2.11`).
10. **Stack overflow past the guard page**: goc functions have stack probing and will not skip past it. C/C++ functions may not, and can skip past the guard page if they consume more stack space than the guard page size in one step.
    - Functions execute on the stack of the calling thread; calling C is an ordinary function call, and the runtime does not switch stacks (`Spec0.5.1`). The language has no stacks of its own (`Spec26.1.2`).
    - A thread's stack and guard page are provided by the platform (the main thread's by the OS, and library-created threads' by the creating library).
    - A C/C++ function classified as safe therefore carries an additional default assumption (`Spec32.2.3`): any single stack frame of it (and functions it calls) does not exceed the guard page, and its total stack usage does not exceed the calling thread's stack. This is the same assumption as when any C program calls it.
    - Frameworks that allocate their own stacks (stackful coroutines, fibers) are responsible for ensuring sufficient stack and guard page size when calling C/C++ on such stacks (`Spec26.1.4`).

**Not** undefined behavior: integer overflow (wraps around, `Spec4.1.2`); leaks; deadlocks; panic; using `unsafe.Cast` to read an object of one type as another, provided the value read is a valid value of the target type (there is no "type-based aliasing rule"); pointer arithmetic on a raw pointer computing an out-of-bounds address without dereferencing it.

### 1.2 Mutation Behind a Read-Only Borrow

Memory pointed to by `*const T` does not change while that borrow is live. The sole exception is the `T` inside `unsafe.Cell[T]` (`Spec10.1.7`): writing to it through the raw pointer obtained from `c.Ptr()` is allowed, provided the writer guarantees no other borrow is pointing to the same `T` and no other thread is accessing it.

- Interior-mutable types recognized by the language (`cell.Cell`, `cell.RefCell`, atomic types, `sync.Mutex`, the refcount of `rc.Rc`) are conceptually `unsafe.Cell` plus a layer of checks.
- A type containing `unsafe.Cell` does not satisfy `Shareable`; to allow concurrent access from multiple threads, the author adds `unsafe @assume(Shareable)` and guarantees that all accesses through `*const` are properly synchronized.

### 1.3 Obligations of Safe Interfaces

A function or method not declared as `unsafe func` makes a promise: **no matter how safe code calls it, it will never trigger 1.1.** For callers outside the package, this promise rests on the entire package (1.4). Authors using `unsafe(…)` inside a function body must check against the checklist below.

What callers **may** do, and therefore cannot be assumed not to happen:

| What the caller may do… | Therefore |
|---|---|
| Prevent your value's `drop` from running (`mem.Forget`, `rc.Rc` cycles, process exit) | Memory safety cannot depend on destruction definitely occurring (`Spec16.2.2`). Borrowed resources must be reclaimed via borrow rules, not `drop` |
| Instantiate your generic with any type satisfying the constraints | `T` without `Owned` may contain borrows; without `Sendable` may not cross threads; without `Zero` has no zero value; without `Copy` cannot be bitwise-copied into a second instance |
| Pass logically incorrect methods or callbacks (`Less` not a total order, `Hash` inconsistent with `==`, `Next` returning a value after returning `nil`) | Results may be wrong or panic, but must not cause memory errors |
| Panic inside a passed callback | The process terminates (panic does not unwind, `Spec22.1.1`). State not visible to other threads in the meantime need not be restored (`Spec22.1.6`) |
| Cancel your `async` function while suspended (destroy its frame, `Spec27.3.7`) | Code between two suspension points is not interrupted, but code after an `await` may never run: invariants must be restored before `await`. Obligations for leaf, combinator, and executor authors are in `Spec27.3.8`, `Spec27.3.9`, and `Spec27.3.13` |
| Call your safe methods in any valid order, including mid-iteration or re-entrantly from your callback | Borrow rules already block most of this (writable borrows are exclusive); methods callable through `*const` must guard against each other |
| Cause a value you destroy (overwritten, removed, `Truncate`, `Clear`) to call back into your object via a shared handle during its `drop` | Destroying a value of a type parameter is equivalent to calling user code (`Spec16.2.4`). Before destroying it, the object must be in a valid state: unlink/remove the value from the structure first (update length, unlink nodes), then destroy it. If `drop` panics, `Spec22.1.6` applies |

The last row constrains only containers mutable through `*const` (arenas written with `unsafe`, intrusive lists, interior-mutable containers). Predeclared `Vec` and `map` are mutated via `*Vec`, where writable borrows are exclusive; when placed in `cell.RefCell`, the outer writable borrow is still held so re-entering panics; `cell.Cell`'s `T` satisfies `Copy` and has no `drop`. The following `Truncate` has the wrong order:

```go
func (a *const Pool[T]) Truncate(n int) {      // Pool is mutable via *const using unsafe internally
	for i := n; i < a.len.Get(); i++ {
		mem.Drop(unsafe(a.buf.At(i)))              // Wrong: drop calls a.Get(i), reading an already-destroyed element
	}
	a.len.Set(n)
}
```

The correct order is to call `a.len.Set(n)` first, and then destroy elements in `[n, old)` one by one.

What callers **definitely** satisfy, and therefore can be relied upon:

- Borrow rules: `*T` parameters are exclusive during the call, what `*const T` points to will not be modified by others (except per 1.2), and borrows remain valid for the duration of the call.
- Values are valid (1.1 item 3) and initialized.
- Any value of a type usable as a type argument can be bitwise-relocated (`Spec11.1.6`).
- Panic terminates the entire process without stack unwinding (`Spec22.1.1`): after a panic, no more code runs on the panicking thread. Thus, before calling code that might panic, an object need not be restored to a valid state as long as other threads cannot observe it in the meantime (`Spec22.1.6`).
- Methods in constraints are safe code (or their own `unsafe` is correct).

### 1.4 The Safety Boundary Is the Package

`unsafe` code often relies on field invariants of a type, and the code that can write those fields is not limited to the places where `unsafe` appears:

```go
type Vec[T any] struct {
	ptr unsafe.Ptr[T]
	len int
	cap int
}

func (v *Vec[T]) Get(i int) T {
	if i >= v.len {
		panic("index out of range")
	}
	return unsafe(v.ptr.At(i))     // relies on len <= cap and ptr pointing to cap elements
}

func (v *Vec[T]) Reset() { v.len = 100 }   // no unsafe at all, yet causes Get to go out of bounds
```

Therefore:

- A package's promise to the outside is: safe code **outside the package**, no matter how it uses the package's exports, cannot trigger 1.1.
- Invariants relied upon by `unsafe` code inside a package must satisfy:
  1. **Involve only unexported fields** (or invariants guaranteed by the field types themselves). An invariant relying on exported fields can be corrupted directly by code outside the package, which is a violation of 1.3 by the package.
  2. **Withstand every operation external code can perform on the whole value**:
     - Moving and bitwise relocation (`Spec16.2.3`): invariants cannot depend on the value's own address;
     - Whole-value assignment and swapping (`a, b = b, a`, `mem.Swap`, `Spec14.1.3`, `Spec14.1.5`): invariants can only constrain the internals of a single value; invariants linking two values (a handle and its arena) must either remain valid after swapping or be checked at runtime (1.6);
     - Skipping `drop` (`mem.Forget`, `Spec16.2.2`): may only leak, never leave dangling pointers;
     - Zero value `var x T` when the type has a zero value: the zero value must satisfy the invariant (types with `drop` have no zero value, `Spec16.2.5`);
     - Bitwise copying when the type satisfies `Copy`: both copies must remain valid independently (1.5 already requires types owning memory to define `drop`);
     - Reading/writing exported fields via `meta` (`Spec25.2.5`): guaranteed by item 1.
  3. **Every function in the package that can write these fields**, whether it uses `unsafe` or not, must preserve the invariants; any function that cannot must be declared `unsafe func`. Test files in the same package and code in the package writing fields via `meta` count as code in the package.
- Embedding (`Spec9`) does not expose unexported fields of the embedded type and introduces no new requirements.

### 1.5 Types Owning Things via Raw Pointers

When a type owns a `T` on the heap via `unsafe.Ptr[T]` (containers, smart pointers):

- **Define `drop` on it.** Without `drop`, a struct whose fields are all raw pointers and integers is bitwise-copyable (`Spec11.1.2`), so `b := a` would create two "owners." A type with a `drop` declaration is move-only (`Spec16.2.5`).
- **`Owned` is inferred**: `Owned` for `unsafe.Ptr[T]` follows `T` (`Spec11.1.1`), so `MyVec[*const X]` is automatically treated as containing a borrow. Do not erase `T` by writing the field as `unsafe.Ptr[byte]` for "convenience": the type would be treated as borrow-free, allowing short-lived borrows to escape through it. Only raw pointers genuinely unrelated to type arguments (C handles) should be written as `unsafe.Ptr[byte]` or an imported handle type.
- **`Sendable` and `Shareable` default to "no"** (raw pointers do not satisfy them). A container that logically exclusively owns `T` adds `unsafe @assume(Sendable, Shareable)`: on a generic type, its exact meaning is "satisfied when the type arguments satisfy it" (`Spec3.1.3`).
- Write operations that store elements as **methods** with parameter `move x T`: borrows flow into the container via "retained in receiver," so the caller records them against the container (`Spec15.2.4`). Writing them as ordinary functions would force the constraint `T Owned`. Heap memory owned via `unsafe.Ptr` counts as the receiver's own storage (`Spec15.2.4`); writing a borrow-containing value through a raw pointer that points to someone else's object (non-owning raw pointer) does behind a safe interface what `Spec15.2.4` forbids, violating this rule.
- Methods that lend out elements have their result borrowed from the receiver per the elision rules (`Spec12.2.7`), read-only when the receiver is `*const` and writable when `*T`. Do not return a writable borrow from a `*const` receiver.

### 1.6 Types with Multiple Values Pointing to the Same Object

Users cannot define types that "run code on copy" (`Spec16.2.7`), but they can define bitwise-copyable handles: `arena.Handle[T]` with index plus generation, or opaque handles wrapping a raw pointer.

- Constrain the type parameter as `[T Owned]`: different copies of a handle have different lifetimes, so the borrow checker cannot track borrows flowing in and out through them (the reason in `Spec11.1.5`).
- Accessing the object through the handle must either be checked at runtime (generation, borrow count) or be an `unsafe func`.
- They do not satisfy `Sendable` or `Shareable`, unless accesses are synchronized and asserted with `unsafe @assume`.

### 1.7 Auditing

For each `unsafe` listed by `goc audit` (`Spec28.2.6`), the question to answer is: can this site trigger one of the items in 1.1; and if its enclosing function is not `unsafe func`, does it satisfy 1.3?

The unit of auditing is the **package** (1.4): whenever any `unsafe` in a package relies on a type's field invariants, every place in the package that writes those fields is in audit scope. `goc audit` approximates this by listing fields read inside `unsafe(…)` and all locations in the package that write those fields.

## 2. Raw Pointers and the Memory Model

### 2.1 Complete List of Raw Pointer Operations

The operations on `unsafe.Ptr[T]` are solely the following (`Spec2.1.5` and `Spec28.2.2` refer here):

| Operation | Safe | Meaning |
|---|---|---|
| `unsafe.Of(&x)`, `unsafe.FuncOf(f)`, `unsafe.ClosureOf(f)` | Yes | Obtain a raw pointer (the borrow `&x` ends at this moment, 1.1 item 2) |
| `p.Add(n int) unsafe.Ptr[T]` | Yes | Offset by `n` elements. Pure address arithmetic, never undefined behavior on its own: going out of bounds or wrapping around is allowed; checking happens on access per 1.1 item 1. Implementations must not compile it to LLVM `inbounds` |
| `p.IsNil() bool` | Yes | Check whether the pointer is null |
| `p.Addr() uintptr` | Yes | Convert address to integer, while **exposing** the object (2.3) |
| `unsafe.FromAddr[T](a uintptr) unsafe.Ptr[T]` | Yes | Convert integer to pointer. Any bit pattern is a valid `unsafe.Ptr` value (1.1 item 3), so creating it does not require `unsafe`; access is governed by 2.3 |
| `p.Load() T`, `p.Store(v T)` | No | Read or write a `T`. When `T` is move-only, `Load` is a bitwise copy: afterward at most one of the two copies may be used or destroyed (1.1 item 6) |
| `p.At(i int) T` | No | Equivalent to `p.Add(i).Load()` |
| `p.LoadVolatile() T`, `p.StoreVolatile(v T)` | No | Volatile access (2.4) |
| `p.Raw() *T` | No | Convert to a borrow. This borrow has no origin and the checker does not track its lifetime; the author of `unsafe(…)` guarantees it is valid whenever used and does not conflict with other borrows |
| `unsafe.Cast[U](p) unsafe.Ptr[U]` | No | Reinterpret type (end of 1.1: no type-based aliasing rule). When relying on struct layout, the type should carry `@assert(CLayout)` (`Spec3.1.5`); `goc vet` warns if a struct without it is used as source or target |
| `unsafe.Adopt(p)`, `unsafe.Leak(x)` | No / Yes | Adopt or relinquish ownership (`Spec31.1.5`) |
| `unsafe.Sizeof`, `unsafe.Alignof` | Yes | Layout queries |

### 2.2 Access by Name vs. Access via Raw Pointer

Uses an "address-exposed" model:

```go
p := unsafe.Of(&x)
x = 5
unsafe(p.Store(6))
print(x)          // 6: well-defined
```

- Reading or writing a variable by name is an instantaneous borrow (`Spec12.2.3`). Between it and accesses via raw pointers, the only requirements are: no conflict with live borrows (1.1 item 2) and no data race (1.1 item 5). Access by name does **not** invalidate previously derived raw pointers.
- Therefore, the compiler cannot assume that a variable whose raw pointer has been taken "has no other path of modification": across raw pointer reads/writes and unknown calls, it must be treated as a value in memory. Variables whose raw pointer has never been taken and that have not been borrowed to unknown code are unaffected.

### 2.3 Integers and Pointers

Uses an "exposed provenance" model:

- An object's address is **exposed** if it has been converted to an integer via `p.Addr()`, or passed by pointer to C/C++ (as an argument or written into memory visible to C).
- Accessing a pointer obtained via `unsafe.FromAddr` is defined if and only if the address falls within:
  1. a live object whose address has been exposed (within bounds and aligned per 1.1 item 1); or
  2. memory not belonging to any goc object: MMIO registers, linker-script-defined regions, or memory allocated by C/C++. Such accesses are platform-defined.
- For objects whose address has never been exposed, the compiler may assume pointers constructed from integers cannot reach them.
- Bare-metal registers: `r := unsafe.FromAddr[uint32](0x4002_0014)`, then use volatile access per 2.4.

### 2.4 `volatile`

- `p.LoadVolatile()`, `p.StoreVolatile(v)`: each call is exactly one access of size `T`, never elided, merged, or split; volatile accesses are not reordered with respect to one another. It is not an atomic operation and not a memory fence: it may be reordered with ordinary accesses; multi-threaded synchronization must use the mechanisms in 2.5.
- `T` may only be an integer, floating-point number, `bool`, or `unsafe.Ptr[U]`.
- Imported C/C++ (`Spec32`): `volatile T*` is already `unsafe.Ptr[T]` per `Spec32.2.2`; reading and writing `volatile` members of structs are unsafe operations (`Spec28.2.2`) and compile to volatile accesses.

### 2.5 Memory Model

Adopts the C++11 memory model (including C++20 revisions). No translation is needed when sharing memory with C/C++: C/C++ atomic operations, `pthread_mutex`, and `std::mutex` belong to the same model as goc's synchronization primitives.

- **Data races** are undefined behavior (1.1 item 5), defined as in C++.
- **Atomic operations**: in v0.1, all `sync/atomic` operations are `seq_cst` (as in Go's memory model), and there is a total order over all `seq_cst` operations.
- **happens-before** (as in Go's memory model):
  1. Completion of package initialization happens before `main` begins (`Spec17`).
  2. The *n*-th unlock of a `sync.Mutex` happens before the *n+1*-th lock returns.
  3. Completion of the function inside `sync.Once` happens before any `Do` call returns.
  4. Within the same thread, earlier in program order happens before later; happens-before is transitive.

  The language has no built-in syntax for spawning threads or sending messages (`Spec26`), so the Go memory model rules for `go` statements and channels do not appear here. Thread entry points and queues provided by libraries each document the relationships they establish and implement them using the primitives above or platform primitives; thread entry points exposing a safe interface at least guarantee that the call spawning a thread happens before the thread starts executing, and thread termination happens before the call waiting on it returns (`Spec26.1.4`).

## 3. Rejected Alternatives

| Alternative | Reason for Rejection |
|---|---|
| Omit the list, "the author of unsafe code is responsible" | What one is responsible for is undefined; what assumptions compiler optimizations (noalias, readonly) rely on would also be undefined |
| Add type-based aliasing rules (C's strict aliasing) | Limited optimization gain, and the most commonly triggered UB in C; borrow rules already give the compiler stronger non-aliasing information |
| Reading uninitialized memory byte-by-byte yields an arbitrary but definite value | Designated UB in v0.1, can be relaxed to well-defined later; the reverse is not possible |
| After converting a borrow to a raw pointer, the original borrow is no longer live, or its lifetime extends to the last use of the raw pointer | The former turns `unsafe.Of(&x)` into an off switch for borrow checking and prevents noalias optimizations; the latter requires the checker to track where raw pointers go, which fails once stored in structs or passed to C |
| Allow safe interfaces to depend on `drop` running | Violates `Spec16.2.2` |
| Switch stacks on every C call (Go's approach) | Violates `Spec0.5.1` and multiplies call overhead by dozens of times |
| Unit of auditing is only functions containing `unsafe` | Functions in the same package without `unsafe` can directly corrupt field invariants (`Reset` in 1.4) |
| Safety boundary is the type: only a type's own methods can write its fields | Inconsistent with Go's package-level visibility; same-package helpers and tests would all have to be rewritten |
| Add `unsafe` fields in v0.1 (writing them is an unsafe operation) | Only narrows audit scope without affecting safety; can be added later without breaking existing code |
| Access by name invalidates previously derived raw pointers (Rust's Stacked/Tree Borrows) | Complex rules that `unsafe` authors easily trip over; inconsistent with the C/C++ mental model, making mixed code harder to reason about |
| Pointers created from integers can only access memory not belonging to any object (strict provenance) | Idioms like exchanging pointers with C or hashing by address and recovering the pointer would be undefined; "exposing" once allows them, with cost limited to exposed objects |
| Custom memory model, or following Go's wording alone | Requires translation when sharing memory with C/C++; Go's model does not cover non-`seq_cst` atomics or C synchronization primitives |
| Provide explicit memory orderings (`Relaxed`, `Acquire`, `Release`) in v0.1 | One of the easiest areas to misuse; can be added later without breaking existing code |

## 4. Forward Compatibility

Can be relaxed later (turning undefined behavior into well-defined behavior) without breaking existing code:

- Reading uninitialized memory as bytes (yielding an unspecified but stable value)
- Finer-grained "borrow is live" rules, allowing more interleavings of raw pointers and borrows
- Dedicated annotation for "logically owns `T`," replacing inference from field types in 1.5
- `unsafe` fields: fields declared `unsafe len int`, where writing (and mutably borrowing) them is an unsafe operation, shrinking audit scope from the whole package back to `unsafe` sites
- Explicit memory orderings in `sync/atomic` (`Relaxed`, `Acquire`, `Release`, `AcqRel`)
- Volatile access on more types

Fixed upon release: the list in 1.1 may only shrink, not grow (newly added unsafe operations may bring new entries, but existing operations will not acquire new undefined behaviors); the five items "that can be relied upon" in 1.3; the operations in 2.1 and their safety; the "address-exposed" model in 2.2; the memory model and happens-before relations in 2.5.

## 5. Implementation Gaps

There are currently no known implementation gaps. The main body of this specification defines obligations of `unsafe` code authors rather than compiler frontend checks. The compiler already uses noalias assumptions on parameters for optimization; all operations on `unsafe.Cell[T]` and `unsafe.Ptr` (2.1, including `LoadVolatile` and `StoreVolatile`, restricted to integers, floats, `bool`, and `unsafe.Ptr`, compiled to LLVM `load volatile` and `store volatile`) are implemented; `p.Add` compiles to `getelementptr` without `inbounds`; `sync/atomic` operations are all `seq_cst` (2.5); `goc audit` lists fields read in `unsafe(…)` within a package as well as all locations in the package that write, swap, mutate in place via methods or builtins, or take writable borrows of those fields (1.7); standard library types with `unsafe.Ptr` fields have been audited one by one against 1.5: those owning heap objects (`future.Task`, `future.Frame`) have `drop` declarations and are move-only, while the rest point into fields of the same handle (`rc`, `sync.Mutex`) or executor frames without owning them.
