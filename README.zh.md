# goc

> **Language**: [English](README.md) | 中文

goc（全称 goc-lang）是一门 Go 语法风格的系统语言：Go 的开发效率，C/C++ 的生态，Rust 级的内存安全，没有垃圾回收。
源文件后缀 `.goc`。名字取自 Go 和 C：继承 Go 的基础语法，打通 C/C++ 生态。

编译器 `goc` 用 goc 自己写成（`compiler/`），经 LLVM 22 生成本机代码、WebAssembly 和汇编；`import Cpp` 通过 libclang 直接导入 C/C++ 头文件。

## 项目状态

goc 目前处于 **v0.1，概念验证阶段**：编译器已经自举，标准库也在日常使用，但语言和 API 在版本之间仍可能调整。

一门语言是否完备，要靠真实的应用来检验。我们在几个对语言要求各不相同的领域里，用 goc 构建了这些项目：

| 领域 | 项目 | 验证什么 | 源码 |
|---|---|---|---|
| 图形界面 | **goc-ui** | GUI 工具库，提供两层接口：底层的绘制与控件 API，以及基于 HTML/CSS 的高层 API。其概念项目 **goc-browser** 是一个浏览器，能打开 GitHub、YouTube 等日常网站。按我们自己的评估，它在静态页面呈现和 UI 完备性上已达到桌面版 Chrome 的 90% 以上，滚动和视频播放仍在优化。目前只支持桌面端（现为 macOS），而 Chrome 的生态还包括移动端 | Coming soon |
| 办公 | **goc-office** | 文字、表格、演示，支持多人实时协作：验证日常桌面软件所需的通用性 | Coming soon |
| 网关 | **goc-gateway** | API 网关：验证经典网络服务能达到的极致性能。在我们的多数基准测试中，单个请求的 CPU 开销低于 nginx 和 HAProxy | Coming soon |
| 消息队列 | **goc-queue** | 分布式消息队列，功能参照 Google Cloud Pub/Sub，面向海量小租户的平台：每个租户有独立的队列，投递在租户间公平调度，数据经 raft 多副本复制 | [qizhanchan/goc-queue](https://github.com/qizhanchan/goc-queue) |
| 大模型推理 | **goc-infer** | 灵活的大语言模型推理引擎，支持 Apple 与 NVIDIA GPU，自带兼容 OpenAI 的服务 | [qizhanchan/goc-infer](https://github.com/qizhanchan/goc-infer) |
| 代码编程 | **goc-code** | 桌面 IDE：验证专业编码场景的辅助能力，包括补全、跳转、重构、调试和 Git | Coming soon |

## 来历与致谢

goc 最初是在 [Carbon Language](https://github.com/carbon-language/carbon-lang) 项目的工具链上构建的：
第一个编译器是 Carbon 工具链的分叉，在它的词法、语法分析和语义检查里加了 Go 语法的模式，
并原样复用了它的 C++ 互操作（内嵌 Clang、模板实例化、重载解析）。
这个编译器编译出了最早的自举编译器，此后 goc 编译器由自己编译，不再依赖 Carbon。

本仓库只包含自举编译器、运行时和标准库，不包含 Carbon 工具链的代码；少数最初写在那个分叉里的文件沿用其许可，
详见 [NOTICE](NOTICE)。感谢 Carbon 项目，goc 的起步离不开它的工具链和设计。goc 与 Carbon 项目没有隶属关系。

## 目录

| 目录 | 内容 |
|---|---|
| [docs/arch/](docs/arch/README.md) | 架构文档（英文）：设计哲学、LLVM 入门与从 Carbon 工具链到自举的历程、编译器、运行时、C/C++ 互操作、验证体系 |
| [docs/spec/00-overview.md](docs/spec/00-overview.zh.md) | 语言规范总览、核心设计原则与规范目录（`Spec0`–`Spec34`） |
| [docs/std/00-overview.md](docs/std/00-overview.zh.md) | 标准库工程设计、所有权/并发/异步实践与给规范的反馈 |
| [docs/migration/from-go.md](docs/migration/from-go.zh.md) | 从 Go 迁移：移植时常见的改写，附编译器的报错原文和改法 |
| [docs/STDCOV.md](docs/STDCOV.md) | 标准库对 Go 标准库的 API 覆盖率统计 |
| [compiler/](compiler/) | 编译器 `goc`，用 goc 写：build、run、test、bench、fmt、vet、debug、lsp |
| [std/](std/) | 标准库，大部分移植自 Go 标准库 |
| [runtime/](runtime/) | 运行时：`cabi/` 是 C++ 写的 C-ABI 运行时，`bare/` 是裸机核心层，`wasm/goc.mjs` 在浏览器或 Node.js 里加载 WebAssembly 程序 |
| [bridge/](bridge/) | 编译器用的 C++ 桥：`llvm/`（LLVM 22）、`clang/`（`goc-clang`，解析 C/C++ 头文件）、`onnx/` |
| [bootstrap/](bootstrap/) | 自举种子：编译器自身的 LLVM IR（xz 压缩），没有 goc 时用 clang 编出第一个编译器 |
| [examples/](examples/) | 由浅入深的 23 个例子，从 hello world 到 llama.cpp 推理服务器（OpenAI Responses API），见 [examples/README.md](examples/README.zh.md) |
| [bench/](bench/) | 基准：有 goc、Go、C/C++ 版本 |
| [tests/](tests/) | 回归测试：`lang/`、`goc/`（含按规范条款编号的 `spec/`）、诊断、调试、LSP、fmt、vet 等 |
| [scripts/](scripts/) | 构建、自举、回归和对比脚本 |
| [tools/](tools/) | 统计 C/C++ 头文件按 Spec32.2.2 能安全导入多少的分类器，以及 `stdcov` 覆盖率工具 |

## 安装

macOS 15 以上、Apple 芯片，用 [Homebrew](https://brew.sh/zh-cn/) 安装：

```bash
brew trust --formula qizhanchan/tap/goc   # 新版 Homebrew 只加载已信任的公式
brew tap qizhanchan/tap
brew install qizhanchan/tap/goc
goc version
```

[发布页](https://github.com/qizhanchan/goc/releases)的压缩包还支持 Linux x86-64，需要自行安装 LLVM 22。

## 构建

需要 macOS 或 Linux（arm64 或 x86-64）、LLVM 22（macOS 上是 Homebrew 的 `llvm@22`，其他位置用 `GOC_LLVM_DIR` 指定）、`pkg-config` 和 `xz`。
对比脚本还需要 Go；WebAssembly 目标需要 wasi-libc、wasi-runtimes 和 `wasmtime`。

```bash
scripts/build_goc.sh        # 构建运行时、LLVM 桥、bin/goc-clang 和 bin/goc
scripts/selfhost.sh         # 三阶段自举：stage2 与 stage3 必须逐字节相同，再跑全部回归
scripts/check.sh            # 开发中用：核心检查当场跑完，其余放后台（合并前用 `gate`）
```

第一次构建时还没有 `bin/goc`，`build_goc.sh` 先用 clang 把 `bootstrap/seed.ll.xz` 编成种子 `bin/goc-seed`，
再用它编译 `compiler/`。之后的构建用已有的 `bin/goc`（或 `GOC_SEED` 指定的编译器）。
编译器的源码开始用到种子编不了的写法时，用 `scripts/update_seed.sh` 更新种子。

## 使用

```bash
bin/goc run main.goc                      # 编译并运行，参数是文件或包目录
bin/goc build -o hello main.goc           # 生成二进制；-O 0..3、-debug、-sanitize address、-emit-ir
bin/goc build ./...                       # 检查下面所有的包（不生成二进制），也可以列出多个路径
bin/goc test -v std/strings               # 跑 *_test.goc 里的 TestX，-run 过滤
bin/goc bench std/strings                 # 跑基准
bin/goc fmt ./...                         # 格式化（-l 只列出）
bin/goc vet ./...                         # 检查常见错误（docs/vet.zh.md；-list、-json）
bin/goc debug examples/15-mathcalc       # 在 lldb 里运行，变量按 goc 的写法显示
bin/goc lsp                               # 语言服务器
```

一个目录是一个包。多个包的程序在模块根目录放 `goc.mod`（`module example.com/app`），用 `import "example.com/app/geom"` 引入，
见 `tests/modules/shapes`。版本、`replace` 与 `goc.work` 工作区见 [docs/modules.zh.md](docs/modules.zh.md)。

编译成 WebAssembly 或汇编（`Spec33`）：

```bash
bin/goc run -target wasm32-wasip1 examples/19-webassembly/wasi examples/19-webassembly/wasi/sample.txt
                                           # WASI 0.1，用 wasmtime 运行
bin/goc build -target wasm32-wasip2 -o app.wasm main.goc            # WASI 0.2 组件
bin/goc run examples/19-webassembly/module # 无 WASI 的模块（//goc:target wasm32-unknown-unknown），node 加载
node runtime/wasm/goc.mjs app.wasm         # 在 Node.js（或浏览器）里运行 WASI 0.1 程序
bin/goc build -S -o main.s main.goc        # 输出目标汇编
bin/goc run examples/20-asm                # 包里的 .s/.S 文件按文件名后缀挑选，实现 unsafe @asm 函数（Spec33.3）
```

WebAssembly 目标上 `int` 是 64 位（同 Go 的 wasm），指针 32 位；WASI 需要 wasi-libc 和 wasi-runtimes（Homebrew 的同名包，或 `$WASI_SYSROOT`），
`scripts/build_cabi.sh` 找到 sysroot 时构建 WASI 运行时。

一个用 std 的例子：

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
	sort.Strings(words[:]) // Fields 返回拥有所有权的 Vec[string]，[:] 借成切片
	fmt.Println(strings.Join(words, ","))

	u := User{Name: "goc", Age: 1}
	b, _ := json.Marshal(&u) // 只读参数是 *const T
	fmt.Println(string(b))
}
```

std 的写法和 Go 基本一致，区别主要在所有权：返回值常是 `Vec[T]`，传给 `[]T` 参数要写 `v[:]`；只读的参数取 `&x`。
每个 `std/<pkg>/example_test.goc` 和旁边 Go 的 `example_test.go` 写法一一对应，是最好的参考；
实现了哪些 API 见 [docs/STDCOV.md](docs/STDCOV.md)。

## 测试

```bash
scripts/goc_check.sh          # 回归：demo 对比 Go、tests/、借用检查、调试、LSP、fmt、vet 等
scripts/spec_check.sh         # 按规范条款编号的一致性测试（goc_check 的快速子集）
scripts/stdlib_check.sh       # std 各包 Example 的输出、CPU 和 RSS 与 Go 对比
scripts/sanitize.sh           # demo、sqlite 和编译器自身在 ASan/UBSan/TSan 下跑
scripts/wasm_std_check.sh     # std 各包的测试在 wasm32-wasip1 上跑一遍
scripts/linux/test.sh         # 在 podman 或 docker 的 Linux 容器里构建并跑以上检查（不需要装别的）
```

`tests/lang/x.goc` 的输出要和 `x.out` 一致；`fail_x.goc` 里每个标了 `// ERROR` 的行报一个错。

## 许可

Apache License v2.0 with LLVM Exceptions，见 [LICENSE](LICENSE)。std 中移植自 Go 的代码沿用 Go 的 BSD 许可，见 [std/LICENSE](std/LICENSE) 和 [NOTICE](NOTICE)。
