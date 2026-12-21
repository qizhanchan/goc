# Spec6. Nullable Types

Only four operations can be performed directly on `?T`: comparison with `nil`, equality comparison, `??`, and `?.`. All other operations require **narrowing** to `T` first. Narrowing is a dataflow fact: it is established after a test and invalidated after the place may have been modified. This document specifies the syntax of nullable types, permitted operations, and when narrowing is established and invalidated.

## 1. Syntax

```
OptionalType = "?" Type .
Coalesce     = Expression "??" Expression .
OptSelector  = PrimaryExpr "?." identifier .
```

- In type position, `??T` is read as `?(?T)`: lexically it is a single `??` token, which the parser splits into two `?`s in type position.
- `??` is the lowest-precedence binary operator (lower than `||`), left-associative.

## 2. Rules

### 2.1 Type

- `?T` is valid for any value type `T`, including another nullable type. Its zero value is `nil`.
- When nested, `nil` refers to the outermost layer; `T` can be implicitly wrapped into arbitrarily many layers.
- The `nil` literal may only appear where the expected type is a nullable type or `error`, and where compared with such a value. `x := nil` is a compile error.
- `T` implicitly converts to `?T`; `?T` can only be used as `T` after narrowing, with no other conversion.

### 2.2 What Can Be Done on Unnarrowed `?T`

For an expression `e` of type `?T`, only the following are allowed:

| Operation | Condition | Result |
|---|---|---|
| `e == nil`, `e != nil` | | `bool` |
| `e == x`, `e != x`, where `x` has type `?T` or `T` | `T` is comparable | `bool`: equal if both `nil`, unequal if only one is `nil`, otherwise compares the inner values |
| `e ?? d` | `2.6` | |
| `e?.f` | `2.7` | |
| Assignment, argument passing, returning, storing in a container | Target type is `?T` | |

Everything else is a compile error: arithmetic, ordering comparisons (`<`, etc.), `!`, `&&`, `||` and direct condition use on `?bool`, field and method selection `e.f`, indexing, calling (`?Box[func()]`), dereferencing `*e`, `len`, `range`, passing to a parameter of type `T`. Diagnostics suggest checking `!= nil` first or using `??`.

### 2.3 Narrowing: Narrowable Places

Only **stable places** can be narrowed:

- A local variable or parameter;
- A field path `x.f.g` starting from it (may auto-dereference through pointers and `Box`);
- `*p`, where `p` is a local pointer variable or parameter.

Cannot be narrowed: package-level variables, index and map elements (`v[i]`, `m[k]`), call results, and variables assigned inside any function literal. To use them, extract into a local variable first: `if v := m[k]; v != nil { … }`.

### 2.4 Narrowing: When Established, When Invalidated

At a program point, a place `π` is **narrowed** if and only if on every control-flow path reaching that point, the last event concerning `π` is "established" rather than "invalidated". Loop back-edges are also paths.

**Established** (after a condition evaluates to true or false):

| Condition | When True | When False |
|---|---|---|
| `π != nil` | `π` is narrowed | |
| `π == nil` | | `π` is narrowed |
| `!c` | Conclusions when `c` is false | Conclusions when `c` is true |
| `a && b` | Conclusions when `a` and `b` are true both hold; evaluating `b` already carries conclusions when `a` is true | |
| `a \|\| b` | | Conclusions when `a` and `b` are false both hold; evaluating `b` already carries conclusions when `a` is false |

- Applies to conditions of `if` and `for`, conditionless `switch { case c: }` (entering a `case` means it is true and preceding ones are false), and the right operand of `&&` and `||`.
- Early exits need no separate rule: after `if x == nil { return }`, only paths where `x != nil` can reach subsequent code.
- Saving the test result into a variable (`ok := x != nil; if ok { … }`) does not narrow.

**Invalidated**:

