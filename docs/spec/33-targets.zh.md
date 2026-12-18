# Spec33. 编译目标、WebAssembly 与汇编

一个程序为一个**目标**编译。目标是一个三元组，用 `//goc:target` 或 `-target` 指定，不指定时是宿主（运行 `goc` 的机器）。目标决定三件事：指针和 `int` 的宽度，构建标记，以及链接哪一层运行时。

本篇规定：

- 有哪些目标；
- WebAssembly 目标的规则：入口、导入和导出、WASI 上的运行时、panic 与退出码、单线程；
- 汇编：`-S` 输出，以及包里的 `.s`、`.S` 文件。

目标是工具链的选择，不改变语言。同一份源码在不同目标上的差别只有四处，都在下文列出：

- 指针和 `uintptr` 的宽度，以及 32 位裸机目标上 `int` 的宽度（1.1）；
- 构建标记（1.3）；
- 运行时有没有某项系统能力（2.3、2.5）；
- `import Cpp`（6）。

## 1. 目标

### 1.1 目标三元组

| 目标 | 规范形式与别名 | 运行时（2.1） | 指针 | `int` |
|---|---|---|---|---|
| 宿主 | 不写 | 全部三层 | 64 位 | 64 位 |
| 裸机 | `thumbv7m-none-eabi` 等无操作系统的三元组（`Spec0.5.5`） | 核心层 | 随架构 | 同指针 |
| WebAssembly，无宿主接口 | `wasm32-unknown-unknown`；别名 `wasm32`、`wasm32-none`、`wasm32-unknown-none` | 核心层 | 32 位 | 64 位 |
| WASI 0.1 | `wasm32-unknown-wasip1`；别名 `wasm32-wasi`、`wasm32-wasip1`、`wasm32-unknown-wasi` | 全部三层，单线程（2.3、2.5） | 32 位 | 64 位 |
| WASI 0.2 | `wasm32-unknown-wasip2`；别名 `wasm32-wasip2` | 全部三层，单线程，有套接字（2.3、2.5） | 32 位 | 64 位 |

- 宿主是 64 位的 macOS（arm64）或 Linux（arm64、amd64）。
- 别名先换成规范形式，再比较、使用。诊断里出现的都是规范形式。
- 以下目标是编译错误，消息说明原因：
  - 宿主以外的有操作系统的三元组，即交叉编译到别的 Linux、macOS、Windows；
  - `wasm64-*`（memory64）；
  - WASI 0.3（`wasm32-wasip3`）；
  - 其他 `wasm32-*`。

  这些后来可能支持的目标见 6。
- **`int` 的宽度**（`Spec4.1.1`）：
  - `int`、`uint` 在宿主和 WebAssembly 上都是 64 位，和 Go 的 `wasm` 移植相同；在 32 位裸机目标上和指针一样宽。
  - `len`、`cap` 的结果、下标，以及 `string`、切片、`Vec` 里的长度字段都是 `int`。所以同一个程序的整数运算、常量是否溢出，在宿主和 WebAssembly 上结果相同。
  - `error` 句柄和 `int` 一样宽。
- **指针宽度**：`uintptr` 和指针一样宽，`wasm32` 上是 32 位。`unsafe.Sizeof(uintptr(0))` 是 4。
- **布局**：头部按 C 的规则排布：指针在前，`int` 在后，对齐取两者中较大的。`wasm32` 上的大小如下：
  - `string` 是 `{ptr, ptr, int}`，占 16 字节；
  - 切片是 `{ptr, int}`，占 16 字节；
  - `Vec` 是 `{ptr, int, int}`，占 24 字节。

  宿主上分别是 24、16、24 字节。
- **大小超出线性内存**：`wasm32` 的线性内存至多 4 GiB，`int` 却能表示更大的值。一次分配的大小超出 C 的 `size_t` 时 panic，消息是 "allocation size out of range"，不会截断成小的分配。
- **常量**：无类型常量按 `Spec4` 精确求值。它被赋给 `int`，或和 `int` 的操作数一起运算时，必须能用目标宽度的 `int` 表示，否则是编译错误（32 位裸机目标上 `fmt.Println(1 << 40)` 是编译错误）。
  - `math.MaxInt`、`math.MinInt`、`math.MaxUint`、`bits.UintSize` 都按目标取值。
  - 要写与宽度无关的最大 `int`，用 `math.MaxInt` 或 `int(^uint(0) >> 1)`。

