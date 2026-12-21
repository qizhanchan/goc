# Spec10. Predeclared Library Types and the Language–Library Boundary

The only predeclared library types are `Vec[T]` and `Box[T]`: they have dedicated syntax that cannot be expressed without language support.
All other library types live in packages and must be imported before use. A small subset of them must be known to the language (because they carry properties such as "interior mutability" or "executes code on copy").
This specification lists that subset in full; library types outside this list have no language behavior that user-defined types cannot obtain.

## 1. Rules

### 1.1 Predeclared Library Types

There are only two, in the universe scope, requiring no import (`Spec2.1.3`):

| Type | Syntax provided by the language |
|---|---|
| `Vec[T]` | Literal `Vec[T]{a, b}`; `make(Vec[T], n)`, `make(Vec[T], n, cap)`; `append`; `len`, `cap`; indexing `v[i]`; slicing `v[lo:hi]` (produces a view); `range`; implicit conversion to `[]const T` in argument position (`Spec13.1.5`); conversions `Vec[byte](s)` and `string(v)`; the methods in 1.2 |
| `Box[T]` | `new(x)`; dereference `*b`; automatic dereference when selecting fields or calling methods through it; implicit conversion `*Box[T]` to `*T` (`Spec13.1.5`); `b.Ptr()` (1.4); conversion to `Box[I]` (`Spec23.2.5`); `case Box[T]` in a type switch (`Spec23.2.8`) |

- `Vec[T]`: owned, growable, move-only; its zero value is empty and does not allocate.
- `Box[T]`: owns a heap-allocated `T`, move-only, has no zero value. `Box[T]{…}` is not a valid composite literal; constructing a `Box[T]` must use `new(…)` (such as `new(T{…})`).
- Whether either is `Owned`, `Sendable`, or `Shareable` follows `T`.
- Popping, removing, truncating, and inserting on `Vec` are predeclared methods on it (1.2, `Spec14.1.6`), not built-in syntax or library functions.

### 1.2 Predeclared Methods on `Vec` and `map`

```go
func (v *Vec[T]) Insert(i int, move x T)   // insert before index i; panics if i > len(v)
func (v *Vec[T]) Pop() ?T from *v          // take the last element; nil if empty
func (v *Vec[T]) Remove(i int) T from *v   // take element at index i, shifting subsequent elements forward; panics if out of bounds
func (v *Vec[T]) Truncate(n int)           // keep only the first n elements, destroying the rest; panics if n > len(v)
func (v *Vec[T]) Clear()                   // equivalent to Truncate(0), keeping capacity

func (m *map[K]V) Take(k K) ?V from *m     // take the value for key k and delete the key; nil if absent
func (m *map[K]V) Clear()                  // delete all keys
```

- Only these seven exist. `Vec` and `map` have no other methods, users cannot declare methods on them, and they satisfy no interface with methods.
- Why they are methods rather than `slices.Insert(&v, i, x)`: an ordinary function cannot store a borrow carried by one parameter into another parameter (`Spec15.2.4`),
  so a library-function version of `Insert` would have to constrain `T Owned`, leaving `Vec[[]const byte]` and `Vec[*const Node]` with only `append` to add elements.
  Methods take the "kept in the receiver" path, which works for any `T`. Call sites also do not need to write `&v` (`Spec13.1.8`).
- The usual way to add an element remains `v = append(v, x)`; there is no `Push`.
- The three methods that extract elements are written with `from *v` and `from *m` (`Spec12.2.7`): the result carries whatever borrows the element originally carried, and the container is released after the call.
  Thus `a := v.Pop(); b := v.Pop(); n := len(v)` is valid. Without `from *v`, under the elision rules `v` would remain writably borrowed for as long as `a` is alive.

### 1.3 Using `Vec`, `map`, and Arrays Through Pointers

When `p` has type `*C` or `*const C`, where `C` is `Vec[T]`, `map[K]V`, or `[N]T`, the following forms automatically dereference `p`, equivalent to writing them on `*p`:

| Form | Equivalent to |
|---|---|
| `p[i]`, `p[k]`, `p[lo:hi]` | `(*p)[i]`, `(*p)[k]`, `(*p)[lo:hi]` |
| `&p[i]`, `&p[k]` | `&(*p)[i]`, `&(*p)[k]` |
| `len(p)`, `cap(p)` | `len(*p)`, `cap(*p)` |
| `for … := range p` | `for … := range *p` |
| `delete(p, k)` | `delete(*p, k)` |
| `p.Insert(…)`, etc. (methods in 1.2) | receiver is `p` |

