# Spec Feedback and Engineering Pain Points from Standard Library Practice

One of the core responsibilities of the standard library is to validate the completeness and practical usability of the language specification at the scale of real systems and business libraries. This document organizes rule friction, current engineering workarounds, and topics warranting future evolution in the language spec or compiler, grouped by the relevant `SpecN`.

## 1. Dynamic Interfaces `Box[I]` and the `Owned` Constraint (`Spec23`, `Spec11`, `Spec3`)

### 1.1 Self-Referential Streaming Wrappers: `http`'s `gzipBody`

- **Scenario**: When the `net/http` client receives a gzip-compressed response, it cannot decompress everything at once (to guard against high-ratio decompression bombs such as the 1 GB lazy decompression test); it must bundle both the underlying response stream and the `compress/gzip.Reader` borrowing it into `Box[io.ReadCloser]` as a lazy `Response.Body`.
- **Rule friction**: `Spec23.2.5` requires any concrete type boxed into `Box[I]` to satisfy `Owned` (carrying no borrows), whereas `gzip.Reader` borrows the source within the same struct. Meanwhile, per `Spec3.1.3`, `unsafe @assume` can only assert `Sendable` and `Shareable`, not `Owned`.
- **Current workaround**: `net/http` stores `gzip.Reader` via `unsafe.Ptr.Store` into a raw `Vec[uint64]` buffer to hide the self-reference from the type system, retrieving it via `Load` for destruction in `Close`. If the caller fails to call `Close`, the decompressor's internal buffer leaks.
- **Evolution feedback**:
  1. Short-term: provide reader types or generic wrappers in `compress/flate` and `compress/gzip` that own (rather than borrow) their underlying source, eliminating `net/http`'s raw-storage workaround;
  2. Long-term: evaluate whether the spec needs a restricted self-referential ownership abstraction to cover the common systems-programming pattern of "an owned source + a parser borrowing that source".

### 1.2 Dynamic Handlers Back-Referencing Host Objects: 4 Raw-Pointer Lifetime Workarounds

- **Scenario**: The Go standard library frequently relies on garbage collection to let returned interface objects hold pointers back to a host (such as a server or config struct). Once `Spec23.2.5` enforced `Owned`, the following four standard library implementations could no longer safely express "the returned dynamic handler has a shorter lifetime than its host":
  1. The transport callback of `net/http/httptest.Server.Client`;
  2. The matched handler returned by `net/http.ServeMux.Handler`;
  3. `net/http.CrossOriginProtection.Handler`;
  4. `log/slog.HandlerOptions.Level` (with newly added `slog.LevelerRef` and `slog.RefLeveler(&lv)`).
- **Current workaround**: These four places switched to raw pointers or address-bit patterns to back-reference the host, with safety contracts in comments requiring callers to ensure the host outlives the returned handler. This degrades lifetime checking to manual guarantees, outside borrow-checker protection.
- **Evolution feedback**: Evaluate whether future versions can allow restricted borrowed dynamic interfaces (or explicitly returning borrowed interface views `*const I from s`) in place of `Box[I]`, bringing such factory methods back under static borrow checking without compromising `Spec11.1.5`.

## 2. Closures, Callbacks, and Concurrency Boundary Constraints (`Spec19`, `Spec24`, `Spec26`)

### 2.1 Overly Strict Read-Only Capture Constraint on `thread.OnStack`

- **Scenario**: `thread.OnStack(stackBytes, f func() & Sendable)` synchronously executes `f` on a new thread with the specified stack size while the calling thread blocks completely until `f` returns.
- **Rule friction**: While the calling thread is blocked waiting, local data captured by read-only reference on the new thread is never accessed by two threads simultaneously, so in theory the target type should not need to satisfy `Shareable`. However, current concurrency constraint suffixes on function types (`Spec24.2.8`, `Spec26.1.3`) only offer `Sendable` and `Shareable`, and `& Sendable` uniformly requires read-only captured types to satisfy `Shareable`.
- **Current workaround**: Two places in standard library template tests introduce small wrapper structs with `unsafe @assume` to lend non-`Shareable` data, accompanied by manual safety notes.
- **Evolution feedback**: If concurrency signature expressiveness is extended in the future, consider distinguishing "exclusive cross-thread execution while the caller blocks" semantics, or relaxing the `Shareable` requirement on read-only captures when the caller cannot access them concurrently.

