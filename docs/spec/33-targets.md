# Spec33. Compilation Targets, WebAssembly, and Assembly

A program is compiled for a **target**. A target is a triple specified via `//goc:target` or `-target`, defaulting to the host (the machine running `goc`). The target determines three things: the width of pointers and `int`, build tags, and which layers of the runtime are linked.

This specification defines:

- Which targets exist;
- Rules for WebAssembly targets: entry points, imports and exports, runtime on WASI, panic and exit codes, single-threading;
- Assembly: `-S` output, and `.s`/`.S` files in packages.

The target is a toolchain choice and does not change the language. There are only four places where the same source code differs across targets, all listed below:

- The width of pointers and `uintptr`, and the width of `int` on 32-bit bare-metal targets (1.1);
- Build tags (1.3);
- Whether the runtime has a given system capability (2.3, 2.5);
- `import Cpp` (6).

## 1. Targets

### 1.1 Target Triples

| Target | Canonical Form & Aliases | Runtime (2.1) | Pointer | `int` |
|---|---|---|---|---|
| Host | Omitted | All three layers | 64-bit | 64-bit |
| Bare-metal | OS-less triples such as `thumbv7m-none-eabi` (`Spec0.5.5`) | Core layer | Per arch | Same as pointer |
| WebAssembly, no host interface | `wasm32-unknown-unknown`; aliases `wasm32`, `wasm32-none`, `wasm32-unknown-none` | Core layer | 32-bit | 64-bit |
| WASI 0.1 | `wasm32-unknown-wasip1`; aliases `wasm32-wasi`, `wasm32-wasip1`, `wasm32-unknown-wasi` | All three layers, single-threaded (2.3, 2.5) | 32-bit | 64-bit |
| WASI 0.2 | `wasm32-unknown-wasip2`; alias `wasm32-wasip2` | All three layers, single-threaded, has sockets (2.3, 2.5) | 32-bit | 64-bit |

- The host is 64-bit macOS (arm64) or Linux (arm64, amd64).
- Aliases are normalized to canonical form before comparison and use. Diagnostics always show the canonical form.
- The following targets are compile errors with messages explaining why:
  - OS-bearing triples other than the host (i.e., cross-compiling to another Linux, macOS, or Windows);
  - `wasm64-*` (memory64);
  - WASI 0.3 (`wasm32-wasip3`);
  - Other `wasm32-*`.

  Targets that may be supported later are listed in 6.
- **Width of `int`** (`Spec4.1.1`):
  - `int` and `uint` are 64-bit on both host and WebAssembly, matching Go's `wasm` port; on 32-bit bare-metal targets they have the same width as pointers.
  - Results of `len` and `cap`, indices, and the length fields of `string`, slices, and `Vec` are all `int`. Thus integer arithmetic and whether constants overflow produce the same results on host and WebAssembly.
  - `error` handles have the same width as `int`.
- **Pointer width**: `uintptr` is pointer-sized, 32-bit on `wasm32`. `unsafe.Sizeof(uintptr(0))` is 4.
- **Layout**: headers are laid out per C rules: pointers first, `int` after, with alignment equal to the larger of the two. Sizes on `wasm32`:
  - `string` is `{ptr, ptr, int}`: 16 bytes;
  - slices are `{ptr, int}`: 16 bytes;
  - `Vec` is `{ptr, int, int}`: 24 bytes.

  On host they are 24, 16, and 24 bytes respectively.
- **Size exceeding linear memory**: `wasm32` linear memory is at most 4 GiB, whereas `int` can represent larger values. When a single allocation's size exceeds C's `size_t`, it panics with `"allocation size out of range"` rather than truncating to a smaller allocation.
- **Constants**: untyped constants are evaluated with exact precision per `Spec4`. When assigned to `int` or operated on with an `int` operand, they must be representable in the target width of `int`, or it is a compile error (on a 32-bit bare-metal target, `fmt.Println(1 << 40)` is a compile error).
  - `math.MaxInt`, `math.MinInt`, `math.MaxUint`, and `bits.UintSize` take target-appropriate values.
  - To write the width-independent maximum `int`, use `math.MaxInt` or `int(^uint(0) >> 1)`.

