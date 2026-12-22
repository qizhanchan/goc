# Spec2. Keywords and Predeclared Identifiers

All 25 keywords of Go are reserved, plus `unsafe`, `move`, `async`, and `await`. Three of them are reserved without syntax: `go`, `chan`, and `select` (the language provides no concurrency syntax; see `Spec26` for rationale and rules). Every one of the remaining 26 has syntax; the syntax of `async` and `await` is in `Spec27`.

## 1. Rules

### 1.1 Reserved Keywords

There are 29 reserved keywords in total, none of which may be used as identifiers:

```
async        await     break      case    chan
const        continue  default    defer   else
fallthrough  for       func       go      goto
if           import    interface  map     move
package      range     return     select  struct
switch       type      unsafe     var
```

- `move` introduces a move, with the same meaning wherever it appears (the value is handed over and is no longer usable at the original place): parameter declaration `move x T`, receiver `(move x T)` (`Spec15`), expression `move x` (`Spec14.1.1`), and capture mode of a function literal `move func(…) {…}` (`Spec19.2.4`).
- `go`, `chan`, and `select` are reserved keywords with no syntax (`Spec26.1.1`): they cannot be used as identifiers, and appearing anywhere is a compile error with a diagnostic specifically stating "this language has no `go` statement (channel type, `select` statement); concurrency is provided by libraries". Reserving them serves two purposes: Go concurrency code ported over produces this clear diagnostic rather than a mysterious syntax error; and giving them syntax later will not break existing code.
- `<-` remains a single token lexed by longest match (same as Go), also without syntax: `x<-1` is a compile error, not `x < -1`.
- `async` and `await` are reserved keywords, with syntax in `Spec27`: `async` qualifies functions, methods, function literals, function types, and methods in constraints, while `await` is a prefix unary operator. They are reserved keywords rather than contextual keywords because `await x` appears at the start of an expression, where a contextual keyword would be indistinguishable from "a function or variable named `await`" (same as `move`). Both words are ordinary identifiers in Go: Go code using them as names fails to compile rather than silently changing meaning (same as `move`).

### 1.2 Contextual Keywords

The following words have special meaning only in the specified positions, and are ordinary identifiers elsewhere:

| Word | Position | Meaning |
|---|---|---|
| `enum` | In a type declaration, after the type name (and type parameters) | `enum` declaration (`Spec8`) |
| `from` | After the result list of a function signature | Borrow origin (`Spec12.2.7`) |
| `library` | After `import Cpp` | C/C++ header import (`Spec32`) |
| `drop` | At the start of a package-level declaration, followed by `(` | Destructor declaration (`Spec16.2.4`) |

In these positions they are always interpreted according to the table above: for example, a type named `from` cannot be written as a result type without parentheses.

`const` is itself a reserved keyword; all of its uses (constant declarations, `*const T`, `[]const T`, `const if`/`for`/`switch`) are introduced by this reserved keyword.

### 1.3 Predeclared Identifiers

They live in the universe scope and are not reserved keywords.

| Category | Identifiers |
|---|---|
| Types | `bool` `byte` `rune` `string` `error` `int` `int8` `int16` `int32` `int64` `uint` `uint8` `uint16` `uint32` `uint64` `uintptr` `float32` `float64` |
| Library types | `Vec` `Box` (only these two; see `Spec10.1.1`) |
| Constraints | `any` `comparable` `Copy` `Zero` `Owned` `Sendable` `Shareable` (see `Spec24.2.3` for meanings) |
| Constants | `true` `false` `nil` `iota` |
| Functions | `Box` `append` `cap` `copy` `delete` `len` `make` `max` `min` `panic` |
| Package | `meta` (compile-time reflection, `Spec25.2.5`), no import needed |

Predeclared identifiers in Go that do not exist here: `new`, `clear`, `close`, `complex`, `real`, `imag`, `print`, `println`, `recover`, and the types `complex64`, `complex128`. Using them yields "undefined identifier"; `new` (write `Box(x)`, `Spec10.1.1`), `recover` (`Spec22`) and `close` (no channels, `Spec26.1.1`) give dedicated hints. v0.1 has no complex types or imaginary literals.

### 1.4 Shadowing

- Predeclared identifiers may be redeclared in inner scopes under the same rules as Go: `func clamp(x, min, max int)` and `len := 3` are both valid, after which the name refers to the newly declared entity in that scope.
- Exception: `nil`, `true`, `false`, and `iota` cannot be redeclared anywhere; `nil := 3` and `true := false` are compile errors.
- Exception: the uppercase predeclared library types `Vec` and `Box` cannot be redeclared in any scope (`type Vec struct{ X, Y float64 }` is a compile error). They have no qualified form: if a package declared its own `Vec`, there would be no way to name the predeclared `Vec[T]` or write the result type of `append` or `make` in that package. Exported identifiers with the same name from other packages are unaffected (`geom.Vec`).
- Exception: the five uppercase predeclared constraints `Copy`, `Zero`, `Owned`, `Sendable`, and `Shareable` are allowed as names of **package-level function declarations** (such as `io.Copy`, `maps.Copy`, `field.Zero`—outside the package they can only be accessed qualified by the package name, and a function name does not shadow constraint positions on type parameters); in all other declaration positions (types, variables, constants, parameters, local variables, type parameters), redeclaring these five names is prohibited.

### 1.5 `unsafe`

`unsafe` is a reserved keyword with three uses, none of which require an import:

- `unsafe(expression)` (`Spec28`);
- modifiers in `unsafe func` and `unsafe @attribute`;
- `unsafe.Name`: `unsafe.Ptr[T]`, `unsafe.Cell[T]`, `unsafe.Closure[F]`, `unsafe.Of`, `unsafe.Cast`, `unsafe.Sizeof`, C integer types `unsafe.CInt`, etc. (`Spec30.3.2`). All operations on `unsafe.Ptr[T]` are in `Spec29.2.1`, and which operations are unsafe is in `Spec28.2.2`.

`import "unsafe"` is a compile error (`unsafe` is not a package). Go's `unsafe.Pointer` does not exist here.

### 1.6 Blank Identifier

`_` behaves as in Go: it may appear in declarations, on the left-hand side of assignments, as parameter names, and as import names; it introduces no binding and cannot be read (see also `return` with error results in `Spec7.1.10`).

## 2. Rejected Alternatives

See the section for Spec2 in [Spec35](35-rationale.md).

## 3. Forward Compatibility

Prohibited in v0.1, can be relaxed later without breaking existing code:

- Complex types
- Built-in functions such as `clear`, `print`, `println`
- Giving syntax to `go`, `chan`, `select`, `<-` (`Spec26.5`)
- Redeclaring `Vec`, `Box`, and uppercase constraint names; adding a qualified syntax for predeclared identifiers

Fixed upon release:

- None of the 29 reserved keywords may be used as identifiers (the three without syntax may gain syntax later)
- Positions of the four contextual keywords
- `nil`, `true`, `false`, `iota` cannot be redeclared
- Spelling of predeclared identifiers, including the five uppercase constraint names
