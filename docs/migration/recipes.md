# Porting Recipes, Gotchas & Performance Guide

> **Language**: English | [中文](recipes.zh.md)

This guide captures **reusable templates, recurring real-world gotchas, and verified safe-goc performance
rules** distilled from porting 25+ Go ecosystem libraries (`yaml`, `toml`, `config`, `validator`, `router`,
`client`, `websocket`, `jsonrpc2`, `jwt`, `cli`, `metrics`, `fsnotify`, `cron`, `snappy`, `lz4`, `postgres`,
`sqlx`, `testing` assertions, etc.) to goc.

Back to the overview: [README.md](README.md).

---

## 1. Compile-Time `meta` Reflection Handbook

goc has no runtime `reflect` (`Spec25.2.6`). Struct mapping (codecs, validation, ORM, SQL scanning,
`DeepEqual`) is expanded at compile time with `meta` + `const for` / `const if` / `const switch`.

### 1.1 Standard Struct Field Walk (from `std/encoding/toml/codec.goc`)

```go
const for _, f := range meta.Fields[T]() {
    const if f.Tag("toml") != "-" {
        tag := parseTag(f.Name, f.Tag("toml"))
        if isExportedName(f.Name) && tag.name == name {
            return true, decodeValue(v, f.Of(dst), path)
        }
    }
}
```

### 1.2 Key Rules & Boundaries

- **Tag keys passed to `f.Tag("key")` must be compile-time constants**: runtime variables are rejected. If a library supports selectable tag names (see `std/validator`), enumerate a fixed set of common candidate keys (`validate`, `binding`, `json`, `yaml`, `toml`, `config`, …) at compile time and dispatch at runtime.
- **Unexported fields/variants of another package are hidden**: check `meta.HasHidden` where needed. For example, `testing.DeepEqual` falls back to `==` for comparable hidden structs/enums and conservatively returns `false` otherwise.
- **Type specialization**: branch with `meta.TypeID[T]() == meta.TypeID[time.Time]()` or `meta.Kind` inside `const if` / `const switch`.
- **No runtime `map[string]any`**: represent dynamic trees with a package-specific `enum Value` or `json.Value` / `json.Raw`.

---

## 2. Panic Boundaries & Cleanup Templates

On host targets (macOS / Linux), goc supports stack-unwinding panic recovery that runs `drop`, `defer`, and
releases held `sync.Mutex` / `cell.Var` guards (**unsupported on WASM and bare metal**).

```go
// 1. Synchronous boundary (std/runtime)
err := runtime.Catch(func() {
    runPlugin()
})
if err != nil {
    // err carries the panic message and stack trace
}

// 2. Async boundary (std/future)
err := await future.Catch(async func() {
    await handleRequest()
})

// 3. Async with return value (T must satisfy Owned)
res, err := await future.CatchValue[Result](async func() Result {
    return await compute()
})
```

> Rule: return `error` for expected failures; use `Catch` only at request, task, or plugin boundaries.

---

## 3. Concurrency, Cancellation & Background-Thread Templates

### 3.1 `queue.Queue` + `context.AfterFunc` Instead of `chan` / `select`

goc has no built-in `chan` / `select`. Combine `std/queue` or futex wait words with `context.AfterFunc` for
cancellation-aware waiting:

- Reference implementations: `std/os/fsnotify` (`NextEvent()` / `NextEventTimeout(d)`), `std/sync/semaphore` (`Acquire(ctx, n)`), `std/net/jsonrpc2` (pending call cancellation).
- Background workers must use **non-blocking sends** (e.g., `TrySend`) so they cannot deadlock `Close()`, and `Close()` must wake, close handles, and `Join()` the worker thread.

### 3.2 Avoiding Reader-Thread Deadlocks in Bidirectional RPC (`std/net/jsonrpc2`)

For protocols where the server can call back into the client (MCP / ACP), **the reader thread must only read,
decode, and deliver responses**. Dispatch incoming request handlers on worker threads so a handler calling
back into its peer cannot deadlock the reader loop.

One handler runs concurrently with itself, so it must be `Shareable`: keep mutable state in a `sync.Mutex[T]`. Each
request takes a thread; limit them with `sync/semaphore`.

---

## 4. High-Frequency Gotchas (From 25+ Real Ports)

