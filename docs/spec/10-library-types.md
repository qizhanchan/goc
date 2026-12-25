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
| `Box[T]` | `Box(x)` (1.1.1); dereference `*b`; automatic dereference when selecting fields or calling methods through it; implicit conversion `*Box[T]` to `*T` (`Spec13.1.5`); `&b` points to the value inside (1.9); conversion to `Box[I]` (`Spec23.2.5`); `case Box[T]` in a type switch (`Spec23.2.8`) |

- `Vec[T]`: owned, growable, move-only; its zero value is empty and does not allocate.
- `Box[T]`: owns a heap-allocated `T`, move-only, has no zero value. The only way to make one is `Box(x)`.
- Whether either is `Owned`, `Sendable`, or `Shareable` follows `T`.
- Popping, removing, truncating, and inserting on `Vec` are predeclared methods on it (1.2, `Spec14.1.6`), not built-in syntax or library functions.

#### 1.1.1 `Box(x)`

`Box(x)` puts the value `x` on the heap and gives a `Box[T]`, `T` being `x`'s type. It is the only way to allocate a single value.

- Where a `Box[U]` is wanted, `U` decides: `var f Box[float64] = Box(1)`; for an interface it is a `Box[I]` at once: `var s Box[Shape] = Box(Sq{4})`.
- A move-only variable is given with `Box(move x)`.
- The argument is a value, not a type: write the zero value out, `Box(T{})`, `Box(0)`. A call takes no type argument (`Box[T](x)`) and there is no literal `Box[T]{…}`; both are compile errors: the type goes where the box goes, one way to say it.
- A `Box[E]` converts implicitly to `error` (`Spec5.1.2`) and to `Box[I]` (`Spec23.2.5`).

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

### 1.4 Choosing a Type

| To | One thread | Across threads |
|---|---|---|
| have one owner | `Box[T]` | `Box[T]` |
| share, read-only | `shared.Ptr[T]` | — |
| share and change | `shared.Var[T]` | `sync.Mutex[T]` |
| not share, but change in a read-only method (a counter, a cache) | `cell.Cell[T]` (a small copyable value), `cell.Var[T]` (any value) | `sync/atomic` |

- **`shared.Var[T]` and `cell.Var[T]`** have the same methods: `Get()` (`T` copyable), `Set(v)`, `With(func(x *T))`, `WithRO(func(x *const T))`, `Borrow()`, `BorrowMut()`.
  The first is a handle: its copies use one value. The second holds the value in place, cannot be copied, and has a zero value when `T` has one, so a struct literal can omit it.
- Conflicting uses are checked at run time: `With` and `BorrowMut` require that nothing else is using the value, `WithRO`, `Borrow` and `Get` that nothing else is changing it. Otherwise they panic (`Spec34.4.6`), as relocking a `sync.Mutex` does.
- `shared.NewPtr(x)`, `shared.NewVar(x)`, `cell.NewCell(x)`, `cell.NewVar(x)` and `sync.NewMutex(x)` make one from a value: `T` is the wanted type's, or else `x`'s (a constant takes its default type).
- Package `cell` does not use the heap; it is in the core layer and usable on bare metal. Package `shared` needs the heap.

**Guards.** A callback of `With` cannot `return` from the outer function; use `Borrow` or `BorrowMut` where that is needed, and `Lock()` for a `sync.Mutex`. They give a guard, used like a pointer to the value:
`g.f`, `g.M()`, `*g` and `&g` all reach the guarded value, read-only through `Borrow`. Every link is borrow-checked (`Spec12`):

- A guard borrows its `Var` or `Mutex` read-only: while it lives, that cannot be assigned, moved or dropped. A guard has a `drop`, so its destruction is a use (`Spec12.2.3`): it lives to the end of its block, not to the last line that names it. `mem.Drop(move g)` ends it earlier.
- A pointer obtained through a guard borrows the guard and cannot outlive it.
- A guard that is a temporary (`v.Borrow().n`) ends with its statement (`Spec12.2.3`): `return v.Borrow().n` leaves `v` free. Keep the guard in a variable to use a pointer or a view it gives in later statements, or to loop over what it guards.
- A guard cannot be alive across an `await` (`Spec27.3.6`), a temporary one included: `await f(v.Borrow().n)` is an error; read the value in a statement before.

**`m.Lock()`** locks a `sync.Mutex[T]` and gives a guard that writes; the guard's `drop` unlocks it, on every way out of the block, a panic that `runtime.Catch` takes included (`Spec22.1.5`).

```go
closed := t.mu.Lock().closed   // unlocked at the end of the statement
t.mu.Lock().n++

g := t.mu.Lock()               // locked to the end of the block
if g.closed {
	return ErrClosed           // unlocked here too
}
g.items.push(x)
```

