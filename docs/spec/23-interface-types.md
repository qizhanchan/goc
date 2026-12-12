# Spec23. Dynamic Interface Types

An interface `I` has two roles: a generic constraint (`[T I]`, static dispatch) and a dynamic type (dynamic dispatch).
As a dynamic type, `I` itself is **not a value type**: it has no fixed size, cannot be owned directly, and cannot be copied. It can only be held through three pointer forms.

## 1. Syntax

No new productions are added. The target of a type assertion may be an optional type, representing a non-panicking assertion (see 2.8):

```
TypeAssertion = "." "(" Type ")" .      // Type may be ?P
```

## 2. Rules

### 2.1 The Three Holding Forms

| Form | Meaning | Copy semantics (`Spec13.1.1`) | Callable methods |
|---|---|---|---|
| `*const I` | Read-only borrow | Bitwise copy | Read-only methods |
| `*I` | Writable borrow | Exclusive borrow, reborrow | All |
| `Box[I]` | Owned, object on the heap | Move-only | All; only read-only methods when accessed through a read-only path |

- None of the three has a zero value (`Spec7.1.1`, `Spec7.1.2`); their optional forms are `?*const I`, `?*I`, and `?Box[I]`.
- They are ordinary types and may appear in any type position (fields, results, local variables, container elements, enum payloads, type arguments).
- v0.1 does not support other holding forms: `rc.Rc[I]` and `rc.Weak[I]` are compile-time errors.

### 2.2 Where Bare `I` May Appear

1. Constraint of a type parameter: `[T I]`.
2. Element of `*I`, `*const I`, or `Box[I]`.
3. Parameter type, as shorthand for `*const I` (see 2.3).
4. Embedding inside an interface body.
5. Right-hand side of a type declaration: `type J I`, `type J = I`, which still yields an interface.
6. Type argument to `meta`'s built-in queries: `meta.Implements[T, I]()`.

All other positions are compile-time errors, including: fields, local variables (`var s I`), results, `Vec[I]`, `[]I`, `[N]I`, `map[K]I`, `?I`,
enum payloads, type arguments to ordinary generics (`Stack[I]`), method receivers, and conversions `I(x)`.
Diagnostic: "interface `I` cannot be used directly as a value type: write `Box[I]` to own, or `*I` / `*const I` to borrow".

`error` is exempt from this rule; it is a built-in single-word type (`Spec5.1`). For `any`, see `Spec18.3.2`.

### 2.3 Parameter Shorthand

When the type of a `ParameterDecl` is exactly an interface type `I` (not part of a larger type) and has no `move`, it is equivalent to `*const I`.

- Applies to function declarations, methods, function literals, function types, interface method parameters, and homogeneous variadics `p ...I` (whose elements are `*const I`).
- Does not apply to result lists (errors per 2.2).
- `var s I` is an error, with a diagnostic suggesting `var s Box[I]`.
- The two forms are the same type: `func(I)` and `func(*const I)` are identical. `goc fmt` does not rewrite one to the other.
- It is a read-only borrow, so the same place may be passed to multiple such parameters in a single call: `eq(x, x)`.
- **A shorthand parameter cannot be a borrow source for a result** (`Spec12.2.7`): it cannot appear after `from` (neither `from s` nor `from *s`), and the elision rules do not select it.
  To return something borrowed from it, write the parameter as `*const I`. That way `s Shape` in a signature behaves like `t Table`: a reader does not need to know `Shape` is an interface to know whether a result can borrow from it (`Spec13.1.3`).
  - When checking whether the elision rules are ambiguous, it still counts as a parameter carrying a borrow: `func f(s Shape, p *const X) *const Y` must write `from p`;
    `func describe(s Shape) *const Name` is a compile-time error, with a diagnostic suggesting `s *const Shape`. Allowing shorthand parameters as sources in the future will only make previously rejected signatures valid.
  - A method's result still borrows from its receiver by the elision rules, unaffected.

### 2.4 Satisfaction

A type `T` satisfies an interface `I` if and only if, for every method `m` of `I` (with embedded interfaces flattened first), `T` has a method with the same name and:

- Matching signature: parameter types, each parameter's `move` marker, variadicity, and result types match one-to-one, and the result's borrow source matches (`Spec15.2.5`, `Spec12.2.7`).
  When an interface method omits `from`, the elision rules make it "borrow from the receiver"; an implementing method that writes `from b` or borrows from another parameter does not satisfy it.
  Exception: the source may be narrower. Where the interface specifies borrowing from a pointer receiver (or parameter `p`), an implementation writing `from *receiver` (or `from *p`) also satisfies it (`Spec12.2.7`).