1. Assigning to `π` or any prefix of `π` (including `op=`, `++`, multiple assignment).
2. Mutably borrowing any **prefix** of `π` (writing `&x`, `x[:]`, calling a method with `*T` receiver, passing as an argument to a `*T` parameter), or borrowing `π` itself as `*?T` (`2.5`). Borrowing the inner value (`*T`) of `π` does not count.
3. Moving `π` or any prefix of `π` (appearing in a `move` expression, `Spec14.1.1`).
4. Reassigning a pointer variable dereferenced along the path.
5. Entering a function literal: the body of a function literal does not inherit outer narrowing, except for a local variable `x` narrowed where the literal is and captured as a copy (`move func`), or captured by reference when the enclosing function never changes `x` after its declaration (no assignment, `++`/`--`, `&x`, `x[:]` or `move x` anywhere in its body, function literals included; a later variable of the same name counts as a change): the literal then sees `x` narrowed.

Assigning to a sub-place of `π` (`π.f`) does not invalidate `π`, only `π.f` and its sub-places. Read-only borrowing, reading, and calling read-only methods never invalidate narrowing.

Deferred calls are type-checked at `defer` using the narrowing active there, and the same types must hold again at every return point (`Spec20.2.5`): invalidating the narrowing of `u.Manager` after `defer u.Manager.Close()` is a compile error.

### 2.5 After Narrowing

- The expression `π` has type `T` (unwrapping one layer when nested; testing again unwraps another layer), and all operations on `T` are available.
- When assigning to `π`, the target type remains the declared `?T`, and after assignment narrowing is invalidated (`2.4` invalidation rule 1). v0.1 does not perform "assigning a non-nil value establishes narrowing".
- Writing `&π` on a narrowed `π` produces a result determined by the target type (same mechanism as `&b` on `Box` in `Spec13.1.5`):

  | Target Type | Result | Narrowing |
  |---|---|---|
  | `*?T` | Points to the nullable place itself, allowing `π` to be set to `nil` | Invalidated (`2.4` invalidation rule 2) |
  | `*T`, or no target type (`p := &π`) | Points to the inner value; cannot change presence | Preserved; while the borrow is alive `π` still cannot be assigned to |
  | `*const ?T`, `*const T` | Read-only borrow | Preserved |

- Calling a `*T`-receiver method on a narrowed `π`, or passing it to a `*T` parameter, borrows the inner value, so narrowing is preserved.
- Thus `if n.Next != nil { old := mem.Take(&n.Next) … }` works: `mem.Take` takes `*?Box[Node]`, receiving the nullable place itself, after which `n.Next` is no longer considered narrowed.
- **A narrowed pointer**: when `p` is a local variable or parameter of type `*const ?T` and `*p` is narrowed, reading `p` as a value (an argument, an initializer, a `return`, a type argument to infer) gives a `*const T` to the value inside (`Spec10.1.9`).
  Where the `*const ?T` itself is wanted (the target type is that), it is `p` itself. `*p`, `p.f`, `&p`, `move p` and assigning `p` are unaffected.

### 2.6 Null Coalescing `a ?? b`

`a ?? b` falls back to `b` when `a` is `nil`, and otherwise directly yields the value inside `a` (or keeps the non-nil nullable value).

#### 2.6.1 Left Operand, Right Operand, and Result Type

- `a` must have an **unnarrowed** type `?T`. Both of the following are compile errors:
  1. `a`'s type is not a nullable type;
  2. `a` has already been narrowed to `T` here via `2.4` (it can never be `nil`, making the right-hand side dead code).
- On a nested nullable type `??T`, `a ?? b` strips only the outermost `?`: here `T` is the inner `?U`, and `b` may be `?U`, `??U`, or `panic(…)`.
- `b` is restricted to the following three forms; any other type is a compile error:

  | Form of `b` | Result Type | Semantics |
  |---|---|---|
  | Expression assignable to `T` (including untyped constants) | `T` | If `a != nil`, the `T` inside `a`; otherwise `b` |
  | Expression of the same type `?T` | `?T` | The first non-nil value of the two; `nil` if both are `nil` |
  | `panic(…)` | `T` | If `a != nil`, the `T` inside `a`; otherwise panics with the given message (replaces a force-unwrap operator) |

- **Precedence and associativity**: `??` is the lowest-precedence binary operator (lower than `||`, `&&`, comparisons, and arithmetic), and is **left-associative**.
  - `a ?? b ?? c` parses as `(a ?? b) ?? c`: when `a` and `b` are `?T` and `c` is `T`, it takes the first non-nil value in order, resulting in `T`.
  - `a ?? b + 1` is equivalent to `a ?? (b + 1)`; `a ?? b == 0` is equivalent to `a ?? (b == 0)`. To coalesce before arithmetic or comparison, parenthesize: `(a ?? 0) + 1`, `(a ?? 0) == 0`.

