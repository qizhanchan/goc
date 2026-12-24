# Standard Library Engineering Positioning and Architecture Overview

> **Language**: English | [中文](00-overview.zh.md)

This document serves as an overview of `docs/std/`, recording the engineering positioning of the goc standard library, its three-layer architecture, systematic API differences from the Go standard library, and package boundary mechanisms. Language rules are governed by `docs/spec/`; this document only records the engineering trade-offs and practical patterns adopted by the standard library while adhering to the language specification.

## 1. Engineering Positioning

In the overall design of goc, **the language specification (`docs/spec/`) takes top priority; the standard library (`std/`) serves as an engineering proving ground to validate the rigor and completeness of the spec, continuously feeding issues and improvement proposals back to it.**

- **Strict Unidirectional Constraint**: When the standard library encounters idiomatic Go patterns that conflict with the spec, it does not push back to relax the language specification based on existing standard library conventions (see `Spec0.2.6`). Instead, it redesigns APIs within the spec's boundaries to better fit the ownership, borrowing, and threading models.
- **Minimal Language Privileges**: The language spec only recognizes the tiny set of types that cannot be written without dedicated syntax or core memory semantics—predeclared `Vec[T]` and `Box[T]` (`Spec10.1.1`), plus a small number of property types known to the language (`cell.Cell`, `cell.Var`, `sync/atomic`, `sync.Mutex`, `shared.Ptr`/`shared.Weak`, and `future` protocol types; see `Spec10.1.5`). All other standard library types outside this list are ordinary library code (`Spec10.1.8`, `Spec26.1.5`) and enjoy no special compiler treatment unavailable to user code.
- **Bidirectional Validation**: Porting and rewriting over a hundred Go standard library packages tests whether the spec is sufficient to support real-world systems and business libraries, systematically capturing any rule friction, expressiveness gaps, and implementation debt in [03-spec-feedback.md](03-spec-feedback.md).

## 2. Three-Layer Architecture

To support bare-metal embedded targets, standalone libraries, and full OS server environments alike, the standard library is divided into three layers based on runtime dependencies:

| Layer | Runtime Prerequisites | Typical Contents |
|---|---|---|
| Core Layer | No heap allocation, no OS threads, no syscalls, no C/C++ stdlib dependency | `cell` (`Cell`/`Var`, see `Spec10.1.4`), `mmio.Reg[T]` (volatile access), `sync/atomic`, `cpu`, `semihost`, fixed-size arrays `[N]T`, static read-only string views, and static `error` |
| Allocation Layer | Depends on a replaceable heap allocator; no threads or syscalls | `Vec[T]`, `Box[T]`, `map[K]V`, `string` concatenation and atomic refcounted buffers, heap-allocated `error` objects, `shared.Ptr`/`shared.Weak`, pure in-memory algorithms and codec packages (`bytes`, `strings`, `encoding/*`, `math/big`, `crypto/*`, etc.) |
| System Layer | Depends on OS threads, I/O multiplexing, and syscall primitives | `thread`, `queue`, `sync`, `eventloop`, `exec`, `net`, `net/http`, `database/sql`, `os`, `os/exec`, `time`, `context`, `flag`, `prof`, etc. |

- Bare-metal targets (such as OS-less `//goc:target`) link only the core layer without pulling in allocator or system layer symbols; core-layer static `error` values (with the lowest pointer bit set to 1 to skip refcount reads/writes) and static string literals reside in read-only segments, ensuring zero-allocation usability.
- WebAssembly: `wasm32-unknown-unknown` is like bare-metal, having only the core layer; WASI 0.1/0.2 has all three layers, with the system layer built on wasi-libc and single-threaded. Missing target capabilities (threads, processes, sockets on 0.1, profiling) return an error or panic at call time rather than selecting files by target at compile time (`Spec33.2`). Platform-specific branches use `const if meta.Arch == "wasm"`. `int` on WebAssembly is 64-bit (matching Go's wasm port), while pointers and `uintptr` are 32-bit: reading/writing pointers in C memory uses `unsafe.Sizeof(uintptr(0))` rather than assuming 8 bytes.
- Assembly: `crypto/sha256`, `crypto/aes`, `hash/crc32`, and GCM's GHASH (`crypto/cipher`) use hardware SHA-2, AES, CRC32, and PMULL instructions on arm64 (`unsafe @asm`, `Spec33.3`). AES-GCM fuses counter mode and GHASH in a single assembly pass (`crypto/aes` implements `crypto/cipher`'s `gcmCrypter` interface, which GCM uses via type assertion on `Block`), detected at runtime by `internal/cpu` (always present on macOS; reads `AT_HWCAP` on Linux). Other targets and processors without these instructions use the pure-goc versions with identical results.
- Upper layers maintain unidirectional dependencies on lower layers to avoid circular imports; for example, `queue` depends on `time` for timed waits, so `time`'s internal timer queue directly uses `sync.Mutex` and atomic wait words rather than importing `queue` in reverse.

