# Spec24. Generics and Constraints

The body of a generic function is **checked once at its definition site**: a type parameter has only the capabilities granted by its constraints, and using any capability not granted by its constraints is a compile-time error, regardless of whether anyone instantiates it.
At instantiation, only whether the type arguments satisfy the constraints is checked. Code that needs to "expand per concrete type" is written inside `const if`, `const switch`, or `const for`,
which is where instantiation-site checking happens. In Go, every `any` type can be copied and has a zero value; that is not true here, so there are two additional constraints: `Copy` and `Zero`.

## 1. Syntax

```
TypeParameters = "[" TypeParamDecl { "," TypeParamDecl } [ "," ] "]" .
TypeParamDecl  = IdentifierList Constraint .
Constraint     = TypeTerm { "|" TypeTerm }
               | TypeName { "&" TypeName } .
TypeTerm       = Type | "~" Type .

FunctionType   = "func" Signature { "&" BoundName } .
BoundName      = "Owned" | "Sendable" | "Shareable" .
```

A constraint may use either `|` only or `&` only; mixing them is not allowed, and there are no parentheses: `~int | ~string & Sendable` is a syntax error.
To express "a type set and a property", first declare the type set as an interface (`type Num interface { ~int | ~float64 }`), then write `Num & Sendable`.
Each item joined by `&` is an interface name or a predeclared constraint name. `&` appears only in these two places: in type parameter constraints, and after function types.

## 2. Rules

### 2.1 Where Type Parameters May Appear

- Package-level functions, methods, and named types (structs, enums, interfaces, and other type definitions).
- In addition to the receiver type's type parameters, a method may have type parameters of its own (see 2.10).
- Cannot have type parameters: function literals, type aliases, and local type declarations inside function bodies.

### 2.2 The Three Components of a Constraint

| Component | Syntax | Capabilities granted to the type parameter |
|---|---|---|
| Methods | Methods in an interface, including read-only markers (`Spec23.2.4`) | Calling those methods |
| Type sets | `~int \| ~string`, or an interface embedding a type set (`cmp.Ordered`) | Operators and conversions supported by every type in the set; properties possessed by every type in the set |
| Properties | Predeclared constraints from 2.3 | See 2.3 |

- Multiple components are joined with `&`, or placed inside a single interface (one embedding per line). Both forms are equivalent.
- A constraint name must be a declared interface or a predeclared constraint; an undefined name is a compile-time error.

### 2.3 Predeclared Constraints

| Constraint | Types that satisfy it | Capabilities granted to type parameter `T` |
|---|---|---|
| `any` | All types | None (see 2.4) |
| `comparable` | Comparable types | `==`, `!=`, use as a map key |
| `Copy` | Copyable types (`Spec13.1.1`) | Reading a `T` value yields a copy while the original remains usable without `move`; value parameters can be assigned to |
| `Zero` | Types with a zero value (`Spec7.1.2`) | `var z T` is immediately usable; `make(Vec[T], n)`; omitting fields of type `T` in struct literals |
| `Owned` | Types containing no borrows (`Spec11.1.1`) | Storing in package-level variables, placing in shared handles (`Spec11.1.5`), converting to `Box[I]` (`Spec23.2.5`) |
| `Sendable` | Types that can be transferred whole to another thread (`Spec11.1.1`) | Passing to library functions whose signatures require it (thread entry points, `Spec26.1.3`) |
| `Shareable` | Types that can be read concurrently by multiple threads (`Spec11.1.1`) | Borrowing from another thread; safe to read when used as a package-level variable (`Spec17.2.3`) |

- All seven are predeclared identifiers (`Spec2.1.3`).
- Whether a type satisfies a property constraint is inferred structurally by the compiler and cannot be declared manually; the only exception is `unsafe @assume(…)` (`Spec3.1.3`).
- Type-set constraints automatically carry the properties shared by all their members: all members of `cmp.Ordered` are copyable, have zero values, and are comparable, so `[T cmp.Ordered]` does not need `& Copy`.

### 2.4 What Can Be Done Under `any`

When the constraint is only `any`, `T` may be move-only, may lack a zero value, may be non-comparable, and may contain borrows. On a value of type `T`, you can only:

- Move it: write `move x` to assign to a variable, pass to a `move` parameter, store into a container, or `return x` (after which the original cannot be used again, `Spec14.1.1`);
- Borrow it: `&x`, or pass to a value parameter (`Spec13.1.2`: passed as a read-only borrow), `*const T`, or `*T` parameter;
- Let it be destroyed at the end of its scope;
- Pass it to another generic function requiring only `any`;
- Query it with `meta` (yielding compile-time values).