#### 2.6.2 Lazy Evaluation and Control Flow

- `??` short-circuits per `Spec1.1.2`: `a` is evaluated first, and **`b` is evaluated only if `a` is `nil`**.
- When `a` is not `nil`, side effects in `b`, heap allocations, string concatenation inside `panic(…)`, and `await` suspensions in `b` (`Spec27.3.3`, such as `cache.Get(k) ?? await fetch(k)`) do not execute.
- `??` is not a constant expression (`Spec25.2.3`) and cannot be used in `const` declarations or compile-time array lengths.

#### 2.6.3 Ownership, `move`, and Reborrowing

Both `a` and `b` are "handed-over values", governed by the value-reading rules of `Spec14.1.1`:

| Type Category (`Spec13.1.1`) | Examples | Syntax at `??` |
|---|---|---|
| Copyable (bitwise copy / copy-with-code) | `?int`, `?string`, `?rc.Rc[T]` | Write `a ?? b` directly; read by copy, original variable remains usable |
| Reborrowable exclusive borrow | `?*T`, `?[]T` | Write `a ?? b` directly; handled as reborrow, `move` not required |
| Other move-only places | `?Vec[T]`, `?Box[T]`, structs with move-only fields | Must write `move` explicitly: `move a ?? b`, `a ?? move b`, `move a ?? move b` |
| Temporaries | `find(k) ?? Vec[int]{}` | Temporaries do not require `move` |

- As an explicit exception to `Spec14.1.2` where `move` generally cannot be an operand of a binary operator, both left and right sides of `??` allow `move`, provided the operand is a place permitted to be moved out (cannot move out package-level variables or fields behind a borrow).
- **Static move semantics**: For `move a ?? move b`, `a` is moved and unusable afterward; although `b` is only evaluated at runtime when `a == nil`, at the control-flow join point there is a path on which `b` was moved (`Spec12.2.10`), so after the whole expression `b` is likewise considered moved out and cannot be used again until reassigned.

#### 2.6.4 Borrow Origins and Lifetimes

- When the result type contains a borrow (e.g., `*const T`, `*T`, `[]const T`, `[]T`, or a struct containing borrows), because it is unknown at compile time which side will be taken, the result's borrow origin is the **union of the borrow origins of `a` and `b`** (see `Spec12.2.4`, `Spec12.2.10`).
- Consequently, while the result is alive, the objects borrowed by both `a` and `b` remain borrowed; if the result is returned from a function, the borrows of both `a` and `b` must outlive the current function (for example, `func pick(a ?*const T, b *const T) *const T from a, b { return a ?? b }`).
- If `b` is `panic(…)`, only `a` contributes borrow origins.

#### 2.6.5 Examples

```go
// Chained fallback and precedence
port := envPort ?? cfgPort ?? 8080          // (?int ?? ?int) ?? int -> int
n := (u.Age ?? 0) + 1                       // Parenthesize to avoid parsing as u.Age ?? (0 + 1)

// Lazy evaluation: right side runs only on nil
boss := cache.Get(id) ?? panic("missing " + id)
val := cached ?? await loadFromDB(id)       // Valid inside an async function

// Ownership and reborrowing
items := move optItems ?? Vec[int]{1, 2}    // ?Vec[int] requires move; right side is a temporary
chosen := move optA ?? move fallback        // Neither optA nor fallback may be used afterward
p := optPtr ?? &defaultVal                  // ?*T can be reborrowed without move; p borrows from optPtr and defaultVal

// Invalid forms
_ = 1 ?? 2                                  // Error: left operand is not a nullable type
if u.Age != nil {
	_ = u.Age ?? 0                          // Error: u.Age is already narrowed, cannot be nil
}
_ = optItems ?? Vec[int]{}                  // Error: ?Vec[int] is move-only, missing move
_ = u.Age ?? "unknown"                      // Error: "unknown" is not assignable to int
```

### 2.7 Optional Chaining Field Selection `a?.f`

