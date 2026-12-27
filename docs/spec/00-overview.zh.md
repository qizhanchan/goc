# Spec0. goc 语言规范概览

> **Language**: [English](00-overview.md) | 中文

语言名 **goc**（全称 goc-lang），源文件后缀 `.goc`。名字取自 Go 和 C：继承 Go 的基础语法，打通 C/C++ 生态。

本文是 goc 语言规范（`docs/spec/`）的总览与索引，汇集语言目标、核心设计原则、编号与引用约定，以及规范正文之外的运行时与工具链约定。所有具体语法与语义规则以 `Spec1`–`Spec35` 为准。

---

## 1. 目标与出发点

### 1.1 目标与非目标

**目标：**

1. **开发效率接近 Go**：语法、阅读感受、概念数量尽量沿用 Go。
2. **直接使用 C/C++ 生态**：覆盖嵌入式、数据库、深度学习推理等系统领域。
3. **Rust 级的内存安全，没有垃圾回收**：通过所有权、独占借用与类型系统保证时间安全与数据竞争安全。

三者冲突时的优先级：**内存安全不让步 > C/C++ 互通 > 贴近 Go 写法**。

**非目标：**

- Go 式可增长的小栈与内置抢占调度器。
- 与 Go 源码直接兼容（只沿用语法风格，不保证 Go 代码无需修改即可编译）。
- 从 C++ 自动迁移代码。

### 1.2 五类内存安全

内存安全分五类。Go 的规则已覆盖前三类，goc 新增的语法与类型规则主要用来补齐后两类：

| 类别 | Go 现状 | goc 方案 | 对应规范 |
|---|---|---|---|
| 类型安全 | 基本有 | 沿用，同时堵住 `unsafe` 边界、禁止未收窄空值与并发撕裂 | Spec6、Spec7、Spec28、Spec29 |
| 初始化安全 | 零值规则 | 沿用零值规则；无零值类型实施确定赋值检查与条件结果确认 | Spec7.1.2、Spec7.1.10 |
| 空间安全 | 运行时边界检查，无指针运算 | 沿用；裸指针运算限定在 `unsafe` 内 | Spec4、Spec5、Spec28、Spec29 |
| 时间安全 | 依赖 GC | 所有权、独占借用检查与确定性析构 | Spec12–Spec16 |
| 数据竞争安全 | 无语言级保证 | 类型性质推导（`Owned`、`Sendable`、`Shareable`）与线程模型 | Spec11、Spec17、Spec26 |

---

## 2. 设计原则

语言设计的裁决按以下六条原则排序：

### 2.1 内存安全不让步

不写 `unsafe` 的代码不存在内存错误与数据竞争；发现安全缺口必须优先堵上，再谈写法便利。

### 2.2 严格子集

v0.1 发布后语法不做破坏性大改。拿不准的写法一律先禁止并保留：未来放宽只会让更多程序通过，不破坏已有代码；先放开再收回则会造成破坏。

### 2.3 同形同义

与 Go 写法相同的代码，要么语义一致，要么编译报错，绝不静默改变含义。这条原则只约束"写法相同时"；给不出对等语义的 Go 写法不占用其语法（例如 `go`、`chan`、`select` 保留字不提供语法，见 Spec26.1.1）。

### 2.4 所有权事件看得见

一个值被移走、一个对象被取空，读代码的人在发生的那一行就能直接看到（`move`），不需要去查被调函数签名或变量类型；一个借用被接收者留下，在被调函数签名上看得见（`move` 参数）。为此引入显式关键字优先于隐藏所有权语义。变量被移走而可以不写这个词的只有 `return` 语句（`return x`、`return f(x)`）：函数在这里结束，后面没有哪一行会让人以为 `x` 还能用（`Spec14.1.1`）。

### 2.5 运行时对齐 C/C++，语言只做基础层

C/C++ 生态互通优先于与 Go 相像。语言本身不带调度器与强制运行时；并发模型与执行器由库和框架提供，用户按问题域选择（见 Spec26、Spec27）。

### 2.6 规范优先于标准库现状

语言规范优先级最高。标准库（`std/`）的工程实践用于验证规范的严谨性与完备性，并向规范反馈问题，但不以现有标准库写法倒逼放松安全规则。标准库的工程设计考量与反馈见 [docs/std/00-overview.md](../std/00-overview.zh.md)。

---

## 3. 规范约定与编号体系

### 3.1 编号与交叉引用

