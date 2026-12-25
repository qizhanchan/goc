# Migrating from Go to goc

> **Language**: English | [中文](from-go.zh.md)

This guide is for people moving Go code to goc. It does not restate the specification; it gathers in one
place the rewrites a port runs into most: what you wrote in Go, what goc reports, and what to write instead.
Each section links to the specification chapter that governs it, and the specification wins where they differ.

It comes from a real port: rewriting a Go service of about 100k lines (the OLAP engine q-search) in goc.
The diagnostics quoted are the current compiler's, verbatim, and the examples have been compiled and run.

---

## 0. Three things to know first

1. **Same form, same meaning** ([Spec0 §2.3](../spec/00-overview.md)): code written the same as Go either means
   the same or does not compile; it never silently changes meaning. Porting is therefore: copy the Go code over,
   then fix what the compiler reports, one error at a time.
2. **No GC**: every value has one owner and is destroyed when the owner's scope ends; everyone else holds a
   borrow. A Go pointer "taken and kept somewhere" is here either a borrow (which cannot outlive its owner) or
   a `Box[T]` (which owns its heap object).
3. **Diagnostics say how to fix them**: most errors give the fix after the colon (`write move b to hand it
   over`, `write x.(?T)`, …). The tag in parentheses at the end (such as `(12 T1)`) is a rule label; the text
   before it is what you need.

---

## 1. Tooling

| Go | goc |
|---|---|
| `go.mod` | `goc.mod` (goc does not read `go.mod`): `module example.com/app`; `require` / `replace path => dir` as in Go; `go.work` is `goc.work` ([modules](../modules.md)) |
| `*.go` | `*.goc` |
| `go build/run/test/vet ./...` | `goc build/run/test/vet ./...` |
| `go test ./pkg -run X` | `goc test -run X ./pkg`: flags go **before** the package path; after it they are taken as file names |
| An import in one file used by another file of the package? | No, imports are per file as in Go. A missing one reports `undefined: strings (this file does not import it)` |

[docs/STDCOV.md](../STDCOV.md) lists which Go standard library APIs exist. A missing API is a compile error,
never a silent substitute.

---

## 2. Quick reference

Go form on the left, goc's diagnostic (abridged) in the middle, the rewrite on the right.

| Go | goc reports | Write |
|---|---|---|
| `return &T{...}` | `returned value borrows the temporary …, which ends with the function` | `return Box(T{...})`, result type `Box[T]` (§3.2) |
| `return nil, err` (pointer result) | `cannot use value of type untyped nil as *T value` | `return _, err` (§3.3) |
| `p == nil`, `m == nil`, `s == nil` | `cannot compare … with nil: nil belongs only to ?T and error` | declare what may be absent as `?T`; for maps and slices `len(x) == 0` (§3.3) |
| `var r io.Reader = …` | `interface Reader is not a value type: own it with Box[Reader], borrow it with *Reader or *const Reader` | `Box[io.Reader]` to own, `*io.Reader` / `*const io.Reader` to borrow (§3.6) |
| `e, ok := err.(*MyErr)` | `invalid type assertion: operand of type error is not an interface (use errors.As[T](err) …)` | `if e := errors.As[MyErr](err); e != nil { … }` (§3.6) |
| `v, ok := x.(T)` | `no comma-ok type assertion: write x.(?T)` | `if v := x.(?*T); v != nil { … }` (§3.6) |
| `b := []byte(s)` | `cannot convert value of type string to type []uint8` | `Vec[byte](s)` (§3.5) |
| `s := []int{1,2}; s = append(s, 3)` | `first argument to append must be a Vec, not []int: a view cannot grow` | `s := Vec[int]{1, 2}` (§3.5) |
| struct field `cb func()` | `function type func is not a value type: own a function with Box[func]` | `cb Box[func()]`, assigned `Box(func() {...})` (§3.8) |
| returning a closure over locals | `returned value borrows n, which ends with the function: write move func …` | `Box(move func() …)`; mutable state in a `shared.Var[T]` (`sync.Mutex[T]` across threads) (§3.8) |
| using a value after passing it on | `b is moved here: write move b to hand it over, or borrow it` | `move b` at the call; to keep using it, pass a borrow or a `Clone()` (§3.1) |
| `go f()` | `go is a reserved word with no syntax … concurrency comes from libraries such as std/thread` | `thread.Spawn(Box(move func() {...}))` (§3.9) |
| `chan T`, `select` | same | `queue.Queue[T]` (§3.9) |
| `defer` in a loop | `defer is allowed only directly in a function body` | wrap the loop body: `func() { …; defer …; … }()` (§3.11) |
| `recover()` | `undefined identifier recover: use runtime.Catch or future.Catch …` | panic is for bugs, expected failures return an `error`; to keep the process alive, `err := runtime.Catch(func() {…})` at a boundary (`future.Catch` in async code) (§3.11) |