### 2.2 Aligning Retained Method Callbacks with `Spec19.2.2`

- **Scenario**: `Spec19.2.2` stipulates that callback parameters are only borrowed for the duration of the call and must not be placed into a `Box`. However, several standard library methods and functions following Go idioms still accept callbacks as `move f func(…)` and box/retain them internally, including:
  - `testing.T.Cleanup`
  - `net/http.ServeMux.HandleFunc`, `net/http.Server.RegisterOnShutdown`
  - `image/color.ModelFunc`, `image.RegisterFormat`
  - `expvar.FuncOf`, `text/template.FuncOf`
- **Current gap**: The compiler has not yet implemented the check forbidding boxing of callback parameters, allowing these APIs to compile today despite diverging from the text of `Spec19.2.2`.
- **Evolution feedback**: When the compiler completes the `Spec19.2.2` check, these APIs must be converged in tandem—either by uniformly updating their public signatures to `move f Box[func(…)]` (matching `time.AfterFunc`, `context.AfterFunc`, and `sync.OnceFunc`), or by using `unsafe.Closure` (`Spec31.1.5`) internally under explicit lifetime guarantees rather than relying on an unchecked loophole.

### 2.3 API Review of `thread.Both` vs. `thread.Parallel(2, …)`

- **Scenario**: `std/thread` provides both the two-way fork-join entry point `Both(side, body)` and the general `n`-way entry point `Parallel(n, body)`.
- **Evolution feedback**: Their capabilities overlap partially (the main difference being that `Both` supports two heterogeneous closures and only requires `Sendable` rather than `Shareable` on one side). Before 1.0 stabilization, review whether `Both` has sufficient independent value based on real-world and standard library usage frequency to avoid redundant concurrency primitives.

## 3. Converging the Language-Library Boundary (`Spec10.1.5`, `Spec10.1.8`, `Spec25.2.5`)

- **Spec requirement**: `Spec10.1.8` explicitly states that standard library types outside the designated list must not receive any special compiler behavior; `Spec10.1.5` specifies that the language only needs to recognize the memory and concurrency properties of listed types, while their methods themselves should be ordinary library code.
- **Current gaps**:
  1. `container/list.List`, `arena.Arena`, and `arena.Handle` are still compiler built-in type kinds with hardcoded methods;
  2. Methods of `rc.Rc`, `rc.Weak`, and `sync.Mutex` are still hardcoded in the compiler rather than defined in pure library code;
  3. As a side effect, these types are currently classified as `meta.Foreign` rather than `meta.Struct` in compile-time reflection `meta.Kind[T]()` (`Spec25.2.5`), since `meta.Fields` cannot otherwise work consistently.
- **Evolution feedback**: Now that struct `drop` (`Spec16.2.4`) and pull-style iterators `for range` (`Spec21.2.6`) are in place, `list.List`, `arena`, and `Rc`/`Mutex` methods should be migrated in batches back to pure library implementations so the compiler truly converges to `Spec10.1.5`'s minimal property table.

## 4. Completing Struct Embedding and Compile-Time Reflection (`Spec9`, `Spec25`)

- **Spec and implementation status**: Struct embedding (`Spec9`) and the field reflection flag `f.Embedded` (`Spec9.2.5`) are finalized in the spec and mostly implemented, but three gaps remain across the standard library and compiler:
  1. **Migrating standard library types back to embedding**: `bufio.ReadWriter`, `crypto/ecdsa.PrivateKey`, `compress/gzip.Header`, and `net/textproto.Conn`—which were rewritten with explicit named fields before embedding was ready—have not yet been migrated back to idiomatic Go-style embedding;
  2. **Forwarding methods on generic embedding**: When a generic struct instance embeds a base type (e.g., `Outer[T]` embeds `Base`), forwarding methods are not yet generated, so field promotion works while interface satisfaction fails;
  3. **JSON embedding flattening**: `encoding/json` does not yet consume `f.Embedded` to perform Go-compatible flattened serialization/deserialization of embedded struct fields.