- 每篇规范文件按序号命名：`NN-<topic>.md` 对应 **`SpecN`**（本文为 `Spec0`，正文为 `Spec1`–`Spec35`）。
- 文档内部按层级采用数字编号：`1`、`1.1`、`1.1.1`。
- **同文档内引用**直接写节号（如"见 2.4"）；**跨文档引用**统一写 `SpecN`、`SpecN.X`、`SpecN.X.Y`（如 `Spec12.2.7` 表示 `12-borrow-checking.md` 的 2.7 节）。

### 3.2 语法记法与基线

- 语法产生式沿用 Go 规范的 EBNF 记法。
- 规范中未另行规定的语言细节，以 **Go 1.22 规范**为基线（见 Spec1.1.1）。
- 有缺口的篇末尾有 `实现差距` 节，记录当前自举编译器（`bin/goc`）尚未完全落实规范的缺口，供编译器迭代修复使用，不属于语言语义的一部分。

### 3.3 正式规范的完备性要求

整理为正式发布版规范时应满足三项验收标准：

1. **消除泛指的"同 Go"**：在有差异处写全规则，无差异处明确指向 Go 1.22 规范具体小节。
2. **借用模型半形式化**：将 Spec12 中的位置、借用、来源集合、预留与生效、期限等操作整理为表格或推理规则（可参考 Polonius 的 loan + origin 表达，不引入生命期变量）。
3. **一致性反例测试**：每条安全规则在 `tests/goc/spec/` 中至少配备一个应当被拒绝的最小反例程序，持续回归验证。

---

## 4. 规范目录

### 4.1 基础与词法

| 编号 | 文档 | 主题 |
|---|---|---|
| Spec1 | [01-baseline.md](01-baseline.zh.md) | Go 1.22 语言基线与严格从左到右求值顺序 |
| Spec2 | [02-keywords.md](02-keywords.zh.md) | 保留字、上下文关键字、预声明标识符与遮蔽规则 |
| Spec3 | [03-annotations.md](03-annotations.zh.md) | `@name` 属性、`//goc:` 构建指令、字段 tag 与条件编译 |

### 4.2 类型系统

| 编号 | 文档 | 主题 |
|---|---|---|
| Spec4 | [04-numerics.md](04-numerics.zh.md) | 数值类型、溢出回绕、移位、饱和转换与精确常量 |
| Spec5 | [05-error-string-slices.md](05-error-string-slices.zh.md) | `error`、`string`、视图 `[]T`/`[]const T` 与数组 `[N]T` |
| Spec6 | [06-optional.md](06-optional.zh.md) | 可空类型 `?T`、数据流收窄、`??` 与 `?.` |
| Spec7 | [07-absence-and-maps.md](07-absence-and-maps.zh.md) | `nil` 范围、零值表、`map` 三类访问与出错路径条件结果 |
| Spec8 | [08-enum.md](08-enum.zh.md) | `enum` 与和类型、构造、穷尽开关与载荷绑定 |
| Spec9 | [09-embedding.md](09-embedding.zh.md) | 结构体嵌入、成员提升与接口满足 |
| Spec10 | [10-library-types.md](10-library-types.zh.md) | 预声明库类型（`Vec`、`Box`）、语言认识的库类型与 `unsafe.Cell` |
| Spec11 | [11-type-properties.md](11-type-properties.zh.md) | 类型性质总表（拷贝、零值、可比较、`Owned`/`Sendable`/`Shareable`、可搬移） |

### 4.3 所有权、借用与生命周期

| 编号 | 文档 | 主题 |
|---|---|---|
| Spec12 | [12-borrow-checking.md](12-borrow-checking.zh.md) | 借用检查核心模型：独占规则、期限、来源、`from` 与省略规则 |
| Spec13 | [13-params-and-borrows.md](13-params-and-borrows.zh.md) | 拷贝类别、参数传递、调用期别名与隐式借用转换 |
| Spec14 | [14-moving-out.md](14-moving-out.zh.md) | 显式 `move` 移出、置换赋值、取出再写回与 `mem` 包 |
| Spec15 | [15-move-params.md](15-move-params.zh.md) | `move` 参数、借用流向限制与 `move` 接收者 |
| Spec16 | [16-destruction.md](16-destruction.zh.md) | 确定性析构、销毁时机与 `drop` 声明 |
| Spec17 | [17-package-variables.md](17-package-variables.zh.md) | 包级变量声明、初始化顺序与读写安全 |

### 4.4 函数、控制流与语句

| 编号 | 文档 | 主题 |
|---|---|---|
| Spec18 | [18-variadics.md](18-variadics.zh.md) | 同质变参 `...T` 与编译期类型包 `...any` |
| Spec19 | [19-function-values.md](19-function-values.zh.md) | 函数值、回调参数、装箱函数 `Box[func]` 与闭包捕获 |
| Spec20 | [20-defer.md](20-defer.zh.md) | `defer` 位置、稳定位置、返回点检查与执行顺序 |
| Spec21 | [21-range.md](21-range.zh.md) | `range` 遍历借用限制与迭代器协议 `Next() ?E` |
| Spec22 | [22-panic.md](22-panic.zh.md) | `panic` 终止进程模型与正常退出语义 |