---

## 3. By topic

### 3.1 Parameters are read-only borrows; `*T` to change, `move` to take

| Parameter | Copyable type (int, small struct, …) | Move-only type (structs holding `Vec`, `map`, `Box`, …) |
|---|---|---|
| `x T` | a copy, free to change, caller unaffected | **read-only borrow**: no assignment, mutation or moving out |
| `x *T` | writable borrow | writable borrow |
| `move x T` | pointless | takes ownership, the caller's variable is gone; the call writes `move x` |

```go
type Buf struct{ data Vec[byte] }

func size(b Buf) int            { return len(b.data) }   // read-only borrow
func grow(b *Buf)               { b.data = append(b.data, 'x') }
func keep(move b Buf) Vec[byte] { return move b.data }   // takes it

grow(&b)
n := size(b)
kept := keep(move b) // b cannot be used after this
```

Go has no `move`, so a port meets it in three places the compiler points at: a body that moves or mutates a
move-only parameter (add `move` to the declaration), handing a move-only variable over (add `move` at the use),
and a method storing a borrow from a parameter into its receiver (add `move` to the declaration).
A `return` statement needs no `move`: `return b`, `return keep(b)`, `return S{f: b}` move `b`, since the function ends there.

→ [Spec13](../spec/13-params-and-borrows.md), [Spec14](../spec/14-moving-out.md), [Spec15](../spec/15-move-params.md)

### 3.2 Pointers: `*T` borrows; Go's heap pointer is `Box[T]`

goc's `*T` is a borrow and cannot outlive what it points at. The Go pointer that is "`&T{}` on the heap,
passed around" is a `Box[T]`:

```go
func mk() Box[T] { return Box(T{n: 1}) } // Go: return &T{n: 1}
```

A `Box[T]` moves and does not copy; two boxes do not compare addresses with `==`; compare contents with
`*a == *b`. Where several places use one value, take
`shared.Ptr[T]` to read it, or `shared.Var[T]` to change it (`Get`, `Set`, `With(func(x *T) {…})`); across threads, `sync.Mutex[T]`.
`Spec10.1.4` has the choice in a table. A variable a Go closure captures and lets escape is `n := shared.NewVar(0)` here.

→ [Spec10](../spec/10-library-types.md), [Spec11](../spec/11-type-properties.md)

### 3.3 nil belongs only to `?T` and `error`

Write what may be absent as an optional: `?Box[Node]`, `?*const T`, `?Vec[int]`.

- **Narrowing**: after `if x != nil { … }`, `x` is a `T` inside the block. Locals, fields of locals
  (`n.next`), and what a local pointer points to (`*p`, `p.next`) narrow; package variables and elements do not.
- **It ends when the place may have changed**: an assignment, or the pointer it is reached through handed to
  something that may write (`reset(h)`, `h.Close()`), also later in the same loop. Test again, or take the value
  out with `mem.Take` and put it back when done:

  ```go
  func (h *Holder) drain() int {
      v := mem.Take(&h.cur) // h.cur is nil now
      if v == nil {
          return 0
      }
      n := len(v)
      h.cur = move v // put it back if it is still needed
      return n
  }
  ```

