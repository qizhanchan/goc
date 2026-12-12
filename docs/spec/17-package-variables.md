# Spec17. Package-Level Variables and Initialization

Package-level variables are reachable from any function and any thread, and borrow checking inside a function cannot see what other functions do to them.
Therefore the only sound rule is: **after initialization, safe code can only read them.** To mutate them, use types with built-in synchronization, or write `unsafe`.

## 1. Syntax

```
VarDecl = "var" ( VarSpec | "(" { VarSpec ";" } ")" ) .
VarSpec = IdentifierList ( Type [ "=" ExpressionList ] | "=" ExpressionList ) .
```

Same as Go. Attributes (`@align`, `unsafe @section`, see `Spec3.1.2`) are written before the declaration. One reason `@section` requires `unsafe` is 2.2:
functions placed in `.init_array` run before package initialization (`Spec3.1.4`).

## 2. Rules

### 2.1 Declarations

- The type of a package-level variable must satisfy `Owned` (`Spec24.2.3`): it lives until process exit and cannot hold borrows. `var p *const int = &x` is a compile error, even if `x` is also a package-level variable.
  The sole exception is read-only static tables: every borrow in the initializer is a view literal `[]const T{…}` whose elements satisfy `Owned`, where the unnamed array it borrows is static (`Spec5.3.2`).
  The view literal can be the initializer directly (`var primes = []const int{2, 3, 5}`), or nested inside a composite literal in the initializer—struct fields, elements of arrays and `[]const`,
  or map keys and values (`var Digit = RangeTable{R16: []const Range16{{0x30, 0x39, 1}}}`); or copying another such package-level variable (`var Letter = L`,
  which carries a borrow of the same static array, not a borrow of that variable). Borrowing another package-level variable's storage (`&x`, `v[:]`) remains an error.
- When the type has no zero value (`Spec7.1.2`), an initializer must be written. When the type has a zero value and no initializer is written, the initial value is the zero value.
- When one declaration binds multiple variables (`var a, b = f()`), they are initialized together.
- Package-level variables are not destroyed (`Spec16.2.2`).

### 2.2 Initialization Order

- Between packages: a package is initialized only after all packages it imports have been initialized. Import cycles are disallowed.
- Within a package: variables are ordered by dependencies, and variables without dependencies follow declaration order (files ordered by filename).
  Variable `x` depends on variable `y` when `x`'s initializer **refers to** `y`. References are transitive:
  - Variable names and function names appearing in the expression;
  - Anything referred to in the body of a referenced function (including function literals in its body);
  - **Anything referred to in the bodies of all methods of a type that is converted to an interface.** "Converted to an interface" means implicitly or explicitly turning a value of `T` (or `*T`, `?T`, `Box[T]`)
    into an interface value: interface arguments, assignments, `return`, composite literal fields, `Box[I]`, and likewise in constraint checking (erring on the side of including more).
- Dependency cycles are compile errors ("initialization cycle").
- `init` functions in a package run after all variables of that package are initialized, in order of appearance; a file or package may have multiple `init` functions.
  `init` has no parameters or results, cannot be called, and cannot be used as a value.
- The `main` package is initialized last, and then `main` runs.
- Initialization runs on a single thread, and `main` starts on that same thread. The language has no syntax to spawn threads (`Spec26.1.3`), so safe code can only spawn threads during initialization through library thread entry points.
  Thread entry points that expose safe interfaces guarantee that threads spawned during initialization cannot execute code in any package whose initialization has not finished. How they do this is up to the library—queueing them until `main` starts, or panicking if called during initialization.
  Creating threads directly via C (`pthread_create`) is `unsafe`, and this guarantee falls on the author.

The third bullet goes beyond Go: Go's dependency analysis ignores "methods called via dynamic dispatch through an interface", where reading an uninitialized variable yields its zero value.
Here some types have no zero value, so reading one would read uninitialized memory. The only way to call a method without naming it is to convert a value to an interface and dispatch dynamically;
static calls by name are already included, and mentioning a type without converting it to an interface cannot reach its unnamed methods. Thus by including all methods of types converted to interfaces,
all code in the current package reachable by any path from an initializer is covered by dependency analysis. The trade-off is that cycles may be reported that would not be cycles in Go.

### 2.3 Reading and Writing

**Reading** (using a package-level variable as a value, read-only borrowing it, or calling its value-receiver or `*const`-receiver methods):

- Type satisfies `Shareable`: safe.
- Type does not satisfy `Shareable`: unsafe operation (`Spec28.2.2`), written `unsafe(x)`.

**Writing** (assignment, compound assignment, `++`, `--`, taking a writable borrow `&x` or `x[:]`, passing as a `*T` argument, or calling a pointer-receiver method):

- Safe only in the variable's own initializer.
- Unsafe everywhere else, **including inside `init` functions**. Written `unsafe(x) = v`, `unsafe(x).Add(1)` (`Spec28.2.1`).