### 1.2 指定目标

- 主包的文件头可以写 `//goc:target 三元组`（`Spec3.2.2`）。别的包里写这条指令是编译错误。
- `goc build`、`goc run`、`goc test` 接受 `-target 三元组`，它作用于整个构建。
- 两者都写时，规范形式必须相同，否则是编译错误。命令行不能悄悄覆盖源码里写定的目标，源码也不能覆盖命令行。
- 目标在加载包之前确定：文件的选择（1.3）、类型的宽度（1.1）、`meta.OS` 和 `meta.Arch` 的值都由它决定。

### 1.3 构建标记

目标给出的预定义标记（`Spec3.2.3`）：

| 目标 | 架构标记 | 操作系统标记 | 另加 |
|---|---|---|---|
| `wasm32-unknown-unknown` | `wasm` | `none` | — |
| `wasm32-unknown-wasip1` | `wasm` | `wasip1` | `wasi` |
| `wasm32-unknown-wasip2` | `wasm` | `wasip2` | `wasi` |

- `wasi` 和 `unix` 一样，只能写在 `//goc:build` 里，不是文件名后缀。`x_wasi.goc` 不受约束；`x_wasip1.goc`、`x_wasm.goc` 受约束。
- `meta.Arch` 是 `"wasm"`；`meta.OS` 是 `"none"`、`"wasip1"` 或 `"wasip2"`。
- WASI 目标不带 `unix` 标记。WASI 没有进程、信号、用户，接口也不是 POSIX；它的 libc 是 POSIX 的一个子集（2.3）。

## 2. WebAssembly

### 2.1 运行时的分层

标准库的三层（[`docs/std/00-overview.md`](../std/00-overview.zh.md)）在各目标上是这样：

- **`wasm32-unknown-unknown`**：只有核心层，和裸机一样。
  - 没有堆分配，所以不能用 `Vec`、`Box`、`map`、`string` 拼接、堆上的 `error`；用到它们是链接错误。
  - 也没有系统层。
  - 宿主的能力只能经导入取得（3.4）。
- **WASI 0.1、0.2**：三层都有，系统层建立在 wasi-libc 之上。没有的能力在运行时报错，不在编译时报错：
  - 调用对应的函数时返回错误，或者 panic（2.3、2.5）；
  - 包照常编译，所以可移植的代码不需要按目标挑文件。

### 2.2 `wasm32-unknown-unknown`

- **输出**：一个模块，没有 WASI 导入。它导出：
  - `memory`；
  - `_start`；
  - 所有 `unsafe @export` 的函数（3.4）；
  - `goc_panic_message`、`goc_panic_message_len`。
- **初始化**：`_start` 执行包的初始化和 `main`。宿主必须先调用 `_start`，再调用别的导出函数。`main` 可以是空的。
- **panic**：
  1. 消息写进模块内的缓冲；
  2. 执行 `unreachable`，宿主收到一个陷阱（JavaScript 里是 `WebAssembly.RuntimeError`）；
  3. 宿主随后可以读消息：内存中从 `goc_panic_message()` 开始的 `goc_panic_message_len()` 个字节，UTF-8 编码。

  陷阱之后模块不能再用：再调用它的导出函数，行为未定义。
- **`os.Exit`**：不存在，因为这个目标没有系统层。

### 2.3 WASI

- **入口**：
  - 编译器把 `main` 包的入口命名为 `__main_argc_argv`。
  - wasi-libc 的 `_start` 依次准备参数和环境、执行 C++ 静态构造、调用这个入口。
  - 程序是 WASI 的"命令"（command）：`_start` 返回或 `proc_exit` 之后，实例不再使用。
- **WASI 0.2**：链接出的是一个组件（component），不是核心模块。
- **文件系统**：
  - 程序只能看到宿主预先打开（preopen）的目录。
  - 路径在这些目录之外时，操作返回权限错误（`os.ErrPermission`）。