- **Defaults**: `x ?? def`. When the compiler knows the left side cannot be nil it says so
  (`the left operand of ?? cannot be nil: it is known not to be nil here`); drop the `??`.
- **Results with no zero value**: on the error path write `return _, err` rather than making up a placeholder.
- **Maps and slices** have no nil; their zero value is empty: test `len(m) == 0`; writing to a "nil map" is fine.

→ [Spec6](../spec/06-optional.md), [Spec7](../spec/07-absence-and-maps.md)

### 3.4 Maps

| Form | Meaning |
|---|---|
| `v := m[k]`, `m[k] += 1`, `m[k] = append(m[k], x)` | as in Go (the value type needs a zero value) |
| `v, ok := m[k]` | as in Go when the value copies and has a zero value; a compile error otherwise |
| `if p := &m[k]; p != nil { … }` | lookup: a `?*V`, nil when absent. Use it when the value does not copy |
| `m[k].f = x` | allowed (not in Go): inserts the zero value first if absent |
| `for k, v := range m` | `v` is a copy when the value copies, a read-only borrow when it moves; to change values write `for k := range m { … m[k] … }` |

Adding or deleting during iteration is an error (Go allows it): without a GC the old storage is freed when
the table grows.

→ [Spec7 §1.3–1.8](../spec/07-absence-and-maps.md), [Spec21](../spec/21-range.md)

### 3.5 Slices: `Vec[T]`, `[]T`, `[]const T`

| goc | What it is | The Go slice it replaces |
|---|---|---|
| `Vec[T]` | owned, growable | the slice you `append` to |
| `[]T` | writable view, cannot grow, no cap | a parameter read and written in place |
| `[]const T` | read-only view | a read-only parameter |

- `append` takes a `Vec` only; `v[a:b]` is a view.
- `[]byte(s)` → `Vec[byte](s)`; `make([]T, n)` → `make(Vec[T], n)`.
- `return []int{1, 2, 3}` fails (the view borrows a block-local array): return `Vec[int]{1, 2, 3}`.
- When the element does not copy, `append(dst, src...)` reports `… cannot be copied; append them one by one,
  moving each`: move them in one at a time, or give the type a `Clone()`.

→ [Spec5](../spec/05-error-string-slices.md), [Spec10](../spec/10-library-types.md)

### 3.6 Interfaces are not values; sum types are enums

A bare interface type cannot be a field, local, result or container element. It is held in one of three ways:

| Form | Meaning |
|---|---|
| `Box[I]` | owned (object on the heap) |
| `*I` | writable borrow; every method |
| `*const I` | read-only borrow; read-only methods only |

A parameter written `I` is shorthand for `*const I`. **A method that changes state needs `*I`**: `io.Reader`'s
`Read` advances the reader, so `func readAll(r io.Reader)` reports
`cannot call mutating method Read on read-only *const Reader`. Write:

```go
func readAll(r *io.Reader) string { … }

sr := strings.NewReader("hello")
readAll(&sr)
var rb Box[io.Reader] = Box(strings.NewReader("boxed"))
readAll(&rb)
```

Type assertions take pointers only: `x.(*T)` (panics on failure) and `x.(?*T)` (nil on failure). There is
no comma-ok form.

Errors are read by concrete type:

```go
type MyErr struct{ code int }
func (e *const MyErr) Error() string { … }

return Box(MyErr{code: 7})            // Go: return &MyErr{...}
if e := errors.As[MyErr](err); e != nil { use(e.code) }
errors.Is(err, io.EOF)                 // as in Go
```

`fmt.Errorf` may wrap several `%w`, and `errors.Is` / `errors.As` see through `errors.Join`.

Go's "an interface, a few implementing types and a type switch" for one-of-several is more direct as an enum:

