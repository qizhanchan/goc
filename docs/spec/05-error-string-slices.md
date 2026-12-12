# Spec5. `error`, `string`, Views, and Arrays

This document specifies the four built-in composite value types of the language: `error`, `string`, views (`[]T`, `[]const T`), and arrays (`[N]T`).

## 1. `error`

### 1.1 Type

- `error` is a predeclared type occupying one machine word. Its value is `nil`, or points to an **error object**.
- The type of an error object is any concrete type with a read-only method `Error() string`.
- `error` is copied-with-code: after copying, both values point to the same error object with atomic reference counting; the error object is immutable (accessible only via read-only paths). For properties, see `Spec11.1.1`: has a zero value (`nil`), `==` compares whether two values refer to the same object, and satisfies `Owned`, `Sendable`, and `Shareable`.
- Layout: `nil` is 0; lowest bit 1 indicates a static error object (in the read-only segment; copying and destruction do not touch memory); lowest bit 0 indicates a heap-allocated error object. This is an implementation convention; `unsafe` code must not rely on it.
- Operations permitted on `error`: comparison with `nil`; `==`, `!=`; calling `Error()`; assignment, parameter passing, returning; functions in the `errors` package. Type assertions and type switches on it are not allowed (see `1.3`).

### 1.2 Obtaining an `error`

| Form | Result |
|---|---|
| `errors.New("msg")` in a package-level variable initializer with a string constant argument | Static error object, no allocation, usable in bare-metal |
| `errors.New(s)` or `fmt.Errorf(…)` elsewhere | Heap-allocated error object; each evaluation produces a new object (same as Go: two `errors.New("x")` are not equal) |
| A value of type `Box[E]` | Implicitly converts to `error` (in assignable contexts), taking ownership of the `Box`. Go's `return &NotFound{k}` is written `return new(NotFound{k})` |
| `nil` | No error |

- Conditions for `E` to convert to `error`: `E` has a read-only method `Error() string`; **`E` satisfies `Owned`, `Sendable`, and `Shareable`** (`Spec11.1.5`). Because an `error` may be sent to another thread or held concurrently by multiple threads, an error object cannot contain borrows, `rc.Rc`, or `cell.Cell`.
- Only `Box[E]` converts. Values `E`, `*E`, and `*const E` cannot be used directly as `error`: allocation must be visible (write `new`), and borrows cannot be hidden inside `error`.

### 1.3 Recovering the Concrete Type

- `errors.As[E](err)` returns `?*const E`: if the object type of `err` (or a wrapped error) is `E`, it points to it; otherwise `nil`. The result borrows from `err`: while it is alive, `err` is read-only borrowed and cannot be assigned to or destroyed. When wrapping it in your own function, write `from err` (`Spec12.2.7`).
- `errors.Is(err, target)` compares along the wrapping chain using `==`.
- Wrapping: if an error object has a method `Unwrap() error`, `errors.Is` and `errors.As` follow it (same as Go).
- Type assertions `err.(*E)` and type switches `switch err.(type)` are compile errors; diagnostics suggest `errors.As[E]`.
- An error object obtained through `error` is read-only; its ownership cannot be taken (it may have multiple holders).

## 2. `string`

### 2.1 Type and Operations

- `string` is an immutable sequence of bytes whose contents are not required to be valid UTF-8 (same as Go). Zero value is `""`.
- It is copied-with-code: copies share the same buffer with atomic reference counting. String literals live in the read-only segment and are not reference-counted. For properties, see `Spec11.1.1`.
- `len(s)` is the byte count. `s[i]` is the `i`-th `byte`, panicking if out of bounds; `s[i]` cannot be assigned to or have its address taken.
- `s[lo:hi]` is a `string` sharing the buffer with `s` without copying; indices must satisfy `0 <= lo <= hi <= len(s)`, otherwise panicking. While a substring is alive it retains the entire buffer; use `strings.Clone` to detach.
- `s + t` concatenates, allocating a new buffer; similarly for `+=`. Belongs to the alloc layer (see `docs/std/00-overview.md`).
- `==`, `!=`, `<`, `<=`, `>`, `>=` compare lexicographically by byte (`Spec11.1.3`, `Spec11.1.4`).
- `range` decodes UTF-8 (`Spec21.2.2`).
- In the bare-metal core layer (no heap), `string` can only be literals and their substrings, without concatenation.