| # | Symptom / Diagnostic | Cause | Fix |
|---|---|---|---|
| 1 | `a boxed function must be Owned` | `Box(move func ...)` lacks ownership bound | Add `& Owned` (and `& Sendable` across threads): `Box[func() error & Owned & Sendable]` |
| 2 | Cannot return bare `func(...)` | Function types are not value types | Return `Box[func(...)]` (e.g., `router.Recovery() Box[HandlerFunc]`) |
| 3 | Cannot construct `Box[http.Handler]` | Interfaces with `async` methods are constraints, not dynamic types | Use `Box[http.HandlerFunc]` or generic constraints (e.g., `sql.DB[C]`) |
| 4 | `enum` variant collides with method name (`Spec8 2.1`) | e.g., `ID.String(string)` vs `ID.String()` | Rename variant (e.g., `ID.Str(string)`) |
| 5 | `sync.Mutex[T]` / `errgroup.Group` / `semaphore.Weighted` have no zero value | Internal handle must be initialized | Always construct with `New*` / `WithContext` |
| 6 | Package-level var read/write error (`Spec17.2.3`) | Mutable package globals are disallowed | Use explicit instances; **sentinel `error`s** are allowed as package vars (`errors.Is` identity) |
| 7 | Cannot construct `V` on error path of `(V, error, bool)` | `return _, err` applies when `error` is last | Add `Zero` bound on `V` (e.g., `singleflight.Group[K, V Copy & Zero & Owned & Sendable]`) |
| 8 | Borrow-origin error on returned views | Unclear origin across multiple slice params | Annotate with `from a, b` (see `std/slices/functional.goc`) |
| 9 | `testing.TB` lacks `Errorf`/`Logf` | Interfaces cannot carry generic or type-pack methods (`Spec18.3.8`) | Define package-level generic helpers: `testing.AssertEqual(&t, got, want)` |
| 10 | `unsafe` rejected as field/local name | Reserved keyword | Rename field internally (e.g., `unsafeMode`); `Unsafe()` methods remain valid |
| 11 | Borrow conflict passing multiple generic values to `fmt` | Type pack borrows multiple generic args at once | Format values one at a time (see `std/testing/assert.goc`) |
| 12 | `[]T` cannot grow or be returned owned | `[]T` is a borrowed view; `Vec[T]` owns | Return `Vec[T]`; return a clear error when decoding into `[]T` |
| 13 | Cannot consume `Request.Body` via `*const http.Request` | `Read` mutates the reader | Accept `*http.Request` when consuming the body (see `net/http/router.ServeHTTP`) |
| 14 | Test scanner / visibility mismatch | External tests use `package foo_test` | Test public API in `foo_test`, internal helpers in `foo` |
| 15 | A slice cannot be spread into a type pack: `db.Exec(q, args...)` | A pack's length is fixed at compile time | Use `ExecValues`/`QueryValues` of `sql.DB`/`sql.Tx` (`[]const driver.Value`) and `Rows.Values`; do not write a `switch` over the count |

---

## 5. Safe-goc Performance Rules (Verified Benchmarks)

Backed by `std/compress/snappy` (decode **2657 → 4258 MB/s, +60%, zero `unsafe`**) and `std/compress/lz4`
(uncompress **1601 → 3404 MB/s, +113%**, frame decode alloc **4.26 MB → 131 KB**):

1. **Advance a remaining slice `src = src[n:]` instead of indexing `src[pos+k]`**: a single length check lets `src[0]` and fixed-size prefix slices eliminate redundant bounds checks.
2. **Guarded fast loops + fixed 16/8-byte copies**: guard with `si+32 <= len(src) && di+48 <= len(dst)` / `d <= len(dst)-16`, emit constant-size 16-byte or dual 8-byte copies, and fall back to an exact slow tail.
3. **Watch out for LLVM loop-idiom pessimizations**: simple small-length copy loops may be lowered into large `memmove` guard preambles. Manually unrolling short copies (≤64 B) in 8-byte steps is often dramatically faster.
4. **Reuse hot-path state & buffers**:
   - Provide reusable codec structs (`lz4.Compressor`, `zstd.Encoder`/`Decoder`) for **0 allocs/op** in steady state.
   - Do not allocate full theoretical max blocks (e.g., 4 MiB) eagerly; size from `ContentSize` or grow dynamically.
   - Reuse column-mapping plans across rows (`sqlx.Select` 100 rows: 22.9 µs vs per-row `StructScan`: 42.4 µs).
   - Reuse connection-level write buffers (`postgres` `EncodeExtendedReuse`: 1 alloc vs 6 allocs fresh).
5. **Avoid moving huge inline structs by value**: `?T`, `Vec`, enums, and nested structs live inline; box large enum variants so moves stay small.
6. **Skip intermediate `KindAny` / string preformatting**: encode primitive scalars directly on hot paths (see `slog.FastJSONHandler`).
