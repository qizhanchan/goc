# Spec11. Type Properties Summary

Every type has six properties, all derived by the compiler from the type's structure rather than declared manually (the sole exception is `unsafe @assume`, `Spec3.1.2`, `Spec3.1.3`).
There is also a seventh property, "relocatable", which all of this language's own types satisfy and only imported C++ types may lack (1.6):

| Property | Question asked | Corresponding constraint | Defined in |
|---|---|---|---|
| Copy category | Is `a` still usable after `b := a`? | `Copy` | `Spec13.1.1`, `Spec14.1.1` |
| Zero value | Is `var x T` usable without assignment? | `Zero` | `Spec7.1.2` |
| Comparable | Can `==` be used, and can it be a map key? | `comparable` | 1.3 |
| Borrow-free | Can it outlive the current function? | `Owned` | 1.1, `Spec24.2.3` |
| Transferable | Can it be handed off to another thread? | `Sendable` | 1.1, `Spec24.2.3` |
| Shareable | Can it be read concurrently by multiple threads? | `Shareable` | 1.1, `Spec24.2.3` |

## 1. Rules

### 1.1 Master Table

"Follows `T`" means it has the property whenever `T` does. There are four copy categories: **bitwise**, **with code** (together called *copyable*), **move-only**, and **exclusive borrow** (treated as move-only, plus reborrowing, `Spec14.1.1`).

| Type | Copy | Zero value | What `==` compares | `Owned` | `Sendable` | `Shareable` |
|---|---|---|---|---|---|---|
| `bool`, integers, floats | Bitwise | Yes | Value | Yes | Yes | Yes |
| `string` | With code | `""` | Content | Yes | Yes | Yes |
| `error` | With code | `nil` | Whether it is the same error object | Yes | Yes | Yes |
| `*const T` | Bitwise | No | Address | No | When `T` is `Shareable` | When `T` is `Shareable` |
| `*T` | Exclusive borrow | No | Address | No | Follows `T` | When `T` is `Shareable` |
| `[]const T` | Bitwise | Empty | Not comparable | No | When `T` is `Shareable` | When `T` is `Shareable` |
| `[]T` | Exclusive borrow | Empty | Not comparable | No | Follows `T` | When `T` is `Shareable` |
| `Box[T]` | Move-only | No | Not comparable | Follows `T` | Follows `T` | Follows `T` |
| `Vec[T]` | Move-only | Empty | Not comparable | Follows `T` | Follows `T` | Follows `T` |
| `map[K]V` | Move-only | Empty | Not comparable | Follows `K`, `V` | Follows `K`, `V` | Follows `K`, `V` |
| `[N]T` | Follows `T` | Follows `T` | Element by element | Follows `T` | Follows `T` | Follows `T` |
| `?T` | Follows `T` | `nil` | `Spec6.2.2` | Follows `T` | Follows `T` | Follows `T` |
| Struct | 1.2 | 1.2 | Field by field | 1.2 | 1.2 | 1.2 |
| Enum | 1.2 | `Spec8.2.2` | Variant first, then payload | 1.2 | 1.2 | 1.2 |
| `*const I` | Bitwise | No | Not comparable | No | When `I` embeds `Shareable` (`Spec24.2.9`) | When `I` embeds `Shareable` |
| `*I` | Exclusive borrow | No | Not comparable | No | When `I` embeds `Sendable` | When `I` embeds `Shareable` |
| `Box[I]` | Move-only | No | Not comparable | Yes | When `I` embeds `Sendable` | When `I` embeds `Shareable` |
| `Box[func(A) R]` | Move-only | No | Not comparable | Yes | With `& Sendable` suffix | With `& Shareable` suffix |
| Closure type (`Spec19.2.4`) | Move-only | No | Not comparable | By captures | By captures (`Spec24.2.8`) | By captures |
| `Box[async func(A) R]` (`Spec27.3.4`) | Same as `Box[func(A) R]` | | | | | |
| `future.Task[R]` (`Spec27.3.8`) | Move-only | No | Not comparable | Yes | When type has `& Sendable` suffix (all arguments to `future.New` are `Sendable`) | No |
| `future.Frame[R]` | Move-only | No | Not comparable | Yes | **No**: cannot change threads once started | No |
| `future.Waker` | With code | No | Not comparable | Yes | No | No |
| Function item (named function used as value) | Bitwise | — | Not comparable | Yes | Yes | Yes |
| `cell.Cell[T]`, `cell.RefCell[T]` | Move-only | Follows `T` | Not comparable | Follows `T` | Follows `T` | No |
| `sync/atomic` types | Move-only | Yes | Not comparable | Yes | Yes | Yes |
| `sync.Mutex[T]` | With code | No | Not comparable | Yes | When `T` is `Sendable` | When `T` is `Sendable` |
| `rc.Rc[T]`, `rc.Weak[T]` | With code | No | Not comparable | Yes | No | No |
| `unsafe.Cell[T]` (`Spec10.1.7`) | Move-only | Follows `T` | Not comparable | Follows `T` | Follows `T` | No |
| `unsafe.Ptr[T]` (`T` not a function type) | Bitwise | Null pointer | Address | **Follows `T`** | No | No |
| `unsafe.Ptr[func(A) R]` | Bitwise | Null pointer | Address | Yes | Yes | Yes |
| `unsafe.Closure[func(A) R]` | Bitwise | No | Not comparable | **No** | No | No |
| Named type `type N U` | Follows `U` | Follows `U` | Follows `U` | Follows `U` | Follows `U` | Follows `U` |
| Type parameter `T` | Copyable when `Copy` in constraint | When `Zero` | When `comparable` | When `Owned` | When `Sendable` | When `Shareable` |
| Imported C/C++ types, opaque foreign types | `Spec32.2.6` | `Spec32.2.6` | Not comparable | `Spec32.2.6` | When trivially copyable, no pointer members, no `mutable` members | Same as left |

