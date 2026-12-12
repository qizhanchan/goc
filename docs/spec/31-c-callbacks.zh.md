# Spec31. C 回调与导出

C 函数指针不需要新的类型写法：它就是指向函数的裸指针 `unsafe.Ptr[func(A) R]`。任何签名能用 C 表示的具名函数都可以取出这样一个指针交给 C；持有它是安全的，经它调用是不安全操作。要让 C 按名字调用，用 `unsafe @export("sym")`。闭包不能直接交给 C：C 的回调约定是"函数指针加一个 `void*`"，这里照这个约定手写，语言只提供把借用、`Box`、函数值换成裸形式的几个函数。

## 1. 规则

### 1.1 C 函数指针：`unsafe.Ptr[func(A) R]`

- `unsafe.Ptr[F]`（`F` 是函数类型）是 C 的函数指针 `R (*)(A)`：一个机器字，只有代码地址，没有捕获。
- `F` 的签名满足 `Spec30.3.2`（参数和结果都是 C 可表示的类型，结果至多一个，不是变参）。`A` 里可以再出现 `unsafe.Ptr[func(…) …]`。
- 和别的裸指针一样（`Spec28.2.4`）：可拷贝，有零值（空指针），可以用 `==` 比较，不参与借用检查。它总是满足 `Owned`（代码不带借用）。和指向数据的裸指针不同的一点：它指向的是代码，所以满足 `Sendable`、`Shareable`（`Spec11.1.1`）。
- 它可以出现在任何类型位置，包括结构体字段和 `@extern` 的签名（`Spec30.3.2`）。
- **经它调用** `p(args)` 是不安全操作（`Spec28.2.2`）：调用者担保它不是空指针、确实指向一个这种签名的函数、并且实参满足那个函数的要求。按 C 调用约定调用。

### 1.2 取得函数指针：`unsafe.FuncOf(f)`

```go
func FuncOf[F](f F) unsafe.Ptr[F的签名]      // 编译器内建，示意
```

- 实参必须是一个**具名的函数**：包级函数 `f`、`pkg.F`、方法表达式 `T.M`，或它们实例化了类型参数之后的形式（`tramp[int]`）。不能是函数字面量、闭包变量、任何函数值。
- 这个函数的签名必须满足 `Spec30.3.2`，不带类型包。它可以是 `unsafe func`。
- 结果指向这个函数按 C 调用约定的入口（编译器在需要时生成一层转接）。
- 取指针本身是安全的，不需要 `unsafe(…)`（同 `unsafe.Of`，`Spec28.2.2`）。
- 被取了指针的函数不需要任何属性。

把这个指针交给 C，是在调用某个 `@extern` 或契约函数，那次调用本来就在 `unsafe(…)` 里。它的担保（`Spec30.3.6`）多一条：**C 一侧只按这个签名表达的假设来调用它**——`*T` 参数不传空指针，指针在调用期间有效，`[]T` 是有效的指针和长度。信不过 C 一侧时，回调的参数写成 `unsafe.Ptr[T]`、`?*T`，在函数体里自己检查。

### 1.3 回调执行时

被 C 调用的函数（经 1.2 的指针，或经 1.4 导出的符号）就是普通的函数体，规则不变。另外：

- **panic**：不展开栈，直接结束进程（`Spec22.1.4`），所以不会穿过 C 的栈帧。反过来，C++ 的异常也不会穿过本语言的栈帧（`Spec32.2.11`）。
- **线程**：C 可能在任何线程上调用它，包括不是本语言的库创建的线程。语言不带调度器，也没有每个线程的运行时状态（`Spec26.1.2`），所以这样的线程上语言的全部功能照常可用：分配、原子操作、`sync.Mutex`、panic。依赖"当前线程属于我"的库（事件循环、协程框架）在外来线程上怎么表现，由那个库规定。
- 包级变量照常按 `Spec17.2.3`：类型不满足 `Shareable` 的只能在 `unsafe(…)` 里访问。C 在别的线程上回调时，这是写的人要想清楚的地方。

### 1.4 导出：`unsafe @export("sym")`

```go
unsafe @export("plugin_init")
func pluginInit(host unsafe.Ptr[Cpp.host_api], flags uint32) int32 { … }
```

