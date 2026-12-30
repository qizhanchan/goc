# The compiler

`bin/goc` is one binary written in goc (`compiler/`, about 54,000 lines in one
`main` package). It compiles goc programs and also serves `test`, `bench`,
`fmt`, `vet`, `debug`, `lsp` and `audit`. This page follows a build from
source files to a linked binary. LLVM terms are explained in
[02, section 1](02-from-llvm-to-self-hosting.md#1-llvm-in-brief).

## 1. The pipeline

```
 goc.mod, *.goc, //goc: directives
        │  loader.goc, token.goc, parser.goc
        ▼
 arena AST (all packages)  ─────────────────────────► goc fmt, lsp outline
        │  sema.goc, sema_check.goc, sema_async.goc,
        │  types.goc, meta.goc, consteval.goc, cpp.goc
        ▼
 checked program: interned types, monomorphized functions ──► goc vet, lsp index
        │  mir.goc
        ▼
 MIR: explicit CFG per function ──────────────────────► goc -emit-mir
        │  borrow.goc
        ▼
 borrow-checked MIR (errors stop here)
        │  codegen*.goc
        ▼
 textual LLVM IR (one module) ────────────────────────► goc -emit-ir
        │  llvm.goc → bridge/llvm (C ABI) → LLVM 22
        ▼
 object file (+ goc.pcln)  ───────────────────────────► goc build -S
        │  link.goc, target.goc
        ▼
 executable / .wasm / bare-metal image
```

The driver (`main.goc`) runs these steps in order: `LoadProgram`,
`CheckProgram`, `BuildMir`, `CheckBorrows`, `GenerateLLVMIR`,
`CompileAndLink`. The MIR borrow pass runs even when the type checker has
already found errors. Every independent error is then reported on its own
source line, which the `fail_*.goc` tests rely on.

## 2. Front end

**Loading** (`loader.goc`, `modfile.goc`). One directory is one package. The
loader reads `goc.mod` and `goc.work` ([modules](../modules.md); Go's minimal
version selection), fetches the versions the cache lacks (`modvcs.goc`,
`modcache.goc`), resolves imports against the main modules, the standard
library root and requirements, and enforces `internal` visibility. It reports missing
packages and import cycles with positions. Before parsing it evaluates
build constraints (`//goc:build`, `-tags`, `_os`/`_arch` file suffixes).

**Lexing and parsing** (`token.goc`, `parser.goc`). The lexer is hand-written
and inserts semicolons as Go does. The parser is recursive descent. It keeps
comments and source spans, because `fmt` and `lsp` use the same tree.

**The arena AST** (`ast.goc`). Nodes are not individually allocated: files,
declarations, statements, expressions and types live in a few growing
vectors, and nodes refer to each other by integer id. The tree has no
pointers between nodes, so it has no ownership cycles, and a borrow into it
is short-lived. This is how goc expects large tree-shaped programs to be
written (see `std/arena`).

## 3. Checking

**Types** (`types.goc`). Types are interned in a pool and compared by id.
The pool also computes the ABI layout of every type: sizes, alignments,
field offsets, `enum` payload sharing, and target-dependent widths (`int` is
pointer-sized on 32-bit bare metal and 64-bit on wasm32).

**The checker** (`sema*.goc`) resolves names, infers and checks types, and
enforces Go's static rules: assignability, constant overflow, argument
counts, terminating statements, `break`/`continue` targets, exhaustive `enum`
switches. It also checks goc's own rules: nullable narrowing, read-only
views, `unsafe` boundaries, the type properties `Owned`/`Sendable`/
`Shareable` at thread boundaries, and the rules for `async`/`await`
(`sema_async.goc`).

**Generics are monomorphized.** Each instantiation of a generic function or
type becomes its own checked function with concrete types. There is no
dictionary passing and no boxing.

**Compile-time evaluation and reflection** (`consteval.goc`, `constint.goc`,
`constbig.goc`, `meta.goc`, `clone.goc`). Constants are exact: integer
arithmetic uses 128 bits and goes beyond when needed. `const for` over
`meta.Fields[T]()` clones the loop body once per field (`clone.goc`), and the
copy is checked with that field's concrete type. `encoding/json` and `fmt`
work this way, so there are no reflection tables in the binary.

**C/C++ declarations** (`cpp.goc`) enter the checker as synthesized extern
functions and types, read from the manifest `goc-clang` prints for each
`import Cpp` header ([05](05-c-cpp-interop.md)).

## 4. MIR and the borrow checker

**MIR** (`mir.goc`) is the program as an explicit control-flow graph:
basic blocks of instructions ending in a terminator (`goto`, `branch`,
`switch`, `range-next`, `return`, `cancel`, `unreachable`). Everything that
happens at scope exit is explicit: drops of locals in reverse order and
`defer` calls in LIFO order. So are the short-circuit evaluation of `&&`/`||`
in conditions, the skeletons of `range` and `switch`, closure captures, and
the suspension points of `async` functions, each with its own cancellation
path. MIR instructions keep their AST ids, so diagnostics point at source.
`goc -emit-mir` prints it, and `tests/mir/*.mir` are golden files.

**The borrow checker** (`borrow.goc`) runs dataflow over MIR:

1. Each block's instructions become events: *read*, *mutable borrow*,
   *move*, *definition*, *escape*.
2. A forward pass tracks live loans (which holder borrows which place) and
   moved places.
3. A backward pass computes where each holder is still used. Borrows end at
   their last use, not at the end of the scope (non-lexical lifetimes).
4. A use conflicts with a loan when the places overlap, the holder is still
   live, and the use writes to a read-only loan or touches a mutable loan at
   all.

Places are a variable plus field and element steps. Moving or borrowing one
field therefore leaves the other fields usable. A conflict names the line
where the conflicting borrow was made. The checker is adapted from the stage-0
checker ([02](02-from-llvm-to-self-hosting.md), section 5.2).

## 5. Code generation

`codegen*.goc` walks MIR and writes **textual LLVM IR** into string builders:
type definitions, constants, function bodies, thunks. It emits one module per
program.

- **Locals are `alloca`s.** LLVM's SROA and `mem2reg` promote them to SSA
  registers, so the generator never builds `phi` nodes itself.
- **Value layouts** are the runtime's ABI structs (`%GocString`, `%GocSlice`,
  `%GocVec`, `%GocIface`) and the interned types' layouts
  ([04](04-runtime.md)).
