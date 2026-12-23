# From LLVM to self-hosting

goc's compiler, `bin/goc`, is written in goc and compiles itself. It did not
start that way. The first goc compiler was a fork of the
[Carbon Language](https://github.com/carbon-language/carbon-lang) toolchain:
a C++ compiler built on LLVM, with Go syntax added. This document tells how
the project went from that fork to a compiler that builds itself from a
checked-in seed, with no Carbon code left.

LLVM runs through the whole story. Section 1 introduces the parts of LLVM a
reader needs. Sections 2–8 are the history, and section 9 explains how to
bootstrap goc today.

## 1. LLVM in brief

[LLVM](https://llvm.org) is a library for building compilers. A compiler built
on it is split into three parts:

```
 front end               middle end                 back end
 (language specific)     (shared)                   (per target)
 source --> LLVM IR --> optimization passes --> machine code: .o / .s
            goc writes      LLVM's optimizer          arm64, x86-64, wasm32,
            this part                                 thumbv7m, ...
```

The front end knows the language: syntax, types, ownership rules. It emits
**LLVM IR**, a typed, target-neutral assembly language. Everything after that
is shared by every language built on LLVM: Clang (C, C++), Rust, Swift, Zig,
Julia, Carbon and goc. A new language that emits IR gets decades of optimizer
and code-generator work for free.

### 1.1 Terms

| Term | What it is |
|---|---|
| **Module** | One unit of IR, usually a `.ll` file (text) or `.bc` file (bitcode). It holds functions, global variables, type definitions and metadata. goc emits one module per program. |
| **Function**, **basic block**, **terminator** | A function is a list of basic blocks. A basic block is a straight run of instructions that ends in exactly one *terminator* (`br`, `switch`, `ret`, `unreachable`). The blocks and the terminators' edges form the **control-flow graph (CFG)**. |
| **SSA** | *Static single assignment*: every value (`%t5`) is assigned exactly once. Where control flow merges, a **`phi`** instruction picks a value according to the block it came from. |
| **`alloca`, `load`, `store`** | Stack slots and memory access. A front end may put every local variable in an `alloca` and let LLVM's `mem2reg`/SROA passes promote them to SSA registers. goc's code generator does this, and so does Clang. |
| **Types** | Integers of any width (`i1`, `i8`, `i64`), `float`/`double`, one opaque `ptr`, arrays `[N x T]`, structs `{ ... }` and vectors `<4 x i32>`. goc's `string` is the struct `%GocString = type { ptr, ptr, i64 }`. |
| **`getelementptr`** | Address arithmetic: "the address of field 2 of this struct" or "of element `i` of this array". It computes an address and does not touch memory. |
| **Attributes** | Facts the front end promises about a function or parameter: `noalias` (no other pointer reaches this memory), `dereferenceable(n)`, `nounwind`, `memory(none)`, `noreturn`. Ownership and borrow rules let goc promise more than C can. A read-only value parameter is `noalias`, for example, because the borrow checker has proved that nothing writes to it during the call. |
| **Intrinsics** | Built-in functions with a reserved `llvm.` prefix that passes understand: `llvm.memcpy`, `llvm.lifetime.start`, `llvm.vector.reduce.add`, and the `llvm.coro.*` family that goc's `async` functions are built from. |
| **Metadata** | Data attached to IR that does not change what it computes: debug information (source lines, variables, types, which become **DWARF**), loop hints and alias information. |
| **Pass**, **pass manager**, **pipeline** | A pass is one analysis or transformation over IR: inlining, SROA, GVN, loop vectorization, dead-code elimination. The pass manager runs passes in a fixed order, the pipeline, chosen by optimization level: `-O0` runs almost nothing, and `-O2`/`-O3` run dozens of passes, several of them more than once. |
| **Target triple**, **data layout** | `arm64-apple-macosx`, `x86_64-unknown-linux-gnu`, `wasm32-wasip1`, `thumbv7m-none-eabi`: architecture, vendor and OS. The data layout gives sizes, alignments and endianness for that target. |
| **TargetMachine**, **MC** | The back end. TargetMachine chooses instructions, allocates registers and schedules code for one target. The **MC** (machine code) layer writes the result as an object file (Mach-O, ELF, Wasm) or as assembly text. |
| **lld** | LLVM's linker. It links Mach-O (`ld64.lld`), ELF (`ld.lld`), Wasm (`wasm-ld`) and COFF. |
| **compiler-rt** | Run-time support libraries: integer and floating-point helper builtins, and the run-time parts of the **sanitizers** (AddressSanitizer, UndefinedBehaviorSanitizer, ThreadSanitizer). |
| **Clang**, **libclang** | The C/C++/Objective-C front end of the LLVM project. libclang is its stable C API for parsing headers and walking the declarations in them. goc uses it to import C and C++ headers ([05](05-c-cpp-interop.md)). |

### 1.2 What it looks like

Here is a goc function:

```go
func sum(xs []const int) int {
	total := 0
	for _, x := range xs {
		total += x
	}
	return total
}
```

`goc -emit-ir` produces this IR. It is unoptimized and written the simple way:
each local variable lives in an `alloca` and every use is a `load` or
`store`. The `range` loop is four basic blocks.

```llvm
define internal i64 @goc_main__sum(%GocSlice %arg.0) {
entry:
  %l.0 = alloca %GocSlice, align 8          ; xs
  %l.1 = alloca i64, align 8                ; total
  %l.2 = alloca i64, align 8                ; x
  %t4 = alloca i64                          ; the range index
  store %GocSlice %arg.0, ptr %l.0
  ...
  br label %rng.cond.1
rng.cond.1:                                 ; index < len(xs)?
  %t5 = load i64, ptr %t4
  %t6 = icmp slt i64 %t5, %t3
  br i1 %t6, label %rng.body.2, label %rng.end.4
rng.body.2:                                 ; x = xs[i]; total += x
  %t7 = getelementptr i64, ptr %t2, i64 %t5
  %t8 = load i64, ptr %t7
  ...
  %t11 = add i64 %t9, %t10
  store i64 %t11, ptr %l.1
  br label %rng.post.3
rng.post.3:                                 ; index++
  ...
rng.end.4:
  %t14 = load i64, ptr %l.1
  ret i64 %t14
}
```

The `-O2` pipeline transforms it. The `alloca`s become SSA values merged with
`phi`. The loop vectorizer then adds four elements per iteration in two
`<2 x i64>` accumulators, followed by a scalar loop for the remainder:

```llvm
vector.body:
  %index   = phi i64      [ 0, %vector.ph ], [ %index.next, %vector.body ]
  %vec.phi = phi <2 x i64> [ zeroinitializer, %vector.ph ], [ %2, %vector.body ]
  ...
  %wide.load = load <2 x i64>, ptr %0, align 8
  %2 = add <2 x i64> %wide.load, %vec.phi
  ...
middle.block:
  %bin.rdx = add <2 x i64> %3, %2
  %5 = tail call i64 @llvm.vector.reduce.add.v2i64(<2 x i64> %bin.rdx)
```

The arm64 back end turns that loop into NEON instructions: one paired 128-bit
load and two vector adds per four elements.

```asm
LBB0_5:                         ; %vector.body
	ldp	q2, q3, [x8, #-16]
	subs	x10, x10, #4
	add	x8, x8, #32
	add.2d	v0, v2, v0
	add.2d	v1, v3, v1
	b.ne	LBB0_5
```

goc wrote none of this optimization or code generation. Its compiler emits the
simple IR and promises facts in attributes. LLVM does the rest, for every
target it supports.

### 1.3 What goc uses from LLVM

| LLVM part | Used for |
|---|---|
| IR parser, verifier, pass pipeline | Every build: goc hands textual IR to LLVM, which checks and optimizes it |
| Coroutine passes (`CoroEarly`, `CoroSplit`, `CoroAnnotationElide`, `CoroCleanup`) | Lowering `async` functions into state machines with heap or inlined frames ([04](04-runtime.md)) |
| TargetMachine and MC | Object files and `goc build -S` assembly for arm64, x86-64, wasm32 and Cortex-M |
| DWARF emission | `goc build -debug`, `goc debug` under lldb |
| lld | Linking on macOS (`ld64.lld`), for bare-metal targets and for WebAssembly |
| compiler-rt sanitizers | `goc build -sanitize address|undefined|thread` |
| Clang and libclang | Importing C/C++ headers, and building the C++ runtime and the bridges |

## 2. Stage 0: Go syntax on the Carbon toolchain (2026-12-03)

The project started as an experiment called *golike*: could Go's syntax sit
on top of a compiler that already had a working LLVM back end and real C++
interoperability? The Carbon toolchain had both. It is written in C++ and
built with Bazel. Its pipeline lexes, parses, type-checks into its own
semantic IR (SemIR) and lowers SemIR to LLVM IR. Its C++ interop embeds
Clang, so it can instantiate templates and resolve overloads.

Stage 0 grew in steps, all on 2026-12-03:

1. **Prototype 0: token rewriting.** After lexing, a rewrite turned Go-style
   tokens in `.gol` files into Carbon tokens. Carbon's parser, checker and
   lowering then compiled them unchanged. It handled integer programs with
   functions, `if`, `for`, `var` and `:=`.
2. **A Go-syntax mode in the parser and checker.** Token rewriting runs out
   quickly, so Go syntax was parsed directly. Structs, methods, slice and map
   literals, `defer`, interfaces, nullable types, `enum` and a first borrow
   checker followed the same day.
3. **A C++ runtime header.** Built-in generic types (`Vec`, `map`, `Box`)
   were C++ templates in a runtime header, instantiated through Carbon's C++
   interop.
4. **Demos against Go.** Small programs (a calculator, an LRU cache, a web
   server, an order system, a pipeline) were written in both languages, and
   each goc version had to print exactly what the Go version printed.

Late that night the fork became its own repository, *gulang*. It kept
Carbon's history so that upstream could still be merged, and dropped
Carbon's own language documents and proposals. The command was still
`carbon`.

## 3. The decision: self-host, keep LLVM (2026-12-03)

The same night, self-hosting became the goal for 1.0, following the path Go
took in Go 1.5:

1. Freeze the Carbon-based compiler as **stage 0**: bug fixes only, no new
   features.
2. Write a new compiler in the language itself. Stage 0 compiles it into
   **stage 1**, stage 1 compiles itself into **stage 2**, and stage 2 compiles
   itself into **stage 3**. Stage 2 and stage 3 must be **byte-identical**.
3. From then on, each compiler is built by the previous one. Stage 0 is needed
   only to start from nothing.

The decision also said what *not* to rewrite. The front end and middle end
would be written in goc. **LLVM and Clang would stay**, used as libraries
through a thin bridge. Writing a back end, as Go did, would bring nothing:
C++ interop needs Clang, Clang is built on LLVM, and LLVM's code generation is
better than a new one would be for years. It also made the compiler the
biggest test of goal 2: the largest goc program would also be the largest
user of C/C++ libraries.

The planned pipeline:

```
source -> tokens/parse (arena AST) -> type check + monomorphize (typed AST)
       -> MIR (explicit CFG) -> borrow check -> LLVM IR -> object -> link
```

## 4. Learning to write large goc programs (2026-12-04)

Before writing the compiler, the project wrote its tools in goc. The first
was `gu`, the `build`/`run`/`test`/`bench` command. It replaced the `carbon`
driver for everyday use and was compiled by stage 0. Writing it turned up
compiler bugs that small demos never hit, for example:

- File-scope declarations had to appear in order; now types, then function
  signatures, then constants and variables, then bodies are processed, so
  order does not matter.
- Temporaries in the right operand of `&&`/`||` were destroyed outside their
  branch, which produced invalid SemIR.
- Slicing a string was treated as a borrow when it should give an owned
  string.

The same day added `fmt`, `vet`, `debug` (lldb formatters), `lsp`, profiles
over HTTP, modules, and C++ interop with RocksDB and ONNX Runtime. Each
became a test for the compiler that would replace stage 0.

## 5. The self-hosted compiler (2026-12-04 to 12-05)

### 5.1 Version 0.5: a new front end, a C-ABI runtime, a thin bridge

The new compiler, `guc` (now `goc`), had a hand-written lexer and
recursive-descent parser over an arena AST, a loader for packages and
modules, a type checker with monomorphization, compile-time reflection, and
a code generator that writes LLVM IR as text. Three architecture choices
shaped it:

- **A pure C-ABI runtime.** Stage 0's runtime was C++ templates instantiated
  by Clang at every build. The new compiler lays out and monomorphizes
  built-in generic types itself, and calls a small runtime library with a
  plain C ABI (`runtime/cabi`, `libgoc_rt.a`) for allocation, strings,
  vectors, maps, panics, profiling and the event loop. Compiling a pure goc
  program no longer starts Clang, and the web server demo's cold build time
  fell from 6.0 s to 0.26 s.
- **Textual IR through a thin bridge.** The compiler does not import LLVM's
  C++ API. It builds IR as text and passes it to a C bridge,
  `bridge/llvm/llvm_bridge.h`. The bridge has a handful of entry points:
  compile IR to an object file, to assembly or to optimized IR, and report the
  host's target triple. On the goc side these are five declarations in
  `compiler/llvm.goc`.
- **Text output is easy to check.** Textual IR can be read, compared and
  diffed, which matters for the determinism work below. LLVM parses and
  verifies it, so many code-generator bugs show up as verifier errors
  instead of miscompiled programs.

How did stage 0 call the bridge? Stage 0 could not parse the new compiler's
`@extern` declarations, so it built from a temporary copy of the compiler in
which `llvm.goc` was replaced by a template that reached the same bridge
through `import Cpp`. The new compiler itself used `@extern`, which needs no
C++ import at all.

### 5.2 Version 0.6: MIR and the borrow checker

Next came an explicit control-flow MIR (`compiler/mir.goc`): basic blocks,
terminators, scope exits with drops in reverse order, `defer`, and the
lowering of `range`, `switch` and closures. The borrow checker
(`compiler/borrow.goc`) was ported from stage 0's checker to run on this MIR.
It does dataflow over the CFG with non-lexical lifetimes and tracks field-level
moves and borrows.

At this point the new compiler could compile its own source into a compiler
that could `-check` itself. One bug remained before that compiler worked: it
dropped every statement after a `for`. The cause was a view of the AST
arena's id list that was still in use while recursion grew, and so moved, the
arena. The fix copied the list first. It was the kind of bug goc's borrow
rules exist to reject, found in the compiler for those rules.

### 5.3 Version 0.7: C and C++ through Clang

C and C++ headers were imported by a separate helper, `goc-clang`
(`bridge/clang`). It parses a header with libclang and prints a line-based
manifest of functions, structs, enums and, later, C++ classes, constructors,
methods and templates. The compiler reads the manifest. It never links Clang
itself. With this, the SQLite, RocksDB, ONNX Runtime and calculator (CBLAS)
demos built with the new compiler.

### 5.4 Version 0.8: three stages, byte-identical (2026-12-05)

`scripts/selfhost.sh` ran the Go 1.5 chain: stage 0 (Carbon) → stage 1 →
stage 2 → stage 3, with **stage 2 == stage 3** byte for byte. Making that true
meant removing every source of non-determinism:

- map iteration order, ordering by pointer address, and the order in which
  generic instances and symbols are named and numbered;
- absolute build paths and temporary-directory names leaking into debug
  information, symbol names or the binary;
- the Mach-O UUID and ad-hoc signature changing with the output path.
  Linking to a fixed name and then moving the file fixed this.

To prove it, stage 3 is built **from a different directory, under a different
name, from a copy of the compiler at a different absolute path**. The binary,
the emitted IR and a `-debug` build of a test program must all match stage
2's. Stage 3 then runs the full regression suite and the sanitizer runs. The
gate uses the default `-O2` pipeline. It found a double free in the borrow
checker's own lists: a path was shallow-copied into a list and freed twice.

## 6. Linux, and the first IR seed (2026-12-05)

Stage 0 had only ever been built on macOS. Linux x86-64 needed a seed without
it, and LLVM provided one. The compiler emits IR that names **no target
triple** and assumes only a 64-bit little-endian machine, so the IR it emits
*for itself* on macOS is valid input on x86-64 Linux:

```
macOS:   bin/goc -emit-ir compiler  ->  seed.ll
Linux:   clang seed.ll + libgoc_rt.a + bridge  ->  seed compiler
         seed compiler -> stage 1 -> stage 2 -> stage 3   (stage 2 == stage 3)
```

`scripts/linux/test.sh` still does this in an Ubuntu container, from the seed
in `bootstrap/`.
That was the first time goc bootstrapped on a platform where stage 0 had
never run. A seed that is the compiler's own IR turned out to be enough.

## 7. Cutting the cord (2026-12-07)

Stage 0 was frozen, but the language kept changing. Between 12-07 and 12-09
the v0.1 spec review rewrote many rules, and the largest change made
ownership explicit: moves are written `move x`, and parameters that keep a
borrow are `move` parameters ([01](01-design-philosophy.md), 4.4). The
compiler's source adopted the new syntax at once. From then on, **stage 0
could no longer read the compiler's source**, and each compiler was built by
the previous goc compiler, as in step 3 of the plan. Stage 0 remained only as
a way to build a first seed from an older checkout.

Everything after that was built by the self-hosted compiler alone:
`async`/`await` lowered to LLVM coroutines (12-08), the language server's
full feature set (12-08), WebAssembly and assembly-file targets (12-10), and
crash reports, tracebacks and execution traces (12-11). Running the
correctness checks at `-O0` as well as `-O2` (12-09) exposed bugs that
optimization had hidden. One of them, fixed on 12-12, was in how LLVM's
coroutine split decides which values must live in the coroutine frame: an
array reached only through an aggregate value stayed on the stack across a
suspension. goc now pins such pointers with an empty inline-asm marker. The
marker is declared side-effect-free, so the `-O2` pipeline deletes it again.

## 8. The goc repository: no Carbon, an IR seed (2026-12-12)

For the open-source release the language was renamed goc, and the repository
was rebuilt without the Carbon toolchain. What replaces stage 0 is the
technique from section 6, made permanent:

- **`bootstrap/seed.ll.xz`** is the LLVM IR of the compiler, as `goc -emit-ir
  compiler` writes it: about 37 MB of IR and roughly 4,900 functions,
  compressed with xz to about 2.5 MB. It names no target, so one seed serves
  macOS and Linux on arm64 and x86-64.
- **`scripts/build_seed.sh`** compiles it with clang and links it with the
  runtime and the LLVM bridge into `bin/goc-seed`. No goc compiler is needed,
  only LLVM 22.
- **`scripts/build_goc.sh`** uses the seed, an existing `bin/goc`, or
  `$GOC_SEED` to compile `compiler/` into `bin/goc`.
- **`scripts/update_seed.sh`** rewrites the seed. It is run after
  `selfhost.sh` passes, when the compiler's source starts using something the
  current seed cannot compile. Otherwise the seed is left alone: it does not
  have to match the current source, only be able to compile it.

None of Carbon's code is in the goc repository. A few files that began in the
fork keep their license, and the borrow checker is adapted from the fork's
checker. [NOTICE](../../NOTICE) lists them.

| | Stage 0 (Carbon fork) | Self-hosted goc |
|---|---|---|
| Written in | C++ (Bazel) | goc (about 54,000 lines in `compiler/`) |
| Front end | Carbon's lexer, parser and checker with a Go-syntax mode | Own lexer, parser, loader, type checker |
| Middle | Carbon SemIR | Typed AST, then MIR (explicit CFG) |
| Borrow checker | On SemIR | On MIR, ported from stage 0 |
| To LLVM | SemIR lowered through LLVM's C++ API | Textual IR through a 5-function C bridge |
| Built-in generics | C++ templates in a runtime header, via Clang | Laid out and monomorphized by the compiler; C-ABI runtime |
| C/C++ headers | Clang embedded in the compiler | `goc-clang` helper process, line manifest |
| Linking | Clang driver | `ld64.lld` directly on macOS, clang driver on Linux, `ld.lld` for bare metal, `wasm-ld` for WebAssembly |

## 9. Bootstrapping today

From a fresh checkout with LLVM 22 installed:

```bash
scripts/build_goc.sh    # no bin/goc yet: clang builds bin/goc-seed from
                        # bootstrap/seed.ll.xz, which builds bin/goc
scripts/selfhost.sh     # bin/goc -> stage 1 -> stage 2 -> stage 3,
                        # stage 2 == stage 3, then the full regression suite
```

The chain of trust is: the seed IR in the repository, LLVM 22 and clang, the
C++ runtime and bridge sources. The fixed point (stage 2 == stage 3 from
different paths) shows the compiler reproduces itself exactly. It does not by
itself prove the seed is honest; Ken Thompson's "trusting trust" argument
still applies. Because the seed is text, it can be audited. Build a
compiler from the seed, have it emit the IR of the same commit it was
generated from, and compare: the seed should match.

## 10. What carried over

- **Keep the back end, own the front end.** LLVM gave goc optimized code,
  debug information, sanitizers, WebAssembly, Cortex-M and coroutines from the
  start. The compiler's own work is the language itself: syntax, types,
  ownership and borrows.
- **Text interfaces at the boundaries.** IR goes to LLVM as text, and C/C++
  declarations come back from `goc-clang` as a text manifest. Both are easy to
  inspect, diff and test, and neither ties the compiler to LLVM's or Clang's
  C++ API.
- **A seed is just IR.** Once the compiler could print its own IR, the
  bootstrap needed nothing from the toolchain it started on.
- **Determinism is a feature.** Reproducing stage 2 from different paths is
  checked on every self-host run, not hoped for.
