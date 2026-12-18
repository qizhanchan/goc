# Spec25. Compile-Time Evaluation and Reflection

goc replaces runtime reflection with compile-time evaluation and compile-time reflection (`const if`, `const switch`, `const for`, `meta`) for scenarios such as serialization, formatting, and conditional compilation that expand code per type at compile time. v0.1 does not support calling ordinary functions at compile time; `meta.Kind` returns a named constant; reflective construction of enum variants provides both `Set` and `Make`.

## 1. Syntax

```
ConstIfStmt     = "const" "if" Expression Block [ "else" ( ConstIfStmt | Block ) ] .
ConstSwitchStmt = "const" "switch" Expression "{" { ExprCaseClause } "}" .
ConstForStmt    = "const" "for" [ IdentifierList ":=" ] "range" Expression Block .
```

- `const if` and `const switch` do not have Go's simple-statement prefix (`const if x := f(); x { }` is invalid); for intermediate values, write a `const x = …` statement first.
- `const switch` only has expression switches, with compile-time expressions in `case`s, and no `fallthrough`.
- These three statements may only appear inside function bodies. Constant declarations `const x = e` follow Go's syntax and are allowed both in function bodies and at package level.

## 2. Rules

### 2.1 The Three `const` Statements

- `const if c { A } else { B }`: `c` is a compile-time `bool` (see 2.3). When true, this statement is block `A`; when false, it is block `B` (or empty if there is no `else`).
- `const switch e { case v1: Block1 … default: BlockD }`: `e` and each `case` value are compile-time values comparable for equality. The first equal branch is selected; if none match, `default` is selected (or empty if there is no `default`).
- `const for i, x := range L { B }`: `L` is a compile-time list (`meta.Fields[T]()`, `meta.Variants[T]()` from 2.5, or a type-pack parameter name, see `Spec18.3.7`). This statement expands `B` once for each element of `L` in order; in each expansion, `i` is the index (an integer constant starting from 0) and `x` is that element, both compile-time values. The type of `x` may differ across expansions.
  - The number and meaning of loop variables match Go's `range` over sequences (`Spec21.2.2`): with one variable, it is the **index**, `const for i := range L`; to take only the element, write `const for _, x := range L`; for both, write `const for i, x := range L`; for neither, write `const for range L`. At most two variables.
  - When only the index is written, the element is not introduced: the expanded code contains no place for that element, so type-pack elements are not borrowed or read because of it.
- The selected branch and each expanded iteration become ordinary statements in the enclosing function: their blocks are ordinary blocks (with their own scopes), and `return`, `break`, `continue`, and `goto` inside them act on the enclosing function and loops.
- Inside a `const for` body, an unlabeled `continue` jumps to the start of the next expanded iteration, and `break` jumps to after the entire statement—whether they are inside a `const if` (decided at compile time) or an ordinary `if` (decided at runtime).
- **Unselected branches are only parsed, not name-resolved or type-checked.** Thus `const if meta.OS == "linux" { epollWait(fd) }` compiles on other platforms even if `epollWait` does not exist there (`Spec3.2.3`).
- When selected branches are checked: if the enclosing function is not generic, at the definition site, with borrow checking, move checking, and narrowing performed as usual on the expanded code; if it is generic and the condition or list depends on type parameters, at instantiation (`Spec24.2.6`), and opaque to the outside per 2.2.

### 2.2 Regions Dependent on Type Parameters Are Opaque to the Outside

In a generic function, a `const` statement whose condition or list depends on type parameters (called a **`T`-dependent region** below) is not type-checked at the definition site (`Spec24.2.6`), whereas code outside the region is borrow-checked at the definition site (`Spec24.2.5`). Therefore, the outside views it through a conservative abstraction, and what the region may do to the outside is restricted, with those restrictions checked at instantiation. This ensures instantiation errors occur **inside** the region, never in code outside the region.

**At the definition site: how the outside sees it.** The entire `const` statement is treated as an opaque statement that may read or write (but will not move) the outer variables it **mentions**, and leaves no borrows outliving it:

