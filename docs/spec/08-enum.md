# Spec8. enum

`enum` is a closed sum type: a value is always one of the variants in the declaration, each optionally carrying a single payload. It has no integer identity, cannot do arithmetic, and can only be constructed by variant name and unpacked with a `switch`. For integers, use `const` with `iota`.

## 1. Syntax

```
TypeSpec    = identifier [ TypeParameters ] ( Type | EnumType ) .
EnumType    = "enum" "{" { VariantDecl ";" } "}" .
VariantDecl = [ "default" ] identifier [ Type ] [ string_lit ] .
```

`enum` is a contextual keyword, having special meaning only in this position of a type declaration. There are no anonymous enum types.

## 2. Rules

### 2.1 Declaration

- At least one variant. There is no language-imposed limit on the number of variants.
- Variant names are unique within the enum and cannot collide with method names on the type (both are written `E.Name`).
- Visibility of variant names matches struct fields: only uppercase-initial names are usable by other packages.
- At most one payload, which may be any type valid as a struct field, including anonymous structs. Per `Spec23.2.2`, it cannot be a bare interface type.
- When a payload directly or indirectly contains the enum itself, it must go through an indirection layer such as `Box`, `Vec`, or `map`.
- A string literal after a variant is a tag for libraries (`Spec25.2.5`), matching struct field tags.
- An enum may have type parameters, following the same rules as generic structs: `type Opt[T any] enum { None; Some T }`.
- An enum is a named type; it may have methods and satisfy interfaces.

An enum whose variants all have no payload is called a **pure enum** below.

### 2.2 Zero Value

The zero value is specified by the declaration: writing `default` before a variant makes that variant the zero value, with its payload taking its zero value.

```go
type Status enum { default Pending; Paid; Shipped }   // Zero value is Status.Pending
type Level enum { Low; High }                         // No zero value
```

- At most one variant may be marked `default`. If it carries a payload, the payload type must have a zero value (`Spec7.1.2`); otherwise it is a compile error.
- When no variant is marked `default`, the enum has no zero value: it does not satisfy `Zero`, and `var s Level`, omitting a field of this type in a struct literal, `make(Vec[Level], n)`, and direct map reads (`Spec7.1.2`, `Spec7.1.4`) are all compile errors.
- A `default` variant may be unexported: this is how to represent "unknown" as the zero value (`2.8`).
- The `default` variant has tag 0 in layout (all-zero bytes represent the zero value; see `2.11`); `Index` in `meta.Variants` is numbered in tag order, not guaranteed to match source declaration order.
- Changing which variant is marked `default` or removing the `default` marker is a breaking change. Reordering variants does not change any semantics (`2.5`).

### 2.3 Construction

| Variant | Form |
|---|---|
| Without payload | `E.V`. Writing `E.V()` is a compile error |
| With payload | `E.V(x)`, where `x` is passed as a `move` parameter: copied if copyable, or `E.V(move x)` for move-only variables |
| Payload is a struct (named or anonymous) | May also write `E.V{…}`, equivalent to `E.V(S{…})` where `S` is the payload type |

- Must be written with the full name: `E.V`, `pkg.E.V` in another package, `Opt[int].Some(3)` for generics. Type arguments are not inferred.
- Payloadless `E.V` is a constant of this type and may be used in `const` declarations.
- Payload-carrying `E.V` is not a function value; `f := Shape.Circle` is a compile error.

### 2.4 Operations

- Arithmetic, `++`, `--`, bitwise operations, negation, and ordering comparisons (`<`, etc.) cannot be used on enums.
- Enums cannot index arrays or slices.
- `==`, `!=`: an enum is comparable iff all its payload types are comparable (same as structs: comparable iff all fields are comparable). Compares variants first, then payloads if variants match. Comparable enums satisfy `comparable` and can be map keys. Pure enums are always comparable.

### 2.5 Relationship to Integers

There are no conversions between enums and integers: `int(e)` and `E(i)` are both compile errors.

- Variant ordinals are provided by the library via compile-time reflection (`Index` in `meta.Variants[E]()`, numbered in tag order; see `2.2`, `2.11`), not part of the language.
- For stable numeric values persisted to storage or sent over the wire, write an explicit mapping or use an integer type with `const` and `iota`. Encoding by name (the default for JSON) is unaffected by variant ordering.

### 2.6 Two Forms of `switch`

| Goal | Which `switch` | Applicable To |
|---|---|---|
| Inspect only which variant it is | Value switch `switch e { … }` | Any enum |
| Also use the payload | Type switch `switch v := e.(type) { … }` | Enums with at least one payload-carrying variant |

