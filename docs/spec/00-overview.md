# Spec0. goc Language Specification Overview

> **Language**: English | [中文](00-overview.zh.md)

The language is named **goc** (full name: goc-lang), with source file extension `.goc`. The name comes from Go and C: it inherits Go's core syntax and bridges the C/C++ ecosystem.

This document is the overview and index of the goc language specification (`docs/spec/`), bringing together language goals, core design principles, numbering and citation conventions, and runtime and toolchain conventions outside the specification body. All concrete syntax and semantic rules are governed by `Spec1`–`Spec35`.

---

## 1. Goals and Motivation

### 1.1 Goals and Non-Goals

**Goals:**

1. **Developer productivity close to Go**: Preserve Go's syntax, reading feel, and small concept count as much as possible.
2. **Direct use of the C/C++ ecosystem**: Cover systems domains such as embedded systems, databases, and deep learning inference.
3. **Rust-level memory safety without garbage collection**: Guarantee temporal safety and data-race safety through ownership, exclusive borrowing, and the type system.

Priority when the three conflict: **Memory safety is non-negotiable > C/C++ interoperability > Familiarity with Go syntax**.

**Non-Goals:**

- Go-style growable small stacks and built-in preemptive scheduler.
- Direct source compatibility with Go (only the syntactic style is inherited; Go code is not guaranteed to compile without modification).
- Automatic code migration from C++.

### 1.2 Five Categories of Memory Safety

Memory safety is divided into five categories. Go's rules already cover the first three; goc's new syntax and type rules are primarily designed to complete the latter two:

| Category | Status in Go | goc Approach | Corresponding Spec |
|---|---|---|---|
| Type safety | Mostly present | Inherited, while sealing `unsafe` boundaries and prohibiting unnarrowed null values and concurrent tearing | Spec6, Spec7, Spec28, Spec29 |
| Initialization safety | Zero-value rules | Inherited zero-value rules; definite assignment checking and conditional result confirmation for types without zero values | Spec7.1.2, Spec7.1.10 |
| Spatial safety | Runtime bounds checks, no pointer arithmetic | Inherited; raw pointer arithmetic restricted to `unsafe` | Spec4, Spec5, Spec28, Spec29 |
| Temporal safety | Relies on GC | Ownership, exclusive borrow checking, and deterministic destruction | Spec12–Spec16 |
| Data-race safety | No language-level guarantee | Type property derivation (`Owned`, `Sendable`, `Shareable`) and thread model | Spec11, Spec17, Spec26 |

---

## 2. Design Principles

Language design decisions are prioritized according to the following six principles:

### 2.1 Memory Safety Is Non-Negotiable

Code written without `unsafe` has no memory errors or data races; whenever a safety gap is found, it must be closed before considering syntactic convenience.

### 2.2 Strict Subset

After v0.1 is released, no breaking syntactic overhauls will be made. Any uncertain construct is prohibited and reserved first: relaxing it in the future only allows more programs to compile without breaking existing code, whereas allowing it first and revoking it later causes breakage.

### 2.3 Same Form, Same Meaning

Code written identically to Go either has the same semantics or fails to compile; it never silently changes meaning. This principle only constrains "when the syntax is identical"; Go constructs without equivalent semantics do not occupy their syntax (for example, the reserved keywords `go`, `chan`, and `select` have no syntax; see Spec26.1.1).

### 2.4 Ownership Events Are Visible

When a value is moved away or an object is emptied, a reader sees it directly on the line where it happens (`move`), without having to look up the callee's signature or variable types; when a borrow is retained by a receiver, it is visible in the callee's signature (`move` parameter). Introducing explicit keywords is preferred over hiding ownership semantics. The one statement in which a variable is moved without the word is `return` (`return x`, `return f(x)`): the function ends there, so there is no later line on which a reader could take `x` for still usable (`Spec14.1.1`).

### 2.5 Runtime Aligned with C/C++; Language as Foundation Only

C/C++ ecosystem interoperability takes precedence over looking like Go. The language itself carries no scheduler or mandatory runtime; concurrency models and executors are provided by libraries and frameworks, chosen by the user according to the problem domain (see Spec26, Spec27).

### 2.6 Specification Takes Precedence Over Current Standard Library

The language specification has the highest priority. Engineering practice in the standard library (`std/`) serves to validate the rigor and completeness of the specification and feed issues back to it, rather than forcing safety rules to be relaxed to accommodate existing standard library idioms. Design considerations and feedback from the standard library are documented in [docs/std/00-overview.md](../std/00-overview.md).

---

## 3. Specification Conventions and Numbering System

### 3.1 Numbering and Cross-References