- There is no `Unlock`. A statement that is only `m.Lock()`, and `defer m.Lock()`, are compile errors: they would unlock at once.
- A guard does not satisfy `Owned`, `Sendable` or `Shareable`: it cannot be handed to another thread, so the thread that locked unlocks. A pointer from it (`&g`) can be lent to one like any `*T` (`Spec26.1.3`).
- Two guards of one `Mutex` in one statement (`m.Lock().a + m.Lock().b`) relock it on the same thread, which panics (1.5): take one guard. The target of an assignment is evaluated first, so `m.Lock().n = f()` calls `f` with the lock held.
- `m.Lock` can only be called; it is no method value and satisfies no interface method.

### 1.5 Library Types Known to the Language

The following types live in packages, but the language must know their properties. The v0.1 list is closed: it lists handles that "execute code on copy"
and types used by built-in language syntax. Types that are merely internally mutable do not need to be in this table; they are written using `unsafe.Cell[T]` (1.7).
Among these, shared handles (`sync.Mutex[T]`, `shared.Ptr[T]`, `shared.Var[T]`) require `T` to satisfy `Owned` (`Spec11.1.5`); all properties of each type are given in `Spec11.1.1`.
All `sync/atomic` operations are `seq_cst`, and unlocking a `sync.Mutex` happens-before the next lock acquisition returns: see `Spec29.2.5` for the memory model.

Locking a `sync.Mutex` (`With`, `Lock`, `Get`):

- **Threads wait for the lock.** When the lock is held by another thread, the current thread blocks until the holder releases it. Locking is not a yield point (the only yield point is `await` inside an `async` function, `Spec26.1.2`);
  the callback to `With` is synchronous and cannot `await`, and a guard cannot be alive across one, so holding a lock cannot span a suspension point (`Spec27.3.6`).
- **Relocking on the same thread panics** ("recursive lock"): the lock records the thread holding it, so this check is deterministic. Deadlock itself is not undefined behavior (`Spec29.1.1`); here it is simply detected when it can be.
  A framework that multiplexes multiple tasks on a single thread therefore must not suspend one piece of code while it holds a lock and let another piece acquire the same lock; when it needs a lock that "waits by task", it provides its own (`Spec26.1.4`).
- Fairness is unspecified: the order in which waiters are woken is not guaranteed.

| Type | Property the language needs to know | Copy category | Zero value | `Sendable` | `Shareable` |
|---|---|---|---|---|---|
| `cell.Cell[T]` (`T` must satisfy `Copy`) | Interior mutability: `Set` is allowed through `*const` | Move-only (`Spec13.1.1`) | If `T` has one | Follows `T` | No |
| `cell.Var[T]` | Interior mutability; borrowing rules checked at runtime, panicking on conflict | Move-only | If `T` has one | Follows `T` | No |
| `sync/atomic` types | Interior mutability; operations are atomic | Move-only | Yes | Yes | Yes |
| `sync.Mutex[T]` | Handle: copies share the same lock, reference count is atomic; threads wait for the lock | Copy with code | No; created with `sync.NewMutex` | When `T` satisfies `Sendable` | When `T` satisfies `Sendable` |
| `shared.Ptr[T]`, `shared.Var[T]`, `shared.Weak[H]` (`H` one of the first two) | Handle: copies share the same object, reference count is non-atomic | Copy with code | No | No | No |


The language's own types that also carry these properties are listed here for reference: `string` and `error` (copy with code, atomic reference count, `Spec11.1.1`).
Function values are not in this list: closures are move-only anonymous structs, not handles (`Spec19.2.4`).

Several names in the `future` package used by `async` and `await` (`New`, `Task`, `Frame`, `Poll`, `Context`, `Waker`) are also known to the language; their rules and properties are in `Spec27.3.8` and `Spec11.1.1`.
They neither spawn threads nor schedule: advancing a `Frame` is the job of an executor in a library.

This table contains no thread-spawning types and no channels: concurrency primitives are ordinary library types (1.8, `Spec26.1.5`),
and thread boundaries are expressed through constraints on signatures (`Spec26.1.3`).

### 1.6 `shared.Ptr[T]`

When `p` has type `shared.Ptr[T]`, `*p` is the shared value, a **read-only place**:

- `p.f` and `p.M()` are `(*p).f` and `(*p).M()` (`M` a read-only method; through a pointer to the handle too). **The handle has no methods of its own**, so no member `T` ever gains can clash with one.
  The operations on handles are package functions: `shared.Same(a, b)` (one value?), `shared.ID(p)` (an identity, usable as a map key), `shared.Count(p)`, `shared.WeakOf(p)`. They take a `shared.Var` as well.
- `&p` is a `*const T` (1.9); an argument that wants a `*const T` takes `p` itself. To replace the handle, ask for a `*shared.Ptr[T]` by type.
- Reading out a copyable value (`x := *p`) copies as usual. The value cannot be written or moved out. To change a shared value, use `shared.Var[T]`.
- `p` must be a place (a variable, field, `*q`): `*f()` is a compile error, since the temporary handle would be released at the end of the statement.
- **Borrowing `*p` borrows `p`** (`Spec12.2.1`): while the borrow lives, `p` cannot be assigned or moved away, so the value is not destroyed. It does not move on the heap, so the borrow can span an `await`.
- `shared.Weak[H]` breaks reference cycles: it does not keep the value alive, and `w.Upgrade()` gives a `?H`.