### 2.2 Conversions

| Form | Meaning | Cost |
|---|---|---|
| `[]const byte(s)` | Views the bytes of `s` as a read-only view, borrowing from `s` | None |
| `string(b)`, where `b` is `[]const byte` (including implicit conversion from `[]byte` or `Vec[byte]`) | New `string` with a copy of `b`'s contents | Allocates and copies |
| `Vec[byte](s)` | New `Vec[byte]` with a copy of `s`'s contents | Allocates and copies |
| `string(r)`, where `r` is `rune` | UTF-8 encoding of `r`; U+FFFD if not a valid code point | Allocates |
| `Vec[rune](s)`, `string(rs)` (`rs` is `[]const rune`) | Decode, encode | Allocates |

- `[]byte(s)` and `make([]byte, n)` are compile errors: views do not own memory; diagnostics suggest `Vec[byte](s)` and `make(Vec[byte], n)`.
- `string(i)` (where `i` is an integer type other than `rune`) is a compile error, suggesting `strconv.Itoa` or `string(rune(i))` (Go's `vet` warns on this; here it is prohibited outright).
- There is no zero-copy conversion from `Vec[byte]` to `string`; `strings.Builder` serves that use case.

## 3. Views `[]T`, `[]const T`

### 3.1 Type

- `[]T` is a writable view and `[]const T` is a read-only view: a pointer plus a length, not owning the elements it points to. They are borrows (`Spec11.1.1`): `[]const T` is bitwise-copied, while `[]T` is an exclusive borrow. Zero value is an empty view.
- Views **have no capacity**. `cap(s)` on a view is a compile error; the first operand of `append` cannot be a view. Three-index slice expressions `s[lo:hi:max]` do not exist.
- `len(s)`; `s[i]` (panics if out of bounds); `s[lo:hi]` produces the same kind of view (requiring `0 <= lo <= hi <= len(s)`), as a reborrow.
- Where views come from:

  | Form | Result |
  |---|---|
  | `v[lo:hi]`, `v[:]`, where `v` is `Vec[T]`, `[N]T`, or another view | `[]T` in writable places; `[]const T` in read-only places or when target type is `[]const T` (`Spec13.1.6`) |
  | Implicit conversion from `Vec[T]` | `[]const T` (`Spec13.1.5`) |
  | `[]T{a, b, c}`, `[]const T{…}` | A view into an unnamed array (`3.2`) |
  | Function result | According to the borrow origin in the signature (`Spec12.2.7`) |

- `copy(dst, src)`: `dst` is `[]T`, `src` is `[]const T` or `string` (when `T` is `byte`); `T` must satisfy `Copy`. Copies `min(len(dst), len(src))` elements and returns that count; when the two regions overlap, the result is as if all elements were read before writing. For borrow flow, see `Spec12.2.12`.
- Views are not comparable (`Spec11.1.1`); compare contents with `slices.Equal` or `bytes.Equal`.

### 3.2 View Literals

`[]T{a, b, c}` does not allocate heap memory: it is an unnamed array of length 3 together with a view pointing to it.

- Inside a function body: the array is on the stack and lives until **the end of the enclosing block**. The view borrows from it and cannot outlive it—it cannot be returned or stored into a longer-lived object.
- Inside a package-level variable initializer: the array is static and lives until the end of the process. Read-only tables are written `var table = []const T{…}`.
- To own and grow elements, write `Vec[T]{a, b, c}`.

## 4. Arrays `[N]T`

### 4.1 Arrays

- `[N]T` stores `N` elements directly in the value. `N` is a non-negative integer constant; `[...]T{a, b}` determines `N` from the element count.
- It is a value: assignment and parameter passing copy or move the entire array. Copy category, zero value, comparability, `Owned`, etc. all follow `T` (`Spec11.1.1`).
- `[N]T{a, b}` specifies the first few elements, with the rest taking zero values (all elements must be given if `T` has no zero value); keyed syntax `[N]T{2: x}` matches Go.
- `len(a)` and `cap(a)` are the constant `N`. `a[i]`: out-of-bounds constant index is a compile error; out-of-bounds variable index panics (`Spec4.1.8`).
- `a[lo:hi]` and `a[:]` are views borrowing the array. There is no implicit conversion from arrays to views (`Spec13.1.5`).
- When elements are move-only, individual elements of an array cannot be moved out (`Spec14.1.1`); the whole array can be moved, or swap assignment can be used.
- Uses no heap; usable in the core layer.

## 5. Differences from Go

| Form | Go | Here |
|---|---|---|
| `return &MyErr{…}` (result is `error`) | Allowed | Compile error; write `return new(MyErr{…})` |
| `err.(*MyErr)`, `switch err.(type)` | Allowed | Compile error; write `errors.As[MyErr](err)` |
| `err == io.EOF` | Allowed | Identical |
| `[]byte(s)`, `make([]byte, n)` | Allocates | Compile error; write `Vec[byte](s)`, `make(Vec[byte], n)` |
| `s := []int{1, 2, 3}`, then `append(s, 4)` | Allowed | First line valid (no allocation), `append` is a compile error; to grow, write `Vec[int]{1, 2, 3}` |
| `return []int{1, 2, 3}` | Allowed (allocates) | Compile error: view borrows from block-scoped array; return `Vec[int]{1, 2, 3}` |
| `cap(s)`, `s[a:b:c]` (on slices) | Allowed | Compile error: views have no capacity |
| `string(65)` | `"A"` (`vet` warns) | Compile error |
| `s[i:j]` (string), `for i, r := range s`, `s + t` | | Identical |

Every difference is a compile error.

## 6. Rejected Alternatives

| Alternative | Reason for Rejection |
|---|---|
| Make `error` an ordinary dynamic interface (`Box[Error]`) | Then it would be move-only and could not be copied, stored as package-level sentinel values, or compared in multiple places like Go; `error` is defined as a built-in single-word type |
| Require only `Owned` when converting to `error` | `Spec11.1.5`: `error` can cross threads; an `rc.Rc` inside an error object would have its count modified simultaneously by two threads |
| Implicitly box a value `E` into `error` | Allocation would be invisible (`Spec0.2.4`, `Spec0.5.1`) |
| Also make `errors.New` with a constant argument inside function bodies a static object | Would turn `mk() == mk()` from false to true—same form, different meaning from Go |
| Allow type assertions or type switches on `error` | The result would either be a borrow (which is `errors.As`) or take ownership (impossible since error objects are shared); coexisting with `errors.As` would also introduce ambiguity over whether to walk the wrapping chain; one form is enough |
| Allow `string(i)` (integer other than `rune`) to compile and only warn in `goc vet` | Almost always a bug; prohibit outright |
| Make `[]T` both a view and `append`-able (Go's slice) | Without GC, "who owns the backing array" must be visible in the type (`Spec10.1.1`) |
| Set `cap(s)` of a view equal to `len(s)` | Same form, different meaning from Go |
| Keep the array of a view literal alive until the end of the function | A literal inside a loop needs a fresh instance each iteration; living until block end matches local variable rules |
| Prohibit view literals in package-level variable initializers and write read-only tables as arrays | Would require writing `[:]` everywhere when passing to functions taking views |

## 7. Forward Compatibility

Prohibited in v0.1, can be relaxed later without breaking existing code:

- Type switches on `error` (defined as shorthand for `errors.As`)
- Implicit conversion from `[N]T` to `[]const T` (`Spec13.4`)
- Zero-copy conversion from `Vec[byte]` to `string` (`string(move v)`)
- `==` on views

Fixed upon release: `error` is a copyable single-word type with identity `==`; `string` is immutable and substrings share buffers; views have no capacity and cannot be `append`-ed; view literals do not allocate and live until block end; arrays are values.

## 8. Implementation Gaps

There are currently no known implementation gaps. The `Owned`, `Sendable`, and `Shareable` requirements when converting `Box[E]` to `error` (1.2) are implemented, and checked at definition site against constraints in generic functions.