`append` is not included: `*p = append(*p, x)` is written out as usual so the assignment target remains visible. The same applies to `Box[C]` (which already auto-dereferences).
Read-only vs. writable follows `p`: through `*const C`, only reading is allowed.

Rationale: `Vec` and `map` are values here, so letting a callee modify one requires passing a pointer; `*Vec[T]` and `*map[K]V` are much more common than in Go,
and Go already auto-dereferences pointers to arrays in this way.

### 1.4 `Cell` and `RefCell` Live in a Package

`Cell[T]` and `RefCell[T]` are no longer predeclared identifiers; they live in package `cell`: `cell.Cell[T]` and `cell.RefCell[T]`.
This package belongs to the core layer (does not use the heap) and is usable on bare metal.

**Guards and `Ptr` borrow what they come from.** `RefCell`'s run-time check holds only while the guard lives, so every link of the chain is borrow-checked (`Spec12`):

- `c.Borrow()` and `c.BorrowMut()` give the guards `RefGuard[T]` and `RefMutGuard[T]`. A guard borrows `c` read-only: while it lives, `c` cannot be assigned, moved or dropped. A guard has a `drop`, so its destruction is a use (`Spec12.2.3`).
- A guard's `g.Ptr()` gives `*const T` (`RefGuard`) or `*T` (`RefMutGuard`) and borrows `g`: read-only for a read guard, mutably for a write guard, so one guard has only one usable `*T` at a time. The pointer cannot outlive the guard: not past the guard's block, not returned.
- `Box[T]`'s `b.Ptr()` is a pointer to the value it holds and borrows `b`: a `*T` where `b` is a writable place, a `*const T` where it is read-only (through a `*const`, a value parameter that borrows its argument; as in 1.3). `b` owns what it points to, so assigning or moving `b` while the borrow lives is a compile error.
- An address inside what a call's result points to (`&(*f())[i]`, `&(*f()).x`, `&(*g.Ptr())[0]`) carries the borrows that result carries.

### 1.5 Library Types Known to the Language

The following types live in packages, but the language must know their properties. The v0.1 list is closed: it lists handles that "execute code on copy"
and types used by built-in language syntax. Types that are merely internally mutable do not need to be in this table; they are written using `unsafe.Cell[T]` (1.7).
Among these, shared handles (`sync.Mutex[T]`, `rc.Rc[T]`, `rc.Weak[T]`) require `T` to satisfy `Owned` (`Spec11.1.5`); all properties of each type are given in `Spec11.1.1`.
All `sync/atomic` operations are `seq_cst`, and unlocking a `sync.Mutex` happens-before the next lock acquisition returns: see `Spec29.2.5` for the memory model.

Locking a `sync.Mutex` (`With`, etc.):

- **Threads wait for the lock.** When the lock is held by another thread, the current thread blocks until the holder releases it. Locking is not a yield point (the only yield point is `await` inside an `async` function, `Spec26.1.2`);
  the callback to `With` is synchronous and cannot `await`, so holding a lock cannot span a suspension point (`Spec27.3.6`).
- **Relocking on the same thread panics** ("recursive lock"): the lock records the thread holding it, so this check is deterministic. Deadlock itself is not undefined behavior (`Spec29.1.1`); here it is simply detected when it can be.
  A framework that multiplexes multiple tasks on a single thread therefore must not suspend one piece of code while it holds a lock and let another piece acquire the same lock; when it needs a lock that "waits by task", it provides its own (`Spec26.1.4`).
- Fairness is unspecified: the order in which waiters are woken is not guaranteed.

