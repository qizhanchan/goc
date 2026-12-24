# 标准库工程定位与架构概览

> **Language**: [English](00-overview.md) | 中文

本文档是 `docs/std/` 的总览，记录 goc 标准库的工程定位、三层架构划分、与 Go 标准库的系统性接口差异以及包边界机制。语言规则以 `docs/spec/` 为准，本文只记录标准库在遵循语言规范前提下的工程取舍与实践模式。

## 1. 工程定位

在 goc 的整体设计中，**语言规范（`docs/spec/`）优先级最高；标准库（`std/`）是用于验证规范严谨性与完备性的工程实践场，并持续向规范反馈问题与改进建议。**

- **严守单向约束**：标准库遇到与规范冲突的 Go 习惯写法时，不以标准库现状倒逼放松语言规范（见 `Spec0.2.6`），而是在规范边界内重新设计更契合所有权、借用与线程模型的接口。
- **最小化语言特权**：语言规范只把极少数离了专属语法或核心内存语义就写不出来的类型纳入视野——预声明的 `Vec[T]`、`Box[T]`（`Spec10.1.1`），以及少量语言认识的性质类型（`cell.Cell`、`cell.Var`、`sync/atomic`、`sync.Mutex`、`shared.Ptr`/`shared.Weak`、`future` 协议类型，见 `Spec10.1.5`）。清单之外的全部标准库类型都是普通库代码（`Spec10.1.8`、`Spec26.1.5`），不享有任何用户代码无法获得的编译器特例。
- **双向校验**：覆盖百余个 Go 标准库包的移植与重写过程，用来检验规范是否足以支撑真实系统与业务库，并将暴露出的规则摩擦、表达力缺口与实现债务系统沉淀到 [03-spec-feedback.md](03-spec-feedback.zh.md)。

## 2. 三层架构

为了同时覆盖裸机嵌入式、独立库和完整操作系统服务端，标准库按运行时依赖划分为三层：

| 层级 | 运行时前提 | 典型内容 |
|---|---|---|
| 核心层 | 无堆分配、无 OS 线程、无系统调用，不依赖 C/C++ 标准库 | `cell`（`Cell`/`Var`，见 `Spec10.1.4`）、`mmio.Reg[T]`（volatile 访问）、`sync/atomic`、`cpu`、`semihost`、定长数组 `[N]T`、静态只读字符串视图与静态 `error` |
| 分配层 | 依赖可替换堆分配器，无线程与系统调用 | `Vec[T]`、`Box[T]`、`map[K]V`、`string` 拼接与原子引用计数缓冲、堆上 `error` 对象、`shared.Ptr`/`shared.Weak`、纯内存算法与编解码包（`bytes`、`strings`、`encoding/*`、`math/big`、`crypto/*` 等） |
| 系统层 | 依赖操作系统线程、I/O 多路复用与系统调用原语 | `thread`、`queue`、`sync`、`eventloop`、`exec`、`net`、`net/http`、`database/sql`、`os`、`os/exec`、`time`、`context`、`flag`、`prof` 等 |

- 裸机目标（如无操作系统的 `//goc:target`）仅链接核心层，不引入分配器与系统层符号；核心层的静态 `error`（指针最低位为 1，跳过引用计数读写）和静态字符串字面量均落在只读段，确保零分配可用。
- WebAssembly：`wasm32-unknown-unknown` 同裸机，只有核心层；WASI 0.1/0.2 三层都有，系统层建在 wasi-libc 上，单线程。目标缺的能力（线程、进程、0.1 的套接字、剖析）在调用时返回错误或 panic，不在编译时按目标挑文件（`Spec33.2`）。平台相关的分支用 `const if meta.Arch == "wasm"`。`int` 在 WebAssembly 上是 64 位（同 Go 的 wasm 移植），指针和 `uintptr` 是 32 位：读写 C 内存里的指针用 `unsafe.Sizeof(uintptr(0))`，不假定 8 字节。
- 汇编：`crypto/sha256`、`crypto/aes`、`hash/crc32` 和 GCM 的 GHASH（`crypto/cipher`）在 arm64 上用处理器的 SHA-2、AES、CRC32、PMULL 指令（`unsafe @asm`，`Spec33.3`），AES-GCM 的计数器模式和 GHASH 融合在一遍汇编里（`crypto/aes` 实现 `crypto/cipher` 的 `gcmCrypter` 接口，GCM 对 `Block` 断言后使用），由 `internal/cpu` 在运行时检测（macOS 上恒有，Linux 上读 `AT_HWCAP`）；其他目标和没有这些指令的处理器用 goc 写的版本，结果相同。
- 上层对下层保持单向依赖，避免循环导入；例如 `queue` 依赖 `time` 做超时等待，因此 `time` 内部的定时器队列直接使用 `sync.Mutex` 与原子等待字，而不反向导入 `queue`。