The `*const I` row follows the same rule as `*const T`: a read-only pointer can be copied into multiple copies and distributed to multiple threads, so for it to be transferable, what it points to must be shareable.
Opaque runtime or foreign C/C++ types are never comparable and cannot be map keys.

**Raw pointers and borrow checking.** Borrow checking does not track raw pointers (`Spec28.2.4`): they have no lifetime and can be aliased freely. However, when the type a raw pointer points to carries borrows,
a type holding it cannot be considered "borrow-free"—a container `List[T]` written with raw pointers (with field `unsafe.Ptr[node[T]]`) logically owns `T`,
so `List[*const X]` carries borrows. Therefore, `Owned` on `unsafe.Ptr[T]` follows `T`. `unsafe.Closure` does not see the types of its captures, so it is never `Owned`.
To put a raw pointer in a type that is "independent of type arguments", write `unsafe.Ptr[byte]` and use `unsafe.Cast` when accessing it.

For a type containing raw pointers to cross threads, use `unsafe @assume(Sendable, Shareable)`. When placed on a generic type, it asserts that
"when all type arguments satisfy this property, this type satisfies it" (`Spec3.1.3`): `List[rc.Rc[X]]` does not become `Sendable` as a result.

### 1.2 Derivation for Structs, Enums, and Arrays

- **Copy category** takes the strictest among all fields (payloads, elements): if any member is move-only or an exclusive borrow, the type is move-only;
  otherwise if any member is copy-with-code, it is copy-with-code; otherwise bitwise. Any type with a `drop` declaration is always move-only (`Spec16.2.5`).
- **Zero value**: all fields have one; for enums, depends on the variant marked `default`, and without such a variant there is no zero value (`Spec8.2.2`); types with a `drop` declaration have none (`Spec16.2.5`).
- **Comparable**, **`Owned`**, **`Sendable`**, **`Shareable`**: satisfied only if all fields (or payloads of all variants) satisfy it.
- Fieldless structs and payloadless enums: bitwise, comparable, and satisfy all three properties; structs have a zero value, and enums have a zero value when a variant is marked `default`.
- These properties are part of an exported type's public contract: adding a `Vec` field to an exported struct turns it from copyable to move-only,
  causing code that uses it to fail to compile. To pin a property, an author writes `@assert(…)` on the type (`Spec3.1.5`): it does not alter derivation, and only reports an error at the declaration
  if the derived result fails the assertion. `goc vet` also reports such changes when comparing two versions.

### 1.3 `==` and `!=`