- **错误号**：`syscall.Errno` 和 `os` 包看到的错误号换算成 Linux 的编号。可移植的代码按 `os.ErrNotExist` 等判断，不依赖编号。
- **标准输出**：和宿主相同，`fmt` 与 `os.Stdout()` 的输出保持次序。测试里 `Example` 的输出由运行时收集（WASI 没有 `dup2`），不经文件描述符。
- **套接字**：
  - WASI 0.1 没有套接字。`net` 包的监听、拨号、地址解析都返回错误。
  - WASI 0.2 有 TCP、UDP 和域名解析，能用到什么由宿主授予。
- **没有的能力**：进程、信号、用户和组、网络接口列表。

  | 调用 | 结果 |
  |---|---|
  | `os/exec`、`exec` 启动进程 | 错误："not supported on WASI" |
  | `os.Getuid` 等 | 返回 Go 的 wasip1 移植用的固定值 |
  | `os.Chown`、`os.Getppid`、`os/user` 的查询等 | 错误：`ENOSYS` |

- **异步**：
  - `eventloop`、`async`/`await` 的事件循环建在 WASI 的 `poll_oneoff` 上。可等待的有：
    - 定时器；
    - 标准输入输出；
    - WASI 0.2 上的套接字。
  - 事件循环在没有任何可等待的事情时仍然等待，就是死锁。这时 panic，消息以 "all threads are asleep - deadlock!" 开头。

### 2.4 链接

- 模块的栈放在线性内存的开头（stack-first），大小 8 MiB。
  - 栈溢出时越过线性内存的下界，引发陷阱，不会覆盖静态数据。
  - `goc run`、`goc test` 运行 WASI 程序时，把执行引擎的原生栈也设为 8 MiB。
- 未引用的函数和数据在链接时去掉。
- 非调试构建去掉调试信息。
- 链接器的警告按错误处理。例如两处声明给同一个导入写了不同的签名，是链接错误，不是运行时的陷阱。

### 2.5 单线程与其他限制

- **线程**：WebAssembly 目标上，一个程序只有一个线程。
  - `thread.Spawn`、`thread.Scope` 里启动线程时 panic，消息含 "a wasm32 program has no other threads"。
  - `thread.OnStack(n, f)` 在当前线程上调用 `f`；`n` 超过 8 MiB 时 panic。
  - 锁、原子操作、`sync` 包照常可用。锁和条件变量在没有超时的情况下等待别的线程，就是死锁，这时 panic（同 2.3 的消息）。
  - `time.Sleep` 照常可用。`time.Timer`、`time.Ticker`、`time.AfterFunc` 和 `context` 的截止时间要一个计时线程，v0.1 在 WebAssembly 上启动它时 panic（同上）；等待定时用 `time.Sleep` 或事件循环（2.3）。
- **测试**：`goc test` 在宿主上把每个测试函数放在单独的线程上运行，`t.FailNow`、`t.SkipNow` 停下那个线程。WebAssembly 上测试函数在唯一的线程上运行，`FailNow`、`SkipNow` 用 `longjmp` 回到测试的运行者，被跳过的帧不再执行（同宿主上停下的线程）。`longjmp` 由 WebAssembly 的异常处理实现，所以测试程序要求运行时支持它（wasmtime、Node.js 22 以上都支持）；普通程序不用异常处理。
- **剖析**：`prof` 的 CPU 剖析和堆剖析返回错误："not supported on WebAssembly"。
- **sanitizer**：`-sanitize` 只用于宿主构建，用在 WebAssembly 目标上是命令行错误。

## 3. 汇编

### 3.1 `-S`：输出目标汇编

- `goc build -S` 输出目标的汇编文本，不链接。
  - 有 `-o` 时写到那个文件，否则写到标准输出。
  - 和 `-emit-ir` 同时给出时，`-emit-ir` 优先。
- 输出和目标文件出自同一次编译、同一组优化选项。
- WebAssembly 目标上，输出是 LLVM 的 WebAssembly 汇编文本（`.s`），不是 WAT。