| Type | Property the language needs to know | Copy category | Zero value | `Sendable` | `Shareable` |
|---|---|---|---|---|---|
| `cell.Cell[T]` (`T` must satisfy `Copy`) | Interior mutability: `Set` is allowed through `*const` | Move-only (`Spec13.1.1`) | If `T` has one | Follows `T` | No |
| `cell.RefCell[T]` | Interior mutability; borrowing rules checked at runtime, panicking on conflict | Move-only | If `T` has one | Follows `T` | No |
| `sync/atomic` types | Interior mutability; operations are atomic | Move-only | Yes | Yes | Yes |
| `sync.Mutex[T]` | Handle: copies share the same lock, reference count is atomic; threads wait for the lock | Copy with code | No; created with `sync.NewMutex` | When `T` satisfies `Sendable` | When `T` satisfies `Sendable` |
| `rc.Rc[T]`, `rc.Weak[T]` | Handle: copies share the same object, reference count is non-atomic | Copy with code | No | No | No |

`cell.NewCell[T](v)` and `cell.NewRefCell[T](v)` construct a cell from a value: when `T` has no zero value (such as a type with `drop`, `Spec16.2.5`), this is the only way to construct one.

The language's own types that also carry these properties are listed here for reference: `string` and `error` (copy with code, atomic reference count, `Spec11.1.1`).
Function values are not in this list: closures are move-only anonymous structs, not handles (`Spec19.2.4`).

Several names in the `future` package used by `async` and `await` (`New`, `Task`, `Frame`, `Poll`, `Context`, `Waker`) are also known to the language; their rules and properties are in `Spec27.3.8` and `Spec11.1.1`.
They neither spawn threads nor schedule: advancing a `Frame` is the job of an executor in a library.

This table contains no thread-spawning types and no channels: concurrency primitives are ordinary library types (1.8, `Spec26.1.5`),
and thread boundaries are expressed through constraints on signatures (`Spec26.1.3`).

### 1.6 Dereferencing `rc.Rc[T]`

When `r` has type `rc.Rc[T]`, `*r` is the shared value `r` points to, and is a **read-only place**:

- **Selecting through `r` selects through `*r`**: `r.f` is `(*r).f`, and `r.M()` calls `T`'s `*const T` method (also when `r` is a pointer to an `rc.Rc[T]`).
  `T`'s own members come first: the handle's own methods `Get`, `With`, `StrongCount`, `ID`, `Same`, `Downgrade` and `Ptr` are reached by `r.name` only when `T` has no member of that name; a defined type over an `rc.Rc` (`type H rc.Rc[S]`) reaches its own methods before either.
  So on an `rc.Rc[cell.RefCell[X]]` write `r.BorrowMut()` and `r.With(func(x *X) {…})` directly.
- **`&r` lends the shared value**: where a `*const T` (or a `*const I` for an interface `T` satisfies) is wanted, `&r` is one; with no type wanted (`h := &r`)
  it is a `*const rc.Rc[T]`, converted implicitly where a `*const T` is wanted (`Spec13.1.5`), and selecting through it reaches `T` too. An argument that wants a `*const T` takes `r` itself.
  A writable `*rc.Rc[T]` (to replace the handle itself) is asked for by the type wanted.
- Reading out a copyable value (`x := *r`) copies as usual.
- Cannot be written: `*r = v`, `(*r).f = v`, and `*T` methods are compile errors. To mutate a shared value, put `cell.Cell` or `cell.RefCell` inside `T` (1.7).
- Cannot be moved out: `move *r` and `move (*r).f` are compile errors.
- `r` must be a place (a variable, field, `*p`): `*f()` is a compile error, since the temporary handle would be released at the end of the statement.
- **Borrowing `*r` borrows `r`** (`Spec12.2.1`): while the borrow is alive, `r` cannot be assigned to or moved away, so the reference count cannot drop to zero and the value will not be destroyed.
  The value in an `Rc` does not move on the heap, so the borrow can span an `await` (`r` lives in the frame; `Spec27.3.6` only restricts borrows from `RefCell`).
- `rc.Weak[T]` has no dereference: call `Upgrade` first.

```go
h := &hr                     // hr is rc.Rc[Handler]
await h.Serve(&req, &w)      // synchronous With cannot do this: callbacks cannot await
```

### 1.7 How These Properties Propagate to User Types

- When a struct, array, or enum contains an internally mutable type, it is itself internally mutable: it is move-only (`Spec13.1.1`) and does not satisfy `Shareable`
  (unless that member itself satisfies it, such as an atomic type), and the compiler does not assume that what `*const` points to is immutable.