- **Attributes carry what the checker proved.** Read-only value parameters are
  passed by pointer with `noalias`, `dereferenceable` and alignment. Bounds
  checks are unsigned comparisons that branch to a cold panic path, which
  LLVM's inductive range check elimination (IRCE) can hoist out of loops.
  Floating-point math is strict: no reassociation and no implicit fused
  multiply-add.
- **`async` functions** become LLVM switched-resume coroutines
  (`presplitcoroutine`, `llvm.coro.id`/`begin`/`suspend`/`end`). Directly
  awaited calls are marked `coro_elide_safe`, so the callee's frame can be
  placed inside the caller's ([04](04-runtime.md), section 4).
- **C++ objects held by value** get storage of the class's size and
  alignment plus a "constructed" byte, and their constructors and
  destructors are called through `extern "C"` wrappers
  (`codegen_cpp.goc`).
- **Debug information** (`codegen_debug.goc`) is DWARF metadata: real file
  paths, local variables, and struct and `enum` types that the lldb
  formatters in `runtime/goc_lldb.py` display the way goc writes them.
- **Determinism.** Output depends only on the input: no map-order iteration,
  no pointer-ordered sorting, stable numbering of temporaries, instances and
  string constants, and no absolute build paths. The self-host check
  depends on this ([06](06-verification.md)).

The IR names no target triple. The bridge supplies it, which is why one IR
seed serves every 64-bit little-endian host.

## 6. The LLVM bridge

`bridge/llvm/llvm_bridge.cpp` is the only C++ that touches LLVM's API. It
exposes plain C functions: compile IR to an object, to assembly or to
optimized IR, and return the host triple. The compiler declares them with
`@runtime(...)` in `llvm.goc`. For each build the bridge:

1. parses and verifies the textual IR;
2. creates a `TargetMachine` for the triple (the host's by default);
3. runs the pass pipeline:
   - **`-O1`–`-O3`**: LLVM's standard per-module pipeline, with IRCE added in
     the loop optimizations;
   - **`-O0`**: only what correctness needs: `AlwaysInliner`, then the
     coroutine passes (`CoroEarly`, `CoroSplit` with
     `CoroAnnotationElide`, `CoroCleanup`), then global dead-code elimination
     for coroutines nobody calls;
4. emits an object file through the MC layer. For host builds it also writes
   **`goc.pcln`**, a location table built from the object's line tables. It
   maps program counters to functions, files and lines, and powers
   tracebacks and profiles without DWARF at run time (`Spec34`).

### The build cache

A host build compiles the program in parts and keeps each part's object
(`bridge/llvm/partition.cpp`), so that an edit costs what it touched. Before
LLVM parses anything, the bridge cuts the IR text into functions, globals,
types and metadata. It names what the compiler numbers (closures, types,
drop helpers) after its content, drops what `main` does not reach, and
groups the rest by source file. Like ThinLTO, a part also gets the bodies of
the small functions it calls, so they still inline. The key of a part is a
hash of its text, the options, the bridge and LLVM's version: the text says
all that the code depends on, so there is nothing to invalidate. Source
paths are those that tracebacks show, so checkouts share parts.

What makes this work in the front end: nothing in the IR may depend on a
number that an unrelated edit shifts. Run-time type ids are therefore hashes
of the type's name (`typeids.goc`), and only the functions that something
names are generated (`reach.goc`).

`compiler/buildcache.goc` caches the rest: objects of `.c`, `.m` and `.s`
files by the text of every header they include, and `goc-clang`'s manifests.

| Variable | Effect |
|---|---|
| `GOCCACHE` | where the cache is (default `~/.cache/goc`); entries unused for five days are removed |
| `GOC_NO_CACHE=1` | builds without it |
| `GOC_PARTITIONS=0`, `=1` | the program as one module, or split however small it is |
| `GOC_BUILD_TIMES=1`, `GOC_LLVM_TIMES=1` | the time of each step; the parts compiled, of how many |

Programs under 1 MB of IR and `-O 3` builds are one part. `-O 3` is the build
for the last percent: calls between files are then optimized without limits.
`-debug`, `-S`, `-emit-ir`, sanitizer and cross builds do not use parts.
`scripts/buildcache_check.sh` checks that builds with and without the cache
give the same bytes.

### Memory

A large program (goc-ui's browser: 10 million expression nodes, most of them
bodies of generic instances, and 470 MB of IR) needs about 4.5 GB at the end
of code generation and under 3 GB while LLVM runs. What keeps it there:

- `ExprNode` is 128 bytes: a `Span` is five `int32`, and what few nodes have
  is behind `more`. A field added to it costs 80 MB in that build.
- What an expression was resolved to is in a packed table (`restable.goc`),
  found through the node's number, not in a map.
- The module's text is kept in pieces and joined once the front end's memory
  is free (`releaseFrontEnd`); the checker is empty after `GenerateLLVMIR`.
- A partition's text is made by the thread that compiles it (`Plan::text`).
  All of them together, with the bodies brought along, are larger than the
  program.

`GOC_BUILD_TIMES=1` prints the phases; to see the memory of each, sample the
process's footprint next to it.

## 7. Linking and targets

`link.goc` and `target.goc` choose the linker by target:

| Target | Runtime linked | Linker |
|---|---|---|
| macOS host | `libgoc_rt.a`, libc++ | `ld64.lld` directly, with the arguments the clang driver would pass (SDK, platform version, `-lSystem`, compiler-rt builtins) |
| Linux host | `libgoc_rt.a`, libstdc++ | clang driver |
| Sanitizer builds | `libgoc_rt_{asan,ubsan,tsan}.a` | IR compiled and linked by the clang driver with `-fsanitize=...` |
| Bare metal (`thumbv7m-none-eabi`, ...) | `runtime/bare` core layer only | `ld.lld` with a linker script |
| `wasm32-wasip1`, `wasm32-wasip2` | the WASI runtime, wasi-libc | clang driver (which runs `wasm-ld`) |
| `wasm32-unknown-unknown` | core layer only | `wasm-ld`, a library module |

`//goc:ldflags` and `//goc:pkg-config` directives add libraries. A package's
`.s`/`.S` files are picked by file-name suffix, assembled, and linked to
implement `unsafe @asm` functions (`Spec33.3`). On macOS a `-debug` build also
runs `dsymutil`.

## 8. Tools in the same binary

| Command | Built on | Notes |
|---|---|---|
| `goc test`, `goc bench` (`testmode.goc`) | the full pipeline | Compiles the package as `main` with a generated `main` that registers every `TestX`/`BenchmarkX`/`ExampleX` with `testing.M` |
| `goc fmt` (`goc_format.goc`) | tokens and lines | gofmt's layout, one style, no options |
| `goc vet` (`goc_vet.goc`, `goc_vet_typed.goc`, `goc_vet_driver.goc`) | tokens; the checker | The syntactic checks of `go vet`'s default set, and checks of its own on the type-checked package ([`docs/vet.md`](../vet.md)) |
| `goc lsp` (`lsp*.goc`) | the checker, through a per-package index | Diagnostics, hover with borrow information, definition, references, rename, completion, semantic tokens, inlay hints, call and type hierarchy |
| `goc debug` (`debug_cmd.goc`) | `-debug` build | Runs under lldb with `runtime/goc_lldb.py` |
| `goc audit` | the checker | Lists every `unsafe(...)`, `unsafe func`, `@assume`, `@extern`, `@export`, `@trust` and `@contract` in a package |

`goc_format.goc` and `goc_vet.goc` are written in the subset of goc that is
also valid Go, so `scripts/fmt_check.sh` and `scripts/vet_check.sh` compile
them with Go and compare them with the real `gofmt` and `go vet` on Go's own
source tree.

## 9. Where to start reading

| To change… | Start in |
|---|---|
| Syntax | `token.goc`, `parser.goc`, `ast.goc`, then `goc_format.goc` |
| A typing rule | `sema.goc` (resolution), `sema_check.goc` (Go's static rules) |
| An ownership rule | `mir.goc` (what the event is), `borrow.goc` (what conflicts) |
| Generated code | `codegen.goc` (functions, statements, layouts), `codegen_expr.goc` (expressions and calls) |
| C/C++ import | `bridge/clang/goc_clang.cpp` (manifest), `cpp.goc` (reading it), `codegen_cpp.goc` |
| The LLVM pipeline | `bridge/llvm/llvm_bridge.cpp`; the parts of a build, `bridge/llvm/partition.cpp` |

After any compiler change, rebuild with `scripts/build_goc.sh`. Then run
`scripts/selfhost.sh` so the change also survives compiling itself.