- Both operands must have the same type (untyped constants are converted first); comparison between `?T` and `T` is in `Spec6.2.2`; `*T` and `*const T` can be compared with each other.
- Using `==` on types marked "Not comparable" in the table above (including opaque runtime or C/C++ types) is a compile error. The types satisfying `comparable` are exactly the comparable types in the table above.
- What each type compares:
  - Numbers: value. Floating-point follows IEEE 754: NaN is not equal to any value, `+0 == -0` (`Spec4.1.5`).
  - `string`: byte content.
  - Pointers, raw pointers: address. `a == b` does not dereference; to compare the pointed-to values, write `*a == *b`.
  - `error`: whether it is the same error object. `err == io.EOF` holds for package-level declared error values (same as Go);
    two calls to `errors.New("x")` produce two distinct objects and are not equal (same as Go). To check by content or type, use `errors.Is` or `errors.As`.
  - Arrays, structs: element by element, field by field, in declaration order, stopping at the first inequality. Padding bytes do not participate.
  - Enums: first compare whether it is the same variant, then compare the payload (`Spec8.2.4`).
- `x == nil` holds only for `?T` and `error` (`Spec7.1.1`) and does not require `T` to be comparable.
- Map keys require `comparable` and `Copy` (`Spec7.1.3`), so `*T` (exclusive borrow) can be compared but cannot be a map key.

### 1.4 `<`, `<=`, `>`, `>=`

Allowed only for integers, floats, `string` (lexicographical by byte), and named types whose underlying type is one of these. The standard library constraint `cmp.Ordered` is the type set of these types.
`bool`, pointers, enums, structs, and arrays have no ordering.

### 1.5 Shared Handles Can Only Hold Borrow-Free Values

The type arguments `T` to `rc.Rc[T]`, `rc.Weak[T]`, and `sync.Mutex[T]` must satisfy `Owned`, or else it is a compile error.
Handle types written by users with `unsafe` (where multiple values point to the same object, such as library queues) have the same obligation, expressed by the author using the constraint `[T Owned]` (`Spec29.1.6`).

Rationale: borrow checking relies on "a value has a single owner, and a borrow cannot outlive what it borrows", checked per variable.
Once a handle is copied, the same object has multiple holders with different lifetimes: putting a borrow of a short-lived variable in through one handle
and taking it out through another longer-lived handle would escape borrow checking.

For the same reason, conversions that erase concrete type information also require `Owned`, because once erased, the type no longer reveals the borrows it carries:
`Box[T]` to `Box[I]` (`Spec23.2.5`), to `Box[func(A) R]` (`Spec19.2.3`), and to `error` (`Spec5.1.2`).

Whichever properties the erased type has, the conversion requires the concrete type to have those properties:

| Conversion target | Target properties | Requirements on concrete type |
|---|---|---|
| `Box[I]` | `Owned`; has `Sendable` / `Shareable` when `I` embeds them | `Owned`, plus whichever `I` embeds |
| `Box[func(A) R]` | `Owned`; has `Sendable` / `Shareable` when suffixed | `Owned`, plus whichever the suffix specifies (`Spec24.2.8`) |
| `error` | Has all of `Owned`, `Sendable`, `Shareable` | **All three**: an `error` can be sent to another thread and held by multiple threads concurrently |

Thus an error type cannot contain `rc.Rc[T]`, `cell.Cell[T]`, or borrows.

Containers with a single owner are not subject to this restriction: `Vec[*const T]`, `map[K]*const V`, `Box[View]`, and structs with borrow fields are all allowed; they are checked along with their owning variable.

### 1.6 Relocatable

- Values of all of this language's own types can be moved bitwise to another address (`Spec16.2.3`). `move`, function returns, container growth, and swap assignments all rely on this;
  containers written with `unsafe` may assume it for any type that can be a type argument.
- Imported C++ types are not necessarily relocatable: classes with a user-defined move constructor or destructor that are not asserted with `unsafe @relocatable` are **non-relocatable** (`Spec32.2.9`).
  Structs and arrays containing such members are also non-relocatable.
- A value of a non-relocatable type can only live in: a local variable (constructed in place), a `Box[T]` (constructed in place on the heap), behind a pointer,
  or as a struct field or array element (making that struct or array non-relocatable as well).
- It cannot be `move`d, cannot be a `move` parameter, cannot be an element of `Vec` or `map`, and cannot be a type argument (except to `Box[T]`).
  When used as a result, the callee constructs it in place at the location provided by the caller; this does not count as relocating.