- **Narrowing**: outer places it mentions (and any places prefixed by them) have their narrowing invalidated after it and must be re-tested to be used (`Spec6.2.4`). Unmentioned ones remain unchanged.
- **Definite assignment**: assignments inside it do not count. Variables unassigned before it remain unassigned after it.
- **Move state**: unchanged (Rule 1 below).
- **Borrows**: outer borrows that cross it and are used afterward remain alive; whether they conflict with uses inside the region is checked by Rule 3.
- **Control flow**: `return`, `break`, `continue`, and `goto` inside the region are connected syntactically into the control-flow graph (the region has been parsed).

"Mentioned" is determined by lexical scope: an identifier appearing in the region that, at that position, refers to an outer local variable or parameter (not shadowed by a declaration inside the region). Determining this requires only local scoping, not name resolution of the region, so 2.1's "unselected branches are not name-resolved" is unaffected.

**At instantiation: what the region cannot do.** Checked on the expanded code:

1. It cannot move out outer variables, either wholly or partially (`move x`, `move x.f`, or passing by value to a `move` parameter).
2. It cannot store a borrow-containing value into an outer place (`out = x` where `x`'s type contains borrows; likewise `*p = x`). Storing values without borrows is allowed.
3. Uses of outer places inside the region must not conflict with borrows computed at the definition site that remain alive across the region.
4. At `return` points inside the region, result sources (`Spec12.2.7`) and deferred calls (`Spec20.2.5`) are checked here.

Borrows created and finished entirely within the region are unrestricted: reborrowing an outer `w` for a call, taking a field borrow with `f.Of(v)`, or `x.Set(dst)` are all allowed. The region's block has its own scope, so variables declared inside it cannot escape anyway. `encodeStruct`, `encode`, and `decodeVariant` in the examples below all satisfy this rule.

```go
func f[T any](a Vec[int], p ?*X) {
	if p == nil {
		return
	}
	const if meta.Kind[T]() == meta.Struct {
		consume(move a)       // Error (at instantiation): moves out an outer variable (Rule 1)
		p = nil
	}
	use(*p)                   // Error (at definition site): region mentions p, so narrowing is invalidated after it
}
```

`const` regions that do not depend on type parameters (`meta.OS` or `meta.Arch` conditions) are checked in full at the definition site and are not subject to this rule.

### 2.3 Compile-Time Expressions

The only compile-time expressions are:

1. Go constant expressions (`Spec4.1.7`): literals, declared constants, operations between them, and built-in calls on constants (`len("abc")`).
2. `meta` constants and queries (2.5), and compile-time members of query results (`f.Name`, `f.Index`, `f.Tag("json")`, `v.HasPayload`).
3. `const for` loop variables and their compile-time members; `len(args)` on a type pack (`Spec18.3.6`).
4. Comparisons, logical operations, arithmetic, string concatenation, indexing, and slicing among the above.

**v0.1 cannot call functions at compile time.** `const x = f(…)` (where `f` is a function) is a compile-time error, just as in Go; function calls cannot appear in `const if` or `const switch` conditions either. To parse strings such as tags, call an ordinary function at runtime: when arguments are constants, the optimizer will typically fold the call, though the language does not guarantee this.

- Types of compile-time values: `bool`, integers, floats, `string` (which, like Go constants, may be untyped), plus three compile-time-only entities provided by `meta`: type kind (`meta.KindOf`), type identity (`meta.TypeID`), and field/variant descriptors. The latter three cannot be stored in variables to carry into runtime.
- Tag syntax is checked by `goc vet` (`Spec3.3.1`); libraries handle malformed tags at runtime according to their own conventions.

### 2.4 Scope of `const` Declarations

- In a `const x = e` inside a function body, `e` may reference outer compile-time values (such as a `const for` loop variable), so it is evaluated once per expansion.
- Names declared with `const` cannot be assigned to and cannot have their address taken.

### 2.5 `meta`

`meta` is a predeclared package (`Spec2.1.3`) and does not need to be imported. Its members are all compile-time. Complete list of members in v0.1:

**Constants**

| Name | Type | Value |
|---|---|---|
| `meta.OS` | `string` | Target operating system: `"darwin"`, `"linux"`, `"windows"`, `"none"` (`Spec3.2.3`) |
| `meta.Arch` | `string` | Target architecture: `"arm64"`, `"amd64"`, `"arm"`, `"riscv64"`, etc. |
| `meta.Bool`, `meta.Int`, `meta.Uint`, `meta.Float`, `meta.String`, `meta.Struct`, `meta.Enum`, `meta.Array`, `meta.Slice`, `meta.Vec`, `meta.Map`, `meta.Pointer`, `meta.Box`, `meta.Optional`, `meta.Func`, `meta.Error`, `meta.Interface`, `meta.Foreign` | `meta.KindOf` | Kind of a type, see table below |

**Type Kinds**

| Constant | Which types |
|---|---|
| `meta.Bool` | `bool` and named types whose underlying type is `bool` (likewise below) |
| `meta.Int` | `int`, `int8`…`int64`, `rune` |
| `meta.Uint` | `uint`, `uint8`…`uint64`, `uintptr`, `byte`, and unsigned C integers such as `unsafe.CUInt`; signed C integers are `meta.Int` |
| `meta.Float` | `float32`, `float64` |
| `meta.String` | `string` |
| `meta.Struct`, `meta.Enum` | Structs; enums (both plain enums and enums with payloads) |
| `meta.Array`, `meta.Slice`, `meta.Vec`, `meta.Map` | `[N]T`; `[]T`, `[]const T`; `Vec[T]`; `map[K]V` |
| `meta.Pointer`, `meta.Box` | `*T`, `*const T` (including pointers to interfaces); `Box[T]` (including `Box[I]`) |
| `meta.Optional` | `?T` |
| `meta.Func`, `meta.Error`, `meta.Interface` | Function types (only seen as the element type of `Box[func…]`); `error`; interfaces themselves (usable only as constraints or dynamic types) |
| `meta.Foreign` | Imported C/C++ types, types under `unsafe` such as `unsafe.Ptr[T]` and `unsafe.Cell[T]`; compiler-builtin library types (`rc.Rc`, `rc.Weak`, `sync.Mutex`, `cell.Cell`, `cell.RefCell`, `list.List`, `arena.Arena`, etc., see `Spec10.1.5`, `Spec10.1.8`): they are opaque to `meta` and have no field descriptors |

Every type belongs to exactly one kind. New kinds may be added in the future, so a `const switch` on `meta.Kind[T]()` should include a `default` branch. Compiler-builtin library types not yet migrated to ordinary library structs tentatively report `meta.Foreign`; once converted to ordinary structs (`Spec10.1.8`), they may be relaxed to `meta.Struct`, which will only allow more code to work.

**Type Queries** (type arguments are written in square brackets)

| Query | Result |
|---|---|
| `meta.Kind[T]()` | Kind of `T`, a constant of type `meta.KindOf`; comparable with `==` and `!=`, usable as the operand and `case` of `const switch` |
| `meta.TypeID[T]()` | Identity of `T`: a compile-time-only value that can only be compared for equality. `meta.TypeID[T]() == meta.TypeID[U]()` if and only if `T` and `U` are the same type (nominal for named types, transparent through aliases, structural otherwise). Usable as the operand and `case` of `const switch`. It is not a runtime type ID |
| `meta.TypeName[T]()` | `string` constant. For named types, `"pkg.TypeName"` (predeclared types have no package name; generic instances include type arguments: `geom.Pair[int, bool]`); other types use their source syntax, with named types inside them likewise package-qualified (`Vec[?order.State]`) |
| `meta.IsOptional[T]()` | Whether `T` is `?U`, equivalent to `meta.Kind[T]() == meta.Optional` |
| `meta.Implements[T, I]()` | Whether `T` satisfies interface `I` (`Spec23.2.4`; `I` may be a constraint-only interface) |
| `meta.HasHidden[T]()` | Whether `meta.Fields[T]()` or `meta.Variants[T]()`, at the place of use, leaves out members (see Visibility below); `false` for other kinds |
| `meta.Fields[T]()` | When `T` is a struct: list of field descriptors in declaration order |
| `meta.Variants[T]()` | When `T` is an enum: list of variant descriptors in declaration order |

Querying an inapplicable type (`meta.Fields[int]()`) is a compile-time error. Package names come from the package declaration, not the import path; two packages with the same name produce the same `meta.TypeName`, so it must not be used as a unique identifier.

**Field Descriptor `f`**

| Member | Meaning |
|---|---|
| `f.Name` | Field name, `string` constant |
| `f.Index` | Index, starting from 0 |
| `f.Type` | Field type, used in type positions: `meta.Kind[f.Type]()`, `var x f.Type` |
| `f.Kind`, `f.IsOptional` | Shorthand for `meta.Kind[f.Type]()` and `meta.IsOptional[f.Type]()` |
| `f.Embedded` | Whether it is an embedded field (`Spec9.2.5`) |
| `f.Tag(key)` | Value for `key` in the tag, or `""` if absent (`Spec3.3.1`); `key` is a compile-time `string` |
| `f.Of(p)` | Where `p` is `*S` or `*const S`: yields `*F` or `*const F` pointing to this field, equivalent to `&p.FieldName`. This is a runtime expression |

**Variant Descriptor `v`**

| Member | Meaning |
|---|---|
| `v.Name`, `v.Index`, `v.Tag(key)` | Same as for fields |
| `v.HasPayload` | Whether it has a payload |
| `v.IsDefault` | Whether it is marked `default` (`Spec8.2.2`) |
| `v.Type` | Payload type, used in type positions; using it when there is no payload is a compile-time error |
| `v.Kind` | `meta.Kind[v.Type]()` (`meta.KindOf`) if it has a payload; `v.Kind == 0` (no kind) for payloadless variants |
| `v.Is(p)` | Where `p` is `*const E`: runtime check whether `*p` is this variant, `bool` |
| `v.Payload(p)` | Where `p` is `*E`: `?*T`; where `p` is `*const E`: `?*const T`. Points to the payload if `*p` is this variant, otherwise `nil`. Using it on a payloadless variant is a compile-time error |
| `v.Set(p)` | Where `p` is `*E`: switches `*p` to this variant (destroying the old value) with a zero-valued payload; returns `*T` pointing to the new payload if it has a payload, or no result if payloadless. Compile-time error if the payload type has no zero value |
| `v.Make(x)` | Constructs a value of this variant, equivalent to `E.VariantName(x)`, passing `x` as a `move` argument to the payload; when payloadless, write `v.Make()`. Works for any payload type |

- **Visibility**: outside the package declaring `T`, `meta.Fields[T]()` lists only exported fields, and `meta.Variants[T]()` lists only exported variants. Thus, for a value currently in an unexported variant, no expansion in an external library will match (`v.Is` and `v.Payload` all miss), and the library must decide how to handle that. A library that must see every field (a byte-layout encoder, say) checks `meta.HasHidden[T]()` and rejects such types instead of silently skipping fields.
- Imported C/C++ types expose `meta.Fields` only for aggregate types whose members are all public.
- Borrows obtained from `f.Of(p)`, `v.Payload(p)`, and `v.Set(p)` are subject to borrow checking as usual: they are simply alternative syntax for field selection, type switches, and assignment, and the result borrows from `p`.

### 2.6 No Runtime Reflection

The language provides no runtime type descriptors, field lookup by name, or dynamic invocation. Libraries that need to traverse type structure at runtime use this spec to build a static descriptor table at compile time. `any` has no runtime representation (`Spec18.3.2`). Both `meta.TypeID` and `meta.TypeName` are compile-time; the result of `meta.TypeName` is an ordinary string constant that can be carried into runtime.

### 2.7 Relation to Generic Checking

Generic function bodies are checked at the definition site (`Spec24.2.5`); `T`-dependent `const` regions are the exception, checked at instantiation with diagnostics including the instantiation call site. Library authors should make functions with `const` regions produce clear errors for unsupported types rather than failing with type mismatches deep inside an expansion.

## 3. Examples

```go
func encodeStruct[T any](w *Writer, v *const T) {
	w.BeginObject()
	const for _, f := range meta.Fields[T]() {
		tag := parseTag(f.Name, f.Tag("json"))        // runtime call; arguments are constants
		if tag.skip {
			continue                                  // skip to next field
		}
		x := f.Of(v)                                  // *const field type
		const if f.IsOptional {
			if tag.omitEmpty && *x == nil {
				continue
			}
		}
		w.Key(tag.name)
		encode(w, x)
	}
	w.EndObject()
}

func encode[T any](w *Writer, v *const T) {
	const if meta.TypeID[T]() == meta.TypeID[json.Raw]() {
		w.Raw(*v)
		return
	}
	const switch meta.Kind[T]() {
	case meta.Int:
		w.Int(int64(*v))
	case meta.Struct:
		encodeStruct(w, v)
	case meta.Enum:
		const for _, x := range meta.Variants[T]() {
			const if x.HasPayload {
				if pl := x.Payload(v); pl != nil {
					w.Variant(x.Name)
					encode(w, pl)
					return
				}
			} else {
				if x.Is(v) {
					w.String(x.Name)
					return
				}
			}
		}
	default:
		w.Unsupported(meta.TypeName[T]())
	}
}

func decodeVariant[T any](dec *Decoder, dst *T, name string) error {
	const for _, x := range meta.Variants[T]() {
		const if x.HasPayload {
			if x.Name == name {
				return decode(dec, x.Set(dst))        // switch to this variant and fill the zero-valued payload
			}
		}
	}
	return errUnknownVariant
}
```

## 4. Rejected Alternatives

| Alternative | Reason for Rejection |
|---|---|
| Runtime reflection (Go's `reflect`) | Requires runtime type descriptor tables, unusable on bare metal; writing fields via reflection bypasses move, destruction, and borrow checking |
| Support calling ordinary functions at compile time in v0.1 (with or without a `const func` marker) | Which functions are callable, compile-time allocation, step limits, and matching runtime floating-point results all require a whole separate rule set; omit for now, as adding it later does not break existing code |
| Re-run borrow checking on the entire generic function body at each instantiation when it contains a `T`-dependent region | Code **outside** the region would also fail at instantiation, defeating `Spec24.2.5`'s goal (library bodies pass checking, downstream type arguments never cause errors outside); relaxing later is backwards-compatible, whereas tightening is not |
| Forbid writable borrows of outer variables inside a region | Too strict: `w.Int(…)` in `encode` and `x.Set(dst)` in `decodeVariant` could not be written. What must be blocked are effects outliving the region, not borrowing itself |
| Make a single variable in `const for` the element, or require two variables | Single variable as element has the same syntax as Go and `Spec21.2.2` with different semantics; requiring two variables unnecessarily introduces the element when only the index is needed |
| Type-check unselected branches as well | Functions used in platform branches do not exist on other platforms; type-expanded branches are inherently invalid for other types |
| Use representative types for `meta.Kind` comparison (`meta.Kind[int]()`) | There is no single place listing all kinds; `meta.Kind[struct{}]()` and `meta.Kind[*int]()` would have to be memorized |
| Use `meta.Same[T, U]()` instead of comparing `meta.TypeID` | Cannot be used with `const switch`; stating that `meta.TypeID` is not a runtime type ID suffices |
| Omit `meta.TypeName` in v0.1 and have users register names | `fmt`'s `%T` and debug diagnostics need static type names, and the compiler already has this information |
| Keep only `Set` or only `Make` | Only `Set`: variants whose payload has no zero value could not be constructed reflectively. Only `Make`: decoding "switch first, then fill in" would require an extra local variable, which cannot even be declared if the payload has no zero value |
| Have `v.Payload(p)` panic when the variant does not match | Adds another runtime failure; returning an optional lets one call answer both "is it this variant" and "where is the payload" |
| Expose unexported variants outside the package | Unexported names would leak outside the package via reflection and could be constructed externally |
| Macros or code generation tools | Generated code sits outside type checking and adds an extra build step outside the toolchain |

## 5. Forward Compatibility

Absent in v0.1, can be added later without breaking existing code:

- Calling functions at compile time (`const x = f(…)`), and with it making malformed tags a compile-time error
- More `meta` queries: element and key types, method lists, size and alignment
- New type kinds (which is why `const switch meta.Kind[T]()` should have a `default`)
- `const` regions outside function bodies (conditional function and field declarations)
- Moving outer variables and storing borrow-containing values into outer places inside `T`-dependent regions (Rules 1 and 2 of 2.2), and preserving narrowing after them

Frozen upon release: meanings of the three `const` statements; unselected branches are not checked; names and meanings of all members in the tables of 2.5.

## 6. Implementation Gaps

There are currently no known implementation gaps. `v.Payload(p)` returning `?*T` (`nil` when `*p` is not that variant), `v.Set(p)` yielding `*T` pointing to the new zero-valued payload when a payload is present and erroring when the payload type has no zero value (2.5), external `meta.Fields[T]()` and `meta.Variants[T]()` listing only exported fields and variants, and unselected `const if` / `const switch` branches skipping name resolution and type checking (2.1, 2.5) have all been verified.