### 3.2 包里的汇编文件

- 包目录里扩展名为 `.s`（不经预处理）或 `.S`（先经 C 预处理器）的文件，是这个包的汇编源文件。
- **文件选择**：
  - 文件名后缀的约束和 `.goc` 文件相同（`Spec3.2.3`）：`add_arm64.s` 只用于 arm64，`add_wasm.s` 只用于 `wasm`。
  - 汇编文件里不能写 `//goc:build`，只能靠文件名选择。
  - 单文件的包（`goc run x.goc`）没有汇编文件。
- **汇编方式**：
  - 选中的文件用 Clang 为目标三元组汇编。宿主构建时是宿主的三元组。
  - `-I 包目录` 让 `.S` 能 `#include` 包里的头文件。
  - 汇编出的目标文件和程序一起链接。
  - `.S` 另外得到 `-D GOC_PKG=…` 和工具链头文件 `goc_asm.h` 所在的目录（3.3.4）。
- **从 goc 调用**，两种方式：
  - `unsafe @asm` 声明一个本包的汇编函数（3.3）。符号由包和函数名决定，不和别的包冲突，编译器在链接前核对它有定义。包自己的汇编例程用这种。
  - `unsafe @extern("sym")`（`Spec30`）绑定一个链接符号。例程也要被 C 代码按名字调用、或者名字由外部规定时用这种。编译器不核对汇编里有没有这个符号。
  - 两种都不核对汇编例程的签名，由声明的担保负责。
  - 例程不必另外打包成 C 库再用 `//goc:libpath` 链接。

### 3.2a 包内的 C 与 Objective-C 文件

- 包目录中扩展名为 `.c`（C）或 `.m`（Objective-C）的文件是该包的 C 源文件。按文件名选择，规则与汇编文件相同（3.2）：`view_darwin.m` 只在 darwin 上使用。单文件包没有这类文件。
- **如何编译**：由 Clang 按目标三元组编译（`-x c`；`.m` 为 `-x objective-c -fobjc-arc`），优化级别与本次构建相同，调试构建加 `-g`；带 `-I <包目录>`、本包自己的 `//goc:cflags`（带 OS 的行如 `//goc:cflags darwin -DX` 只在该 OS 上生效）和 `//goc:pkg-config` 的参数。目标文件与程序一起链接；它们需要的框架和库由 `//goc:ldflags` 给出。
- **从 goc 调用**：经包内的头文件 `import Cpp library "x.h"`（`Spec32`）：头文件声明函数，`.c` / `.m` 文件定义它们。C 回调 goc 用 `unsafe @export`（`Spec31`）。
- 这些代码是 C：goc 的安全保证止于头文件的签名，与任何 C 库相同（`Spec32.2.15`）。

### 3.3 汇编函数：`@asm`

#### 3.3.1 语法和位置

```
AsmDecl = "unsafe" "@" "asm" [ "unsafe" ] "func" identifier Signature .
```

- `@asm` 不带参数。不带 `unsafe` 的 `@asm` 是编译错误。
- 位置、签名、借用和调用安全的规则都和 `@extern` 相同：
  - 只能用在包级的函数声明上；没有函数体、接收者、类型参数、变参，没有 `move` 参数（`Spec30.3.1`）；
  - 参数和结果只能用 `Spec30.3.2` 的类型，按 C 调用约定传递；`wasm32` 上 `int`、`uint` 在边界上转换（3.4）；
  - 借用的假设和结果的来源同 `Spec30.3.3`、`Spec30.3.4`；
  - 签名含 `unsafe.Ptr[T]` 时必须写 `unsafe func`，调用是否安全同 `Spec30.3.5`。
- 一个声明不能同时有 `@asm` 和 `@extern`、`@runtime`。

第一个 `unsafe` 属于属性：声明的人担保 3.3.5 的断言。第二个 `unsafe` 属于函数：调用的人要守约定。

#### 3.3.2 符号

包 `P` 里的 `unsafe @asm func f` 绑定的符号是

```
goc_asm_ + 编码(P 的路径) + __ + f
```