- Each specification file is named by sequence number: `NN-<topic>.md` corresponds to **`SpecN`** (this document is `Spec0`; the main body is `Spec1`–`Spec35`).
- Within a document, hierarchical numeric numbering is used: `1`, `1.1`, `1.1.1`.
- **Intra-document references** cite the section number directly (e.g., "see 2.4"); **cross-document references** uniformly use `SpecN`, `SpecN.X`, `SpecN.X.Y` (e.g., `Spec12.2.7` refers to Section 2.7 of `12-borrow-checking.md`).

### 3.2 Grammar Notation and Baseline

- Grammar productions follow the EBNF notation of the Go specification.
- Language details not otherwise specified here use the **Go 1.22 specification** as the baseline (see Spec1.1.1).
- Where there are gaps, an `Implementation Gaps` section at the end of a document records where the current self-hosted compiler (`bin/goc`) does not yet fully implement the specification, for iterative compiler fixes; it is not part of the language semantics.

### 3.3 Completeness Requirements for the Official Specification

When finalized for an official release, the specification should meet three acceptance criteria:

1. **Eliminate generic "same as Go"**: Write out full rules wherever differences exist, and point explicitly to specific subsections of the Go 1.22 specification where there is no difference.
2. **Semi-formal borrow model**: Organize places, borrows, origin sets, reservation and activation, lifetimes, and related operations in Spec12 into tables or inference rules (Polonius-style loan + origin formulations may be referenced, without introducing lifetime variables).
3. **Conformance negative tests**: Every safety rule is accompanied by at least one minimal counterexample program in `tests/goc/spec/` that must be rejected, verified via continuous regression.

---

## 4. Specification Index

### 4.1 Basics and Lexical Structure

| Number | Document | Topic |
|---|---|---|
| Spec1 | [01-baseline.md](01-baseline.md) | Go 1.22 language baseline and strict left-to-right evaluation order |
| Spec2 | [02-keywords.md](02-keywords.md) | Reserved keywords, contextual keywords, predeclared identifiers, and shadowing rules |
| Spec3 | [03-annotations.md](03-annotations.md) | `@name` attributes, `//goc:` build directives, struct tags, and conditional compilation |

### 4.2 Type System

| Number | Document | Topic |
|---|---|---|
| Spec4 | [04-numerics.md](04-numerics.md) | Numeric types, wrapping overflow, shifts, saturating conversions, and exact constants |
| Spec5 | [05-error-string-slices.md](05-error-string-slices.md) | `error`, `string`, views `[]T`/`[]const T`, and arrays `[N]T` |
| Spec6 | [06-optional.md](06-optional.md) | Nullable types `?T`, dataflow narrowing, `??`, and `?.` |
| Spec7 | [07-absence-and-maps.md](07-absence-and-maps.md) | `nil` scope, zero-value table, three `map` access modes, and conditional results on error paths |
| Spec8 | [08-enum.md](08-enum.md) | `enum` and sum types, construction, exhaustive switches, and payload bindings |
| Spec9 | [09-embedding.md](09-embedding.md) | Struct embedding, member promotion, and interface satisfaction |
| Spec10 | [10-library-types.md](10-library-types.md) | Predeclared library types (`Vec`, `Box`), language-recognized library types, and `unsafe.Cell` |
| Spec11 | [11-type-properties.md](11-type-properties.md) | Type properties summary (copying, zero values, comparability, `Owned`/`Sendable`/`Shareable`, relocatability) |

### 4.3 Ownership, Borrowing, and Lifetimes

| Number | Document | Topic |
|---|---|---|
| Spec12 | [12-borrow-checking.md](12-borrow-checking.md) | Core borrow-checking model: exclusivity rules, lifetimes, origins, `from`, and elision rules |
| Spec13 | [13-params-and-borrows.md](13-params-and-borrows.md) | Copy categories, parameter passing, call-duration aliasing, and implicit borrow conversions |
| Spec14 | [14-moving-out.md](14-moving-out.md) | Explicit `move` out, swap assignment, take-and-write-back, and the `mem` package |
| Spec15 | [15-move-params.md](15-move-params.md) | `move` parameters, borrow-flow restrictions, and `move` receivers |
| Spec16 | [16-destruction.md](16-destruction.md) | Deterministic destruction, destruction timing, and `drop` declarations |
| Spec17 | [17-package-variables.md](17-package-variables.md) | Package-level variable declarations, initialization order, and read/write safety |

### 4.4 Functions, Control Flow, and Statements