### 1.2 Specifying the Target

- Files in the main package may carry `//goc:target triple` in the header (`Spec3.2.2`). Writing this directive in any other package is a compile error.
- `goc build`, `goc run`, and `goc test` accept `-target triple`, which applies to the whole build.
- When both are specified, their canonical forms must match, or it is a compile error. The command line must not silently override a target fixed in source, nor vice versa.
- The target is determined before loading packages: file selection (1.3), type widths (1.1), and the values of `meta.OS` and `meta.Arch` all depend on it.

### 1.3 Build Tags

Predefined tags provided by the target (`Spec3.2.3`):

| Target | Arch tag | OS tag | Additional |
|---|---|---|---|
| `wasm32-unknown-unknown` | `wasm` | `none` | — |
| `wasm32-unknown-wasip1` | `wasm` | `wasip1` | `wasi` |
| `wasm32-unknown-wasip2` | `wasm` | `wasip2` | `wasi` |

- `wasi`, like `unix`, can only appear in `//goc:build`, not as a filename suffix. `x_wasi.goc` is unconstrained; `x_wasip1.goc` and `x_wasm.goc` are constrained.
- `meta.Arch` is `"wasm"`; `meta.OS` is `"none"`, `"wasip1"`, or `"wasip2"`.
- WASI targets do not carry the `unix` tag. WASI has no processes, signals, or users, and its interface is not POSIX; its libc is a subset of POSIX (2.3).

## 2. WebAssembly

### 2.1 Runtime Layers

The three layers of the standard library ([`docs/std/00-overview.md`](../std/00-overview.md)) behave on each target as follows:

- **`wasm32-unknown-unknown`**: core layer only, same as bare-metal.
  - No heap allocation, so `Vec`, `Box`, `map`, `string` concatenation, and heap-allocated `error` cannot be used; using them causes a link error.
  - No system layer either.
  - Host capabilities can only be obtained via imports (3.4).
- **WASI 0.1, 0.2**: all three layers, with the system layer built on wasi-libc. Missing capabilities fail at runtime, not compile time:
  - calling the corresponding function returns an error or panics (2.3, 2.5);
  - packages compile as usual, so portable code need not split files by target.

### 2.2 `wasm32-unknown-unknown`

- **Output**: a module with no WASI imports. It exports:
  - `memory`;
  - `_start`;
  - all `unsafe @export` functions (3.4);
  - `goc_panic_message` and `goc_panic_message_len`.
- **Initialization**: `_start` runs package initialization and `main`. The host must call `_start` before calling any other exported function. `main` may be empty.
- **panic**:
  1. The message is written into an in-module buffer;
  2. `unreachable` is executed, and the host receives a trap (`WebAssembly.RuntimeError` in JavaScript);
  3. The host can then read the message: `goc_panic_message_len()` UTF-8 bytes starting at `goc_panic_message()` in linear memory.

  After trapping, the module must not be used again: calling its exported functions again is undefined behavior.
- **`os.Exit`**: does not exist, as this target has no system layer.

### 2.3 WASI

- **Entry point**:
  - The compiler names the `main` package's entry point `__main_argc_argv`.
  - wasi-libc's `_start` prepares arguments and environment, runs C++ static constructors, and calls this entry point.
  - Programs are WASI "commands": after `_start` returns or `proc_exit` is called, the instance is no longer used.
- **WASI 0.2**: the linked output is a component, not a core module.
- **Filesystem**:
  - Programs can only see directories preopened by the host.
  - Operations on paths outside those directories return a permission error (`os.ErrPermission`).
- **Error numbers**: error numbers seen by `syscall.Errno` and `os` are translated to Linux numbers. Portable code checks `os.ErrNotExist`, etc., rather than raw numbers.
- **Standard output**: as on the host, output from `fmt` and `os.Stdout()` preserves ordering. `Example` output in tests is collected by the runtime (WASI has no `dup2`), not via file descriptors.
- **Sockets**:
  - WASI 0.1 has no sockets. Listen, dial, and address resolution in `net` return errors.
  - WASI 0.2 has TCP, UDP, and DNS resolution, subject to what the host grants.