`a?.f` safely reads fields across multiple layers of potentially nullable structures, short-circuiting to `nil` upon encountering `nil` to avoid nested `if x != nil` blocks.

#### 2.7.1 Operand Requirements and Auto-Dereferencing

- `a` must have an **unnarrowed** nullable type `?S`. If `a` is not nullable, or has already been narrowed to `S` here, it is a compile error (write `a.f` directly on narrowed places).
- `.f` must be a valid **struct field** selection on `S`:
  - Supports direct fields and promoted fields from struct embedding (`Spec9.2.3`);
  - When `S` is a pointer (`*X`, `*const X`) or `Box[X]`, it auto-dereferences one level to access fields of `X` (same as ordinary `.f`); implicit multi-level dereferencing (such as `?.f` on `?**X`) is not supported.
- `?.` selects fields only, not methods; if `f` is a method name on `S`, compilation fails with a diagnostic suggesting narrowing first (`if a != nil { a.M() }`).

#### 2.7.2 Result Type and Single-Layer Flattening

Let the type of the final field `f` be `F`:

| Declared Type `F` of `f` | Result Type of `a?.f` | Notes |
|---|---|---|
| Non-nullable type `T` | `?T` | Wraps one layer of `?` |
| Nullable type `?G` | `?G` | **Flattened to one layer**, does not produce `??G` |