Both forms write variant names in `case`, and a single `case` may list multiple variants.

- A type switch must include the binding `v :=`: if you do not need the payload, use a value switch. Writing a type switch on a pure enum is a compile error. One task has one form.
- Value switches do not touch the payload: only the discriminant is read, so payload-carrying enums do not need to be copyable. Adding a payload to a variant does not break existing value switches.
- The operand of a value switch must have the enum type itself; if you have a pointer, write `switch *p`.
- `fallthrough` is allowed in value switches, not in type switches (same as Go).

### 2.7 Names in `case`

- Only variant names of this enum may be written in `case`, without any prefix: `case Paid:`. The same applies to enums from other packages—do not write the package name.
- Identifiers in this position are **resolved exclusively as variant names**, without consulting the enclosing scope. Variables, constants, or types with the same name in scope have no effect and are not referenced. A name that is not a variant of this enum is a compile error.
- Writing the qualified name `case E.V:` or an arbitrary expression (`case x:`) is a compile error; to compare with a variable, use `if e == x`.

### 2.8 Exhaustiveness

- Without `default`, all variants must be covered, and each missing variant is reported individually. When all are covered, code after the `switch` is unreachable and a function may end with it.
- With `default`, exhaustiveness is not checked.
- Listing the same variant twice is a compile error.
- Adding a variant to an exported enum is a breaking change: downstream switches without `default` will fail to compile. This is intentional.
- **Unexported variants.** Outside the package declaring the enum, any `switch` on an enum that has unexported variants must include `default`: those variants cannot be written in `case` outside the package (`2.1`), and `meta.Variants` does not list them (`Spec25.2.5`). Without `default`, the error says "this enum has variants not visible outside the package; `default` is required", without listing the hidden variants. Inside the declaring package, all variants are visible and exhaustiveness is checked as usual.
- Consequently, once an exported enum already has at least one unexported variant, adding further exported variants does not break downstream code; adding the first unexported variant is a breaking change; removing the last one is not (a redundant `default` is not an error).
- Library authors who want to add variants to an enum in the future should include an unexported variant upfront. It is a real value: switches in the defining package must handle it; if the zero value should mean "unknown", mark it `default` (`2.2`).

### 2.9 Type Switch Bindings

In `switch v := e.(type)`, inside a `case` listing a single payload-carrying variant, `v` is the payload:

| Operand `e` | `v` |
|---|---|
| Expression of type `E` | A read-only place of payload type `T`: cannot be assigned to, mutated, or moved out; copyable payloads may be copied out |
| Type `*const E` | `*const T`, borrowing from `e` |
| Type `*E` (including `&x`) | `*T`, exclusively borrowing `e` until the last use of `v` |

- In a multi-variant `case`, a payloadless-variant `case`, or `default`, `v` does not exist and using it is a compile error.
- While `v` is alive, `e` cannot be whole-value assigned (changing variants): its payload is borrowed.
- **Consuming switch**: write the operand as `move e` (where `e` is a movable place, `Spec14.1.1`), `switch v := (move e).(type)`. The entire enum value is consumed by the `switch`:
  - In a single payload-carrying variant `case`, `v` is the payload itself (type `T`, owned by this branch, movable and mutable).
  - In a single payloadless variant `case`, `v` does not exist.
  - In a multi-variant `case` or `default`, `v` is the whole enum value (type `E`, owned by this branch).
  - When the operand is a temporary, `move` is omitted: `switch v := parse(s).(type)`.
  - If the enum type itself has a `drop` declaration, a consuming switch cannot be used (`Spec16.2.5`: a value with `drop` cannot be taken apart).
  The syntax matches the consuming type switch on `Box[I]` in `Spec23.2.8`.
- When the payload is behind a borrow (`*E`) and the whole enum cannot be moved out, use `mem.Take(v)` or `mem.Replace(v, newVal)` as usual (`Spec14.1.5`).

### 2.10 Derived Properties

- Copy category is the strictest among all payloads (`Spec13.1.1`).
- If any payload contains a borrow, the enum is a borrow-containing type (`Spec12.2.9`).
- `Owned`, `Sendable`, and `Shareable` hold iff all payloads satisfy them (`Spec11.1.2`).

### 2.11 Layout

Tag plus the largest payload, with the payload stored inline and no heap allocation. When a variant is marked `default`, that variant's tag is 0 (zero value is all-zero bytes), and `Index` in `meta.Variants` is numbered in tag order. The layout is not C layout; enums cannot appear in `@extern` or `@contract` signatures (`Spec30.3.2`).

