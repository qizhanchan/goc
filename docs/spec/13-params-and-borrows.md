# Spec13. Value Parameters, Read-Only Borrows, and Call-Site Conversions

**A value parameter of a copyable type is a copy; a value parameter of a move-only type is a read-only borrow.**
This specification formalizes this rule and specifies which conversions at call sites are implicit: read-only borrows are implicit in argument position, writable borrows always write `&`, and moves always write `move`.
A value parameter only means "I want its value": if the result needs to point into the caller's object, the parameter must be written as a pointer or view.

## 1. Rules

### 1.1 Copy Categories of Types

Types fall into four copy categories (see `Spec11.1.1`): bitwise copy, copy with code (together called **copyable**), move-only, and exclusive borrow. A struct takes the strictest category among its fields.

**Types with interior mutability are not copyable and are classified as move-only.** This includes `cell.Cell[T]`, `cell.RefCell[T]`, `sync/atomic` types, `unsafe.Cell[T]`,
and structs, arrays, and enums containing them.

- Rationale: copying a counter or the state of a lock is almost always a bug (Go relies on `go vet`'s copylocks check), and it would pit "value parameters are copies" against
  "mutating through a read-only path".
- Shared handles are unaffected: copies of `sync.Mutex[T]` and `rc.Rc[T]` point to the same object and remain copyable.

### 1.2 Four Ways to Write a Parameter

| Form | Argument is copyable | Argument is move-only |
|---|---|---|
| `x T` | **Copy**: the function's own variable; assignable, caller unaffected | **Read-only borrow**: cannot be assigned, mutated, or moved out of |
| `x *const T` | Read-only borrow, guaranteed to point to the caller's object | Read-only borrow, guaranteed to point to the caller's object; the result may borrow from it (1.3) |
| `x *T` | Writable borrow | Writable borrow |
| `move x T` | See `Spec15.2.2`: redundant and has no effect when borrow-free; `goc vet` warns | Moved in, invalidating the caller's variable; call site writes `move` (`Spec14.1.1`, `Spec15`) |

- Receivers work the same way: `(x T)`, `(x *const T)`, `(x *T)`, and consuming receivers `(move x T)` (`Spec15.2.6`, called as `(move x).M()`).
- Type parameters: `x T` (where `T` is a type parameter) is checked at the definition site as "move-only"—cannot be assigned or copied out—unless the constraint guarantees `T` is copyable (`Spec24`).
- For read-only parameters, write `T`. Write `*const T` only when 1.3 requires it.

### 1.3 Whether a Result Can Borrow From a Parameter

- Value parameters and value receivers mean "just give me its value": a result cannot borrow from **its own storage**, **whether its type is copyable or move-only**.
  `return &p.x` is an error, just like returning the address of a local variable.
- This restriction applies only to the value parameter's own storage; a result may borrow from **borrows carried by** a value parameter (what its pointer or view fields point to).
- When the parameter itself is a pointer (`*const T`, `*T`), view (`[]const T`, `[]T`), or optional pointer (`?*T`, `?*const T`), the borrow is of the object or elements it points to and is not subject to this restriction.
  To let a result point into the caller's object, write the parameter as a pointer or view.
- Elision rules: a method's result borrows from its receiver—the object pointed to by a pointer receiver, or the borrows carried by a value receiver;
  a function's result borrows from the sole borrow-carrying parameter. All other cases write `from`. The complete rules and `from` syntax are in `Spec12.2.7`.

Effect: if a signature's result has borrows, the parameters must contain a pointer, a view, or a value carrying them; where a borrow comes from is visible from reading the signature.

```go
type Pt struct{ x, y int }
func (p Pt) X() *const int        { return &p.x }   // Error: p is a value
func (p *const Pt) X() *const int { return &p.x }   // OK

type Table struct{ rows Vec[Row] }                  // move-only
func (t Table) Row(i int) *const Row        { return &t.rows[i] }   // Error: t is a value parameter
func (t *const Table) Row(i int) *const Row { return &t.rows[i] }   // OK
func first(rows []const Row) *const Row     { return &rows[0] }     // OK: borrows from elements pointed to by the view

type Req struct{ body []const byte }                // copyable, carries a borrow
func (r Req) Body() []const byte { return r.body }  // OK: borrows from the borrow carried by r
```

### 1.4 Aliasing During a Call

- A value parameter of a move-only type read-only borrows the argument for the duration of the call. Writably borrowing the same place in the same call is a compile error:
  `g(v, &v)` (`func g(v Vec[int], w *Vec[int])`).
- A value parameter of a copyable type is a copy, so `f(p, &p)` is valid and `a` is a snapshot from before the call (same as Go).
- An implementation may pass by address instead of actually copying, provided the difference is unobservable: when the argument is also writably borrowed in the same call, it must actually copy. In the specification it is always a copy.

### 1.5 Implicit Conversions

**Assignable contexts** are assignment, initialization, arguments, `return`, and fields/elements of composite literals. **Argument position** means call arguments, including variadic elements, excluding the receiver (see 1.8 for receivers).

Implicit in all assignable contexts:

| # | Source | Target | Reference |
|---|---|---|---|
| a | `*T` | `*const T` | |
| a | `[]T` | `[]const T` | |
| c | `*Box[T]` | `*T` | Unbox `Box` |
| c | `*const Box[T]` | `*const T` | Unbox `Box` |
| c | `*rc.Rc[T]`, `*const rc.Rc[T]` | `*const T` | The shared value is read-only (`Spec10.1.6`) |
| d | Pointer or `Box` of concrete type | Pointer or `Box` of dynamic interface | `Spec23.2.5` |
| e | `T`, `nil` | `?T` | `Spec6` |

Implicit only in argument position:

| # | Source | Target | Notes |
|---|---|---|---|
| g | Place expression or temporary of type `T` | `*const T` | **Implicit read-only borrow**. A temporary lives until the end of the enclosing full statement (same as `Spec18.2.3`) |
| b | Place expression or temporary of type `Vec[T]` | `[]const T` | Implicit read-only view, same as g |

g and b are implicit only in argument position for the same reason: a borrow stored in a variable or field, or returned as a result, lives longer than a single call and should be visible where it is written.
In all other assignable contexts, write them out: `&x`, `v[:]` (both produce read-only borrows when the target is `*const T` or `[]const T`, 1.6).

```go
send(buf)                                     // argument: implicitly borrowed as []const byte
r := Req{body: buf[:]}                        // field: must write [:]; buf cannot be modified while r is alive
func (s *const S) Items() []const T { return s.items[:] }
```

Never implicit; must be written out:

| Desired | Syntax |
|---|---|
| Writable borrow of a value | `&x` |
| Writable view of `Vec[T]`, `[N]T` | `v[:]`, `a[:]` |
| Read-only view of `[N]T` | `a[:]` |
| Read-only view of `Vec[T]` outside argument position | `v[:]` |
| Value pointed to by a pointer or `Box` | `*p`, `*b` |
| Writable borrow inside `Box[T]` | `&b` (then unbox `Box` via c) |

- When using `Vec`, `map`, or an array through a pointer, indexing, slicing, `len`, `cap`, `range`, and `delete` auto-dereference (`Spec10.1.3`):
  `p[i]` and `len(p)` do not need `(*p)[i]` or `len(*p)`. This is not a conversion, but a rule of those forms themselves.
- Chaining: a single conversion may apply at most one step from each of g or b, a or c, d, and e in that order (at most one of g and b).
  Example: `b` has type `Box[T]` and the parameter is `*const I`; the steps are g (`*const Box[T]`), c (`*const T`), d (`*const I`).
- `&b` (where `b` is `Box[T]`) has type `*Box[T]`; when the target is `*T` or `*I` it unboxes `Box` via c, when the target is `*Box[T]` it stays unchanged, and when there is no target type (`p := &b`) it is `*Box[T]`.
- Passing a pointer to a value parameter `x T` is written `f(*p)`: for a copyable type it copies; for a move-only type it borrows the pointed-to object, rather than moving out.

### 1.6 Which Kind of Borrow `&x` Produces

The type of `&x` is determined by whether `x` is writable and by the target type:

| `x` | Target type | `&x` |
|---|---|---|
| Writable place | `*T`, or no target type (`p := &x`) | `*T`, writable borrow |
| Writable place | `*const T` (or a type convertible only from `*const T`, such as `*const I`) | `*const T`, **read-only borrow**: does not go through a writable borrow and downgrade |
| Read-only place (reached through `*const`, a value parameter, or a read-only borrow) | Any | `*const T`, read-only borrow |

- Thus `Pair{a: &x, b: &x}` (where both fields are `*const T`) is valid: both are read-only borrows. If the fields are `*T`, it is two writable borrows and errors.
- Slice expressions `x[lo:hi]` and `x[:]` follow the same rule: when the target is `[]const T`, it is a read-only borrow.
- The target type comes from assignment, initialization, arguments, `return`, or composite literal fields ("assignable contexts").
- When `x` is a narrowed optional place, `Spec6.2.5` also applies.

### 1.7 Implicit Borrows and Type Inference

When inferring type parameters, matching without borrows is tried first; if all fail, g or b is tried on arguments. For `func sum[T any](xs []const T)`, `sum(v)` (where `v` is `Vec[int]`) infers `T = int` via b.
For `func id[T any](v *const T)`, `id(p)` (where `p` is `*const P`) infers `T = P`, and `id(x)` (where `x` is `P`) also infers `T = P`.

### 1.8 Receiver of a Method Call

`x.M(…)` handles `x` according to `M`'s receiver declaration:

| Receiver | `x` is a writable place | `x` is a read-only place or path | `x` is a temporary | `x` is `*T`, `Box[T]` | `x` is `*const T` |
|---|---|---|---|---|---|
| `(r T)` | Copyable: copy; move-only: read-only borrow | Same as left | Same as left | Auto-dereference, same as left | Auto-dereference, same as left |
| `(r *const T)` | Implicit read-only borrow | Implicit read-only borrow | Allowed; lives until end of statement | Convert to read-only | Pass directly |
| `(r *T)` | Implicit writable borrow | **Compile error** | **Compile error** | Reborrow | **Compile error** |

- A method call is the only place where a writable borrow is taken implicitly (same as Go: `x.Inc()` automatically takes the address).
- Calling a `*T` receiver method on a temporary is a compile error (same as Go: `mk().Inc()` is not addressable), as the mutation would be lost.
- `m[k].M()` on a map element (where `M` has a `*T` receiver) is a compile error (`Spec7.1.4`): an implicit `&` here would not match the meaning of an explicit `&m[k]` (a non-inserting lookup).
- A receiver's writable borrow takes effect only after all arguments have been evaluated and the call begins (`Spec12.2.6`): `s.Add(s.Count())` and `v.Insert(len(v), move x)` are valid.

## 2. Examples

```go
func show(o Order) string            // read-only; Order contains Vec, so it is a borrow
func total(o *const Order) int       // equivalent, not recommended
func discount(o *Order, pct int)     // writable
func archive(move o Order)           // takes ownership

show(o)             // borrow
total(o)            // g: implicit read-only borrow, no &o needed
discount(&o, 10)    // writable must write &
archive(move o)     // move; o cannot be used afterward

var b Box[Order] = new(Order{})
show(*b)            // borrows the object b points to
total(b)            // g + c
discount(&b, 10)    // &b unboxes Box
```

## 3. Rejected Alternatives

| Alternative | Reason for rejection |
|---|---|
| Make all value parameters read-only borrows | Copyable parameters couldn't be assigned to inside the function; `f(p, &p)` would become an error, differing from Go |
| Make all value parameters copies or moves, with all borrows explicit (Rust's approach) | Every read-only `Vec` or struct parameter would have to write `*const` and `&` |
| Make writable borrows implicit too (`discount(o, 10)`) | Call sites wouldn't show that `o` can be modified |
| Auto-dereference pointers to values in argument position (`show(p)`) | Go also requires `*p`; implicit dereference plus implicit copy hides copies from the reader |
| Do not allow implicit read-only borrows in argument position, requiring `&x` | "Passing a value to an interface parameter" in `Spec23.2.3` would become an isolated exception |
| Make `Vec[T]` to `[]const T` implicit in all assignable contexts | `Req{body: buf}` would silently leave a long-lived borrow, while `var p *const Vec[byte] = buf` still requires `&buf` |
| Keep internally mutable types copyable | `func bump(n atomic.Int64) { n.Add(1) }` would mutate a copy with no error |
| Do not provide `*Box[T]` -> `*T` unboxing, leaving only `&*b` | Redundant syntax; `&*` is no longer a form of the language (`Spec10.1.9`) |
| Disallow results from borrowing from copyable value parameters while allowing them to borrow from move-only value parameters | Rules would vary by type, and signatures wouldn't show where borrows come from |
| Write consuming parameters as `var x T` with no marker at the call site | `var` is the wrong word, and the call site wouldn't show that the argument is taken away |
| Have `&x` take a writable borrow first and downgrade when the target is `*const T` | False conflict on `Pair{a: &x, b: &x}` |

## 4. Forward Compatibility

Disallowed in v0.1, can be opened later without breaking existing code:

- Implicit conversion from `[N]T` to `[]const T`
- Implicit read-only borrows outside argument position (such as `var p *const T = x`, `r := Req{body: buf}`); the most likely to open first is `return`, where the borrow is visible in the signature
- Explicit copy protocol for internally mutable types
- Results borrowing from value parameters of move-only types

Fixed at release:

- Value parameters of copyable types are copies; value parameters of move-only types are read-only borrows
- Writable borrows must write `&` or `[:]` (except method receivers), and moves must write `move` (`Spec14.1.1`)
- Internally mutable types are not copyable
- Borrows of temporaries live until the end of the full statement

## 5. Implementation Gaps

There are currently no known implementation gaps. Internally mutable types being non-copyable (1.1), disallowing assignment to value parameters (1.2, checked at the definition site in generic functions), disallowing results from borrowing from value parameters and value receivers (1.3), aliasing checks during calls (1.4), implicit read-only borrows in argument position and `Box` unboxing conversions (1.5), `&x` choosing borrow kind from target (1.6), and disallowing `*T` method calls on temporaries (1.8) are all implemented.
