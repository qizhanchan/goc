# `goc vet`

[中文](vet.zh.md)

`goc vet` reports likely mistakes in code that compiles. It changes nothing.

```bash
goc vet                       # the package in this directory
goc vet ./...                 # every package below
goc vet std/strings a.goc     # a package and one file
goc vet -json ./... | jq .    # for tools
```

A package named by its directory is type- and borrow-checked first, its `_test.goc` files included; compile errors are reported as findings (`typecheck`), and the typed checks run only when there are none. Files of an external test package (`package x_test`) are checked as the separate package they are. A file named by itself, and one this platform's build tags leave out, gets the token checks only.

## Flags

| Flag | Meaning |
|---|---|
| `-checks=a,b` | run only these checks |
| `-disable=a,b` | do not run these |
| `-list` | print the checks: name, on or off by default, needs tokens or types, one line of description |
| `-json` | print findings as JSON to standard output instead of text to standard error |
| `-tags=a,b` | build tags, as for `goc build` |

The exit status is 0 when nothing was found, 1 when something was (compile errors and unreadable paths included), 2 for a wrong flag or check name.

## Output

Text, on standard error: `file:line:col: message (check)`.

With `-json`, one object per line (JSON Lines), nothing when there are no findings:

```json
{"file":"a.goc","line":3,"column":7,"check":"assign","message":"self-assignment of x"}
```

| Field | Type | |
|---|---|---|
| `file` | string | as the arguments name it; absolute for a file outside them; `""` for an error with no position |
| `line` | number | from 1; 0 when there is no position |
| `column` | number | in bytes, from 1; 0 when there is no position |
| `check` | string | a check's name, `typecheck` or `nolint` |
| `message` | string | |

`goc lsp` publishes the same findings (checks on by default) for open files, with source `goc vet` and the check as the diagnostic's `code`.

## Silencing a finding

```go
k := move name //goc:nolint redundantmove name must not be used below

//goc:nolint doubleoptional nil and "present but nil" differ in the protocol
var next ??int
```

`//goc:nolint <check> <reason>` silences one check on its own line when it follows code, and on the next line that is not only a comment when it stands alone. The reason is mandatory. An unknown check, a missing reason, and a comment that silences nothing are findings (`nolint`); those and `typecheck` cannot be silenced. A comment for a check that did not run (disabled, or the package does not compile) is not reported as unused.

## Checks

### On tokens

| Check | Example | Finding |
|---|---|---|
| `printf` | `fmt.Printf("%d %d\n", x)` | reads arg #2, but call has 1 arg |
| `assign` | `x = x` | self-assignment |
| `bools` | `a \|\| a` | redundant or |
| `unreachable` | `return 1; f()` | unreachable code |
| `structtag` | `` x int `json:x` `` | has a value that is not quoted |

### On types

**`compiler`**: the warnings `goc build` prints, for the packages being vetted (not their dependencies).

**`redundantmove`** (`Spec14.1.1`, `Spec15.2.2`): `move` on an expression, a parameter or a receiver whose type is `Copy` and `Owned`, so that it is copied either way.

```go
func scale(move n int) int { return n * 2 }   // write n int
t := move s                                   // s string: write t := s
```

In a generic function it is reported only when the constraints guarantee both. Not reported: function values and shared handles (`shared.Ptr`, `sync.Mutex`), where a move is not just a copy; the operand of a type switch; a method parameter that some loaded interface declares with `move` (the two must match; the interface's own declaration is reported); a function used as a value, whose type may have to have the `move`; the parameters of function literals and function types.

**`doubleoptional`**: `?error` or `??T` written in a signature, field or variable declaration. `error` is nullable already; a nested optional has two nils that are easily mixed up.

```go
func run() ?error      // write error
type Job struct{ next ??int }
```

Not reported: the result of a method `Next()`, where `for range` needs one more `?` around the element type; a type argument in an expression (`future.Ready[?error](nil)`).

**`takenarrowed`**: `mem.Take(&x)` or `mem.Replace(&x, …)` with the type argument inferred, where `x` is an optional known to be non-nil at that point. `&x` is then a pointer to the value inside, so `x` keeps a zero value instead of becoming nil. Not reported when the next statement assigns `x` again.

```go
if s.v != nil {
	n := mem.Take(&s.v)         // s.v is now 0, not nil
	n := mem.Take[?int](&s.v)   // s.v is now nil
}
```

**`asyncblocking`** (`Spec27.3.11`): an `async` function that calls a function of the same package which calls, directly or through others of the package, a `@blocking` one. The compiler reports only the direct call. Not followed: calls through other packages, interfaces and function values, and function literals that are not called on the spot.

```go
func nap() { time.Sleep(time.Second) }
async func work() { nap() }     // blocks every task of the thread
```

**`unassertedprops`** (off by default; `Spec3.1.5`, `Spec11.1.2`): an exported struct or enum with no `@assert` naming one of `Copy`, `Zero`, `comparable`, `Owned`, `Sendable`, `Shareable`. A new field can turn such a type from copyable to move-only without an error where it is declared. The message lists the properties it has now and the `@assert` that pins them; keep those that callers rely on.

```go
type Point struct{ X, Y int }   // add @assert(Copy, Zero, comparable, …)
```

## Adding a check

Token checks go in `compiler/goc_vet.goc`, which has to stay valid Go: `scripts/vet_check.sh` compares it with `go vet`. Checks that need types go in `compiler/goc_vet_typed.goc`. Both are listed in `vetRegistry` (`compiler/goc_vet_driver.goc`), with a case in `tests/vet`. A check that is on by default must have next to no false positives over `std/`, `compiler/` and `examples/`.