- When a struct contains a handle, copying it copies field by field, incrementing the handle field's reference count.
- **The root of interior mutability is `unsafe.Cell[T]`.** It is a box holding a `T` about which the language knows only one thing: the `T` behind `*const unsafe.Cell[T]`
  may be mutated. It has a safe method `func (c *const unsafe.Cell[T]) Ptr() unsafe.Ptr[T]`; reading or writing through that raw pointer is an unsafe operation (`Spec28.2.2`).
  In v0.1, `unsafe.Cell[T]` is constructed via its zero value (`var c unsafe.Cell[T]` or `unsafe.Cell[T]{}`) and written through `Ptr()`.
  It is move-only and does not satisfy `Shareable`; its other properties follow `T` (`Spec11.1.1`). `cell.Cell`, `cell.RefCell`, atomic types, and `sync.Mutex`
  are conceptually wrappers adding a safe interface around it; users and the standard library write new internally mutable types (read-write locks, `Once`, object pools, lock-free queues)
  using it, adding `unsafe @assume(Shareable)` when they can be shared across threads.
- Modifying bytes pointed to by `*const` via `unsafe` without going through `unsafe.Cell[T]` (or one of the inherently internally mutable types in 1.5) is undefined behavior (`Spec29.1.2`).
- **Methods on internally mutable synchronization types take read-only receivers.** The `sync/atomic` types, locking on `sync.Mutex[T]`, and methods on `sync.RWMutex`, `sync.Once`, and `sync.WaitGroup`
  take `*const T` receivers (where Go uses `*T`): the mutation happens inside internal atomic units and does not count as a write for the caller. Thus package-level locks and atomics do not require
  `unsafe` (`Spec17.2.3`: taking a writable borrow of a package-level variable requires `unsafe`), and a single value can be used simultaneously by multiple threads through `*const T` (the meaning of `Shareable`).
  A method's read-only-ness is part of its signature (`Spec23.2.4`) and must match when satisfying an interface. User types of the same kind written with `unsafe.Cell` should follow this convention.
  `sync.Cond` is an exception and remains `*Cond`: it stores a writable borrow `L *Locker` that `Wait` unlocks through, and a `Cond` carrying it does not satisfy `Shareable` anyway.
- User code cannot define types that "execute code on copy" in v0.1 (`Spec16.2.7`). "Execute code on destruction" is declared with `drop` (`Spec16.2.4`).

### 1.8 Outside the List

Standard library types outside 1.1 and 1.5 (`arena.Arena`, `arena.Handle`, `list.List`, `os.File`, `net.Conn`, as well as concurrency primitives such as threads, queues, and scopes) are ordinary library types:

- Their methods are ordinary methods, iteration uses iterators (`Spec21.2.6`), and they have no special syntax.
- The language specification does not mention them; how they are implemented internally (`unsafe`, runtime support) is up to the library.

### 1.9 No `&*`

`&*x` (and `&(*x)`) is not a form of the language, whatever `x` is; the diagnostic names the form to write. Each of its former uses has a more direct form:

| Former form | Form now |
|---|---|
| `&*b` (`b` a `Box[T]`) where a pointer to `T` is wanted | `&b`: lends the value `b` holds and, like `&*b`, borrows `b`; an argument that wants a `*const T` takes `b` itself (`Spec13.1.5`) |
| `&*b` with no type wanted (`p := &*b`, a type argument to infer) | `b.Ptr()`; `&b` is a `*Box[T]` there |
| `(&*b).M()`, `(&*b).(T)` | `b.M()`, `b.(T)`: selecting through and asserting on a `Box` already reach the value it holds |
| `&*r`, `(&*r).M()` (`r` an `rc.Rc[T]`) | `&r`, `r`, `r.M()` (1.6) |
| `&*r` with no type wanted | `r.Ptr()`: a `*const T`, like `b.Ptr()` |
| `&o` (`o` a `?Box[T]` or `?rc.Rc[T]` narrowed non-nil) | `&o`: lends the value inside, as `&b` does |
| `(&**x).(T)` (`x` an `rc.Rc[Box[I]]`, or a pointer to a `Box[I]` or an `rc.Rc[Box[I]]`) | `x.(T)`: the assertion goes through handles and pointers to the `Box[I]` inside; with an `rc.Rc` or a `*const` on the way it is read-only and asserts only `*const T`, `?*const T` |
| `&*p` (`p` a pointer): a reborrow | `p`: a pointer that is not moved is reborrowed, and `p` is usable again once the new borrow ends (`Spec14.1.1`) |
| `&*p` (`p` a `*const ?T` whose `*p` is narrowed non-nil) | `p`: with `*p` narrowed, reading `p` gives a `*const T` (`Spec6`); the `*const ?T` itself is asked for by the type wanted |

