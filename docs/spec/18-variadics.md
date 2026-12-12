# Spec18. Variadics and `...any`

There are two kinds of variadics. `p ...T` is a homogeneous variadic parameter, which has a read-only view inside the function body. `p ...any` is a **type pack**: an anonymous pack of type parameters,
where the function is monomorphized per sequence of argument types at each call site, and the body can only forward it or unroll it element by element with `const for`.
`any` has no runtime representation (`Spec25`) and cannot appear anywhere except in constraints and `...any`.

## 1. Syntax

```
ParameterDecl = [ "move" ] [ IdentifierList ] Type
              | [ IdentifierList ] "..." Type .          // same as Spec15
Arguments     = "(" [ ExpressionList [ "..." ] [ "," ] ] ")" .
ConstForStmt  = "const" "for" [ IdentifierList ":=" ] "range" Expression Block .
```

`...` may appear only on the last `ParameterDecl`, which may have at most one name and cannot carry `move`.

## 2. Homogeneous Variadics `p ...T` (`T` Not `any`)

### 2.1 Type Inside the Function Body

Inside the function body, `p` has type `[]const T`.

Difference from Go: in Go, `p` is a writable `[]T`; writing `p[i] = x` here is a compile error.

### 2.2 Call Forms

A call has only two forms, which cannot be mixed: listing 0 to n arguments individually; or a single `s...` occupying the entire variadic position.

### 2.3 Individually Listed Arguments

When listed individually, each argument is read-only borrowed per `Spec13.1.2`, evaluated once from left to right, and remains usable after the call. The temporary array holding them lives on the stack until the end of the enclosing full statement.

### 2.4 Spreading an Argument `s...`

In `s...`, `s` must be implicitly convertible to `[]const T` (`Vec[T]`, `[]T`, `[]const T`; for arrays, write `a[:]...`); no copy is made, and the callee sees `s`'s storage directly.

### 2.5 Where It Can Appear and Function Types

Allowed in function declarations, methods, function literals, function types, and interface methods; whether a parameter is variadic is part of the function type.

### 2.6 `move p ...T` Is Disallowed

`move p ...T` is an error, reserved for future consuming variadics.

## 3. Type Packs `p ...any`

### 3.1 Position

Allowed only as the last parameter of a top-level function declaration or method declaration. Disallowed in function literals, function types, interface methods, and bodyless declarations (`@extern`, `@contract`).

### 3.2 All Other Positions of `any`

`any` (and `interface{}`) may only be used as a type constraint. `x any`, `[]any`, `map[K]any`, `Vec[any]`, struct fields, results, and local variables are all errors, suggesting writing a type parameter `[T any]`.

### 3.3 Implicit Generics

A function with a type pack is monomorphized per sequence of argument types (T1…Tn), n ≥ 0:

- Untyped constants take Go's default types (`int`, `float64`, `rune`, `string`, `bool`).
- Untyped `nil` is an error.
- There is no syntax for explicit instantiation.
- The function itself may also have explicit type parameters.

### 3.4 Passing Convention

Same as 2.3: each element is read-only borrowed without moving or copying, and temporaries live until the end of the enclosing full statement.

### 3.5 Results Cannot Borrow From a Pack

The elision rules in `Spec12.2.7` do not count a pack as a borrow-carrying parameter, and pack names cannot be written after `from`.

### 3.6 A Pack Name Is Not a Value

Inside the function body, only three uses are allowed:

1. `len(args)`, which is an integer constant.
2. Forwarding `g(x1, …, xk, args...)`: `g` is a function or method with a type pack, `x1…xk` fill its fixed parameters, and `args...` supplies all of its variadic arguments. Can be forwarded multiple times and used in `defer`.
3. `const for i, a := range args { … }`, as well as index-only `const for i := range args` and element-only `const for _, a := range args` (`Spec25.2.1`).