- **包的路径**：
  - 被导入的包：它的导入路径（标准库的包是 `crypto/sha256` 这样的路径）；
  - 主包：它在标准库或模块（`goc.mod`）里的路径；不在两者之内时是 `main`；
  - 包内测试把被测的包编译成测试程序的主包，路径仍是被测包的路径，所以构建和测试用同一个符号。
- **编码**：ASCII 字母和数字原样保留，其余每个字节写成 `_` 加两位大写十六进制。`/` 是 `_2F`，`.` 是 `_2E`，`-` 是 `_2D`，`_` 是 `_5F`。
- **例子**：

  | 包的路径 | 函数 | 符号 |
  |---|---|---|
  | `main` | `add` | `goc_asm_main__add` |
  | `crypto/sha256` | `block` | `goc_asm_crypto_2Fsha256__block` |
  | `example.com/vec_ops` | `dot` | `goc_asm_example_2Ecom_2Fvec_5Fops__dot` |

- 编码后的路径里每个 `_` 后面都跟着两位十六进制数，不含 `__`；所以符号里第一个 `__` 把路径和函数名分开，不同的（包, 函数）得到不同的符号。
- 符号以 `goc_` 开头：`@extern` 不能绑定它（`Spec30.3.1`），`@export` 不能用它（`Spec31.1.4`），也不会和 C 的名字冲突。
- 这是汇编层面的名字。Mach-O（macOS）上照平台规则在前面加 `_`，`goc_asm.h` 的宏会处理（3.3.4）。

#### 3.3.3 核对

链接之前，编译器对每个包核对它选中的汇编文件（3.2）汇编出的目标文件：

1. 本包的每个 `@asm` 函数，其符号必须由**本包**的某个汇编文件定义为全局符号。
   - 不论这个函数有没有被调用。
   - 没有定义时是编译错误，位置是那条声明，消息给出目标的架构和本包选中的汇编文件（一个都没有时说没有）。
2. 本包的汇编文件定义的、以 `goc_asm_` 开头的全局符号，必须是本包某个 `@asm` 函数的符号。
   - 所以 `GOC_FUNC(ad)` 这样的笔误、定义别的包的符号，都是编译错误，不会留到链接或运行时。
   - 不以 `goc_asm_` 开头的全局符号不受这一条约束（`@extern` 绑定的例程照常可用）。

只编译不链接的模式（`-S`、`-emit-ir`）不汇编，也不核对。

单文件的包没有汇编文件，所以里面的 `@asm` 声明总是违反第 1 条。

#### 3.3.4 `goc_asm.h`

`.S` 文件可以 `#include "goc_asm.h"`。编译器为 `.S` 定义宏 `GOC_PKG`，值是本包编码后的路径（3.3.2），头文件据此提供：

| 宏 | 展开 |
|---|---|
| `GOC_SYM(f)` | 本包 `@asm` 函数 `f` 的符号，Mach-O 上带 `_` 前缀。也用来在汇编里调用本包的另一个 `@asm` 函数 |
| `GOC_FUNC(f)` | 函数的开头：`.text`；对齐（WebAssembly 以外 16 字节）；`.globl`；ELF 和 WebAssembly 上 `.type …,@function`；标号 |
| `GOC_END(f)` | 函数的结尾：ELF 上 `.size`，WebAssembly 上 `end_function`，Mach-O 上为空 |
| `GOC_LOCAL(x)` | 汇编器自用的标号：Mach-O 上 `Lx`，其他 `.Lx`。放在函数旁边、用 `adr` 取址的常量表用它，不进符号表 |

- WebAssembly 的 `.functype` 由作者写在 `GOC_FUNC` 之后，名字写 `GOC_SYM(f)`。
- 不经预处理的 `.s` 没有这些宏，直接写 3.3.2 的符号。Mach-O 上的 `_` 前缀也要自己写。
- 汇编文件只按文件名选择（3.2），所以 `_arm64.S` 在所有 arm64 目标上都被汇编。可选的指令（AES、SHA-2、CRC32 等）由汇编文件用 `.arch_extension` 打开，运行时是否可用由调用的一方检查（3.3.6）。