| Number | Document | Topic |
|---|---|---|
| Spec18 | [18-variadics.md](18-variadics.md) | Homogeneous variadics `...T` and compile-time type packs `...any` |
| Spec19 | [19-function-values.md](19-function-values.md) | Function values, callback parameters, boxed functions `Box[func]`, and closure captures |
| Spec20 | [20-defer.md](20-defer.md) | `defer` placement, stable places, return-point checks, and execution order |
| Spec21 | [21-range.md](21-range.md) | `range` iteration borrow restrictions and iterator protocol `Next() ?E` |
| Spec22 | [22-panic.md](22-panic.md) | Process-termination `panic` model and normal exit semantics |

### 4.5 Interfaces, Generics, and Compile-Time Metaprogramming

| Number | Document | Topic |
|---|---|---|
| Spec23 | [23-interface-types.md](23-interface-types.md) | Dynamic interface holding modes, method read-onlyness, type assertions, and type switches |
| Spec24 | [24-generics.md](24-generics.md) | Generics, constraint composition `&`, predeclared constraints, and definition-site checking |
| Spec25 | [25-const-eval.md](25-const-eval.md) | Compile-time branching/unrolling (`const if`/`switch`/`for`) and `meta` reflection |

### 4.6 Concurrency and Asynchrony

| Number | Document | Topic |
|---|---|---|
| Spec26 | [26-concurrency.md](26-concurrency.md) | Thread model, disabled Go concurrency syntax, and signature-level thread-safety boundaries |
| Spec27 | [27-async.md](27-async.md) | Stackless coroutines `async`/`await`, frame lifetimes, cancellation, and the `future` protocol |

### 4.7 Unsafe Code and C/C++ Interoperability

| Number | Document | Topic |
|---|---|---|
| Spec28 | [28-unsafe.md](28-unsafe.md) | `unsafe(…)` expressions, `unsafe func`, and the list of unsafe operations |
| Spec29 | [29-unsafe-obligations.md](29-unsafe-obligations.md) | Undefined behavior list, safe-interface obligations, raw pointer operations, and memory model |
| Spec30 | [30-extern.md](30-extern.md) | `unsafe @extern` and C foreign function safety boundaries |
| Spec31 | [31-c-callbacks.md](31-c-callbacks.md) | C function pointers, `unsafe.FuncOf`, `unsafe @export`, and user-data ownership |
| Spec32 | [32-import-cpp.md](32-import-cpp.md) | `import Cpp` signature tiers, `@trust`, `@contract`, and C++ interoperability rules |

### 4.8 Target Platforms

| Number | Document | Topic |
|---|---|---|
| Spec33 | [33-targets.md](33-targets.md) | Compilation targets, `-target`, WebAssembly (imports/exports, WASI, single-threaded), `-S`, assembly files, and `@asm` |

### 4.9 Diagnostics

| Number | Document | Topic |
|---|---|---|
| Spec34 | [34-diagnostics.md](34-diagnostics.md) | (Proposal) Panic reports and call stacks, location table `goc.pcln`, `@track_caller`, crashes and snapshots, and profiling |

### 4.10 Rationale

| No. | Document | Topic |
|---|---|---|
| Spec35 | [35-rationale.md](35-rationale.md) | The alternatives each document rejected, and why |

---

## 5. Runtime and Toolchain Conventions

The following decisions belong to the runtime, compilation, and toolchain layers. They are not part of the language syntax and semantic specification, but form fixed premises of the goc engineering system.

### 5.1 Runtime Positioning

- **Aligned with C/C++**: Uses the platform C calling convention, native platform thread stacks, and a replaceable allocator, with no mandatory scheduling runtime or GC.
- **Frame pointer policy**: To support sampling profilers, x86-64 preserves all frame pointers; on arm64, leaf functions omit frame pointers (`-momit-leaf-frame-pointer`), the caller is readable in the link register, and small C function call overhead matches C.
- **Heap allocation visibility**: All implicit heap allocations are visible in the type (`Box[T]`, `Vec[T]`, `map[K]V`, `string` concatenation, `await` through a function value, etc.).

### 5.2 Numerical Computing and Hardware Features

- **Strict floating-point by default**: Evaluated according to source associativity, with no reassociation and no automatic fused multiply-add (call `math.FMA` explicitly when fusion is needed); no `@fastmath`-style attributes are provided (see also Spec4.1.5).
- **SIMD**: Regular code relies on auto-vectorization; instruction-level control is achieved by calling platform intrinsics such as `<arm_neon.h>` and `<immintrin.h>` directly via `import Cpp`.
- **Multidimensional arrays**: The language has no built-in multidimensional array type; row slice views (`c[i*n:(i+1)*n]`) suffice for inner loops to eliminate bounds checks and vectorize, while tiling and row iteration are provided by the standard library `slices` or third-party matrix libraries.

### 5.3 Packages, Modules, and `internal` Rules