- **Unsupported capabilities**: processes, signals, users and groups, network interface lists.

  | Call | Result |
  |---|---|
  | `os/exec`, `exec` starting a process | Error: `"not supported on WASI"` |
  | `os.Getuid`, etc. | Returns fixed values used by Go's wasip1 port |
  | `os.Chown`, `os.Getppid`, `os/user` queries, etc. | Error: `ENOSYS` |

- **Async**:
  - The event loop for `eventloop` and `async`/`await` is built on WASI's `poll_oneoff`. Waitable sources are:
    - timers;
    - standard input/output;
    - sockets on WASI 0.2.
  - Waiting in the event loop when there is nothing waitable is a deadlock, which panics with a message starting with `"all threads are asleep - deadlock!"`.

### 2.4 Linking

- The module's stack is placed at the beginning of linear memory (`stack-first`), size 8 MiB.
  - Stack overflow crosses the lower bound of linear memory and traps, without overwriting static data.
  - When `goc run` and `goc test` run WASI programs, they also set the execution engine's native stack to 8 MiB.
- Unreferenced functions and data are stripped at link time.
- Debug info is stripped in non-debug builds.
- Linker warnings are treated as errors. For example, two declarations importing the same function with different signatures is a link error, not a runtime trap.

### 2.5 Single-Threading and Other Restrictions

- **Threads**: on WebAssembly targets, a program has only one thread.
  - Spawning a thread in `thread.Spawn` or `thread.Scope` panics with a message containing `"a wasm32 program has no other threads"`.
  - `thread.OnStack(n, f)` calls `f` on the current thread; panics if `n` exceeds 8 MiB.
  - Locks, atomics, and `sync` work as usual. Waiting on a lock or condition variable without a timeout for another thread is a deadlock and panics (same message as 2.3).
  - `time.Sleep` works as usual. `time.Timer`, `time.Ticker`, `time.AfterFunc`, and `context` deadlines require a timer thread, so in v0.1 they panic when starting it on WebAssembly (same as above); use `time.Sleep` or the event loop (2.3) for timed waits.
- **Testing**: on the host, `goc test` runs each test function on a separate thread, and `t.FailNow`/`t.SkipNow` stop that thread. On WebAssembly, test functions run on the sole thread, and `FailNow`/`SkipNow` use `longjmp` back to the test runner so skipped frames do not execute (matching stopping the thread on host). `longjmp` is implemented using WebAssembly exception handling, so test binaries require runtime support for it (supported by wasmtime and Node.js 22+); ordinary programs do not use exception handling.
- **Profiling**: CPU profiling and heap profiling in `prof` return the error `"not supported on WebAssembly"`.
- **Sanitizers**: `-sanitize` applies only to host builds; using it on WebAssembly targets is a command-line error.

## 3. Assembly

### 3.1 `-S`: Emitting Target Assembly

- `goc build -S` outputs target assembly text without linking.
  - Writes to the file specified by `-o` if given, otherwise to standard output.
  - If `-emit-ir` is also given, `-emit-ir` takes precedence.
- Output comes from the same compilation and optimization flags as object files.
- On WebAssembly targets, output is LLVM's WebAssembly assembly text (`.s`), not WAT.

### 3.2 Assembly Files in Packages

- Files in a package directory with extension `.s` (not preprocessed) or `.S` (run through the C preprocessor first) are assembly source files of that package.
- **File selection**:
  - Filename suffix constraints are the same as for `.goc` files (`Spec3.2.3`): `add_arm64.s` is used only for arm64, `add_wasm.s` only for `wasm`.
  - Assembly files cannot contain `//goc:build`; selection is solely by filename.
  - Single-file packages (`goc run x.goc`) have no assembly files.