### 4.5 接口、泛型与编译期元编程

| 编号 | 文档 | 主题 |
|---|---|---|
| Spec23 | [23-interface-types.md](23-interface-types.zh.md) | 动态接口持有方式、方法只读性、类型断言与类型开关 |
| Spec24 | [24-generics.md](24-generics.zh.md) | 泛型、约束组合 `&`、预声明约束与定义处检查 |
| Spec25 | [25-const-eval.md](25-const-eval.zh.md) | 编译期分支/展开（`const if`/`switch`/`for`）与 `meta` 反射 |

### 4.6 并发与异步

| 编号 | 文档 | 主题 |
|---|---|---|
| Spec26 | [26-concurrency.md](26-concurrency.zh.md) | 线程模型、禁用 Go 并发语法与签名级线程安全边界 |
| Spec27 | [27-async.md](27-async.zh.md) | 无栈协程 `async`/`await`、帧生命周期、取消与 `future` 协议 |

### 4.7 不安全代码与 C/C++ 互操作

| 编号 | 文档 | 主题 |
|---|---|---|
| Spec28 | [28-unsafe.md](28-unsafe.zh.md) | `unsafe(…)` 表达式、`unsafe func` 与不安全操作清单 |
| Spec29 | [29-unsafe-obligations.md](29-unsafe-obligations.zh.md) | 未定义行为清单、安全接口义务、裸指针操作与内存模型 |
| Spec30 | [30-extern.md](30-extern.zh.md) | `unsafe @extern` 与 C 外部函数安全边界 |
| Spec31 | [31-c-callbacks.md](31-c-callbacks.zh.md) | C 函数指针、`unsafe.FuncOf`、`unsafe @export` 与用户数据所有权 |
| Spec32 | [32-import-cpp.md](32-import-cpp.zh.md) | `import Cpp` 签名分级、`@trust`、`@contract` 与 C++ 互操作规则 |

### 4.8 目标平台

| 编号 | 文档 | 主题 |
|---|---|---|
| Spec33 | [33-targets.md](33-targets.zh.md) | 编译目标、`-target`、WebAssembly（导入导出、WASI、单线程）、`-S`、汇编文件与 `@asm` |

### 4.9 诊断

| 编号 | 文档 | 主题 |
|---|---|---|
| Spec34 | [34-diagnostics.md](34-diagnostics.zh.md) | （提案）panic 报告与调用栈、位置表 `goc.pcln`、`@track_caller`、崩溃与快照、性能剖析 |

### 4.10 设计理由

| 编号 | 文档 | 主题 |
|---|---|---|
| Spec35 | [35-rationale.md](35-rationale.zh.md) | 各篇被否决的方案和理由 |

---

## 5. 运行时与工具链约定

以下决定属于运行时、编译与工具链层面，不属于语言语法语义规范，但构成 goc 工程体系的固定前提。

### 5.1 运行时定位

- **对齐 C/C++**：使用平台 C 调用约定、平台原生线程栈、可替换分配器，无强制调度运行时与 GC。
- **帧指针策略**：为支持采样剖析器，x86-64 保留全部帧指针；arm64 上叶子函数不保留帧指针（`-momit-leaf-frame-pointer`），调用者在链接寄存器中可读，小 C 函数调用开销与 C 持平。
- **堆分配可见**：所有隐式堆分配在类型上可见（`Box[T]`、`Vec[T]`、`map[K]V`、`string` 拼接、经函数值 `await` 等）。

### 5.2 数值计算与硬件特性

- **浮点默认严格**：按源码结合顺序求值，不重排、不自动融合乘加（需融合显式调用 `math.FMA`），不提供 `@fastmath` 类属性（另见 Spec4.1.5）。
- **SIMD**：常规代码依赖自动向量化；指令级控制通过 `import Cpp` 直接调用 `<arm_neon.h>`、`<immintrin.h>` 等平台内建函数。
- **多维数组**：语言不内置多维数组类型；按行切片视图（`c[i*n:(i+1)*n]`）即可让内层循环消除边界检查并向量化，分块与行迭代由标准库 `slices` 或第三方矩阵库提供。

### 5.3 包、模块与 `internal` 规则