Everything else is an error: indexing, slicing, assignment, taking the address, passing without `...`, ordinary `for range`, capturing in a function literal, returning, and comparing.

### 3.7 `const for` Unrolling

Unrolled n times at instantiation:

- `i` is an integer constant. Writing only one variable gives `i` (same as Go's `range`) without introducing `a`.
- `a` is a read-only place of type Ti: cannot be assigned to, `&a` yields `*const Ti`, and it may be captured by closures under normal borrow rules.
- `break` and `continue` behave the same as in `const for` over `meta.Fields`.
- The loop body is checked at instantiation (same as `Spec24.2.6`, `Spec25.2.1`), while everything outside the loop body is checked at the definition site.

### 3.8 No Function Type

A function with a type pack cannot be used as a function value, method value, or method expression, nor as a generic type argument; a method with a type pack does not participate in interface satisfaction.

### 3.9 Spreading a Slice Into a Type Pack Is Disallowed

Spreading a slice into a type pack (`fmt.Println(xs...)`, where `xs` is a slice) is an error.

## 4. Examples

```go
// Forwarding
func (l *Logger) Infof(format string, args ...any) {
	if !l.enabled(Info) {
		return
	}
	l.write(Info, fmt.Sprintf(format, args...))
}

// Consuming: collect heterogeneous arguments into homogeneous values, then pass to a non-generic core
func (db *const DB) Exec(query string, args ...any) (Box[Result], error) {
	var qa [len(args)]QueryArg
	const for i, a := range args {
		qa[i] = Arg(a)
	}
	return db.execOn(0, query, qa[:])
}
```

Call sites are the same as Go: `db.Exec(q, 1, "x")`, `log.Infof("%d %s", n, s)`.

## 5. Trade-offs

- Go's `Logger` interfaces with `Printf(format string, args ...any)` methods cannot be ported verbatim. Dynamic dispatch boundaries must format to `string` first,
  or collect into homogeneous values first (such as `sql.QueryArg`).
- One function body is generated per sequence of argument types. Functions with type packs should be written as thin wrappers, keeping the real work in a non-generic core.
- Errors inside a `const for` body are reported only at instantiation, with diagnostics citing the call site.

**Rejected alternatives:**

| Alternative | Reason for rejection |
|---|---|
| Runtime `any` (pointer plus type descriptor), allowing `...any` in interface methods and function values | Requires runtime type information, violating the no-runtime-reflection principle (`Spec25`) and unusable on bare metal |
| Single `x any` parameter as an anonymous type parameter | Convenient when porting Go code, but once exposed it cannot be taken back; should be written explicitly as `[T any](x T)` |
| Special-case `fmt` with single-operand generics | Users could not write logging wrapper functions |
| Make mismatched literal format strings and arguments a compile error | `fmt` would stop being a pure library; delegated to `goc vet` (`Spec0.5.4`) instead, keeping Go's runtime behavior (printing `%!d(string=x)`) |
| Full variadic generics `[Ts ...any]` | Not introduced in v0.1; type packs are an anonymous shorthand for them, so opening them later does not conflict |

## 6. Forward Compatibility

Disallowed in v0.1, can be opened later without breaking existing code:

- Type packs in interface methods, function values, and function literals
- `move args ...any`, `move p ...T`
- Constant indexing `args[0]`, slice forwarding `args[1:]...`
- Capturing a type pack in a closure
- Results borrowing from a type pack
- Single `x any` parameters
- Explicit `[Ts ...any]`
- Spreading a slice into a type pack

Fixed at release:

- Elements are read-only borrows
- Default types of untyped constants and evaluation order
- `len(args)` is a constant
- `...T` is `[]const T` inside the function body
- `any` is static and has no runtime representation

## 7. Implementation Gaps

There are currently no known implementation gaps. Functions with type packs are checked at the definition site (except the body of `const for`, 3.7), `len(args)` is a constant determined only per instantiation at the definition site, and bounds checking for `[len(args)]T` is deferred to instantiation.