#### 3.3.5 担保的范围

`unsafe @asm` 声明等于作者断言：在每个选中了这条声明的目标上，本包的汇编文件按 C 调用约定实现了这个函数，参数和结果与 `Spec30.3.2` 的映射一致，并满足 `Spec30.3.6` 的第 2、3 条。第 1 条（符号存在）由 3.3.3 核对，不必担保。

断言不成立时行为未定义。

#### 3.3.6 按目标选择、纯 goc 的回退

`@asm` 声明和汇编文件一样按目标选择。有汇编的架构用汇编，其余的用 goc 写的同名函数：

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

GOC_FUNC(sum)            // x0 = 指针，x1 = 长度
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

处理器的可选指令要在运行时检查时，`@asm` 函数照常声明，调用前检查特性，没有时走 goc 的版本。标准库的特性在 `internal/cpu`（只有标准库能导入）：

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

#### 3.3.7 审核

`goc audit` 和 `@extern` 一起列出 `@asm` 声明及其符号（`Spec30.3.7`）。

### 3.4 WebAssembly 的导入和导出

- **导入**：`@extern` 带两个参数时，导入宿主的一个函数：

  ```
  ExternDecl = "unsafe" "@" "extern" "(" string_lit [ "," string_lit ] ")" [ "unsafe" ] "func" identifier Signature .
  ```

  - `unsafe @extern("env", "report")` 从模块 `env` 导入名为 `report` 的函数。
  - 目标不是 WebAssembly 时，两参数的形式是编译错误。
  - 模块名和函数名都不能为空，只能由字母、数字、`_`、`-`、`.`、`$` 组成。
  - 签名的规则同 `Spec30.3.2`。`[]T` 展开成指针和 32 位长度，两者都是线性内存里的值。
  - 同一个程序里，两处声明可以导入同一个函数，签名必须相同（2.4）。
  - 一个参数的 `@extern("sym")` 照常绑定链接符号。WASI 目标上它可以是 wasi-libc 的函数，也可以是包里汇编文件（3.2）定义的符号。
- **导出**：`unsafe @export("sym")`（`Spec31.1.4`）在 WebAssembly 目标上把函数以名字 `sym` 导出。导出的函数按 C 调用约定，签名的规则同 `Spec31.1.4`。
- **C 边界上的 `int`**：`Spec30.3.2` 把 `int`、`uint` 对应到 C 的 `intptr_t`、`size_t`，切片的长度也是 `size_t`。`wasm32` 上这些 C 类型是 32 位，`int` 是 64 位，编译器在边界上转换：
  - **调用 `@extern` 函数**：`int`、`uint` 实参和切片长度取低 32 位传给 C。超出 32 位的值由 `@extern` 的担保负责（`Spec30.3.6`）。
  - **`@extern` 的结果**：`int` 按符号扩展成 64 位，`uint` 按零扩展。
  - **`@export` 和 `unsafe.FuncOf` 的入口**：反过来转换，参数扩展，`int`、`uint` 结果取低 32 位。

  所以 JavaScript 看到的 `int` 参数和结果是 `number`，不是 `BigInt`。`int64`、`uint64` 照原样是 64 位，在 JavaScript 里是 `BigInt`。

### 3.5 示例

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

汇编例程：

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

## 4. 运行与测试

- **运行命令**：`goc run` 和 `goc test` 用目标的运行命令执行构建出的程序，依次是：
  1. 主包的 `//goc:runner 命令`（`Spec3.2.2`），把程序的路径作为最后一个参数加上。命令里以 `./`、`../` 开头的词相对主包的目录，所以 `//goc:runner node ./run.mjs` 在任何工作目录下都指同一个文件；
  2. WASI 目标：`wasmtime`（在 `$PATH` 上找），并给出下面几项授权：
     - 当前目录以 `.` 预先打开；
     - 系统临时目录以 `/tmp` 预先打开，`TMPDIR=/tmp`；
     - 宿主的时区数据库（有的话）以 `/usr/share/zoneinfo` 预先打开，供 `time.LoadLocation` 使用。没有 `/etc/localtime`，所以 `TZ` 没有设定时 `time.Local` 是 UTC（同 Go 的 wasip1 移植）；
     - 继承环境变量。

     WASI 0.2 上另外授予网络和域名解析。
  3. 宿主：直接执行。
