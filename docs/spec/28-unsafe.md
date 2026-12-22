# Spec28. Meaning of `unsafe(…)`

`unsafe(e)` has a single meaning: **it allows unsafe operations to appear inside `e`**. Unsafe operations form a closed list. It does not alter type checking, nor does it alter any rule of borrowing, aliasing, or moving. The only escape hatch to bypass the borrow checker is a raw pointer `unsafe.Ptr[T]`.

## 1. Syntax

```
UnsafeExpr = "unsafe" "(" Expression ")" .
```

Its value and type are those of the inner expression; when the inner expression is a place expression, `unsafe(…)` is also a place expression (see 2.1). There are no `unsafe { }` blocks.

## 2. Rules

### 2.1 Scope

- `unsafe(e)` covers the entire expression tree of `e`: nested calls, arguments, and subscripts are all in scope.
- It does not cover the body of a function literal inside `e`: that is a separate function, and any unsafe operations inside it must have their own `unsafe(…)`.
- The body of an `unsafe func` is **not** an unsafe context: every unsafe operation inside the body must still be wrapped in `unsafe(…)`.
- **`unsafe(place)` is a place.** When the unsafe part is "touching this place" (items 4, 5, 7, and 8 of 2.2), wrapping that place allows it to appear on the left-hand side of an assignment, or as the operand of `++`, `--`, or `&`:

  ```go
  unsafe(opts.comparator) = &cmp      // writing a raw-pointer field of a C++ object
  unsafe(hits)++                      // writing a package-level variable
  n := unsafe(hits)                   // reading
  p := &unsafe(table)[i]              // borrowing an element of a package-level variable
  ```

  It is recommended to wrap only the unsafe place (`unsafe(table)[i]`); wrapping a larger expression (`unsafe(table[i])`) is also valid, as it indeed contains an unsafe operation. When the right-hand side has no unsafe operation, you cannot wrap the right-hand side: `opts.comparator = unsafe(&cmp)` is a compile error (`&cmp` is safe).

### 2.2 Unsafe Operations

Here is the complete list. Appearing outside `unsafe(…)` is a compile error:

1. Calling an `unsafe func`, including `unsafe` methods, `@extern` and `@contract` functions declared as `unsafe func` (`Spec30.3.5`), and C/C++ functions not classified as safe by `Spec32.2.2`.
2. Using an `unsafe func` as a function value.
3. Acting through a raw pointer: operations marked "No" in the table in `Spec29.2.1`—reading, writing, indexed reading (`Load`, `Store`, `At`), volatile access, converting to a borrow (`Raw`), reinterpreting types (`unsafe.Cast`), and taking ownership (`unsafe.Adopt`).
4. Reading or writing a raw-pointer field of a C++ object (`Spec32.2.2`).
5. Reading or writing a package-level variable whose type does not satisfy `Shareable`; writing any package-level variable outside its initializer, including inside `init` (`Spec17.2.3`).
6. Calling through a C function pointer `unsafe.Ptr[func(A) R]`, or calling through a raw function value `unsafe.Closure[func(A) R]` (`Spec31.1.1`, `Spec31.1.5`).
7. Reading a member of a C/C++ union (`Spec32.2.8`). Writing is safe.
8. Reading or writing a `volatile` member of an imported C/C++ struct (`Spec29.2.4`).

`Ptr()` on `unsafe.Cell[T]` yields an ordinary raw pointer; reading or writing through it falls under item 3.

Obtaining a raw pointer (`unsafe.Of(&x)`, `unsafe.FuncOf(f)`, `unsafe.ClosureOf(f)`, `unsafe.FromAddr`), relinquishing ownership (`unsafe.Leak`), offsetting a raw pointer (`p.Add(n)`), `p.IsNil()`, `p.Addr()`, and querying layout (`unsafe.Sizeof`, `unsafe.Alignof`) are safe and do not require `unsafe(…)` (`Spec29.2.1`).

If `unsafe(e)` contains no unsafe operations at all, it is a compile error ("`unsafe` is not needed here"). Exception: when `e` contains a call to an imported C/C++ function (not via `@contract`), only a warning is issued. Whether such functions are safe depends on headers, `@trust`, and the toolchain's allowlist (`Spec32.2.2`); a header upgrade adding an annotation or an expanded allowlist can turn a previously unsafe call into a safe one, and should not break compilation. The reverse direction (safe becoming unsafe) remains an error as usual.

### 2.3 `unsafe(…)` Changes No Checks

Code inside `unsafe(e)` is subject to the same type checking, borrow checking (`Spec12.2.1`), aliasing checking (`Spec13.1.4`), move checking, narrowing rules, and bounds checking as code outside.

- Indexing is not on the list in 2.2, and there is no special syntax for unchecked indexing: `unsafe(a[i])` is a compile error ("`unsafe` is not needed here"). To bypass bounds checking, go through a raw pointer: `unsafe(unsafe.Of(&a[0]).At(i))`, or a view's `Ptr()`.
- `unsafe(f(…))` does not waive the argument aliasing check for the call (`Spec13.1.4`), nor does it waive the check against mutating a place borrowed by another parameter through one parameter, nor the check that places borrowed by a retained closure live long enough (see `Spec26.1.3` for how such concurrency entry points are written).

### 2.4 The Only Escape Hatch from Borrow Checking: Raw Pointers

`unsafe.Ptr[T]` does not participate in borrow checking: it has no lifetime, there can be multiple of them, and it can coexist with borrows. For all its operations, its interaction with access by name, and integer-pointer conversions, see `Spec29.2.1`–`Spec29.2.3`. When aliasing or outliving a lifetime is needed, convert a borrow to a raw pointer, pass it in, and convert it back inside `unsafe(…)` in the callee. The author bears full responsibility for the correctness of that code.

```go
// Big-integer addition tolerating overlap between z and x, y: z is passed as a raw pointer, visible in the signature
unsafe func natAdd(z unsafe.Ptr[nat], x, y []const Word) { … }

func (z *Int) addInPlace(y Int) {
	unsafe(natAdd(unsafe.Of(&z.abs), z.abs, y.abs))
}
```

### 2.5 `unsafe func`

- Declaration: `unsafe func f(…)`. It indicates that the caller must uphold invariants that cannot be expressed in the signature; those invariants are documented in doc comments.
- Both calling it and taking it as a function value are unsafe operations (items 1 and 2 of 2.2).
- It cannot satisfy an interface method (`Spec23.2.4`): calling through an interface would bypass `unsafe(…)`.

### 2.6 Auditing

`goc audit` lists all `unsafe(…)`, `unsafe func`, and `unsafe @…` in a package and its dependencies. The guarantee that "code without `unsafe` has no memory errors" rests on the premise that all of these places are correct.

When these places rely on field invariants of a type, the unit of auditing is the entire package: all code in the package that writes those fields is in scope (`Spec29.1.4`, `Spec29.1.7`).

## 3. Rejected Alternatives

See the section for Spec28 in [Spec35](35-rationale.md).

## 4. Forward Compatibility

Prohibited in v0.1, can be relaxed later without breaking existing code: downgrading redundant `unsafe(…)` from an error to a warning; adding new items to the list of unsafe operations.

Fixed upon release: `unsafe(…)` does not relax any checks; raw pointers do not participate in borrow checking; the body of an `unsafe func` is not an unsafe context.