- **How they are assembled**:
  - Selected files are assembled by Clang for the target triple (the host triple for host builds).
  - `-I <package-dir>` lets `.S` files `#include` headers in the package.
  - Assembled object files are linked with the program.
  - `.S` files additionally receive `-D GOC_PKG=…` and the include directory for the toolchain header `goc_asm.h` (3.3.4).
- **Calling from goc**, two ways:
  - `unsafe @asm` declares an assembly function belonging to this package (3.3). Its symbol is determined by package and function name, cannot collide with other packages, and the compiler verifies before linking that it is defined. Use this for a package's own assembly routines.
  - `unsafe @extern("sym")` (`Spec30`) binds a link symbol. Use this when the routine must also be called by name from C code or has an externally fixed name. The compiler does not verify whether the symbol exists in assembly.
  - Neither verifies the assembly routine's signature; that responsibility lies with the declaration's guarantee.
  - Routines do not need to be packaged into a separate C library and linked via `//goc:libpath`.

### 3.2a C and Objective-C Files in Packages

- Files in a package directory with extension `.c` (C) or `.m` (Objective-C) are C source files of that package. They are selected by file name exactly as assembly files are (3.2): `view_darwin.m` is used only on darwin. A single-file package has none.
- **How they are compiled**: by Clang for the target triple (`-x c`, or `-x objective-c -fobjc-arc` for `.m`), at the build's optimization level and with `-g` in debug builds, with `-I <package-dir>`, the package's own `//goc:cflags` (an OS-qualified line, `//goc:cflags darwin -DX`, only on that OS) and its `//goc:pkg-config` flags. The objects are linked with the program; frameworks and libraries they need come from `//goc:ldflags`.
- **Calling from goc**: through a header the package also contains, with `import Cpp library "x.h"` (`Spec32`): the header declares the functions, the `.c` / `.m` files define them. Calls from C back into goc use `unsafe @export` (`Spec31`).
- Their code is C: goc's safety guarantees end at the header's signatures, as for any C library (`Spec32.2.15`).

### 3.3 Assembly Functions: `@asm`

#### 3.3.1 Syntax and Placement

```
AsmDecl = "unsafe" "@" "asm" [ "unsafe" ] "func" identifier Signature .
```

- `@asm` takes no arguments. `@asm` without `unsafe` is a compile error.
- Placement, signature, borrowing, and call-safety rules are the same as for `@extern`:
  - May only be used on package-level function declarations; no body, receiver, type parameters, variadics, or `move` parameters (`Spec30.3.1`);
  - Parameters and result may only use types from `Spec30.3.2`, passed per the C calling convention; on `wasm32`, `int` and `uint` are converted at the boundary (3.4);
  - Borrow assumptions and result origins follow `Spec30.3.3` and `Spec30.3.4`;
  - Signatures containing `unsafe.Ptr[T]` must be written `unsafe func`, and call safety follows `Spec30.3.5`.
- A declaration cannot have both `@asm` and `@extern` or `@runtime`.

The first `unsafe` belongs to the attribute: the declarer guarantees the assertions in 3.3.5. The second `unsafe` belongs to the function: callers must uphold its contract.

#### 3.3.2 Symbols

The symbol bound by `unsafe @asm func f` in package `P` is:

```
goc_asm_ + encode(path of P) + __ + f
```

- **Package path**:
  - Imported package: its import path (for standard library packages, paths like `crypto/sha256`);
  - Main package: its path in the standard library or module (`goc.mod`); `main` if in neither;
  - In-package tests compile the tested package as the test program's main package, keeping the tested package's path so builds and tests use the same symbol.
- **Encoding**: ASCII letters and digits are kept as-is; every other byte is written as `_` followed by two uppercase hex digits. `/` is `_2F`, `.` is `_2E`, `-` is `_2D`, `_` is `_5F`.
- **Examples**:

  | Package path | Function | Symbol |
  |---|---|---|
  | `main` | `add` | `goc_asm_main__add` |
  | `crypto/sha256` | `block` | `goc_asm_crypto_2Fsha256__block` |
  | `example.com/vec_ops` | `dot` | `goc_asm_example_2Ecom_2Fvec_5Fops__dot` |