```go
type Shape enum {
    Circle float64
    Rect   struct{ W, H float64 }
    Empty
}

func area(s *const Shape) float64 {
    switch x := s.(type) {
    case Shape.Circle:
        return 3 * *x * *x
    case Shape.Rect:
        return x.W * x.H
    default: // without default every variant must be listed
        return 0
    }
}

shapes = append(shapes, Shape.Circle(1), Shape.Empty)
```

- Construct with `Shape.Circle(1)`; a variant without payload is just `Shape.Empty`.
- In a borrowing switch (`s.(type)` on a pointer or variable) `x` borrows the payload; to take it, write
  `switch x := (move s).(type)`.
- To test the variant only: `switch *e { case Empty: … }`, with bare variant names.

→ [Spec5 §1](../spec/05-error-string-slices.md), [Spec8](../spec/08-enum.md), [Spec23](../spec/23-interface-types.md)

### 3.7 Generics

Much as in Go. The difference: inside the body a value of type parameter `T` is checked as move-only (no
copying or assigning out) unless the constraint guarantees it copies. Constraints for crossing threads and
storing are written on the type parameter: `[T Sendable & Owned]`.

→ [Spec24](../spec/24-generics.md), [Spec11](../spec/11-type-properties.md)

### 3.8 Function values and closures

| Case | Write |
|---|---|
| a callback parameter `f func(int)` | as in Go: pass a literal or a function name; the closure may change outer variables |
| keeping one (field, variable, container, result) | `Box[func(…)]`, made with `Box(func(…) {…})` |
| returning a closure over locals | `Box(move func(…) {…})`: the captured values move into it |
| a closure that changes what it captured | a `move func` only reads its captures; put mutable state in a `shared.Var[T]` (one thread) or `sync.Mutex[T]` (across threads) |

```go
func counter() Box[func() int] {
    n := shared.NewVar(0)
    return Box(move func() int { n.Set(n.Get() + 1); return n.Get() })
}
```

On `a move func only reads what it captures, but it changes req`, the easiest fix is usually to move the
closure's body into a plain function that takes a pointer, and have the closure just call it. Recursive
closures, method values `x.M` and `f == nil` are not supported.

→ [Spec19](../spec/19-function-values.md)

### 3.9 Concurrency: no `go`, `chan` or `select`

The language knows threads only; concurrency comes from libraries:

| Go | goc |
|---|---|
| `go f()` | `th := thread.Spawn(Box(move func() { … }))`, `th.Join()` |
| `chan T` | `queue.New[T](n)`: `Send`, `TrySend`, `Recv` (a `?T`, nil once closed and drained), `Close` |
| `sync.Mutex` beside the fields it guards | `sync.Mutex[T]` holds the data: `m.With(func(s *T) { … })`. It is a handle; copies share the data |
| package variables read and written freely | only `Shareable` types can be read; writes go through `sync.Mutex[T]`, atomics or `unsafe` |

```go
q := sync.NewMutex[int](0)
th := thread.Spawn(Box(move func() { q.With(func(x *int) { *x = 42 }) }))
th.Join()
```

Data races are stopped at compile time: what may cross threads is `Sendable`, what may be shared is
`Shareable`, and the compiler derives both.

→ [Spec26](../spec/26-concurrency.md), [std concurrency design](../std/02-concurrency-and-async.md)

### 3.10 Network services: async/await on per-core event loops

Go serves with goroutines and blocking calls; goc with `async` functions on one event loop per core. A
`net/http` handler is `async`; do nothing blocking in it (file I/O, heavy computation, blocking locks): hand
that to a worker thread with `exec.Offload` and `await` its result.

```go
async func handle(rt *const exec.Rt, …) error {
    res := await exec.Offload[Result](rt, Box(move func() Result { return compute(…) }))
    …
}
```

`async` and `await` are keywords in goc.

→ [Spec27](../spec/27-async.md), [std concurrency design §3–4](../std/02-concurrency-and-async.md)

### 3.11 defer, panic, releasing resources

- `defer` is allowed only at the top level of a function body; for per-iteration cleanup, wrap the loop body
  in a function called on the spot.
