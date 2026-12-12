# Standard Library Engineering Patterns Under Ownership and Borrowing Rules

This document records the reusable engineering patterns and typical trade-offs distilled from the standard library while strictly adhering to goc's ownership, borrowing, interior mutability, and lifetime rules.

## 1. Interior Mutability and `*const` Receivers

### 1.1 The `*const` Receiver Convention for Synchronization Types

Per `Spec10.1.7` and `Spec17.2.3`, types with interior synchronization mutate their state inside internal atomic units or lock-protected `unsafe.Cell` values, which does not constitute an exclusive mutable borrow to external callers. Synchronization primitives and concurrency-safe state objects in the standard library uniformly use `*const` receivers (unlike Go's `*T`):

- All types in `sync/atomic` (`Bool`, `Int32`, `Int64`, `Uint32`, `Uint64`, `Uintptr`, `Pointer[T]`, `Value[T]`) declare their methods on `*const T` (Go-style free functions such as `atomic.AddInt32(addr *int32, …)` still take `*int32`).
- Locking methods on `sync.Mutex[T]` (`With`, `Get`, `Set`), `sync.RWMutex`, `sync.Once`, `sync.WaitGroup`, and `slog.LevelVar.Set` all use `*const` receivers.

This convention solves two engineering problems at once:
1. **`unsafe`-free use of package-level sync objects**: `Spec17.2.3` mandates `unsafe` to take a mutable borrow or call `*T` methods on package-level variables outside their initializers. With `*const` receivers, package-level atomic counters, mutexes, `Once`, and log-level variables can be called directly in any safe code, eliminating large amounts of internal `unsafe` casts from `*const` to mutable pointers across the standard library.
2. **Alignment with `Shareable` and interface read-only checks**: Concurrent calls to sync methods from multiple threads via `*const T` work naturally; when a sync object satisfies a read-only interface method (`Spec23.2.4`), its method read-only signature also matches directly.

### 1.2 Why `sync.Cond` Retains `*Cond`

`sync.Cond` is the exception among synchronization primitives, keeping `*Cond` receivers on `Wait` and its other methods (`Spec10.1.7`). The reason is that `Cond` holds a mutable borrow `L *Locker` to an external lock, and `Wait` must call mutable `Unlock`/`Lock` through `L`. This makes a `Cond` carrying `L` fail `Shareable` itself; forcing its receiver to `*const` would obscure the underlying mutable-borrow semantics.

### 1.3 State Handling Inside Read-Only Interface Methods

`Spec23.2.4` requires that read-only interface methods (those without `*`) be implemented only by value receivers or `*const T` receivers (preventing covert mutation through `*const I` that could cause concurrent data races). Enforcing this check uniformly converted `hash.Hash` family methods (`Sum`/`Size`/`BlockSize`/`Sum32`/`Sum64`/`Clone`), `crypto.Signer.Public` (with its return type tightened accordingly to `*const crypto.PublicKey`), etc., to `*const` receivers.

For the three implementations that genuinely need to touch internal state inside read-only methods, the standard library adopted three cleanly layered strategies:

| Type | Original Issue | Engineering Solution |
|---|---|---|
| `crypto/sha3.SHA3` | Lazy in-place initialization on the first call to `Sum`/`Size`/`BlockSize` on a zero value | Removed in-place mutation; a zero value computes on the fly using default SHA3-256 parameters |
| `hash/maphash.Hash` | `Sum64` must pick and persist a random seed for an unseeded hash | Placed seed and state inside `cell.Cell`, legally achieving single-threaded interior mutability while letting the type system automatically exclude `Shareable` to prevent cross-thread races |
| `crypto/hmac` | `Sum` reuses the outer hash object as a temporary scratch buffer | Uses one internal `unsafe` block to obtain a mutable pointer with documented safety invariants (`hmacState` is not `Shareable` and `Sum` is non-reentrant) |

## 2. Storing, Sharing, and Iterating Over Function Values and Closures

### 2.1 Callback Parameters vs. Boxed Functions `Box[func(...)]`

Per `Spec19.2.1`–`Spec19.2.3`, function types can only appear as callback parameters (valid only for the duration of the call, non-storable) or boxed functions `Box[func(...)]` (owned and required to satisfy `Owned`). Method values (`x.M` without a call) are prohibited (`Spec19.2.6`); when passing a method, an explicit closure or method expression must be written.

- Higher-order functions that execute synchronously within the call retain callback parameters (e.g., iteration, comparison, critical sections like `m.With(func(v *T) { … })`), incurring zero heap allocation and safely allowing borrows of local variables.
- Functions that must be stored across calls or transferred to other threads (e.g., `time.AfterFunc`, `context.AfterFunc`, `sync.OnceFunc`, `thread.Spawn`, `http.Server` callback fields) uniformly take `move f Box[func(…) & Owned …]`, requiring callers to explicitly write `new(f)` or `new(move func(){ … })` so heap allocation and capture moves are explicit.
- When an existing `Box[func(…)]` needs to be passed to a callback parameter, the inner function is borrowed directly without moving the `Box` (`Spec19.2.2`).

### 2.2 Three Engineering Strategies for Sharing Function Values

In v0.1, closures are move-only anonymous structs and do not support reference-counted sharing of function values (`Spec19.2.4`). When porting Go standard library scenarios that copy or share function values across threads, three strategies are used depending on actual requirements:

1. **Drop unnecessary hook copying**: If a cloned copy does not need to inherit the original object's callback hooks, do not copy them and document this explicitly. Typical cases: `http.Transport.Clone` no longer copies callback hooks; `http.Request.Clone` does not copy `GetBody`, and HTTP redirects move `GetBody` directly from the original request to the new request.
2. **Wrap in a `sync.Mutex` handle for sharing**: Callbacks that must be invoked concurrently from multiple places or threads are placed inside a `sync.Mutex[xBox]` handle (copying the handle shares the same lock, and invoking it acquires the lock). Typical cases:
   - `net/http/httptrace`: `WithClientTrace` no longer synthesizes nested closures; instead, it links the new trace to the old trace and adds `httptrace.Walk(ctx, f)` to traverse and invoke them from newest to oldest.
   - `log/slog`: `ReplaceAttr`, writer, and `LogValuer`.
   - `text/template`: `FuncMap` becomes `map[string]Box[Func]` (`Func` with `& Sendable`), shared via a lock handle.
   - **Constraint note**: Locked invocation means that if a function re-enters itself during execution, it will deterministically trigger `sync.Mutex`'s recursive-lock panic (`Spec10.1.5`); log hooks and template functions do not re-enter in normal usage.
3. **Structurally guarantee lifetime and borrow via `unsafe.Closure`**: When a container structure guarantees that registered functions are never removed and the host outlives all invocations, a non-owning function view `unsafe.Closure[F]` (`Spec31.1.5`) can be borrowed. Typical cases:
   - `net/rpc`: Registered RPC methods are never removed and `Server` outlives all dispatch calls; `lookup` returns `unsafe.Closure`, and call sites wrap the call in `unsafe(…)` with the safety justification documented.
   - `testing` isolated execution (`runIsolated`): Passes the callback via `unsafe.ClosureOf` to a joined worker thread, while the calling thread waits for it to finish before returning.

### 2.3 Replacing `func(yield)` with Iterators

Go 1.23's push-style iterators `func(yield func(E) bool)` rely on closure captures and higher-order callback composition, which interact awkwardly with control-flow jumps under borrowing rules. The standard library uniformly adopts the language-native pull-style iterator protocol—types with a `Next() ?E` method used with `for x := range it` (`Spec21.2.6`):

- `Lines`, `SplitSeq`, `SplitAfterSeq`, `FieldsSeq`, and `FieldsFuncSeq` in `strings` and `bytes` all return named iterator types; the predicate parameter of `FieldsFuncSeq` is changed to `move f Box[func(rune) bool]`.
- `encoding/json/jsontext.Pointer.Tokens` similarly returns an iterator.
- `for x := range &it` borrows the iterator, while `for x := range move it` transfers iterator ownership into the loop; `break`/`continue` and labels work with full native loop semantics.

## 3. Dynamic Interfaces `Box[I]` and the `Owned` Constraint

### 3.1 Attaching `& Owned` to Callback Fields

Per `Spec23.2.5`, boxing a concrete type into a dynamic interface `Box[I]` requires the concrete type to satisfy `Owned` (carrying no borrows). Therefore, any struct or function type that needs to be boxed into a dynamic interface explicitly attaches `& Owned` to its callback fields and function aliases (such as `http.HandlerFunc`, `http.Transport` callbacks, `http.Server`'s `ConnState`/`BaseContext`/`ConnContext`/`ErrorLog`/`RegisterOnShutdown`, `slog.HandlerOptions.ReplaceAttr`, and `image/color.ModelFunc`); wrappers like `io/ioutil.NopCloser` are updated to take `Box[io.Reader]` directly.

### 3.2 Rewriting Self-Referential Adapters as "Owned Data + Offset"

In Go, in-memory readers or test wrappers often store both a buffer and a current slice pointing into that buffer within the same struct. In goc, such structs contain borrows, fail `Owned`, and thus cannot be placed in `Box[io.Reader]` / `Box[io.ReadCloser]`.

The standard pattern is to **remove the internal slice borrow and instead own the underlying `Vec`/`string` plus integer read/write offsets**. The request body in `net/http/httptest` and `memFile` in `net/http` were both refactored using this pattern, satisfying `Owned` without any `unsafe`.

### 3.3 Raw-Storage Trade-Off for Lazy `gzip` Response Bodies

When an outer reader (such as `compress/gzip.Reader`) borrows its underlying source yet must be returned as a lazy stream inside `Box[io.ReadCloser]`, a classic dilemma arises:
- Decompressing everything into memory upon receiving the response would immediately exhaust memory on high-compression decompression bombs (such as `TestClientLazyGzip`'s 1 GB test).
- Decompressing on the fly by placing both the source and the `gzip.Reader` borrowing it into the same struct fails `Owned`, and `unsafe @assume` can only assert `Sendable`/`Shareable`, not `Owned` (`Spec3.1.3`).

The current engineering trade-off stores `gzip.Reader` via `unsafe.Ptr.Store` into a raw `Vec[uint64]` buffer and retrieves it via `Load` for destruction in `Close`, with a type comment documenting the safety premise (a response body whose `Close` is not called will leak the decompressor's internal buffer). A cleaner long-term direction is to provide reader types in `compress/flate` and `compress/gzip` that directly own their underlying source (see [03-spec-feedback.md](03-spec-feedback.md), Section 1.1).

### 3.4 Safe Type Switches and Mutability Preservation

Per `Spec23.2.8` and `Spec13.1.5`:
- Targets of type assertions and type switches must explicitly specify pointer indirection and mutability, preventing Go-style value copies from silently sharing an underlying slice pointer and mutating the original object.
- Read-only checks uniformly use `case *const T:` (followed across more than a hundred type switches in the standard library); when in-place mutation of the target object is required on a mutable interface, `case *T:` is used (e.g., writing to the pixel buffer of destination image `dst` in `image/draw`).
- `Box[I]` is no longer implicitly treated as `*I`: passing it to a function expecting a mutable `*I` requires explicitly writing `&b`, whereas read-only interface parameters implicitly perform a `*const I` borrow at the call site.

## 4. Error Paths and Ownership Replacement for Types Without Zero Values

### 4.1 `return _, err` Instead of Dummy Value Construction

`Box[I]`, resource types with custom `drop`, and `enum` types not marked `default` have no zero value (`Spec7.1.2`). Earlier, before conditional result mechanisms existed, the standard library was forced on error paths to construct "dummy objects that fail on every call" to populate return values.

Per `Spec7.1.10`, error return paths now uniformly write `return _, err` (the caller cannot touch the result variable until confirming `err == nil`):
- Invalid compression level paths in `compress/flate.NewWriter`, `compress/gzip`, and `compress/zlib`, `crypto/cipher.NewGCMWithRandomNonce`, `crypto/ecdsa` private key construction, and query/execution error paths in `database/sql` have all been converted to `return _, err`.
- Wrappers that internally pass fixed valid compression levels (such as `archive/zip.NewWriter`, `gzip.NewWriter`, `zlib.NewWriter`) no longer silently discard errors; instead, they check explicitly and panic on unexpected failure.

### 4.2 Interior-Mutable Construction and Safe Swapping

For member fields that have no zero value or are move-only, the standard library uses the following ownership operations:
- **Interior-mutable construction**: When `T` has no zero value (e.g., it has `drop`), rather than declaring a zero value and then assigning, `cell.NewCell[T](v)` and `cell.NewRefCell[T](v)` are used to construct directly with an initial value (`Spec10.1.5`).
- **Field extraction and replacement**: Positions with a zero value satisfying `Owned` use `mem.Take` (`Spec14.1.5`); positions without a zero value use `mem.Replace` or swap assignment (`Spec14.1.3`).
- **Preventing callback re-entrancy freeing**: When a struct method needs to invoke a `Box[func(…)]` callback stored in one of its own fields, and the callback also receives a mutable pointer to that struct (e.g., `net/http.ClientConn.maybeRunStateHook`, `text/scanner.Scanner.error`), the callback is first swapped out into a local variable via swap assignment and swapped back after execution, preventing the callback from overwriting the field and prematurely freeing the currently executing closure.

## 5. Aliasing in Numerical and Slice Algorithms

### 5.1 `Clone` and the `xxxAlias` Convention in `math/big`

`Int` and `Float` in `math/big` contain `Vec` fields and are therefore move-only. Go-style in-place aliasing like `z.Mod(z, m)` both mutably and read-only borrows `z` in a single call, which is a compile error under `Spec12.2.6`. Furthermore, `Spec28.2.3` specifies that `unsafe(…)` does not disable aliasing checks; the only escape hatch around the borrow checker is raw pointers (`Spec28.2.4`).

The standard library establishes a two-tier convention for this:
- **Public API layer**: Provides `Int.Clone` and `Float.Clone` so external callers explicitly eliminate aliasing (e.g., `z.Mod(z.Clone(), m)`), rather than sacrificing memory safety for implicit aliasing.
- **Internal core algorithm layer**: For the 13 `nat`/`Int` operations that genuinely tolerate overlapping destination and source memory, as well as `Float`'s `mulView`/`quoView`, an `unsafe func xxxAlias(z unsafe.Ptr[…], …)` companion is provided alongside the ordinary safe function. Call sites write `unsafe(natAddAlias(unsafe.Of(&z.abs), z.abs, y))`, with function comments explicitly documenting the memory-safety obligation (the current word of the source operands must be read before writing to the same word of `*z`). Normal non-aliased paths continue to use the safe version with zero extra overhead.

### 5.2 Slice Partitioning with `slices.SplitAt`

When an algorithm needs to pass mutable views of two disjoint regions of the same underlying buffer simultaneously (such as bucket sorting in `index/suffixarray` and `karatsuba` multiplication in `math/big`), rather than attempting to bypass call-site aliasing checks with `unsafe`, it uniformly uses `slices.SplitAt` to split the slice into two non-overlapping independent views, directly satisfying the borrow checker.

## 6. Package-Level Read-Only Tables and Compile-Time Static Data

Per `Spec17.2.1`, if a package-level variable's type does not satisfy `Owned`, borrows in its initializer may only come from static view literals (which may be nested in composite literals) or copies of another package-level variable of the same type.

All character property tables in `unicode` (`RangeTable` and its `R16`/`R32` fields, `CaseRanges`) initially used a "single string + startup decoding" workaround to avoid over twenty thousand runtime element-by-element initialization operations, which violated `Spec17.2.1`. After refactoring each table to directly declare a read-only view literal, the compiler emits the read-only views composed of constant structs and constant arrays directly into the static read-only segment—fully conforming to the spec while eliminating startup decoding logic.

On a typical program importing `strings` and `unicode`, switching to static view literals yielded substantial engineering gains:

| Metric | Startup String Decoding | Compile-Time Static View Literals |
|---|---|---|
| Compile time | 1.43 s | 0.79 s |
| Binary size | 393 KB | 309 KB |
| Runtime resident memory (RSS) | 2.11 MB | 1.93 MB |