- 修饰有函数体的包级函数。这个函数没有接收者、没有类型参数、不是变参，签名满足 `Spec30.3.2`。
- 效果：产出的目标文件里有一个名为 `sym` 的、按 C 调用约定的外部符号指向它；它不会因为没有被本语言的代码调用而被丢掉。它仍然可以按自己的名字被本语言的代码正常调用。
- 一个函数至多一个 `@export`。符号名是合法的 C 标识符，不以 `goc_` 开头（`Spec30.3.8`）。同一次构建里两个 `@export` 用了同一个名字是编译错误。
- 为什么带 `unsafe`：它担保两件事。这个名字不会顶替掉别的库或 C 运行时里的同名符号（顶掉 `malloc` 就是内存错误）；按名字调用它的 C 代码遵守 1.2 说的签名假设。`goc audit` 列出全部导出。
- WebAssembly 目标上，`@export` 的函数以同一个名字从模块导出（`Spec33.3.4`）。
- `@export` 属于属性清单（`Spec3.1.2`）。`@interrupt`（`Spec0.5.5`）是裸机上的专用形式，同样带 `unsafe`（`Spec3.1.4`）。
- v0.1 只保证主程序是本语言写的情形：导出的函数在 `main` 开始之后才会被调用。把本语言的代码编成库嵌进 C 程序（运行时由谁初始化）不在 v0.1 的范围里。

### 1.5 用户数据

C 的回调接口几乎都是"函数指针加一个 `void*`"。`void*` 这一侧不需要新的语言特性，用三个 `unsafe` 包的函数：

| 函数 | 作用 | 安全吗 |
|---|---|---|
| `unsafe.Of(&x)`（已有） | 借用换成裸指针，所有权不动 | 安全 |
| `unsafe.Leak(move b)`，`b` 是 `Box[T]` | 交出 `Box`，得到 `unsafe.Ptr[T]`；对象不再自动释放 | 安全（泄漏不是内存错误） |
| `unsafe.Adopt[T](p)` | 把 `unsafe.Ptr[T]` 重新变成 `Box[T]`，之后照常自动释放 | 不安全：担保 `p` 来自 `Leak`，并且只接管一次 |

回调里把 `void*` 换回来：`unsafe.Cast[T](p)` 得到 `unsafe.Ptr[T]`，再转成借用（`Spec28.2.2`）。

两种用法：

- **用户数据只在这次调用期间用**（`qsort_r`、`sqlite3_exec`）：传 `unsafe.Of(&state)`，调用返回后 `state` 照常归调用者。
- **用户数据交给 C 保管**（注册回调，另有一个销毁回调）：传 `unsafe.Leak(move box)`，在销毁回调里 `unsafe.Adopt` 回来让它析构。

**把闭包交给 C。** 闭包不能直接当 C 的回调：C 的函数指针没有地方放捕获。办法是把函数值本身当用户数据传，另写一个具名的转接函数。为此 `unsafe` 包多一个类型：

| | 作用 | 安全吗 |
|---|---|---|
| `unsafe.Closure[func(A) R]` | 裸的函数值：两个机器字（捕获的地址、代码的地址）。可拷贝，不参与借用检查。它不算 `Owned`（看不到捕获的类型，`Spec11.1.1`），所以含它的类型不能进 `rc.Rc`、`Box[I]`、包级变量；要交给 C 就转成 `unsafe.Ptr[byte]` | 持有是安全的 |
| `unsafe.ClosureOf(f)` | 从回调参数、绑定了字面量的局部变量、`Box[func(A) R]` 得到它；所有权不动 | 安全 |
| 调用 `c(args)` | 经裸的函数值调用 | 不安全：担保闭包和它捕获的东西都还活着，并且这次调用不会和别处对它们的使用冲突 |

它之于回调参数，就像 `unsafe.Ptr[T]` 之于 `*T`。库里要把回调留到调用结束之后的地方（留下回调的方法，`Spec19.2.2`；线程入口，`Spec26.1.3`）也用它。