Corollaries:

- In safe code, package-level variables are immutable once initialized. Borrows obtained from reading them are read-only, need no alias checking, and can live until process exit.
- For global state that changes at runtime, use types with built-in synchronization that mutate through `*const`: `sync.Mutex[T]` and `sync/atomic` types. They satisfy `Shareable`, so both reading and calling methods on them are safe.

  ```go
  var registry = sync.NewMutex(map[string]Format{})
  var hits atomic.Int64

  func Register(name string, f Format) {
  	registry.With(func(m *map[string]Format) { m[name] = f })
  }
  ```

- Read-only tables are initialized directly: `var crcTable [256]uint32 = makeCRCTable()`.
- Variables of zero-sized types (empty structs) have no data to race on, so reading and writing them are exempt from this restriction.
- Anyone writing `unsafe(x)` guarantees that no other thread is accessing `x` at that moment and no live borrows pointing to `x` exist on the current thread.

### 2.4 Constants

`const` declarations define compile-time values (`Spec4.1.7`, `Spec25.2.3`), not variables: they have no address, cannot have `&` taken, and are not subject to any of the rules in this section.

## 3. Examples

```go
var reg Vec[string]

func fill(dst *Vec[string]) {
	for _, s := range reg {          // reading reg: Vec[string] satisfies Shareable, safe
		*dst = append(*dst, s)
	}
}

func init() {
	fill(&reg)                       // Error: taking a writable borrow of a package-level variable is unsafe
	reg = append(reg, "a")           // Error: same; write in the initializer var reg = Vec[string]{"a"}
}
```

If `fill(&reg)` were safe, `fill` would iterate over `reg` while growing the exact same `Vec` through `dst`, and borrow checking inside `fill` could not see that `dst` and `reg` are the same object.

## 4. Differences from Go

| Form | Go | Here |
|---|---|---|
| Reading a package-level variable | Allowed | Same when the type is `Shareable`; otherwise compile error requiring `unsafe` |
| Assigning to a package-level variable in functions or `init` | Allowed (potential data race) | Compile error requiring `unsafe`; or use `sync.Mutex[T]` or atomic types |
| Initialization order | By dependency analysis | Same, except dependency analysis also inspects methods of types converted to interfaces; extra cycles are compile errors |
| `var p *T` (package-level, uninitialized) | `nil` | Compile error: no zero value; must write an initializer |

Every difference is a compile error.

## 5. Rejected Alternatives

| Alternative | Reason for rejection |
|---|---|
| Make writing package-level variables in `init` safe | See the example above: `init` passing `&reg` to a function that reads `reg` would be use-after-free in safe code. Spawning threads in `init` would also still race |
| Make package-level variables thread-local by default | Differs from Go's meaning (in Go all threads see the same variable), and single-thread aliasing issues would still exist |
| Forbid mutable package-level variables altogether | Global state on bare metal and global tables exposed to C libraries need them; `unsafe` is their escape hatch |
| Follow Go's dependency analysis without inspecting methods of types converted to interfaces | A variable without a zero value could be read via dynamic dispatch before it is initialized |
| Include methods of all types mentioned in expressions in dependency analysis | Whenever a type's method uses a package-level variable of the same type with an initializer (like `net.IPv4bcast`, `time.UTC`), it would always form a cycle, and zero-value plus `init` assignment would require `unsafe`, leaving no safe way to write it |
| Follow Go's dependency analysis and forbid dynamic dispatch in initializers | Hard to state cleanly and hard to check |
| Allow only constant initializers for variables without zero values | `var m = sync.NewMutex(…)` and `var b Box[T] = new(…)` could not be written |
| Check "is it initialized?" before every read of a package-level variable without a zero value | Adds runtime overhead to every access just for a case that can be ruled out at compile time |
| Allow package-level variables to hold read-only borrows of other package-level variables | Adds an exception to the meaning of `Owned`, and dependency analysis would also have to track address-taking |
| Run threads spawned during initialization immediately (same as Go) | New threads could run before subsequent package-level variables finish initializing |

## 6. Forward Compatibility

Disallowed in v0.1, can be opened later without breaking existing code:

- Thread-local package-level variables (types need not be `Shareable`; both reading and writing are safe)
- Restricted writes to package-level variables of the current package inside `init` (whole-value assignment without taking borrows)
- More precise dependency analysis (fewer reported cycles)

Fixed at release: safe code cannot write package-level variables after their initializers; reading non-`Shareable` package-level variables requires `unsafe`; packages initialize in import order with `init` running after the package's variables.

## 7. Implementation Gaps

There are currently no known implementation gaps. Static tables and `Owned` checks in 2.1, dependency sorting (including method dependencies at interface conversions) and cycle diagnostics in 2.2, and read/write safety checks in 2.3 are all implemented. Cross-package initialization order, `init` execution timing, and boundary behavior of spawning threads during initialization remain to be verified by dedicated tests.