- This is the strict end: a path to relocate non-relocatable types "using their own move constructor" can be added later without breaking existing code.
- Where and with what expressions they are constructed is specified in 1.7.

### 1.7 In-Place Construction

A value of a non-relocatable type `T` can only be produced at the location where it will ultimately reside.

1. **Construction expressions**: only the following can produce a value of `T` in place:
   - A call whose result type is `T`: functions of this language, imported C++ functions, and constructors.
   - A composite literal: each non-relocatable field or element value within it must itself be a construction expression; omitted fields are constructed in place by the default constructor.
   - Zero value in `var x T`: default constructor (`Spec32.2.6`).

   Named places (variables, fields, `*p`, `v[i]`) are not construction expressions: using one as a value would be a relocation.
2. **In-place construction positions**: construction expressions may appear only in the following positions, which may nest:
   - Initializer of a local variable: `x := e`, `var x T = e`.
   - Argument to `new(e)`: constructed directly on the heap.
   - Operand of `return`: constructed at the result location provided by the caller; multiple results each have their own location.
   - Field or element of a composite literal, provided the literal itself is in an in-place construction position.
   - Argument passed to a value parameter: constructed at a statement-level temporary slot, passed by read-only borrow (`Spec13.1.2`), and destructed at the end of the statement (`Spec16.2.2`).
   - Expression statement: the result of `mk()` is destructed at the end of the statement.

   Example: in `return S{p: mkPinned()}`, `S` is constructed at the result location provided by the caller, and the result of `mkPinned` is constructed in the `p` field of that location.
3. **Result convention**: for a function whose result is a non-relocatable type, the result is always returned via an address provided by the caller (corresponding to C++17 guaranteed copy elision).
   `return x` (where `x` is a local variable or parameter) is a compile error: that would be a relocation, and C++ NRVO is not guaranteed to happen.
4. **No whole-value assignment**: in v0.1, assigning to a non-relocatable place as a whole is a compile error: `x = e`, `s.p = e`, `*b = e`, as well as whole-value assignment to structs and arrays containing such fields.
   - Destructing before constructing: if `e` reads `x` (`x = f(&x)`), it would read an already-destructed object.
   - Constructing to a temporary and moving over: the type cannot be relocated.
   - Calling C++'s assignment operator: its meaning is defined by the class itself, while the syntax looks like ordinary assignment.

   To replace with a new value, either let the old place end (leave the block) or hold it in a `Box` and swap in a new `Box` (`Box[T]` itself is relocatable).
   Swap assignment (`Spec14.1.3`), `mem.Replace`, and `mem.Swap` all require relocation and cannot be used anyway (1.6: cannot be type arguments).
5. **Scope of v0.1.** v0.1 implements only the strictest subset of rules 1–3: non-relocatable values are produced solely by the zero value of `var x T` (default constructor; `var` of a struct or array containing such fields default-constructs each in place).
   Calls returning a non-relocatable type (functions in this language, imported functions, and constructors) are compile errors, as are composite literals that omit or provide non-relocatable fields; such objects are obtained via C++ factory functions returning `std::unique_ptr`, or declared as local variables and initialized through pointers.
   The remaining construction expressions and positions in rules 1–3 will be opened later (4) without changing the meaning of existing code.

## 2. Differences from Go