- `wasm32-unknown-unknown` 和裸机目标没有默认的运行命令，没有 `//goc:runner` 时报错。
- **浏览器和 Node.js**：工具链附带 `runtime/wasm/goc.mjs`，不依赖别的包。它提供：
  - **`wasm32-unknown-unknown` 模块**：实例化，传入导入，调用 `_start`，在陷阱后取出 panic 消息；
  - **WASI 0.1 命令**：在没有 WASI 的宿主（浏览器）里运行。它实现的 WASI 0.1 子集是：
    - 参数、环境变量；
    - 标准输入（空）、标准输出、标准错误；
    - 时钟、随机数、定时等待、`proc_exit`。

    它不提供文件系统：打开文件返回"不存在"。

## 5. 被否决的方案

| 方案 | 否决理由 |
|---|---|
| `wasm32` 上 `int` 和指针一样宽，取 32 位 | 同一个程序的整数运算、常量是否溢出就随目标变：`1 << 40`、`math.MaxInt64` 赋给 `int` 在 `wasm32` 上编译不过，Go 代码和标准库要逐处改写，测试的期望输出也分两份。64 位 `int` 和 Go 的 `wasm` 移植一致；代价是每个长度多 4 字节，C 边界上要转换（3.4） |
| 默认目标 WASI 0.3 | 2026 年 6 月才定稿，需要 LLVM 23，工具链固定在 LLVM 22；运行时（wasmtime 46 以后）也还不普及 |
| 只支持 `wasm32-unknown-unknown`，浏览器以外的宿主自己写胶水 | 文件、时钟、随机数、标准输出都得每个宿主重写一遍；WASI 已是服务端和边缘运行时的共同接口 |
| WASI 上缺的系统调用在编译时报错 | 可移植的包（`os`、`net`）就得按目标拆文件，大多数程序其实不用到缺的那几个；运行时返回错误，和 Go 的 wasip1 移植一致 |
| 两参数导入写成新属性 `@import("m", "f")` | 它和 `@extern` 的担保、签名规则、调用安全性完全相同，只差符号怎么命名；一个属性两种形式，审计（`goc audit`）也只用找一处 |
| 导入的模块名和函数名不限字符 | 名字会进入链接符号；限定字符后，任何 C 标识符都不会和它冲突，诊断也不必转义 |
| 内联汇编进 v0.1 | 寄存器约束、破坏列表、和借用检查的关系都要另定一整套规则；用独立的汇编文件加 `@extern`，担保的范围就是那条声明 |
| 像 Go 那样，没有函数体的声明就是汇编实现，不写属性 | 看不出这里有一条编译器核对不了的担保（签名），`unsafe` 和审计都找不到它；`@asm` 和 `@extern` 一样带 `unsafe` |
| `@asm` 用 goc 内部的调用约定，可以按值传 `string`、切片、结构体 | 内部的调用约定不是语言的一部分，会随实现变（`Spec30.3.8`）；C 调用约定已经能传切片（指针加长度），各架构的汇编作者也都熟悉它 |
| `@asm` 函数只在被调用时才要求有定义 | 缺定义要等到某个目标上真的调用了才发现；声明和汇编文件按目标一起选，全部核对的成本只是读一遍符号表 |
| 用 `@extern` 的符号名，不另立 `@asm` | 符号是全局的：两个包各有一个 `asm_add` 就链接冲突，名字也不提示归属；编译器不知道哪些符号该由汇编定义，缺了只有链接错误 |
| 符号写成 `goc.asm.P.f`（带点，同 WebAssembly 的导入） | `.S` 的宏要用 `##` 拼出符号，拼不出带 `.` 的名字 |
| 包路径的编码沿用编译器内部的（非字母数字都换成 `_`） | 不是单射：`a_b/c` 和 `a/b_c` 得到同一个名字 |
| 汇编文件也能写 `//goc:build` | 要在汇编的注释语法里解析指令，各架构的注释符号还不同（`#`、`;`、`//`）；文件名后缀已经够用 |
| `-target` 覆盖 `//goc:target` | 源码写定的目标（裸机的链接脚本、导入的宿主函数）在别的目标上意义不明，悄悄覆盖只会得到一个能链接但不能运行的程序 |
| panic 在 `wasm32-unknown-unknown` 上调用宿主导入的函数报告 | 每个模块都要多一个导入，宿主不提供就实例化不了；写缓冲加陷阱，宿主按需去读 |

