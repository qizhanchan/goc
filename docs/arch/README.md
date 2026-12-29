# goc architecture

This directory explains why goc is shaped the way it is and how its toolchain
is put together. It is descriptive, not normative: the language rules live in
[`docs/spec/`](../spec/00-overview.md) (`Spec0`–`Spec34`), and where the two
disagree the spec wins. The standard library's own engineering notes are in
[`docs/std/`](../std/00-overview.md).

| Document | What it covers |
|---|---|
| [01-design-philosophy.md](01-design-philosophy.md) | The goals, the order they give way in, the design principles, and the decisions that tested them |
| [02-from-llvm-to-self-hosting.md](02-from-llvm-to-self-hosting.md) | An LLVM primer (IR, SSA, passes, targets, with goc's own IR before and after optimization), then how the first compiler grew out of the LLVM-based Carbon toolchain and how goc became a compiler that builds itself |
| [03-compiler.md](03-compiler.md) | The self-hosted compiler: its pipeline, from source to LLVM IR to a linked binary, and the tools built on it |
| [04-runtime.md](04-runtime.md) | The runtime: value layouts, the C-ABI runtime library, threads, `async`, diagnostics, bare metal and WebAssembly |
| [05-c-cpp-interop.md](05-c-cpp-interop.md) | `import Cpp`: how C and C++ headers become goc declarations, and where the safety line is drawn |
| [06-verification.md](06-verification.md) | How the toolchain is checked: self-host fixed point, regression suites, sanitizers, comparisons with Go and C |
| [07-allocator.md](07-allocator.md) | The small-object allocator: what it promises, how idle threads give memory back, what was measured and what was dropped |

Read 01 and 02 first. Readers new to LLVM should start with section 1 of 02,
which the other pages build on. 03–07 are reference material for working on
the toolchain.

A note on names. The language was called *golike* for its first day and
*gulang* (files ending in `.gu`, compiler `guc`) until it was renamed to goc
for its open-source release. Old names appear in this directory only where
the history needs them.