## 3. 与 Go 标准库的系统性差异

goc 标准库尽量沿用 Go 的包名、类型名与直觉习惯，但在与内存安全、无 GC 所有权模型或无运行时反射冲突的接口上，做了系统性的重新设计。

### 3.1 消除包级可变全局状态

依据 `Spec17.2.1` 与 `Spec17.2.3`，包级变量不得携带非静态借用，且在初始化式之后安全代码一律只读（写入或取可写借用必须 `unsafe`）。因此 Go 中依赖动态初始化或可写全局变量的接口统一改写：

- **命令行与标准流函数化**：`os.Args` 改为函数 `os.Args()`（返回只读视图）；`os.Stdout`、`os.Stderr` 同理改为 `os.Stdout()`、`os.Stderr()`，避免动态初始化的可变全局变量，写入时显式对返回值取可写借用（如 `fmt.Fprintf(&os.Stderr(), …)`）。
- **删除全局路由复用器**：`net/http` 删除包级变量 `DefaultServeMux` 以及包级的 `http.Handle`、`http.HandleFunc`。`Serve`、`ServeTLS`、`ListenAndServe`、`ListenAndServeTLS` 的处理器参数改为必填（不再接受 `nil`）；`Server.Handler` 仍可为空以支持零值配置，但为空时 `ServeOn` 直接返回 `errNoHandler`。调用方统一在显式创建的 `ServeMux` 上注册路由再交给服务器。
- **包级只读表改为编译期静态视图**：`unicode`、`encoding/xml`、`bufio` 等包级只读表不再在启动期从压缩字符串解码出堆缓冲或全局数组切片，而是直接写成由常量结构体组成的只读视图字面量（`Spec17.2.1`），由代码生成直接落入静态只读数据段。

### 3.2 不交出指向库内部存储的指针

在独占借用规则（`Spec12.2.1`）下，从容器或全局注册表交出指向内部字段的 `*T` 会长期锁住整个对象，或被迫引入引用计数。系统层接口采用与 Rust 相似的显式句柄与按需借用模式：

- **`flag`**：取消包级默认标志集，所有标志在显式构造的 `flag.FlagSet` 上登记，`Parse` 之后按名字取值（如 `fs.GetString("o")`），不再返回指向标志集内部存储的 `*string`。
- **`prof`**：Go 的 `pprof.StartCPUProfile(w)` 将 `w` 跨调用保存到 `StopCPUProfile`；goc 改为 `p, err := prof.StartCPU()` 返回会话句柄，仅在 `p.Stop(w)` 调用期间短暂借用写入目标 `w`。
- **`os/exec`**：`exec.Command(name, args...)` 返回的 `Cmd` 通过方法配置（`Arg`、`AddArgs`、`SetDir`、`SetEnv`、`MergeStderr`），不暴露跨调用持有动态接口的 `Stdout`/`Stderr` 字段；`Run` 默认继承父进程标准流，`Output` 捕获标准输出，`ExitCode` 读取退出码。

### 3.3 无运行时 `any` 与纯库格式化

goc 没有运行时反射（`Spec25.2.6`），`any` 只能出现在类型约束和类型包 `...any` 中（`Spec18.3.2`）。这直接影响了格式化、测试与系统信息接口：

- **`fmt`、`log`、`testing` 纯库实现**：`fmt` 的 `Print*`/`Printf`/`Sprint*`/`Fprint*`/`Errorf`/`Append*` 以及 `Scan*` 全部是普通的带类型包（`Spec18.3`）的库函数，借助 `const for` 与 `meta.TypeName`（`Spec25.2.5`）按调用点实参类型序列单态化并分发至内部核心；编译器不再内置对 `fmt` 或 `testing` 报告方法的特判展开。`Scan*` 传入非指针实参直接报编译错误；格式串动词与实参类型的静态检查交由 `goc vet` 完成。
- **`testing.TB` 裁减**：带类型包的方法不参与接口满足（`Spec18.3.8`），因此 `testing.TB` 移除了 `Error`/`Errorf`/`Fatal`/`Fatalf`/`Log`/`Logf`（保留 `Helper`、`Name`、`Failed`、`Skipped`），`testing.T` 与 `testing.B` 上对应方法签名照旧。
- **去除返回 `any` 的 `Sys()` 接口**：`io/fs.FileInfo.Sys()` 与 `SysUsage()` 删除；`os.ProcessState.Sys()`、`os/exec.ExitError.Sys()` 改为直接返回 `int`（原始 wait 状态）。