## 2. Rejected Alternatives

| Alternative | Reason for rejection |
|---|---|
| Keep `Cell` and `RefCell` as predeclared identifiers | `Cell` is a very common user type name (table cells, grid cells); they have no dedicated syntax and are the same kind of thing as `rc.Rc` and `sync.Mutex` yet wouldn't be in a package |
| Also promote `Rc` and `Mutex` to predeclared identifiers | The fewer predeclared names the better; not every program uses them |
| Put `Vec` and `Box` in packages too (e.g., `vec.Vec[T]`) | They have dedicated syntax (`append`, `new`, literals all point to them); writing a package prefix everywhere would also be too verbose |
| Have the compiler know more standard library containers (e.g., `list.List`, `arena`) | User-written containers of the same kind wouldn't benefit; see `Spec21.2.6` |
| Keep the list of internally mutable types closed so users cannot define a new root | Standard library types outside the list need it themselves: `sync.RWMutex`, `sync.Once`, queues sending/receiving through `*const`. Without `unsafe.Cell[T]`, their implementations would fall into undefined behavior |
| Make `Vec` insert/pop library functions | Conflicts with `Spec15.2.4`; see 1.2 |
| Do not auto-dereference `Vec`, `map`, and arrays through pointers; always write `(*p)[k]` | `Vec` and `map` are values in this language, so `*Vec[T]` and `*map[K]V` are common, and Go already auto-dereferences pointers to arrays |
| Keep only `With` on `rc.Rc[T]`, or add an async `With` | Synchronous `With` cannot be used across `await`, forcing every library to write `unsafe`; async `With` would require turning the callback into an `async` function value with more rules, all to express the single idea of "borrowing `r`" |
| Have the language know specific concurrency library types (e.g., task scopes), or make `sync.Mutex` wait by task and yield the thread | The language has no concept of tasks and knows no specific concurrency library (`Spec26`). Concurrency entry points with borrows use callback parameters (fork-join) or `unsafe func` (`Spec26.1.3`) |

## 3. Forward Compatibility

Disallowed in v0.1, can be opened later without breaking existing code:

- User-defined handle types (`Spec16.2.7`)
- Adding new types to the list in 1.5
- Parameter annotations meaning "the object pointed to by this pointer parameter ends before the call returns" (`Spec15.6`), allowing scoped concurrency entry points without `unsafe`
- Additional predeclared methods on `Vec` and `map`; `append` shorthand on `*p`; constructor functions for `unsafe.Cell[T]` (such as `unsafe.NewCell`)

Fixed at release: the only predeclared library types are `Vec` and `Box`; the names and meanings of the seven methods in 1.2; the properties of the types in the 1.5 table; `unsafe.Cell[T]` as the root of interior mutability.

## 4. Implementation Gaps

There are currently no known implementation gaps. The borrows of guards and `Ptr` (1.4) are covered by `tests/goc/spec/fail_W2_guard_ptr_escape.goc`, `fail_W1_box_ptr_escape.goc` and `W2_guard_ptr_ok.goc`. Rejecting `Box[T]{…}` (1.1), the seven predeclared methods on `Vec`/`map` (1.2), auto-dereferencing containers through pointers (1.3), the `cell` package (1.4), `sync.Mutex` waiting by thread and panicking on recursive locking (1.5), dereferencing `rc.Rc[T]` (1.6), and `unsafe.Cell[T]` with read-only receivers on synchronization types (1.7) are all implemented; `arena.Arena`, `arena.Handle`, and `Deque` in `container/deque` are ordinary library types (their methods are ordinary methods, and `Deque` is traversed via an iterator), and closing `os.File`, `net.Conn`, and `net.Listener` is done by `drop` declarations in the library (1.8). The methods of `rc.Rc`, `rc.Weak`, and `sync.Mutex` are written in their respective packages (generic functions such as `rc.rcGet`), so they have method sets and satisfy interfaces like ordinary types; when called directly, the compiler generates the same operations inline (1.5: the language only depends on their properties).