- **包与模块**：模块根目录放置 `goc.mod`（`module 路径`、`goc 主.次[.修订]`（能编译它的最低编译器版本）、`require 路径 v主.次.修订[-预发布][+构建信息]`、`replace 路径 => 目录`），采用 Go 的最小版本选择（MVS）；从 v2 起模块路径以 `/vN` 结尾。文件里的其他内容一律报错。包名与导入路径最后一段一致，大写开头为导出符号，支持导入别名与空白导入 `_`。
- **工作区**：模块根目录或其上层的 `goc.work`（`use 目录`、`replace 路径 => 目录`）让列出的模块都按各自的目录构建，不管要求的是哪个版本；`GOCWORK=off` 关闭。完整规则、模块缓存以及与 Go 的差异见 [`docs/modules.zh.md`](../modules.zh.md)。
- **`internal` 包规则**：与 Go 工具链一致，导入路径包含 `internal` 段的包（如 `a/b/internal/c`），只能被路径以 `internal` 父目录（`a/b`）为前缀的包导入；`std` 顶层 `internal/...` 仅限标准库内部导入。该规则由构建加载器强制执行。
- **链接外部 C++ 库**：默认工具链配置或通过 `//goc:cxxstdlib system` 链接平台 C++ 标准库，并通过 `//goc:pkg-config` 发现外部库（构建指令见 Spec3.2.2，单一构建配置约束见 Spec32.2.16）。
- **获取模块**：`goc get`、`goc mod` 和构建用 git 从模块路径对应的仓库获取所需版本，放入共用的缓存。`goc.sum` 记录每个版本的 Go `h1:` 哈希，内容不同即报错。`GOCMOD=readonly` 让构建既不获取也不写入（[`docs/modules.zh.md`](../modules.zh.md) 第 4 至 6 节）。

### 5.4 工具链命令

工具链围绕 `goc` / `goc` 提供统一开发体验：

- **`fmt`**：对齐 `gofmt`（制表符缩进、单一风格、无格式选项，保留人工换行）。
- **`vet`**：对齐 `go vet`，报告可能的错误，不改代码。检查 printf 格式串、自赋值、冗余布尔条件、不可达代码和 struct tag；对通过类型检查的包，还检查多余的 `move`（Spec14.1.1、Spec15.2.2）、声明里的 `?error` 和 `??T`、对已收窄的可空值调用 `mem.Take`/`mem.Replace`、`async` 函数经同包的其他函数发出的阻塞调用（Spec27.3.11），并转述编译器的警告。检查导出类型有没有写 `@assert`（Spec3.1.5）的一项默认关闭。`//goc:nolint` 压掉一条提示（Spec3.2.4）。全部检查、选项和 JSON 输出见 [`docs/vet.zh.md`](../vet.zh.md)。
- **`get`、`mod`、`clean -modcache`**：添加和更新依赖的模块，维护 `goc.mod` 与 `goc.sum`（`mod init`、`tidy`、`download`、`verify`、`why`、`graph`），删除模块缓存。参数既不是命令也不是存在的路径时报错。
- **`debug`**：无优化构建并生成调试信息（macOS 附带 `.dSYM`），在 `lldb` 中加载 goc 格式化器以可读形式展示 `string`、`Vec`、`map`、`?T`、`enum` 等类型。
- **`lsp`**：语言服务器提供 Go 风格声明悬停，并附加借用检查推导出的借用来源说明。
- **`audit`**：列出被审计包自身的 `unsafe(…)`、`unsafe func`、`unsafe @assume`、`unsafe @extern`、`unsafe @export`、`unsafe @trust` 与 `unsafe @contract` 清单（见 Spec28.2.6、Spec29.1.7）。

### 5.5 裸机目标

- 包内声明无操作系统的 `//goc:target`（如 `thumbv7m-none-eabi`）时，编译器仅链接运行时核心层（无堆、无线程、无系统调用、不依赖 C/C++ 标准库），静态重定位并由内置 `lld` 按链接脚本链接；`//goc:runner` 指定模拟器运行命令。
- 硬件寄存器访问通过 `mmio.Reg[T]`（volatile 读写，见 Spec29.2.4），中断处理函数通过 `unsafe @interrupt(Name)`（见 Spec3.1.4）声明。
- 裸机目标上 `int`/`uint` 和指针一样宽（32 位目标上为 32 位）；WebAssembly 上它们是 64 位，指针是 32 位（见 Spec4.1.1、Spec33.1.1）。
- 目标的完整清单、`-target`、WebAssembly 与 WASI 目标、汇编文件见 Spec33。

### 5.6 与标准库的关系

标准库的架构分层（核心层 / 分配层 / 系统层）、与 Go 标准库的接口取舍、并发与异步工程实践，以及标准库实施过程中反馈给规范的问题清单，统一维护在 [`docs/std/`](../std/00-overview.zh.md)。