- Read-only compatibility: when `m` is a read-only method (without `*`), `T`'s method has receiver `T` or `*const T`;
  when `m` is a writable method (with `*`), `T`'s method may have any receiver (`T`, `*const T`, or `*T`).
- Not an `unsafe func`, has no type pack (`Spec18.3.8`), and has no type parameters of its own.
- `async` matches: if `m` is an `async` method, `T`'s method is also `async`, and vice versa (`Spec27.3.1`). An interface with `async` methods can only be used as a constraint,
  not as a dynamic interface (`*I`, `*const I`, `Box[I]`): the callee's frame size is unknown at a dynamic call.

Satisfaction depends only on `T`, regardless of which pointer form is used in a conversion. There is no Go-style distinction between the method sets of `T` and `*T`.

An interface `J` satisfies an interface `I` if and only if every method of `I` has a method in `J` with the same name and signature, and every read-only method in `I` is also read-only in `J`.

### 2.5 Conversions

All conversions are implicit, triggered by assignable contexts (assignment, initialization, arguments, `return`, composite literal fields and elements). There is no explicit conversion syntax.

Concrete type to dynamic type (`T` satisfies `I`):

| Source | Target | Notes |
|---|---|---|
| `*T` | `*I` | Reborrow |
| `*T`, `*const T` | `*const I` | Allowed even if `I` has writable methods: they cannot be called through `*const I` |
| `Box[T]` | `Box[I]` | Move (write `move b` when source is a variable). **Requires `T` to satisfy `Owned`**: after conversion, `T`'s borrows are no longer visible in the static type. If `I` embeds `Sendable` or `Shareable`, `T` must also satisfy them (`Spec11.1.5`) |

Between dynamic types:

| Source | Target | Notes |
|---|---|---|
| `*I` | `*const I` | |
| `Box[I]` | `*I`, `*const I` | Borrow out, same rules as `Box[T]` borrowing `*T` (`Spec13.1.5`: write `&b` for writable) |
| `*J`, `*const J`, `Box[J]` | `*I`, `*const I`, `Box[I]` (same pointer kind) | `J` satisfies `I` |

Conversions introduce no new borrowing mechanisms:

- **Value to read-only borrow.** A place expression `x` (of type `T`) implicitly borrows as `*const I` only where `Spec13.1.5` allows `x` to implicitly borrow as `*const T`, namely in call argument positions; elsewhere write `&x`.
- **Value to writable borrow.** Must write `&x`. `x` cannot implicitly become `*I`.
- **Temporaries.** A temporary can only borrow as `*const I` in a call argument position, where it lives until the end of the enclosing full statement (same as `Spec18.2.3`).
  Borrowing a temporary as `*const I` or `*I` in initialization, assignment, `return`, or composite literals is a compile-time error,
  with a diagnostic: "assign to a variable first, or write `new(...)` to obtain `Box[I]`".

### 2.6 Method Calls

- Through `*const I` (including shorthand parameters from 2.3), only read-only methods may be called; calling a `*`-marked method is a compile-time error.
- Through `*I` or a writable `Box[I]`, all methods may be called.
- A `Box[I]` on a read-only path (such as a value parameter `b Box[I]` or a field behind `*const`) can only call read-only methods.

### 2.7 `Owned`, `Sendable`, `Shareable`, and Borrow-Containing Types

- `*I` and `*const I` are borrows; structs containing them are borrow-containing types (`Spec12.2.9`).
- `Box[I]` satisfies `Owned` (guaranteed by the requirement in 2.5).
- When an interface does not embed `Sendable` or `Shareable`, `*I`, `*const I`, and `Box[I]` do not satisfy them (the dynamic type is unknown); rules for declaring these properties on an interface are in `Spec24.2.9`.

### 2.8 Type Assertions and Type Switches

The operand `x` has type `*I` or `*const I`, or is a place expression of type `Box[I]` (treated as `*I` or `*const I` depending on whether that place is writable, borrowing `x`).

| Target `P` | Condition | Check |
|---|---|---|
| `*T` | `x` is writable; `T` is a concrete type satisfying `I` | Dynamic type is `T` |
| `*const T` | `T` is a concrete type satisfying `I` | Same |
| `*J` | `x` is writable; `J` is an interface | Dynamic type satisfies `J` |
| `*const J` | `J` is an interface | Same |

- `x.(P)`: the result is `P` reborrowed from `x`; panics if the check fails.
- `x.(?P)`: the result is `?P`, and `nil` if the check fails. Usage: `if f := r.(?*File); f != nil { … }`.
- `v, ok := x.(P)` is a compile-time error, with a diagnostic suggesting `x.(?P)`. Pointers have no zero value (`Spec7.1.1`, `Spec7.1.2`), so there is no value to give `v` on failure.
- `x.(T)` without a pointer in the target is a compile-time error.
- If `T` does not satisfy `I`, the assertion can never succeed and is a compile-time error.