## 6. 前向兼容

v0.1 没有、以后可以加而不破坏已有代码：

- **WASI 0.3**（`wasm32-wasip3`）：原生异步。`async` 函数直接对应 0.3 的异步导出，事件循环交给宿主。等工具链升到 LLVM 23 再加。
- **`wasm64`**（memory64）：指针 64 位，`int` 仍是 64 位，C 边界不必转换。
- **多线程**：WASI 的线程提案（`wasm32-wasip1-threads`）及之后的 shared-everything 线程。届时 2.5 的 panic 改为真的启动线程，已有程序的行为不变：原来能运行的单线程程序照常运行。
- **堆**：`wasm32-unknown-unknown` 上的分配层，链接一个以 `memory.grow` 为后端的分配器。
- **反应器模块**（reactor）：初始化一次，之后宿主多次调用导出函数，不经 `_start`。
- **单线程的计时器**：`time.Timer`、`AfterFunc` 和 `context` 的截止时间建在事件循环上，不要计时线程（2.5）。
- **组件模型的接口**：用 WIT 描述 WASI 0.2 组件的导入、导出，按 `Spec32` 的方式导入。
- **JavaScript 的 Promise**：`async` 函数对应到 JavaScript 的 Promise，经 JSPI 或 WASI 0.3 的异步导出。
- **`import Cpp`**：在 WebAssembly 目标上导入 C++，要用目标的头文件和布局解析。v0.1 在 WebAssembly 目标上写 `import Cpp` 是编译错误。
- **`@asm` 的签名放宽**：按值传结构体、多个结果，届时规定对应的 C 调用约定；已有的声明不变。
- **`@asm` 用在包级变量上**：汇编里定义的数据（查找表），符号规则同 3.3.2。
- **其他**：内联汇编；交叉编译到别的有操作系统的目标；更多的别名。

发布即固定：

- 1.1 的规范形式；WebAssembly 上 `int` 是 64 位、指针和 `uintptr` 是 32 位；
- `//goc:target` 和 `-target` 必须一致；
- `wasm`、`wasip1`、`wasip2`、`wasi` 标记的含义；
- 两参数 `@extern` 是 WebAssembly 导入，`@export` 是 WebAssembly 导出；
- 汇编文件按文件名后缀选择、经 `@asm` 或 `@extern` 调用；
- `@asm` 的符号（3.3.2）、`goc_asm.h` 的四个宏、3.3.3 的两条核对；
- panic 消息经 `goc_panic_message` 取得；
- WASI 上缺的能力在运行时报错。

## 7. 实现差距

- **退出码**：WASI 0.2 的命令只能报告成功或失败，因此不为 0 的退出码在宿主看来都是 1。`goc test` 照样能分辨通过和失败，但看不到 panic 的退出码 2（`Spec22`）。WASI 0.1 保留原退出码。
- **`goc.mjs` 的 WASI 0.2**：没有实现，WASI 0.2 组件要在 Node.js 里运行时，用 `jco` 转换。
- **标准库测试**：`scripts/wasm_std_check.sh` 在 `wasm32-unknown-wasip1`（默认）或 `wasm32-unknown-wasip2` 上跑标准库各包的测试。
  - 依赖线程（包括在另一个线程上跑服务端）、计时器、子进程、管道、Unix 套接字、宿主时区的测试函数放在 `*_nowasm_test.goc` 里，用 `//goc:build !wasm` 排除。
  - 整个包的主题就是目标缺的能力时（线程、进程、计时器、Unix 权限和用户、剖析，WASI 0.1 上还有套接字），整包跳过，清单和理由写在脚本里。