- Every `_` in the encoded path is followed by two hex digits and never `__`; thus the first `__` in the symbol separates path and function name, and distinct `(package, function)` pairs yield distinct symbols.
- The symbol starts with `goc_`: `@extern` cannot bind it (`Spec30.3.1`), `@export` cannot use it (`Spec31.1.4`), and it cannot collide with C names.
- This is the assembly-level name. On Mach-O (macOS), a leading `_` is added per platform rules, handled by the macros in `goc_asm.h` (3.3.4).

#### 3.3.3 Verification

Before linking, for each package the compiler checks the object files assembled from its selected assembly files (3.2):

1. Every `@asm` function in this package must have its symbol defined as a global symbol by some assembly file of **this package**.
   - Regardless of whether the function is called.
   - Missing definitions are a compile error at the declaration, reporting the target architecture and the package's selected assembly files (or stating none if there are none).
2. Any global symbol starting with `goc_asm_` defined by an assembly file of this package must be the symbol of some `@asm` function in this package.
   - Thus typos like `GOC_FUNC(ad)` or defining another package's symbol are compile errors rather than link or runtime failures.
   - Global symbols not starting with `goc_asm_` are unaffected (routines bound via `@extern` work as usual).

Compile-only modes (`-S`, `-emit-ir`) do not assemble or perform this check.

Single-file packages have no assembly files, so any `@asm` declaration in them always violates rule 1.

#### 3.3.4 `goc_asm.h`

`.S` files may `#include "goc_asm.h"`. The compiler defines the macro `GOC_PKG` for `.S` files to the package's encoded path (3.3.2), from which the header provides:

| Macro | Expansion |
|---|---|
| `GOC_SYM(f)` | Symbol of this package's `@asm` function `f`, with `_` prefix on Mach-O. Also used to call another `@asm` function of the same package from assembly |
| `GOC_FUNC(f)` | Function prologue: `.text`; alignment (16 bytes outside WebAssembly); `.globl`; `.type …,@function` on ELF and WebAssembly; label |
| `GOC_END(f)` | Function epilogue: `.size` on ELF, `end_function` on WebAssembly, empty on Mach-O |
| `GOC_LOCAL(x)` | Assembler-local label: `Lx` on Mach-O, `.Lx` elsewhere. Used for constant tables placed next to functions and addressed via `adr`, without entering the symbol table |

- On WebAssembly, `.functype` is written by the author after `GOC_FUNC`, using `GOC_SYM(f)` as the name.
- Unpreprocessed `.s` files do not have these macros and write the symbols from 3.3.2 directly, including the `_` prefix on Mach-O.
- Assembly files are selected only by filename (3.2), so `_arm64.S` is assembled on all arm64 targets. Optional instructions (AES, SHA-2, CRC32, etc.) are enabled by the assembly file via `.arch_extension`, and runtime availability is checked by the caller (3.3.6).

#### 3.3.5 Scope of the Guarantee

An `unsafe @asm` declaration is an assertion by the author that on every target where the declaration is selected, an assembly file in this package implements the function using the C calling convention, with parameters and result matching the mapping in `Spec30.3.2`, and satisfying items 2 and 3 of `Spec30.3.6`. Item 1 (symbol existence) is checked by 3.3.3 and need not be guaranteed.

If the assertion is false, behavior is undefined.

#### 3.3.6 Target Selection and Pure-goc Fallbacks

`@asm` declarations are selected by target just like assembly files. Architectures with assembly use assembly; others use a same-named function written in goc:

```go
// sum_asm.goc
//goc:build arm64 || amd64

package vec

unsafe @asm
func sum(xs []const int64) int64
```

```go
// sum_generic.goc
//goc:build !arm64 && !amd64

package vec

func sum(xs []const int64) int64 {
	s := int64(0)
	for _, x := range xs {
		s += x
	}
	return s
}
```

