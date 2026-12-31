# goc

> **Language**: English | [中文](README.zh.md)

goc (short for goc-lang) is a systems programming language with Go-style syntax: Go's developer productivity, C/C++ ecosystem interoperability, and Rust-grade memory safety—with no garbage collector.
Source files use the `.goc` extension. The name comes from Go and C: inheriting Go's core syntax while bridging directly into the C/C++ ecosystem.

The `goc` compiler is written in goc itself (`compiler/`), generating native code, WebAssembly, and assembly via LLVM 22; `import Cpp` directly imports C/C++ headers through libclang.

## Project Status

goc is at **v0.1, a proof of concept**: the compiler builds itself and the standard library is in daily use, but the language and its APIs may still change between releases.

To find out whether the language is complete enough for real work, we build real applications with it, each in a field that asks something different of a language:

| Field | Project | What it puts to the test | Source |
|---|---|---|---|
| Graphical interfaces | **goc-ui** | A GUI toolkit with two levels: a low-level drawing and widget API, and a high-level one based on HTML and CSS. Its concept project, **goc-browser**, is a web browser that opens everyday sites such as GitHub and YouTube. By our own estimate it reaches 90+% of desktop Chrome in rendering static pages and in the completeness of its interface; scrolling and video still have some way to go. It is for the desktop only (macOS today), while Chrome's ecosystem covers mobile too | Coming soon |
| Office | **goc-office** | Documents, spreadsheets and presentations with real-time collaboration: general-purpose, everyday desktop software | Coming soon |
| Gateways | **goc-gateway** | An API gateway: how far performance goes in a classic network service. It uses less CPU per request than nginx and HAProxy in most of our benchmarks | Coming soon |
| Message queues | **goc-queue** | A distributed message queue with the features of Google Cloud Pub/Sub, for platforms with very many small tenants: every tenant gets its own queue and a fair share of deliveries, on top of raft replication | [qizhanchan/goc-queue](https://github.com/qizhanchan/goc-queue) |
| LLM inference | **goc-infer** | A flexible inference engine for large language models on Apple and NVIDIA GPUs, with an OpenAI-compatible server | [qizhanchan/goc-infer](https://github.com/qizhanchan/goc-infer) |
| Coding | **goc-code** | A desktop IDE: professional assistance for writing code, with completion, navigation, refactoring, debugging and Git | Coming soon |

## Origin and Acknowledgements

goc was originally built on top of the [Carbon Language](https://github.com/carbon-language/carbon-lang) toolchain:
the first compiler was a fork of the Carbon toolchain with a Go-syntax mode added to its lexer, parser, and semantic checker,
reusing its C++ interoperability (embedded Clang, template instantiation, overload resolution) as-is.
That compiler built the earliest self-hosted compiler, after which the goc compiler has been compiled by itself and no longer depends on Carbon.

This repository contains only the self-hosted compiler, runtime, and standard library, without any Carbon toolchain code; a few files originally written in that fork retain its license—see [NOTICE](NOTICE) for details.
We are grateful to the Carbon project; goc could not have started without its toolchain and design. goc is not affiliated with the Carbon project.

## Repository Layout

| Directory | Contents |
|---|---|
| [docs/arch/](docs/arch/README.md) | Architecture documentation: design philosophy, LLVM primer and the journey from the Carbon toolchain to self-hosting, compiler, runtime, C/C++ interop, and verification |
| [docs/spec/00-overview.md](docs/spec/00-overview.md) | Language specification overview, core design principles, and specification index (`Spec0`–`Spec34`) |
| [docs/std/00-overview.md](docs/std/00-overview.md) | Standard library engineering design, ownership/concurrency/async practices, and feedback to the language spec |
| [docs/migration/from-go.md](docs/migration/from-go.md) | Migrating from Go: the rewrites a port runs into, with the diagnostics you will see and what to write instead |
| [docs/STDCOV.md](docs/STDCOV.md) | Standard library API coverage statistics against the Go standard library |
| [compiler/](compiler/) | The `goc` compiler, written in goc: `build`, `run`, `test`, `bench`, `fmt`, `vet`, `debug`, `lsp` |
| [std/](std/) | Standard library, largely ported from the Go standard library |
| [runtime/](runtime/) | Runtime: `cabi/` is the C-ABI runtime in C++, `bare/` is the bare-metal core layer, `wasm/goc.mjs` loads WebAssembly programs in browsers or Node.js |
| [bridge/](bridge/) | C++ bridges for the compiler: `llvm/` (LLVM 22), `clang/` (`goc-clang`, parses C/C++ headers), `onnx/` |
| [bootstrap/](bootstrap/) | Bootstrap seed: the compiler's own LLVM IR (xz-compressed) to build the first compiler with clang when `goc` is not yet available |
| [examples/](examples/) | 23 progressive examples, from hello world to a `llama.cpp` inference server (OpenAI Responses API); see [examples/README.md](examples/README.md) |
| [bench/](bench/) | Benchmarks: goc, Go, and C/C++ implementations |
| [tests/](tests/) | Regression tests: `lang/`, `goc/` (including `spec/` indexed by spec section), diagnostics, debugging, LSP, `fmt`, `vet`, etc. |
| [scripts/](scripts/) | Build, self-hosting, regression, and comparison scripts |
| [tools/](tools/) | Classifier for how much of a C/C++ header can be safely imported under Spec32.2.2, plus the `stdcov` coverage tool |

## Installing

macOS 15 or newer on Apple silicon, with [Homebrew](https://brew.sh):

```bash
brew trust --formula qizhanchan/tap/goc   # recent versions of Homebrew load only what you trust
brew tap qizhanchan/tap
brew install qizhanchan/tap/goc
goc version
```

The archives on the [releases page](https://github.com/qizhanchan/goc/releases) also cover Linux x86-64; they need LLVM 22.

## Building

Requires macOS or Linux (arm64 or x86-64), LLVM 22 (Homebrew `llvm@22` on macOS, or specify via `GOC_LLVM_DIR` elsewhere), `pkg-config`, and `xz`.
Comparison scripts also require Go; WebAssembly targets require `wasi-libc`, `wasi-runtimes`, and `wasmtime`.

```bash
scripts/build_goc.sh        # Build runtime, LLVM bridge, bin/goc-clang, and bin/goc
scripts/selfhost.sh         # 3-stage self-hosting: stage2 and stage3 must be byte-for-byte identical, then run all regressions
scripts/check.sh            # while developing: the core checks now, the rest in the background (`gate` before merging)
```

On the first build when `bin/goc` does not exist yet, `build_goc.sh` compiles `bootstrap/seed.ll.xz` with clang into `bin/goc-seed`,
and uses it to compile `compiler/`. Subsequent builds use the existing `bin/goc` (or the compiler specified by `GOC_SEED`).
When the compiler source starts using syntax the seed cannot compile, run `scripts/update_seed.sh` to update the seed.

## Usage

```bash
bin/goc run main.goc                      # Compile and run (file or package directory)
bin/goc build -o hello main.goc           # Build binary; -O 0..3, -debug, -sanitize address, -emit-ir
bin/goc build ./...                       # Check every package below (no binaries); also several paths
bin/goc test -v std/strings               # Run TestX in *_test.goc, filter with -run
bin/goc bench std/strings                 # Run benchmarks
bin/goc fmt ./...                         # Format (-l to list only)
bin/goc vet ./...                         # Check common mistakes (docs/vet.md; -list, -json)
bin/goc debug examples/15-mathcalc       # Run in lldb with goc-aware variable formatting
bin/goc lsp                               # Language server
```

Each directory is a package. Multi-package programs place a `goc.mod` (`module example.com/app`) at the module root and import via `import "example.com/app/geom"`;
see `tests/modules/shapes`. Versions, `replace` and `goc.work` workspaces: [docs/modules.md](docs/modules.md).

Compiling to WebAssembly or assembly (`Spec33`):

```bash
bin/goc run -target wasm32-wasip1 examples/19-webassembly/wasi examples/19-webassembly/wasi/sample.txt
                                           # WASI 0.1, run with wasmtime
bin/goc build -target wasm32-wasip2 -o app.wasm main.goc            # WASI 0.2 component
bin/goc run examples/19-webassembly/module # Freestanding module (//goc:target wasm32-unknown-unknown), loaded by node
node runtime/wasm/goc.mjs app.wasm         # Run WASI 0.1 program in Node.js (or browser)
bin/goc build -S -o main.s main.goc        # Emit target assembly
bin/goc run examples/20-asm                # Package .s/.S files selected by filename suffix for unsafe @asm functions (Spec33.3)
```

On WebAssembly targets, `int` is 64-bit (matching Go's wasm) and pointers are 32-bit; WASI requires `wasi-libc` and `wasi-runtimes` (same-named Homebrew packages, or `$WASI_SYSROOT`),
and `scripts/build_cabi.sh` builds the WASI runtime when it finds the sysroot.

An example using `std`:

```go
package main

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

type User struct {
	Name string `json:"name"`
	Age  int    `json:"age"`
}

func main() {
	words := strings.Fields("the quick brown fox")
	sort.Strings(words[:]) // Fields returns an owned Vec[string]; [:] borrows it as a slice
	fmt.Println(strings.Join(words, ","))

	u := User{Name: "goc", Age: 1}
	b, _ := json.Marshal(&u) // Read-only parameters take *const T
	fmt.Println(string(b))
}
```

`std` usage is largely consistent with Go, with the main differences around ownership: return values are often `Vec[T]`, so pass `v[:]` to `[]T` parameters; read-only parameters take `&x`.
Each `std/<pkg>/example_test.goc` mirrors the adjacent Go `example_test.go` one-to-one and is the best reference;
see [docs/STDCOV.md](docs/STDCOV.md) for which APIs are implemented.

## Testing

```bash
scripts/goc_check.sh          # Full regression: demos vs Go, tests/, borrow checking, debugging, LSP, fmt, vet, etc.
scripts/spec_check.sh         # Spec-indexed conformance tests (fast subset of goc_check)
scripts/stdlib_check.sh       # Compare std package Example output, CPU, and RSS against Go
scripts/sanitize.sh           # Run demos, sqlite, and the compiler itself under ASan/UBSan/TSan
scripts/wasm_std_check.sh     # Run std package tests on wasm32-wasip1
scripts/linux/test.sh         # Build and run all of these on Linux, in a podman or docker container (needs nothing else)
```

`tests/lang/x.goc` must match `x.out`; `fail_x.goc` must report one error per line marked `// ERROR`.

## License

Apache License v2.0 with LLVM Exceptions; see [LICENSE](LICENSE). Code in `std` ported from Go retains Go's BSD license; see [std/LICENSE](std/LICENSE) and [NOTICE](NOTICE).