### 3.4 可空类型 `?T` 与动态 JSON 的三种形态

标准库和代码生成统一使用语言级可空类型 `?T`（`Spec6`），不再引入 Go 式的指针可空、`sql.NullString`/`sql.Null[T]` 或 `wrapperspb` 包装类型：

- JSON 编解码中，非可空字段缺失取零值，可空字段缺失或 `null` 均为 `nil`；`omitempty` 仅省略 `nil`（不省略 `0` 或 `""`）；PATCH 更新字段集合由请求元数据（如更新掩码）表达。
- 由于 `map[string]any` 不合法（`Spec18.3.2`），动态 JSON 在标准库中显式分化为三种静态外层形态：
  1. **外层固定、内层动态**：业务结构体中需要动态承载的字段声明为 `json.Value`（基于 `enum`、`Vec[Value]`、`map[string]Value` 的 JSON 树）。
  2. **编译期标签分发**：结构随类型字段变化时使用带载荷的 `enum`（`Spec8`），编码器经 `meta.Variants` 按变体名（或字段 tag 改名）展开。
  3. **局部延迟解析**：同一字段类型不固定且不愿构造整棵树时，声明为 `json.Raw`，在知晓具体类型后再调用 `json.Unmarshal`。

### 3.5 借用冲突下的排序 API 导向

Go 常用的 `sort.Slice(x, func(i, j int) bool { return x[i] < x[j] })` 在同一调用中既可写借用 `x` 又令闭包捕获 `x`，违反 `Spec12.2.6` 别名规则。标准库保留 `sort.Slice` 与 `sort.SliceStable` 的 Go 签名以作对照，但明确推荐以 `slices.SortFunc` 作为标准写法；编译器借用诊断会对 `sort.Slice`/`sort.SliceStable` 冲突定向提示改用 `slices.SortFunc`。

## 4. 包边界与覆盖率

### 4.1 `internal` 包隔离机制

为了隐藏标准库内部依赖（例如供 `net`、`net/http` 等使用的底层轮询封装 `internal/poll`），模块加载器实现了与 Go 工具链一致的 `internal` 目录隔离规则：

- 导入路径中包含 `internal` 段的包（如 `a/b/internal/c`），只能被路径以 `internal` 父目录（`a/b`）为前缀的包导入；标准库顶层的 `internal/...` 仅限标准库自身导入。
- 该规则对标准库和用户模块同样生效，属于构建工具链的包可见性约束，不属于语言规范。

### 4.2 Go 标准库 API 覆盖率

goc 对 Go 标准库目标范围内 140 个包的 API 实现与测试覆盖率，由 `tools/stdcov` 按词法 token 解析并持续更新，完整逐包数据见 [../STDCOV.md](../STDCOV.md)。统计排除注释、字符串字面量、空白赋值 `_ = x` 以及仅 panic 或返回未实现错误的桩函数。

## 5. 文档索引

- [01-ownership-and-patterns.md](01-ownership-and-patterns.zh.md) — 所有权、内部可变、函数值、动态接口、无零值出错路径与静态表等标准库核心工程模式。
- [02-concurrency-and-async.md](02-concurrency-and-async.zh.md) — OS 线程、`queue`/`sync`/`time`/`context`、`Stopper` 跨线程停止模式、每核事件循环与 `std/exec`、异步 `net/http` 与泛型 `database/sql` 架构设计。
- [03-spec-feedback.md](03-spec-feedback.zh.md) — 标准库实践中暴露出的规则痛点、裸指针绕路清单与向 `docs/spec/` 及编译器反馈的演进议题。
- [04-ecosystem-plan.md](04-ecosystem-plan.zh.md) — 面向 Go 社区事实标准库的扩展计划、`goc-leap/open-pkg` 迁入评估、`log/slog` 差异盘点与分阶段路线图。