## 3. Examples

```go
type Status enum {
	Pending
	Paid
	Refunded
}

type Payment enum {
	Card   CardInfo
	Bank   struct{ IBAN, Name string }
	Wallet string
	Cash
}

func label(s Status) string {
	switch s {
	case Pending:
		return "pending"
	case Paid, Refunded:
		return "settled"
	}
}

func describe(p Payment) string {
	switch v := p.(type) {
	case Card:
		return "card " + v.Number
	case Bank:
		return "bank " + v.Name
	case Wallet:
		return "wallet " + v
	case Cash:
		return "cash"
	}
}

func (r Result[T]) isOk() bool {      // Value switch: inspects variant only, ignores payload
	switch r {
	case Ok:
		return true
	case Err:
		return false
	}
}

func Unwrap[T any](move r Result[T]) T {      // type Result[T any] enum { Ok T; Err error }
	switch v := (move r).(type) {
	case Ok:
		return v                      // v is T, moved out
	case Err:
		panic(v.Error())
	}
}

func rename(p *Payment, name string) {
	switch v := p.(type) {
	case Bank:
		v.Name = name          // v is *struct{…}
	default:
	}
}

a := Payment.Bank{IBAN: "DE00", Name: "x"}
b := Payment.Cash
if a == b { … }                // All payloads are comparable, so == is valid
```

## 4. Rejected Alternatives

| Alternative | Reason for Rejection |
|---|---|
| Always take the first variant as the zero value | Reordering variants would silently change `var s E`, omitted fields, `make`, and map reads, contradicting `2.5` ("variant order is not a public contract") |
| `int(e)` gives the ordinal and `<` compares by declaration order | Reordering variants would silently change persisted values and comparison results; ordinals can be provided by a library without language commitment |
| Allow arithmetic on enums (`x++`, `x + 1`, `-x`) | Could produce values not in the declaration, breaking closedness and exhaustiveness checks |
| Explicit discriminants `Paid = 2` | That is the purpose of integer constants, already covered by `const` + `iota`; having both would duplicate functionality |
| Prohibit anonymous struct payloads, requiring `E.V(S{…})` | Creating a separate named struct for a one-off payload is overly verbose |
| Omit generic enums in v0.1 | Common sum types like `Opt[T]` and `Tree[T]` could not be written |
| Allow `==` only on pure enums, not payload-carrying enums | Testing "is this a particular payloadless variant" would require a full `switch` |
| Resolve `case` names using normal lexical scope | Variant names are not in package scope, forcing verbose `case Status.Paid:` |
| Use a single `switch` form for all enums | With payloads, value switch and type switch would have the same meaning—two ways to write one thing |
| Allow only type switches on payload-carrying enums | Adding a payload to one variant would force rewriting every switch that only inspects variants into a type switch. Splitting by "whether payload is needed" and requiring a binding on type switches keeps one form per task |
| Omit consuming switch in v0.1 | When a payload is neither copyable nor has a zero value (`T` in `Result[T]`, `Box`, types with `drop`), `mem.Take` and `mem.Replace` cannot be used and even `Unwrap` could not be written; the syntax already exists in `Spec23.2.8` |
| Add a dedicated "non-exhaustive" marker in v0.1 | An unexported variant already achieves this without new syntax |
| Hardcode a 64-variant limit in the specification | That is an implementation limit; token and opcode enums easily exceed 64 |
| `match`, nested patterns, `case` guards, `Result[T, E]` | Introduces too much new syntax clashing with Go style, and error handling already uses `(T, error)` |

## 5. Forward Compatibility

Prohibited in v0.1, can be relaxed later without breaking existing code:

- Single-variant test and payload extraction (such as `e.(?V)`, matching `Spec23.2.8`)
- Type switches without binding; consuming switches on enums with `drop`
- Ordering comparisons, integer conversions, explicit discriminants
- A dedicated marker for "more variants may be added later" without occupying a real variant (currently done with an unexported variant, `2.8`)
- Type argument inference (`Opt.Some(3)`)

Fixed upon release:

- Zero value is the `default` variant; none if unmarked
- Construction uses the full name; `case` uses the unprefixed variant name
- Exhaustiveness is required when `default` is absent
- Enums have no integer identity

## 6. Implementation Gaps

There are currently no known implementation gaps. All rules in this document are implemented, and cross-package generic enum construction (`pkg.E[T].V(x)`, including multiple type arguments) is verified by `tests/modules/genenum`.