Type switch `switch v := x.(type)`:

- `case` targets follow the table above; `v` has that target type in single-target branches, and `x`'s type in multi-target branches and `default`.
- When `x` is a movable `Box[I]` variable, `case` may write `Box[T]`, with the switch operand written `move x` (`switch v := (move x).(type)`, `Spec14.1.1`):
  this is the only form that takes ownership, moving `x` into `v` in the selected branch, while `v` remains `Box[I]` in `default`. All `case`s in a type switch must be either all borrow forms or all `Box[T]` forms.
- There is no `case nil`; narrow `?*I` before switching.
- Duplicate targets and impossible targets are compile-time errors.

### 2.9 Comparison

In v0.1, `==` and `!=` cannot be used on `*I`, `*const I`, or `Box[I]`; they do not satisfy `comparable`, cannot be map keys,
and structs containing them are not comparable.

## 3. Examples

```go
type Shape interface {
	Area() float64
	*Scale(k float64)
}

func total(shapes []const Box[Shape]) float64   // owned in container
func describe(s Shape) string                   // read-only borrow, equivalent to s *const Shape
func double(s *Shape) { s.Scale(2) }            // writable borrow
func load(path string) (Box[Shape], error)      // result: owned

type View struct {
	target *const Shape                         // borrowed in field; View is a borrow-containing type
}

x := Sq{1}
describe(x)          // argument position, implicit read-only borrow
double(&x)           // writable, write &
var b Box[Shape] = new(Sq{2})
double(&b)           // borrow writable *Shape from Box (Spec13.1.5)
if sq := b.(?*Sq); sq != nil {
	sq.S = 3
}
```

## 4. Rejected Alternatives

| Alternative | Reason for Rejection |
|---|---|
| Bare `I` means `*const I` in all positions | Borrows would be invisible in field and result types, leaving readers unable to tell when combined with `Spec12.2.9`'s "borrow inferred from fields" |
| Bare `I` means an owned existential type (inline storage) | Size is not fixed; would either allocate (which is `Box[I]`) or cap the size of implementing types |
| Remove parameter shorthand and keep only `*const I` | Go signatures using read-only interfaces (`color.Color`, `image.Image`, `fmt.Stringer`) could not be ported verbatim |
| Allow shorthand parameters as result borrow sources; or exclude shorthand parameters from elision-rule candidate counting | Allowing them as sources makes `s Shape` borrowable while `t Table` is not—identical-looking signatures with different semantics; excluding them from candidate counting makes `f(s Shape, p *const X)` auto-borrow from `p`, and opening it up later would create two candidates and break existing code |
| Keep comma-ok assertions (`v, ok := x.(P)`) | Pointers have no zero value, leaving nothing to assign to `v` on failure (or forcing extra flow-analysis rules tying `ok` to `v` in the checker) |
| Allow `Box[T]` to `Box[I]` without `Owned` | Borrows inside `T` would escape their lifetime through `Box[I]` |
| Allow `==` on dynamic interfaces (with Go semantics or address-only comparison) | Go semantics are inconsistent with `*T`'s `==` comparing addresses and hard to define for implementations; address-only comparison has the same syntax as Go with different semantics |

## 5. Forward Compatibility

Forbidden in v0.1, can be relaxed later without breaking existing code:

- Bare `I` as a value type (if inline-stored existentials are ever wanted)
- `rc.Rc[I]`, `rc.Weak[I]`
- `==`, `!=`, and use as map keys
- Assertions without a pointer target `x.(T)` (copying out a value)
- Declaring `Sendable` or `Shareable` on a dynamic interface at the use site (such as `Box[I & Sendable]`, see `Spec24.5`)
- Borrowing temporaries outside call argument positions (if temporary lifetime extension is added later)
- Shorthand parameters as result borrow sources (2.3)

Frozen upon release:

- Meanings of the three holding forms
- Bare `I` in parameter position equals `*const I`
- Satisfaction: structural, plus read-only compatibility
- `Box[I]` requires the implementing type to be `Owned`
- Failed assertion panics; `x.(?P)` yields `?P`

## 6. Implementation Gaps

There are currently no known implementation gaps. Dedicated diagnostics exist for `rc.Rc[I]` and `rc.Weak[I]` (2.1); shorthand parameter `I` cannot be a result borrow source (errors when it is the sole candidate with a hint to write `*const I`, and `from s` errors, 2.3); satisfaction checks result borrow sources (an implementation borrowing from a parameter when the interface borrows from the receiver fails with a diagnostic explaining why, 2.4); temporaries only borrow into interface pointers in call argument positions (erroring in initialization, assignment, `return`, and composite literals, 2.5); and impossible or duplicate targets in type switches error (2.8).
