# 例子

> **Language**: [English](README.md) | 中文

由浅入深的 23 个例子：从 hello world 到用 llama.cpp 做大模型推理的服务器。先按 [README](../README.zh.md) 构建 `bin/goc`，
然后在仓库根目录运行，例如 `bin/goc run examples/01-hello`。

每个例子开头的注释说明它演示什么、和 Go 的写法有什么不同。带 `main.go` 的，是同一个程序的 Go 版本，两边输出逐字一致；
带 `want.out` 的，是程序应有的输出。`scripts/goc_check.sh` 逐个核对。

## 基础

| 例子 | 内容 |
|---|---|
| [01-hello](01-hello) | 第一个程序 |
| [02-basics](02-basics) | 函数、递归、`if`、三种 `for`、`var`/`:=`、64 位整数（对照 `main.go`） |
| [03-structs](03-structs) | 结构体、值接收者和指针接收者、复合字面量、类型转换（对照 `main.go`） |
| [04-collections](04-collections) | 切片和 map、闭包、`switch`、`defer`（对照 `main.go`） |
| [05-errors](05-errors) | `error`、`%w` 包装、`errors.Is`/`errors.As`、自定义错误；可选类型 `?T` 和 `??` |
| [06-types](06-types) | 接口（改动接收者的方法标 `*`）、带载荷的枚举、泛型函数和泛型类型 |
| [07-ownership](07-ownership) | 所有权与借用：`move`、`*T`/`*const T`、`[]T`/`[]const T`、`Box`；[rejected/](07-ownership/rejected) 是编译器拒绝的写法 |
| [08-packages](08-packages) | 模块（`goc.mod`）、多个包、`*_test.goc` 里的测试和基准（`goc test`、`goc bench`） |
| [09-stdlib](09-stdlib) | 标准库一览：`strings`、`sort`、`encoding/json`、`regexp`、`time` |

## 并发

| 例子 | 内容 |
|---|---|
| [10-pipeline](10-pipeline) | 线程和队列组成的流水线（对照用 goroutine、channel、select 写的 `main.go`） |
| [11-async](11-async) | `async`/`await`、执行器 `std/exec`：并发任务、`Join`、`Sleep`、把阻塞调用 `Offload` 到别的线程 |

## 程序

| 例子 | 内容 |
|---|---|
| [12-lrucache](12-lrucache) | LRU 缓存：Go 里互相指来指去的节点，改成下标（对照 `main.go`） |
| [13-orders](13-orders) | 订单服务的业务逻辑：可选字段 `?T`、枚举状态、JSON 标签、就地修改 map 元素（对照 `main.go`） |
| [14-webserver](14-webserver) | 手写的 HTTP 服务：`net` 加工作线程和队列，路由表、原子计数、线程间共享的只读状态（对照 `main.go`） |

## C/C++ 生态

| 例子 | 内容 |
|---|---|
| [15-mathcalc](15-mathcalc) | 数值计算，矩阵运算通过 `import Cpp` 调用 CBLAS（对照 `main.go`） |
| [16-sqlite](16-sqlite) | 直接调用 sqlite3 的 C API：契约（`unsafe @contract`）给 C 指针定类型 |
| [17-rocksdb](17-rocksdb) | 通过 C++ API 使用 RocksDB：goc 的结构体实现 C++ 的比较器接口 |
| [18-onnx](18-onnx) | 通过 C++ API 调用 ONNX Runtime 做推理 |

## 目标平台

| 例子 | 内容 |
|---|---|
| [19-webassembly](19-webassembly) | `wasi/`：WASI 程序，用 wasmtime 运行；`module/`：给浏览器或 Node.js 的模块，和宿主互相调用 |
| [20-asm](20-asm) | 包里的汇编函数（`unsafe @asm`），按文件名后缀挑选目标平台的实现 |
| [21-cortexm](21-cortexm) | 裸机程序，Cortex-M3，在 QEMU 上运行 |

## 综合

| 例子 | 内容 |
|---|---|
| [22-shop](22-shop) | 一个完整的后端服务：异步 HTTP，每核一个事件循环，MySQL 加 Redis 缓存，带端到端测试 |
| [23-llama-server](23-llama-server) | 大模型推理服务器：llama.cpp 做推理，提供 OpenAI Responses API（含流式），OpenAI SDK 可以直接连 |

需要第三方库或工具的例子（15–19、21–23）在开头的注释或 README 里写了依赖；没装时 `goc_check.sh` 跳过它们。
