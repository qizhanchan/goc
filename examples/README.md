# Examples

> **Language**: English | [中文](README.zh.md)

23 progressive examples, from hello world to a large language model inference server powered by llama.cpp. First build `bin/goc` following [README](../README.md),
then run from the repository root, for example `bin/goc run examples/01-hello`.

Comments at the top of each example explain what it demonstrates and how it differs from Go. Examples with a `main.go` are Go versions of the same program with byte-for-byte identical output;
examples with a `want.out` specify the expected output. `scripts/goc_check.sh` checks them one by one.

## Basics

| Example | Description |
|---|---|
| [01-hello](01-hello) | First program |
| [02-basics](02-basics) | Functions, recursion, `if`, three forms of `for`, `var`/`:=`, 64-bit integers (with `main.go` for comparison) |
| [03-structs](03-structs) | Structs, value receivers and pointer receivers, composite literals, type conversions (with `main.go` for comparison) |
| [04-collections](04-collections) | Slices and maps, closures, `switch`, `defer` (with `main.go` for comparison) |
| [05-errors](05-errors) | `error`, `%w` wrapping, `errors.Is`/`errors.As`, custom errors; optional type `?T` and `??` |
| [06-types](06-types) | Interfaces (methods mutating the receiver are marked `*`), enums with payloads, generic functions and generic types |
| [07-ownership](07-ownership) | Ownership and borrowing: `move`, `*T`/`*const T`, `[]T`/`[]const T`, `Box`; [rejected/](07-ownership/rejected) contains patterns rejected by the compiler |
| [08-packages](08-packages) | Modules (`goc.mod`), multiple packages, tests and benchmarks in `*_test.goc` (`goc test`, `goc bench`) |
| [09-stdlib](09-stdlib) | Standard library tour: `strings`, `sort`, `encoding/json`, `regexp`, `time` |

## Concurrency

| Example | Description |
|---|---|
| [10-pipeline](10-pipeline) | Pipeline built from threads and queues (compared against `main.go` using goroutines, channels, and select) |
| [11-async](11-async) | `async`/`await`, executor `std/exec`: concurrent tasks, `Join`, `Sleep`, `Offload`ing blocking calls to other threads |

## Programs

| Example | Description |
|---|---|
| [12-lrucache](12-lrucache) | LRU cache: nodes pointing to each other in Go converted to array indices (with `main.go` for comparison) |
| [13-orders](13-orders) | Order service business logic: optional fields `?T`, enum states, JSON tags, in-place mutation of map elements (with `main.go` for comparison) |
| [14-webserver](14-webserver) | Hand-written HTTP server: `net` with worker threads and queues, routing table, atomic counters, read-only state shared across threads (with `main.go` for comparison) |

## C/C++ Interop

| Example | Description |
|---|---|
| [15-mathcalc](15-mathcalc) | Numerical computing, matrix operations calling CBLAS via `import Cpp` (with `main.go` for comparison) |
| [16-sqlite](16-sqlite) | Calling the sqlite3 C API directly: contracts (`unsafe @contract`) to type C pointers |
| [17-rocksdb](17-rocksdb) | Using RocksDB via its C++ API: goc struct implementing a C++ comparator interface |
| [18-onnx](18-onnx) | Calling ONNX Runtime via its C++ API for inference |

## Target Platforms

| Example | Description |
|---|---|
| [19-webassembly](19-webassembly) | `wasi/`: WASI program run with wasmtime; `module/`: module for browsers or Node.js with bidirectional host calls |
| [20-asm](20-asm) | Assembly functions in packages (`unsafe @asm`), selecting target-platform implementations by filename suffix |
| [21-cortexm](21-cortexm) | Bare-metal program, Cortex-M3, running on QEMU |

## Full Applications

| Example | Description |
|---|---|
| [22-shop](22-shop) | A complete backend service: async HTTP, one event loop per core, MySQL plus Redis cache, with end-to-end tests |
| [23-llama-server](23-llama-server) | LLM inference server: inference via llama.cpp, serving the OpenAI Responses API (including streaming), compatible directly with the OpenAI SDK |

Examples requiring third-party libraries or tools (15–19, 21–23) list their dependencies in the header comments or README; `goc_check.sh` skips them when those dependencies are not installed.