- **Packages and modules**: A `goc.mod` file is placed at the module root (`module <path>`, `goc <major>.<minor>[.<patch>]` (the oldest compiler that can build it), `require <path> v<major>.<minor>.<patch>[-<prerelease>][+<build>]`, `replace <path> => <dir>`), using Go's Minimal Version Selection (MVS); from v2 on a module's path ends in `/vN`. Anything else in the file is an error. The package name matches the last segment of the import path, uppercase-initial identifiers are exported symbols, and import aliases and blank imports `_` are supported.
- **Workspaces**: A `goc.work` (`use <dir>`, `replace <path> => <dir>`) at or above the module root builds the modules it lists from their directories, whatever versions are required. `GOCWORK=off` disables it. The full rules, the module cache and the differences from Go are in [`docs/modules.md`](../modules.md).
- **`internal` package rule**: Consistent with the Go toolchain, a package whose import path contains an `internal` segment (e.g., `a/b/internal/c`) may only be imported by packages whose path has the parent directory of `internal` (`a/b`) as a prefix; top-level `std/internal/...` may only be imported within the standard library. This rule is enforced by the build loader.
- **Linking external C++ libraries**: The default toolchain configuration or `//goc:cxxstdlib system` links the platform C++ standard library, and external libraries are discovered via `//goc:pkg-config` (see Spec3.2.2 for build directives and Spec32.2.16 for the single-build-configuration constraint).
- **Fetching**: `goc get`, `goc mod` and builds fetch required versions with git from the repository the module path names, into a shared cache. `goc.sum` records Go's `h1:` hash of each version; different content is an error. `GOCMOD=readonly` makes builds neither fetch nor write ([`docs/modules.md`](../modules.md), sections 4 to 6).

### 5.4 Toolchain Commands

The toolchain provides a unified development experience centered around `goc`:

- **`fmt`**: Aligned with `gofmt` (tab indentation, a single canonical style, no formatting options, preserving manual line breaks).
- **`vet`**: Aligned with `go vet`: reports likely mistakes without modifying code. It checks printf format strings, self-assignments, redundant boolean conditions, unreachable code and struct tags; on type-checked packages also redundant `move` (Spec14.1.1, Spec15.2.2), `?error` and `??T` in declarations, `mem.Take`/`mem.Replace` of a narrowed optional, and blocking calls an `async` function makes through other functions of its package (Spec27.3.11); and it repeats the compiler's warnings. A check for exported types with no `@assert` (Spec3.1.5) is off by default. `//goc:nolint` silences one finding (Spec3.2.4). The checks, flags and JSON output are listed in [`docs/vet.md`](../vet.md).
- **`get`, `mod`, `clean -modcache`**: Add and update required modules, keep `goc.mod` and `goc.sum` in order (`mod init`, `tidy`, `download`, `verify`, `why`, `graph`), and remove the module cache. An argument that is neither a command nor an existing path is an error.
- **`debug`**: Builds without optimization and generates debug info (`.dSYM` on macOS), loading goc formatters in `lldb` to display types such as `string`, `Vec`, `map`, `?T`, and `enum` in human-readable form.
- **`lsp`**: The language server provides Go-style declaration hover, supplemented with borrow-origin explanations inferred by the borrow checker.
- **`audit`**: Lists all `unsafe(…)`, `unsafe func`, `unsafe @assume`, `unsafe @extern`, `unsafe @export`, `unsafe @trust`, and `unsafe @contract` occurrences in the audited package itself (see Spec28.2.6, Spec29.1.7).

### 5.5 Bare-Metal Targets

- When a package declares an OS-less `//goc:target` (such as `thumbv7m-none-eabi`), the compiler links only the core runtime layer (no heap, no threads, no syscalls, no dependency on C/C++ standard libraries), performs static relocation, and links via the built-in `lld` according to a linker script; `//goc:runner` specifies the emulator command to run the binary.
- Hardware register access is performed through `mmio.Reg[T]` (volatile reads and writes, see Spec29.2.4), and interrupt handlers are declared via `unsafe @interrupt(Name)` (see Spec3.1.4).
- On bare-metal targets, `int`/`uint` have the same width as a pointer (32 bits on 32-bit targets); on WebAssembly, they are 64 bits while pointers are 32 bits (see Spec4.1.1, Spec33.1.1).
- For the full list of targets, `-target`, WebAssembly and WASI targets, and assembly files, see Spec33.

### 5.6 Relationship with the Standard Library

The layered architecture of the standard library (core layer / alloc layer / sys layer), interface trade-offs relative to the Go standard library, concurrency and async engineering practices, and the list of issues fed back to the specification during standard library implementation are maintained in [`docs/std/`](../std/00-overview.md).