## 3. Systematic Differences from the Go Standard Library

The goc standard library preserves Go's package names, type names, and idioms where possible, but systematically redesigns APIs that conflict with memory safety, the GC-free ownership model, or the absence of runtime reflection.

### 3.1 Eliminating Package-Level Mutable Global State

Per `Spec17.2.1` and `Spec17.2.3`, package-level variables must not hold non-static borrows and are strictly read-only in safe code after their initializers (writing to them or taking mutable borrows requires `unsafe`). Accordingly, Go APIs that rely on dynamic initialization or mutable globals are uniformly redesigned:

- **Function-based CLI args and standard streams**: `os.Args` becomes the function `os.Args()` (returning a read-only view); similarly, `os.Stdout` and `os.Stderr` become `os.Stdout()` and `os.Stderr()`, avoiding dynamically initialized mutable globals. Writing requires explicitly taking a mutable borrow of the return value (e.g., `fmt.Fprintf(&os.Stderr(), …)`).
- **Removing the global route multiplexer**: `net/http` removes the package-level variable `DefaultServeMux` as well as package-level `http.Handle` and `http.HandleFunc`. The handler parameter to `Serve`, `ServeTLS`, `ListenAndServe`, and `ListenAndServeTLS` is now required (no longer accepts `nil`). `Server.Handler` may still be nil to support zero-value configuration, but `ServeOn` directly returns `errNoHandler` if it is nil. Callers uniformly register routes on an explicitly created `ServeMux` and pass it to the server.
- **Package-level read-only tables as compile-time static views**: Package-level read-only tables in `unicode`, `encoding/xml`, `bufio`, etc. are no longer decoded at startup from compressed strings into heap buffers or global array slices. Instead, they are written directly as read-only view literals composed of constant structs (`Spec17.2.1`), emitted directly into the static read-only data segment by codegen.

### 3.2 Not Handing Out Pointers to Internal Library Storage

Under the exclusive borrowing rule (`Spec12.2.1`), handing out a `*T` pointing to an internal field from a container or global registry would lock the entire object for a prolonged period or force reference counting. System-layer APIs adopt explicit handles and on-demand borrowing patterns similar to Rust:

- **`flag`**: Removes the package-level default flag set. All flags are registered on an explicitly constructed `flag.FlagSet`, and values are retrieved by name after `Parse` (e.g., `fs.GetString("o")`), rather than returning a `*string` pointing into the flag set's internal storage.
- **`prof`**: Go's `pprof.StartCPUProfile(w)` retains `w` across calls until `StopCPUProfile`; goc changes this to `p, err := prof.StartCPU()`, returning a session handle that borrows the writer `w` only briefly during `p.Stop(w)`.
- **`os/exec`**: The `Cmd` returned by `exec.Command(name, args...)` is configured via methods (`Arg`, `AddArgs`, `SetDir`, `SetEnv`, `MergeStderr`) without exposing `Stdout`/`Stderr` fields that hold dynamic interfaces across calls. `Run` inherits the parent's standard streams by default, `Output` captures stdout, and `ExitCode` reads the exit code.

### 3.3 No Runtime `any` and Pure-Library Formatting

goc has no runtime reflection (`Spec25.2.6`), and `any` may only appear in type constraints and type packs `...any` (`Spec18.3.2`). This directly shapes formatting, testing, and system info APIs:

- **Pure-library `fmt`, `log`, and `testing`**: `fmt`'s `Print*`/`Printf`/`Sprint*`/`Fprint*`/`Errorf`/`Append*` and `Scan*` are all ordinary library functions using type packs (`Spec18.3`). Using `const for` and `meta.TypeName` (`Spec25.2.5`), they monomorphize at each call site's argument type sequence and dispatch to the internal core; the compiler no longer has built-in special-case expansion for `fmt` or `testing` reporting methods. Passing a non-pointer argument to `Scan*` is a direct compile error; static checking of format verbs against argument types is handled by `goc vet`.
- **Trimming `testing.TB`**: Methods with type packs do not participate in interface satisfaction (`Spec18.3.8`), so `testing.TB` removes `Error`/`Errorf`/`Fatal`/`Fatalf`/`Log`/`Logf` (retaining `Helper`, `Name`, `Failed`, `Skipped`), while the corresponding method signatures on `testing.T` and `testing.B` remain unchanged.
- **Removing `Sys()` interfaces returning `any`**: `io/fs.FileInfo.Sys()` and `SysUsage()` are removed; `os.ProcessState.Sys()` and `os/exec.ExitError.Sys()` now return `int` directly (the raw wait status).

### 3.4 Nullable Types `?T` and Three Forms of Dynamic JSON

The standard library and code generation uniformly use the language-level nullable type `?T` (`Spec6`), eliminating Go-style pointer nullability, `sql.NullString`/`sql.Null[T]`, or `wrapperspb` wrapper types:

- In JSON serialization/deserialization, missing non-nullable fields take their zero value, while missing or `null` nullable fields become `nil`; `omitempty` omits only `nil` (not `0` or `""`); PATCH update field sets are expressed via request metadata (such as an update mask).
- Because `map[string]any` is illegal (`Spec18.3.2`), dynamic JSON in the standard library explicitly differentiates into three static outer shapes:
  1. **Fixed outer, dynamic inner**: Fields in business structs that need dynamic payloads are declared as `json.Value` (a JSON tree based on `enum`, `Vec[Value]`, and `map[string]Value`).
  2. **Compile-time tag dispatch**: When structure varies by a type field, a payload-carrying `enum` (`Spec8`) is used; the encoder expands via `meta.Variants` by variant name (or struct tag rename).
  3. **Localized deferred parsing**: When a single field has a varying type and building a full tree is undesirable, it is declared as `json.Raw`, and `json.Unmarshal` is called once the concrete type is known.

### 3.5 Sorting API Guidance Under Borrowing Conflicts

The common Go idiom `sort.Slice(x, func(i, j int) bool { return x[i] < x[j] })` both mutably borrows `x` and captures `x` in the closure within the same call, violating the aliasing rules of `Spec12.2.6`. The standard library retains the Go signatures of `sort.Slice` and `sort.SliceStable` for reference, but explicitly recommends `slices.SortFunc` as the standard idiom; compiler borrow diagnostics for `sort.Slice`/`sort.SliceStable` conflicts specifically suggest switching to `slices.SortFunc`.

## 4. Package Boundaries and Coverage

### 4.1 `internal` Package Isolation Mechanism

To hide internal standard library dependencies (such as `internal/poll`, the low-level polling wrapper used by `net`, `net/http`, etc.), the module loader implements `internal` directory isolation rules matching the Go toolchain:

- A package whose import path contains an `internal` segment (e.g., `a/b/internal/c`) may only be imported by packages whose paths share the parent directory of `internal` (`a/b`) as a prefix; top-level `internal/...` in the standard library may only be imported by the standard library itself.
- This rule applies equally to the standard library and user modules, serving as a build-toolchain package visibility constraint rather than part of the language specification.

### 4.2 Go Standard Library API Coverage

goc's API implementation and test coverage across the 140 target Go standard library packages are parsed at the lexical token level and continuously updated by `tools/stdcov`. Full per-package data is available in [../STDCOV.md](../STDCOV.md). Statistics exclude comments, string literals, blank assignments `_ = x`, and stub functions that only panic or return unimplemented errors.

## 5. Document Index

- [01-ownership-and-patterns.md](01-ownership-and-patterns.md) — Core standard library engineering patterns: ownership, interior mutability, function values, dynamic interfaces, zero-valueless error paths, and static tables.
- [02-concurrency-and-async.md](02-concurrency-and-async.md) — Architectural design of OS threads, `queue`/`sync`/`time`/`context`, the `Stopper` cross-thread cancellation pattern, per-core event loops and `std/exec`, async `net/http`, and generic `database/sql`.
- [03-spec-feedback.md](03-spec-feedback.md) — Rule friction, raw-pointer workarounds, and evolution topics fed back to `docs/spec/` and the compiler from standard library practice.
- [04-ecosystem-plan.md](04-ecosystem-plan.md) — Ecosystem expansion plan covering Go de facto standard libraries, `goc-leap/open-pkg` migration assessment, `log/slog` gap audit, and phased roadmap.