```
// sum_arm64.S
#include "goc_asm.h"

GOC_FUNC(sum)            // x0 = pointer, x1 = length
	mov	x2, #0
1:	cbz	x1, 2f
	ldr	x3, [x0], #8
	add	x2, x2, x3
	sub	x1, x1, #1
	b	1b
2:	mov	x0, x2
	ret
GOC_END(sum)
```

When optional processor instructions must be checked at runtime, declare the `@asm` function as usual, check the feature before calling, and fall back to the goc version if absent. Standard library features live in `internal/cpu` (importable only by the standard library):

```go
// block_arm64.goc
func block(dig *digest, p []const byte) {
	if cpu.ARM64.HasSHA2 {
		blockSHA2(&dig.h, p) // unsafe @asm
		return
	}
	blockGeneric(dig, p)
}
```

#### 3.3.7 Auditing

`goc audit` lists `@asm` declarations and their symbols alongside `@extern` (`Spec30.3.7`).

### 3.4 WebAssembly Imports and Exports

- **Imports**: when `@extern` has two arguments, it imports a function from the host:

  ```
  ExternDecl = "unsafe" "@" "extern" "(" string_lit [ "," string_lit ] ")" [ "unsafe" ] "func" identifier Signature .
  ```

  - `unsafe @extern("env", "report")` imports function `report` from module `env`.
  - The two-argument form is a compile error when the target is not WebAssembly.
  - Neither module name nor function name may be empty, and both may contain only letters, digits, `_`, `-`, `.`, and `$`.
  - Signature rules follow `Spec30.3.2`. `[]T` expands to a pointer and a 32-bit length, both values in linear memory.
  - Within the same program, two declarations may import the same function, and their signatures must match (2.4).
  - Single-argument `@extern("sym")` binds link symbols as usual. On WASI targets this can be a wasi-libc function or a symbol defined in a package's assembly file (3.2).
- **Exports**: `unsafe @export("sym")` (`Spec31.1.4`) exports the function under the name `sym` on WebAssembly targets. Exported functions use the C calling convention and follow the signature rules of `Spec31.1.4`.
- **`int` at the C boundary**: `Spec30.3.2` maps `int` and `uint` to C's `intptr_t` and `size_t`, and slice lengths are also `size_t`. On `wasm32`, those C types are 32-bit while `int` is 64-bit, so the compiler converts at the boundary:
  - **Calling an `@extern` function**: `int` and `uint` arguments and slice lengths pass their low 32 bits to C. Values exceeding 32 bits are covered by `@extern`'s guarantee (`Spec30.3.6`).
  - **Result of `@extern`**: `int` is sign-extended to 64 bits; `uint` is zero-extended.
  - **Entry points of `@export` and `unsafe.FuncOf`**: converted in reverse—parameters are extended, and `int`/`uint` results take their low 32 bits.

  Thus JavaScript sees `int` parameters and results as `number`, not `BigInt`. `int64` and `uint64` remain 64-bit as-is and appear as `BigInt` in JavaScript.

### 3.5 Examples

```go
//goc:target wasm32-unknown-unknown
package main

unsafe @extern("env", "report")
func report(v int32)

func fib(n int) int {
	if n < 2 {
		return n
	}
	return fib(n-1) + fib(n-2)
}

unsafe @export("fib")
func Fib(n int32) int32 {
	r := int32(fib(int(n)))
	report(r)
	return r
}

func main() {}
```

```js
const { instance } = await WebAssembly.instantiate(bytes, { env: { report: console.log } });
instance.exports._start();
instance.exports.fib(20); // report 6765
```

Assembly routine:

```
# add_arm64.s
	.globl	asm_add
asm_add:
	add	x0, x0, x1
	ret
```

```go
unsafe @extern("asm_add")
func asmAdd(a, b int64) int64
```

## 4. Running and Testing