```go
// C: void each_row(db *d, void (*cb)(void *user, int32_t id), void *user);
unsafe @extern("each_row")
unsafe func c_each_row(d *Cpp.db, cb unsafe.Ptr[func(unsafe.Ptr[byte], int32)], user unsafe.Ptr[byte])

func rowTramp(user unsafe.Ptr[byte], id int32) {
	c := unsafe(unsafe.Cast[unsafe.Closure[func(int32)]](user).Load())
	unsafe(c(id))
}

// 安全的包装：f 只在这次调用期间被用到，C 不会留着它
func EachRow(d *Cpp.db, f func(int32)) {
	c := unsafe.ClosureOf(f)
	unsafe(c_each_row(d, unsafe.FuncOf(rowTramp), unsafe.Cast[byte](unsafe.Of(&c))))
}

total := 0
EachRow(db, func(id int32) { total += int(id) })
```

C 要长期留着的回调（注册之后反复调用）：参数收 `Box[func(A) R]`，用 `unsafe.Leak` 交给 C，在 C 的销毁回调里 `unsafe.Adopt` 回来。

### 1.6 C++

- C++ 里以虚函数形式出现的回调（比较器、监听器）用 `unsafe @implements(Cpp.X)`（`Spec3.1.2`）。它带 `unsafe` 的理由同 1.4：C++ 按虚函数调用它，实参、调用的线程、对象的生命期都由 C++ 一侧决定。担保的四条见 `Spec3.1.4`。
- `std::function`、lambda、成员函数指针作参数的 C++ 函数在 v0.1 不能自动导入，要在 C++ 一侧写一层 C 接口。

## 2. 和 Go 的差别

Go 用 cgo 的 `//export` 注释导出函数，不能把 Go 函数指针直接交给 C，要靠 `cgo.Handle` 加一层 C 的转接函数。这里取函数指针是语言的一部分，转接函数用本语言写。两边没有同形的写法，不存在同形不同义的问题。

## 3. 被否决的方案

| 方案 | 否决理由 |
|---|---|
| 给 C 函数指针单立一种类型写法（如 `extern func(A) R`） | `unsafe.Ptr[T]` 本来就是"C 的 `T*`"，`T` 是函数类型时正好是 C 的函数指针；多一种类型写法没有多出任何能力 |
| 能被 C 调用的函数必须带属性（如 `@cabi`）才能取指针 | 取指针时编译器已经知道要不要生成转接入口；属性只是让写的人多做一次声明 |
| 闭包自动变成 C 函数指针（运行时生成转接代码） | 要可执行的可写内存，裸机和加固的系统上做不到；C 的回调约定里本来就有 `void*` 的位置 |
| 导出用注释指令（`//goc:export`，同 cgo），或 `@export` 不带 `unsafe` | 导出是影响内存安全的担保，按 `Spec3.1` 必须是带 `unsafe` 的属性 |
| 在外来线程上回调时使用调度器的操作 panic | 语言没有调度器，外来线程和别的线程没有区别（`Spec26.1.2`） |

## 4. 前向兼容

v0.1 禁止、以后放开不破坏已有代码：

- 回调和导出函数的签名里按值传结构体、返回多个结果
- 把本语言的代码编成库嵌进 C 程序
- 导入 `std::function`、lambda 参数
- C 的变参回调

发布即固定：`unsafe.Ptr[func(A) R]` 是 C 函数指针；`unsafe.FuncOf`、`unsafe.Leak`、`unsafe.Adopt`、`unsafe.Closure` 的含义；`unsafe @export` 的符号就是写的那个名字、按 C 调用约定。

## 5. 实现差距

目前无已知的实现差距。`unsafe.Ptr[func…]`、`unsafe.FuncOf`、`unsafe @export`、`unsafe.Leak`、`unsafe.Adopt`、`unsafe.Closure`、`unsafe.ClosureOf` 及外来线程回调（1.1–1.5）均已实现；视图参数在 C 一侧拆成指针与 `size_t` 长度（`unsafe.FuncOf` 与 `@export` 生成转接入口，1.1、1.2、1.4）；`unsafe.FuncOf` 接受方法表达式 `T.M`（接收者作 C 的第一个参数）和实例化的泛型函数 `f[int]`（1.2）；`goc audit` 列出 `@export` 声明（1.4）。