| Form | Go | Here |
|---|---|---|
| `p == q` (pointers) | Compares addresses | Same |
| `a == b` (Go's `*T` is `Box[T]` here) | Compares addresses | Compile error; write `*a == *b` to compare contents |
| `err == io.EOF` | Compares dynamic type and value | Compares whether it is the same object; same result for package-level error values |
| `f == nil`, `s == nil`, `m == nil` (functions, slices, maps) | Allowed | Compile error (`Spec7.1.1`) |
| `==` on interface values | Panics if dynamic type is not comparable | Compile error (`Spec23.2.9`) |
| `==` on structs and arrays | Allowed when all fields are comparable | Same |

## 3. Rejected Alternatives

| Alternative | Reason for rejection |
|---|---|
| `==` on `Box[T]` compares addresses | Two `Box`es always point to different objects, so the result would always be false and useless; code ported from Go's `*T` would mistakenly think it still compares identity |
| `==` on `Box[T]` compares contents (Rust's approach) | The same syntax compares addresses in Go. Disallowed for now; opening it to compare contents later does not break existing code |
| `==` on `rc.Rc[T]` compares whether it is the same object | Viable, but there is no consensus on whether `==` should mean "handle equality" or "content equality"; use library function `rc.Same(a, b)` for now; `r.ID()` (a `uintptr`, equal for handles to the same value while one lives) serves as a map key |
| `==` on `error` compares contents, or disallow `==` entirely | The error object's concrete type is not visible in `error`, so field-by-field comparison is impossible; Go idiom already compares package-level error object identity or uses `errors.Is` |
| Allow handle types to hold borrows, tracking each copy in borrow checking | Requires lifetime parameters in types (Rust's `Rc<&'a T>`), which this language explicitly avoids from the start |
| Treat `unsafe.Ptr[T]` as `Owned` for any `T` | Under `Spec10.1.8`, `list.List` and `arena` are ordinary libraries whose fields are raw pointers. Treating all `unsafe.Ptr[T]` as `Owned` would make `list.List[*const X]` appear borrow-free, allowing `mem.Swap(&long, &short)` to swap a short-lived borrow into a long-lived list, and allowing it into `rc.Rc`, `Box[I]`, and package-level variables |
| Require only `Owned` when converting to `error` | `error` satisfies `Sendable` and `Shareable`. Putting an `rc.Rc[X]` inside an error type, sending it to another thread, and copying it via `*const E` obtained from `errors.As` would cause a data race on the non-atomic reference count |
| Require only that `I` embeds `Sendable` for `*const I` to be `Sendable` | A read-only pointer can be copied and sent to multiple threads; an object embedding only `Sendable` and not `Shareable` is unsafe for concurrent read-only access from multiple cores |
| Have type authors declare properties explicitly (Rust's `derive(Copy)`) | Every small struct would need an extra line; people coming from Go expect `Point` to be directly assignable. The trade-off is that adding a field can silently change properties, which `@assert` and `goc vet` guard against |
| Move non-relocatable C++ types bitwise, or invoke move constructors on every move | libstdc++'s `std::string` is self-referential, so bitwise moving is UB; invoking move constructors on every move would invalidate `Spec16.2.3` and break `unsafe` containers |
| Allow whole-value assignment or `return x` for non-relocatable types | Destructing before constructing in whole-value assignment lets the RHS read a destructed object, and calling C++'s assignment operator has opaque semantics; `return x` relies on NRVO, which C++ does not guarantee |

## 4. Forward Compatibility

Disallowed in v0.1, can be opened later without breaking existing code:

- `==` on `Box[T]` and `rc.Rc[T]`
- `==` on slices, `Vec`, and `map`
- Relaxing "No" cells in the table above (only changing "No" to "Yes")
- Treating `unsafe.Ptr[T]` and `unsafe.Closure` as `Owned` in more cases; adding a "logically owns `T`" annotation on a type instead of deriving from fields
- Moving non-relocatable types by value (1.6)
- In-place construction of calls and composite literals of non-relocatable types at the positions in 1.7 rule 2 (1.7 rule 5)
- Whole-value assignment to non-relocatable places (1.7 rule 4): either mapping to C++'s move-assignment operator, or defining it as "destruct then construct in place" while checking that the RHS does not read the LHS

Fixed at release: all "Yes" cells in the 1.1 table and what `==` compares; the derivation rules in 1.2; 1.5; returning results via caller-provided addresses in 1.7.

## 5. Implementation Gaps

There are currently no known implementation gaps. Comparability checks (`Vec`/`map`/`Box`/`rc.Rc`/functions/interfaces/opaque types cannot use `==`; `map` keys require `comparable & Copy`), predeclared constraints such as `Copy` and `Zero`, `Owned` checks for `rc.Rc`/`rc.Weak`/`sync.Mutex`, `Owned`/`Sendable`/`Shareable` requirements when converting to `Box[I]` and `error`, `Owned` derivation for `unsafe.Ptr[T]`, disallowing non-relocatable types as type arguments, checking constraints at generic type use sites, checking type parameter properties at definitions, the v0.1 construction scope for non-relocatable types (1.7 rule 5) and disallowing whole-value assignment (1.7 rule 4), and imported type properties per `Spec32.2.6` (trivially copyable classes are copyable, types with pointer members do not satisfy `Owned`, and types with `mutable` members do not satisfy `Shareable`) are all implemented.