- **Evolution feedback**: Once interface forwarding for generic embedding is completed, migrate the standard library types above back to embedding and implement `f.Embedded` flattening in `encoding/json`, closing the loop on end-to-end validation of `Spec9` and `Spec25`.

## 5. Concurrency Constraint Checks on `error` (`Spec11.1.5`, `Spec5.1`)

- **Scenario**: `exec.PerCore(n, start)` runs executors in parallel across multiple core threads and must aggregate and return any `error` produced by any executor back to the calling thread.
- **Gap between spec and implementation**: `Spec11.1.5` mandates that converting a concrete type to `error` must satisfy `Owned`, `Sendable`, and `Shareable`, but the compiler does not yet enforce the latter two checks. To avoid data races from passing non-thread-safe error objects across threads while this gap exists, `exec.PerCore` currently returns only executor 0's (the calling thread's) error verbatim, downgrading errors from other cores into newly constructed errors containing only the message string (losing the original concrete type and breaking `errors.As`).
- **Evolution feedback**: Once the compiler enforces `Sendable`/`Shareable` checks on `error` per `Spec11.1.5`, `exec.PerCore` can resume returning error objects from any core verbatim without any signature change.

## 6. Full-Duplex Networking and Streaming Async Evolution (`Spec26`, `Spec27`)

### 6.1 Full-Duplex Read/Write Splitting for `net.Conn`

- **Scenario**: Synchronous `net.Conn` read and write methods both take `*Conn` as their receiver, making it impossible under exclusive borrowing for one thread to continuously `Read` while another thread concurrently `Write`s.
- **Evolution feedback**: For full-duplex communication (such as duplex RPC, long-lived proxies, or chat protocols), the standard library should provide a safe abstraction to split a connection into independent read and write halves (e.g., `Split()` returning paired reader/writer handles), holistically accounting for how `Close`, `SetDeadline`, and `Stopper` interact across the split halves.

### 6.2 Streaming `async` Request and Response Bodies in `net/http`

- **Scenario**: The current async `net/http` uses a bounded pre-buffering model (`MaxBodyBytes` 10 MiB / `MaxResponseBodyBytes` 64 MiB), balancing interoperability with the synchronous `io.Reader` ecosystem and memory safety, but it is not yet suited for large-file streaming uploads/downloads, SSE, or long-lived bidirectional streams.
- **Spec link**: `Spec27.3.1` does not currently support `async` methods in dynamic interfaces, making streaming `async` read/write interfaces difficult to express as dynamic polymorphism in middleware and general request body fields, forcing reliance on generic constraints or boxed `async func`s.
- **Evolution feedback**: Future extensions for streaming `async` HTTP bodies must be co-designed with `Spec27`'s forward-compatible evolution for "`async` methods in dynamic interfaces" and "`async` iteration".

## 7. Borrow Conflicts in Idiomatic Go and Diagnostic Guidance (`Spec12.2.6`, `Spec19`)

- **Scenario**: `sort.Slice(x, func(i, j int) bool { return x[i] < x[j] })`—one of the most natural idioms for Go developers—necessarily fails in goc: `x` is simultaneously passed as a mutable argument to the sort function and captured by the comparison closure, violating `Spec12.2.6`'s call-site aliasing rule.
- **Lessons learned and feedback**: Standard library practice demonstrates that **we neither need to nor should relax exclusive borrowing rules or carve out language exceptions for such Go idioms**. The right engineering solution is "keep the spec strict + provide idiomatic library APIs aligned with the borrowing model + provide targeted compiler migration diagnostics":
  - `sort.Slice` / `sort.SliceStable` retain their signatures without demonstrating any `unsafe` workarounds;
  - The standard library recommends and demonstrates `slices.SortFunc` as the preferred sorting idiom;
  - When the compiler detects a borrow conflict on `sort.Slice` / `sort.SliceStable`, it directly outputs a diagnostic guiding the user to `slices.SortFunc`.
- This three-part pattern—"strict spec + ownership-aligned library API + targeted diagnostics"—also applies to future migration scenarios where other Go idioms conflict with borrowing rules in the standard library.