```go
type Node struct {
	Kids   Vec[shared.Var[Node]]
	Parent ?shared.Weak[shared.Var[Node]]
}
```

### 1.7 How These Properties Propagate to User Types

- When a struct, array, or enum contains an internally mutable type, it is itself internally mutable: it is move-only (`Spec13.1.1`) and does not satisfy `Shareable`
  (unless that member itself satisfies it, such as an atomic type), and the compiler does not assume that what `*const` points to is immutable.
- When a struct contains a handle, copying it copies field by field, incrementing the handle field's reference count.
- **The root of interior mutability is `unsafe.Cell[T]`.** It is a box holding a `T` about which the language knows only one thing: the `T` behind `*const unsafe.Cell[T]`
  may be mutated. It has a safe method `func (c *const unsafe.Cell[T]) Ptr() unsafe.Ptr[T]`; reading or writing through that raw pointer is an unsafe operation (`Spec28.2.2`).
  In v0.1, `unsafe.Cell[T]` is constructed via its zero value (`var c unsafe.Cell[T]` or `unsafe.Cell[T]{}`) and written through `Ptr()`.
  It is move-only and does not satisfy `Shareable`; its other properties follow `T` (`Spec11.1.1`). `cell.Cell`, `cell.Var`, atomic types, and `sync.Mutex`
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

### 1.9 `&x` Points to the Value Inside

When `x` is a `Box[T]`, a `shared.Ptr[T]`, a guard, or a `?T` narrowed non-nil, `&x` is a pointer to **the value inside**, borrowing `x`:

| `x` | `p := &x` |
|---|---|
| `Box[T]` | `*T` (`*const T` where `x` is read-only) |
| `shared.Ptr[T]`, a guard of `Borrow()` | `*const T` |
| a guard of `BorrowMut()` | `*T` |
| a narrowed `?T` | `*T`; one step further for a `Box[U]` or `shared.Ptr[U]` inside: `*U`, `*const U` |

- A pointer to the outer value is asked for by type: `var p *Box[T] = &b`, or a parameter declared `*Box[T]` or `*?T`.
- Type inference looks at such an `&x` last: in `mem.Replace(&b, move v)`, `v` gives `T = Box[N]`, so `&b` is a `*Box[N]`.
- When a type parameter can be inferred only from one such `&x`, both readings are tried: the pointer to the value inside and the pointer to `x` itself. If only one type-checks for the call, constraints included, it is that one: `mem.Take(&b)` takes what is in the box, since a `Box` has no zero value. **If both do, it is a compile error** and the type argument is written out:
  ```go
  if h.a != nil {                  // h.a is a ?A
  	x := mem.Take(&h.a)      // Error: two readings
  	x := mem.Take[?A](&h.a)  // Leaves nil
  	x := mem.Take[A](&h.a)   // Leaves a zero A: h.a is still not nil
  }
  ```
  A read-only parameter (`*const T`) is never asked about: nothing is written through it and nothing is left behind, so it takes the value inside.
  A guard has one reading only, the value it guards. Where several such `&x` give one type parameter between them (`mem.Swap(&b1, &b2)`), it is the value inside.
- In a generic function the types written at its **definition** decide, not the instance: with `x` a `T`, `&x` is a `*T` even where `T` is a `Box[N]`; only with `x` a `Box[T]` does it point to the `T` inside.
  The body of a `const if` or `const for` that depends on a type parameter is not checked at the definition (`Spec24.2.6`); in it, an `&x` with no type wanted always points to `x` itself.
- `&*x` is not a form of the language: write `&x` for a `Box` or `shared.Ptr`; a pointer that is not moved is reborrowed, so write `p` (`Spec14.1.1`); with `*p` a narrowed `?T`, `p` is the pointer to the `T` where one is wanted (`Spec6.2.5`).
- Selecting and asserting go through handles and pointers anyway: `b.M()`, `b.(T)`; read-only when a `shared.Ptr` or a `*const` is on the way.

## 2. Rejected Alternatives

See the section for Spec10 in [Spec35](35-rationale.md).

## 3. Forward Compatibility

Disallowed in v0.1, can be opened later without breaking existing code:

- User-defined handle types (`Spec16.2.7`)
- Adding new types to the list in 1.5
- Parameter annotations meaning "the object pointed to by this pointer parameter ends before the call returns" (`Spec15.6`), allowing scoped concurrency entry points without `unsafe`
- Additional predeclared methods on `Vec` and `map`; `append` shorthand on `*p`; constructor functions for `unsafe.Cell[T]` (such as `unsafe.NewCell`)

Fixed at release: the only predeclared library types are `Vec` and `Box`; the names and meanings of the seven methods in 1.2; the properties of the types in the 1.5 table; `&x` pointing to the value inside (1.9); `unsafe.Cell[T]` as the root of interior mutability.