- Chained `a?.b?.c` associates left-to-right: each step produces `?…`, naturally satisfying the left-operand requirement of the next `?.`.
- Even if an intermediate field `b` is declared as a non-nullable value in the struct (e.g., `Customer`'s `Address` has type `Address` rather than `?Address`), because `order.Customer?.Address` already has type `?Address`, accessing the next level still uses `?.City`:
  `order.Customer?.Address?.City` (result type `?string`).
- `?.` is a postfix primary-expression selector with higher precedence than `??`, so `order.Customer?.Address?.City ?? ""` needs no parentheses.

#### 2.7.3 Short-Circuit Evaluation and Intermediate Value Semantics

- Evaluation short-circuits strictly left-to-right: if any step in the chain is `nil`, the entire expression immediately evaluates to `nil` of the result type, and subsequent steps are neither read nor dereferenced.
- Chained `a?.b?.c` **does not materialize copies of intermediate structs**: it only reads down the path to the final field `c`. Therefore, as long as the final field `c` is copyable, the entire chain is valid even if an intermediate struct `b` contains move-only fields such as `Vec` or `Box`.

#### 2.7.4 Copy Restriction, Read-Onlyness, and Unsupported Forms

- **The final field must be copyable** (bitwise copy or copy-with-code per `Spec13.1.1`, such as numbers, `bool`, `string`, `*const T`, `[]const T`, `rc.Rc[T]`). If the final field has a move-only type (such as `Vec[T]`, `Box[T]`, or aggregates containing them), `a?.f` is a compile error—`?.` does not express partial move-out; narrow first and then borrow or explicitly `move` (e.g., `if a != nil { use(&a.items) }`).
- **Borrowing and read-onlyness**: `a?.f` is a read-only value expression and does not produce a writable place. If the final field `f` itself has a read-only borrow type (such as `*const T` or `[]const T`), the result `?*const T` / `?[]const T` borrows from `a` (or the object `a` points to), following `Spec12.2.4`.
- **Forms explicitly unsupported in v0.1**:
  - Method calls: `a?.M()` (narrow first: `if a != nil { a.M() }`);
  - Assignment and increment: `a?.f = x`, `a?.n++`;
  - Indexing and slicing: `a?[i]`, `a?[lo:hi]`;
  - Address-of: `&a?.f`.

#### 2.7.5 Examples

```go
type Address struct {
	City string
	Zip  ?string
}
type Customer struct {
	Addr  Address          // Non-nullable field
	Tags  Vec[string]      // Move-only field
	Notes ?string
}
type Order struct {
	Customer ?Box[Customer]
}

// Traverses Box, intermediate non-nullable field, and flattens final nullable field to ?string
city := order.Customer?.Addr?.City ?? ""    // ?string ?? string -> string
zip  := order.Customer?.Addr?.Zip           // Zip is already ?string; result remains ?string (no ??string)
// Even though Customer has move-only Tags, Customer is not copied; reading copyable Notes is valid
note := order.Customer?.Notes ?? "none"

// Invalid forms
_ = order.Customer?.Tags                    // Error: final field Vec[string] is move-only
_ = order.Customer?.String()                // Error: v0.1 does not support ?. method calls
order.Customer?.Notes = "ok"                // Error: v0.1 does not support ?. assignment
if order.Customer != nil {
	_ = order.Customer?.Notes               // Error: order.Customer is already narrowed; write order.Customer.Notes
}
```

## 3. Examples

```go
type User struct {
	Name    string
	Age     ?int
	Manager ?Box[User]
}

func describe(u *const User) string {
	if u.Age == nil || u.Age < 18 {       // Right side of || knows u.Age != nil
		return u.Name
	}
	return u.Name + " " + strconv.Itoa(u.Age)   // Only paths with u.Age != nil reach here
}

func promote(u *User) {
	if u.Manager != nil {
		u.Manager.Name = "x"              // Modifying sub-place: narrowing of u.Manager preserved
		u.Manager.Rename("y")             // *User receiver: borrows inner value, narrowing preserved
		reset(u)                          // u passed to *User parameter: narrowing invalidated
		_ = u.Manager.Name                // Error: u.Manager is ?Box[User]
	}
}

city := order.Customer?.Address?.City ?? ""
age := u.Age ?? 0
boss := cache.Get(id) ?? panic("no such user")
```

## 4. Rejected Alternatives

| Alternative | Reason for Rejection |
|---|---|
| Narrow purely syntactically without tracking subsequent mutations | After `wipe(&u)`, `u.Next` would still be treated as non-nil and crash at runtime |
| Always have `&π` on narrowed `π` yield `*T` and invalidate narrowing | Worst of both worlds: the pointer cannot change presence, yet narrowing is lost; and `*?T` (for `mem.Take`) would be unobtainable |
| Allow only "bind new variable" narrowing (`if v := e; v != nil`) | Simplest rules, but natural idioms like `if u.Age != nil { … u.Age … }` would be unusable |
| Allow `?T` to compare only with `nil`, requiring narrowing before equality with `T` | Common checks like `if u.Age == 18` would become overly verbose |
| Auto-propagate `nil` on arithmetic over unnarrowed `?T` (`o + 1` yielding `?int`) | Implicit propagation hides where `nil` can occur; `?.` and `??` already provide explicit forms |
| Add a force-unwrap operator `x!` | Carries no failure message; `?? panic(…)` can attach a message |
| Have `a?.b` yield `??B` when `b` is nullable | Chained access only cares whether a value was obtained; two layers of `nil` are useless; Swift, Kotlin, C#, and TypeScript all flatten |
| Remove `??` and `?.` from the language in favor of narrowing and library functions `opt.Or(x, d)` / `opt.Must(x, msg)` | Defaulting is very common and multi-level optional structures are ubiquitous in application code; keeping both is worthwhile |

## 5. Forward Compatibility

Prohibited in v0.1, can be relaxed later without breaking existing code:

- Establishing narrowing by assigning a non-nil value (`if x == nil { x = d }` making `x` narrowed afterward)
- Narrowing of package-level variables, indices, and map elements
- Method calls, indexing, and assignment after `?.`; `?.` on move-only fields
- Non-returning expressions other than `panic` on the right side of `??`
- `??=`

Fixed upon release:

- Unnarrowed `?T` only has the four operations in `2.2`
- Narrowing unwraps one layer and is established/invalidated by dataflow
- Precedence, associativity, and lazy evaluation of `??`
- Single-layer flattening of `?.`

## 6. Implementation Gaps

There are currently no known implementation gaps. `??T` in type position (1), narrowing in both polarities for `!`, `&&`, and `||` (including the right operand of `||` and after early exits, 2.4), `case` branches of conditionless `switch`, loop bodies of `for` and narrowing after exiting solely via the loop condition, invalidating narrowing beneath a handed-out writable pointer (arguments, copies, storing into fields), not retaining narrowing invalidated during evaluation of the condition itself, re-checking narrowing of deferred calls at each return point (`Spec20.2.5` rule 4), and reporting an error on `a?.f` at already-narrowed places (2.7.1) are all implemented.