- **Runner command**: `goc run` and `goc test` execute the built program using the target's runner, in order:
  1. The main package's `//goc:runner command` (`Spec3.2.2`), appending the program path as the final argument. Words in the command starting with `./` or `../` are relative to the main package's directory, so `//goc:runner node ./run.mjs` refers to the same file regardless of working directory;
  2. WASI targets: `wasmtime` (looked up on `$PATH`), granted the following:
     - current directory preopened as `.`;
     - system temp directory preopened as `/tmp`, with `TMPDIR=/tmp`;
     - host timezone database (if present) preopened as `/usr/share/zoneinfo` for `time.LoadLocation`. There is no `/etc/localtime`, so `time.Local` defaults to UTC when `TZ` is unset (matching Go's wasip1 port);
     - inherited environment variables.

     WASI 0.2 additionally grants networking and DNS resolution.
  3. Host: executed directly.
- `wasm32-unknown-unknown` and bare-metal targets have no default runner and error if `//goc:runner` is absent.
- **Browser and Node.js**: the toolchain ships `runtime/wasm/goc.mjs` with no external dependencies. It provides:
  - **`wasm32-unknown-unknown` modules**: instantiation, passing imports, calling `_start`, and reading panic messages after a trap;
  - **WASI 0.1 commands**: running in hosts without WASI (browsers). The WASI 0.1 subset it implements is:
    - arguments and environment variables;
    - standard input (empty), standard output, standard error;
    - clocks, random numbers, timed sleep, `proc_exit`.

    It does not provide a filesystem: opening a file returns "does not exist."

## 5. Rejected Alternatives

| Alternative | Reason for Rejection |
|---|---|
| Make `int` pointer-width (32-bit) on `wasm32` | Integer arithmetic and constant overflow in the same program would vary by target: assigning `1 << 40` or `math.MaxInt64` to `int` would fail to compile on `wasm32`, requiring Go code and stdlib rewrites and separate expected test outputs. 64-bit `int` matches Go's `wasm` port; the cost is 4 extra bytes per length and conversion at the C boundary (3.4) |
| Default target WASI 0.3 | Not finalized until June 2026 and requires LLVM 23, while the toolchain is pinned to LLVM 22; runtimes (wasmtime 46+) are not yet widespread |
| Support only `wasm32-unknown-unknown` and let non-browser hosts write their own glue | Files, clocks, random numbers, and stdout would have to be reimplemented for every host; WASI is already the common interface for server and edge runtimes |
| Error at compile time for syscalls missing on WASI | Portable packages (`os`, `net`) would have to split files by target even though most programs never call the missing ones; returning errors at runtime matches Go's wasip1 port |
| Use a new attribute `@import("m", "f")` for two-argument imports | Its guarantees, signature rules, and call safety are identical to `@extern`, differing only in symbol naming; one attribute with two forms means `goc audit` only has one place to check |
| Allow arbitrary characters in imported module and function names | Names enter link symbols; restricting characters ensures no C identifier can collide with them and diagnostics need no escaping |
| Include inline assembly in v0.1 | Register constraints, clobber lists, and interaction with borrow checking would require a whole separate rule set; separate assembly files with `@extern` keep the guarantee scoped to that declaration |
| Follow Go: bodyless declarations are assembly-implemented without an attribute | It would not be visible that there is an uncheckable guarantee (the signature), and `unsafe`/auditing could not find it; `@asm`, like `@extern`, carries `unsafe` |
| Have `@asm` use goc's internal calling convention so `string`, slices, and structs pass by value | The internal calling convention is not part of the language and can change (`Spec30.3.8`); the C calling convention already handles slices (pointer plus length) and is familiar to assembly authors on every architecture |
| Require `@asm` functions to have definitions only when called | Missing definitions would go unnoticed until actually called on some target; declarations and assembly files are selected together by target, and checking all of them costs only one symbol-table scan |
| Reuse `@extern` symbol names without `@asm` | Symbols are global: two packages each defining `asm_add` would collide at link time, and the name gives no hint of ownership; the compiler wouldn't know which symbols assembly should define, turning missing ones into link errors |
| Name symbols `goc.asm.P.f` (with dots, like WebAssembly imports) | `.S` macros need `##` token pasting to form symbols, which cannot paste names containing `.` |
| Reuse the compiler's internal package-path encoding (replacing non-alphanumerics with `_`) | Not injective: `a_b/c` and `a/b_c` produce the same name |
| Allow `//goc:build` inside assembly files | Would require parsing directives inside assembly comment syntax, which differs by architecture (`#`, `;`, `//`); filename suffixes are sufficient |
| Let `-target` override `//goc:target` | A target fixed in source (bare-metal linker scripts, host imports) makes little sense on another target; silent overriding would only yield a binary that links but cannot run |
| Report panics on `wasm32-unknown-unknown` by calling a host-imported function | Every module would gain an extra import and fail to instantiate if the host omits it; writing to a buffer and trapping lets the host read it on demand |

## 6. Forward Compatibility

Absent in v0.1, can be added later without breaking existing code:

- **WASI 0.3** (`wasm32-wasip3`): native async. `async` functions map directly to 0.3 async exports, with the event loop handed to the host. To be added once the toolchain upgrades to LLVM 23.
- **`wasm64`** (memory64): 64-bit pointers, `int` remains 64-bit, no C-boundary conversion needed.
- **Multithreading**: WASI threads proposal (`wasm32-wasip1-threads`) and later shared-everything threads. At that time the panic in 2.5 changes to actually spawning threads, without altering existing behavior: single-threaded programs that already run continue to run.
- **Heap**: an allocation layer on `wasm32-unknown-unknown`, linking an allocator backed by `memory.grow`.
- **Reactor modules**: initialized once, after which the host calls exported functions multiple times without going through `_start`.
- **Single-threaded timers**: `time.Timer`, `AfterFunc`, and `context` deadlines built on the event loop without requiring a timer thread (2.5).
- **Component Model interfaces**: describing WASI 0.2 component imports and exports with WIT, imported in the style of `Spec32`.
- **JavaScript Promises**: mapping `async` functions to JavaScript Promises via JSPI or WASI 0.3 async exports.
- **`import Cpp`**: importing C++ on WebAssembly targets using target headers and layout resolution. In v0.1, `import Cpp` on WebAssembly targets is a compile error.
- **Relaxing `@asm` signatures**: passing structs by value and multiple results, defining the corresponding C calling convention when added; existing declarations remain valid.
- **`@asm` on package-level variables**: data defined in assembly (lookup tables), with symbol rules as in 3.3.2.
- **Other**: inline assembly; cross-compiling to other OS targets; additional aliases.

Fixed upon release:

- Canonical forms in 1.1; on WebAssembly, `int` is 64-bit and pointers/`uintptr` are 32-bit;
- `//goc:target` and `-target` must agree;
- Meanings of the `wasm`, `wasip1`, `wasip2`, and `wasi` tags;
- Two-argument `@extern` is a WebAssembly import, and `@export` is a WebAssembly export;
- Assembly files are selected by filename suffix and called via `@asm` or `@extern`;
- `@asm` symbols (3.3.2), the four macros in `goc_asm.h`, and the two checks in 3.3.3;
- Panic messages are retrieved via `goc_panic_message`;
- Missing capabilities on WASI fail at runtime.

## 7. Implementation Gaps

- **Exit codes**: WASI 0.2 commands can only report success or failure, so any non-zero exit code appears as 1 to the host. `goc test` can still distinguish pass from fail, but does not see exit code 2 for panic (`Spec22`). WASI 0.1 preserves the original exit code.
- **WASI 0.2 in `goc.mjs`**: not implemented; to run WASI 0.2 components in Node.js, transpile with `jco`.
- **Standard library tests**: `scripts/wasm_std_check.sh` runs standard library package tests on `wasm32-unknown-wasip1` (default) or `wasm32-unknown-wasip2`.
  - Test functions that depend on threads (including running a server on another thread), timers, subprocesses, pipes, Unix sockets, or host timezones are placed in `*_nowasm_test.goc` and excluded with `//goc:build !wasm`.
  - Packages whose entire subject is a capability missing on the target (threads, processes, timers, Unix permissions/users, profiling, and sockets on WASI 0.1) are skipped as a whole, with the list and rationale recorded in the script.