- There is no `recover`. A panic nobody catches ends the process without running `defer`. To isolate a piece of code (a request, a plugin), use `runtime.Catch(f)` or `future.Catch(f)`: the panic unwinds to it, running the deferred calls and destructors on the way, and becomes an `error` with the message and the stack. The `net/http` server wraps each request already. Not on WebAssembly or bare metal. Expected failures return an `error`.
- Files, connections and the like close when their scope ends; `defer f.Close()` is still fine and means the
  same. Copying a file (`g := f`) is a compile error.

→ [Spec20](../spec/20-defer.md), [Spec22](../spec/22-panic.md), [Spec16](../spec/16-destruction.md)

### 3.12 Performance: large values, strings

- **`?T`, `Vec`, enums and nested structs are stored inline**, where Go often has a pointer. Moving a value copies
  all its bytes, and moving it out of a place (`mem.Take`, `move x.f`) also writes zeros there. A struct with dozens
  of such fields can reach kilobytes; one that is pushed, popped or taken per token then spends its time in
  `memmove`. A parser's value stack is the usual case: Go's `%union` with one field per kind should become an
  `enum` whose large payloads are in a `Box`, or keep the value in place on the stack.
- **A string that is kept costs an atomic increment, and one more when it is dropped.** Passing `s` or `s[i:]` to a
  function that only reads it costs neither.
- Freeing is part of the work here, not of a collector on another core: reuse a `Vec` (`Clear`) in a hot loop.

→ [Spec14](../spec/14-moving-out.md), [Spec5](../spec/05-error-string-slices.md)

### 3.13 What stays as in Go

Struct embedding (field and method promotion as in Go; the outer struct does not convert to the embedded
type), string operations and `range` over strings, `switch`/`for`/`if`, methods, variadics, constants and
iota, struct tags (`encoding/json` honours `json:"…,omitempty"`, and omits a `?T` field that is nil).
Numerics differ in two places only: no complex numbers, and float-to-integer conversion saturates on overflow
(NaN gives 0).

→ [Spec9](../spec/09-embedding.md), [Spec4](../spec/04-numerics.md)

---

## 4. Porting a Go project

The process that worked for q-search.

1. **Start from the leaf packages** and move one package at a time, dependencies first; `goc vet` each to clean
   before the next.
2. **Keep files one to one**, with `Ported from <file>` at the top. Where ownership forces a different
   structure, say in a comment what Go did and why this differs. It pays off every time a behaviour has to be
   compared with the Go version.
3. **Judge by the Go version**: the same input to both, outputs compared, byte for byte where possible. The Go
   project's test tools, corpora and benchmark scripts can be reused as they are, pointed at the goc build.
4. **The structural changes that come up most**:
   - state several goroutines share and change → a `sync.Mutex[T]` handle, cloned into each thread;
   - a closure that changes outer state → a plain function taking a pointer;
   - an optional field behind a writable pointer → `mem.Take`, put back after;
   - a stored callback → `Box[func(…)]`;
   - `&T{}` passed everywhere → `Box[T]` where it is owned, a borrow where it is only looked at;
   - one-of-several via interface + type switch → an enum.
5. **When something looks like a compiler bug** (a form that compiles here but fails with a type mismatch far
   away somewhere else, or a diagnostic that is plainly wrong), cut it down to a dozen-line reproduction first.
   goc's regression tests take that shape: single-file programs with expected output in `tests/goc/`,
   multi-package cases in `tests/modules/`.

---

## 5. Go Ecosystem ↔ goc `std` Mapping

For the domain-by-domain mapping from popular Go ecosystem libraries (`yaml`, `toml`, `config`, `router`,
`client`, `websocket`, `jsonrpc2`, `jwt`, `validator`, `cli`, `postgres`, `sqlx`, `orm`, `cron`, `fsnotify`,
`metrics`, `lz4`/`zstd`/`snappy`, etc.) to goc `std`, recurring migration patterns, and benchmark snapshots:

→ [Go Ecosystem ↔ goc `std` Matrix & Migration Solutions](ecosystem.md)