You cannot: copy it (read the value while keeping the original), use `var z T` directly, use `==` or any operator, call methods, access fields, or store it in a package-level variable.
Diagnostics point out the missing constraint: `T may not be copyable: add constraint Copy, or write move x`.

In `for _, x := range xs` (where `xs` is `[]const T`), `x` is a read-only borrow of the element and does not require `Copy`.

### 2.5 Definition-Site Checking

- Bodies of generic functions and methods on generic types are checked once at the definition site per 2.2–2.4, regardless of whether they are instantiated.
- A body that passes checking is valid for every type argument satisfying the constraints; instantiation will not produce errors inside the function body.
- The exception is the `const` regions of 2.6. They are opaque to the outside (`Spec25.2.2`): code outside the region is checked only at the definition site, and instantiation can only report errors inside the region.
- **Borrow checking is also performed at the definition site.** A type parameter `T` without `Owned` in its constraint has its values treated as "possibly carrying borrows" (`Spec15.2.4`);
  where those borrows come from and where they can go is determined solely by the signatures used in the body (`Spec12.2.11`):
  - A value of type `T` returned by calling a method in the constraint follows that method's borrow source (elision rules: borrows from the receiver).
    In `x := it.Next()`, `x` borrows from `it` and must no longer be in use before the next `it.Next()`—regardless of whether `T` actually carries borrows at instantiation.
  - To store such a value, add the `Owned` constraint.
  Borrow checking is not re-run at instantiation.
- Constraints may contain `async` methods (`Spec27.3.1`), checked at the definition site against the same signatures; frames for `async` generic functions are generated per instantiation, and recursion cycles are checked at instantiation (`Spec27.3.5`).

### 2.6 `const` Regions Are Checked at Instantiation

Inside a generic function, the branches of `const if` and `const switch` and the body of `const for` (`Spec25.2.1`, `Spec18.3.7`) are not type-checked at the definition site;
instead, each instantiation checks the selected branch(es):

- Inside them, `T` is a concrete type and all of its capabilities may be used.
- Unselected branches are not checked.
- In addition to type checking, effects on outer variables are checked: they cannot be moved out, borrow-containing values cannot be stored into them, and they cannot conflict with borrows crossing the region (`Spec25.2.2`).
- Diagnostics include the instantiation call site.

This is the explicit escape hatch for library authors (`fmt`, `json`, deep equality). All other generic code is checked first, then instantiated.

### 2.7 Instantiation

- Type arguments are written in square brackets: `f[int](x)`, `Pair[string, int]{…}`, `x.M[U](y)`.
- Trailing type arguments of functions and methods may be omitted and inferred from value arguments (same as Go's function argument type inference: unification over type parameters, with untyped constants taking their default types);
  failure to infer is a compile-time error. Type arguments of generic types are not inferred and must be written in full.
- Each instantiation checks that the type arguments satisfy the constraints; if not, an error is reported at the use site stating which type argument fails which constraint.
- Recursive instantiation that produces infinitely many distinct instances is a compile-time error.

### 2.8 Constraint Suffixes on Function Types

`func(A) R & Sendable` is a function type, with the suffix as part of the type (`Spec11.1.1`). Function types only appear in callback parameters and `Box[…]` (`Spec19.2.1`):

- Checked when a function value is converted to a function type with a suffix, based on the kind of literal and each capture:

  | Suffix | By-reference literal `func(…) {…}` | `move func(…) {…}` |
  |---|---|---|
  | `Owned` | Satisfied only with no captures | All captured values satisfy `Owned` |
  | `Sendable` | Places borrowed writably satisfy `Sendable`; places borrowed read-only satisfy `Shareable` | All captured values satisfy `Sendable` |
  | `Shareable` | No writable captures; places borrowed read-only satisfy `Shareable` | All captured values satisfy `Shareable` |

  `move func` owns its captures, so transferring it only requires the captures to be transferable (a `move func` capturing a `cell.Cell[int]` satisfies `Sendable`,
  not `Shareable`); a by-reference literal carries borrows, which are computed by the rules for `*T` and `*const T` (`Spec11.1.1`).
  Package-level functions have no captures and satisfy all three.
- A function type with more suffixes can implicitly convert to one with fewer; the reverse is not allowed.
- Only these three names may be used as suffixes. Boxing a literal or named function already requires it to satisfy `Owned` (`Spec19.2.3`), but boxing a `move` callback parameter that lacks `& Owned` gives a box that may still borrow. So `Box[func(A) R]` without the suffix does not satisfy `Owned`; write `Box[func(A) R & Owned]` where an `Owned` box is needed (an element of `rc.Rc`, `sync.Mutex`, a queue).
- A type parameter cannot have a function type as its constraint (`Spec19.2.1`).

### 2.9 Properties on Dynamic Interfaces

An interface declaration may embed `Owned`, `Sendable`, or `Shareable`:

```go
type Job interface {
	Run()
	Sendable
}
```

- Implementing types must satisfy the embedded properties, or they do not satisfy the interface.
- Dynamic pointers to this interface are inferred as "pointing to a type satisfying these properties": `Box[Job]` satisfies `Sendable`.
- Without embedding them, `*I`, `*const I`, and `Box[I]` do not satisfy `Sendable` or `Shareable` (`Spec23.2.7`).

### 2.10 Generic Methods

```go
func (s Stack[T]) Map[U any](f func(T) U) Stack[U]
```

- A method's own type parameters are written after the method name; instantiation is written `s.Map[string](f)` or inferred.
- Methods with their own type parameters do not participate in interface satisfaction (`Spec23.2.4`), cannot appear in interfaces, and method values do not exist in v0.1 (`Spec19.2.6`).

### 2.11 Constraint-Only Interfaces

Interfaces that contain type-set components, or embed `comparable`, `Copy`, or `Zero`, can only be used as constraints: they cannot be used as dynamic types (`*I`, `Box[I]`),
nor in parameter type shorthand (`Spec23.2.3`). Interfaces containing only methods and the three properties from 2.9 can be used in both ways.

## 3. Examples

```go
func Map[T, U any](xs []const T, f func(T) U) Vec[U] {
	out := Vec[U]{}
	for _, x := range xs {          // x is a read-only borrow, does not need Copy
		out = append(out, f(x))
	}
	return out
}

func First[T Copy](xs []const T) ?T {
	if len(xs) == 0 {
		return nil
	}
	return xs[0]                     // reads out a copy: needs Copy
}

func Max[T cmp.Ordered](a, b T) T {  // members of Ordered are all copyable
	if a > b {
		return a
	}
	return b
}

func Index[T comparable](xs []const T, v T) int { … }

func Fill[T Copy & Zero](n int) Vec[T] { return make(Vec[T], n) }

func Spawn(move f Box[func() & Sendable]) Handle { … }     // entry point of some thread library (Spec26.1.3)

func Encode[T any](w *Writer, v *const T) {
	const switch meta.Kind[T]() {    // checked against concrete T inside here
	case meta.Int:
		w.Int(int64(*v))
	case meta.Struct:
		const for _, f := range meta.Fields[T]() { … }
	}
}
```

## 4. Rejected Alternatives

| Alternative | Reason for Rejection |
|---|---|
| Check function bodies only at instantiation (C++ templates approach) | Calling nonexistent methods inside an uninstantiated generic body would compile; constraints would be mere comments; changing a library's body could break downstream calls that previously compiled. Moreover, switching to definition-site checking later breaks existing code, whereas the reverse does not |
| Check methods and operators at definition site, but check properties like copyability, zero value, and `Owned` at instantiation | `[T any]` Go code could be ported verbatim, but `any` would no longer mean "assumes nothing" and function signatures would not tell the whole truth; likewise impossible to tighten later |
| Have `any` implicitly include `Copy` and `Zero` (like Go) | The most common type arguments such as `Vec[T]`, `Box[T]`, and `?Box[T]` could not be passed, forcing generic containers everywhere to write "opt-out of default" markers |
| Conjunction of constraints only via interface embedding, no `&` (or keep `&` only after function types) | One-off combinations like `[T Copy & Zero]` or `func() & Sendable` are not worth declaring a separate interface for |
| Allow mixing `\|` and `&` with `\|` binding tighter | Opposite of boolean algebra and other languages (where AND binds tighter than OR), causing readers to misread; mixing is rarely needed, so forbid it for now and decide precedence later if opened up |
| Defer borrow checking until instantiation | Same problem as checking properties at instantiation: a library body passes, and a downstream caller passing a different type argument gets an error inside the library |

## 5. Forward Compatibility

Forbidden in v0.1, can be relaxed later without breaking existing code:

- Generic type aliases, local generic types, and function literals with type parameters
- Type argument inference for generic types
- Default type arguments and value/numeric type parameters (`[N int]`)
- Safe mechanisms for manually declaring property constraints on user types
- Use-site dynamic interface properties such as `Box[I & Sendable]`
- Mixing `|` and `&` in constraints, and adding parentheses

Frozen upon release:

- Function bodies are checked at the definition site, except for `const` regions
- `any` does not assume copyability, a zero value, or comparability
- Meanings of the seven predeclared constraints
- `|` and `&` are not mixed within a single constraint

## 6. Implementation Gaps

All rules of this specification have been implemented; there are currently no known implementation gaps.
