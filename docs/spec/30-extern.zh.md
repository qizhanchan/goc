# Spec30. `@extern` 与安全边界

`@extern("sym")` 把一个没有函数体的函数声明绑定到链接符号，按 C 调用约定调用。它是**没有头文件可核对的契约**：编译器查不到这个符号的原型，签名对不对全凭声明的人担保。所以它必须带 `unsafe`，签名只能用 C 可表示的类型，调用是否安全的规则和 `unsafe @contract` 相同。

## 1. 外部代码的三条路径

| 路径 | 编译器核对什么 | 用在哪 |
|---|---|---|
| `import Cpp library "x.h"`，带 `unsafe @trust` 时按签名自动分级（`Spec32.2.2`） | 原型来自头文件，调用由 Clang 生成 | 有头文件的 C/C++ 库 |
| `unsafe @contract func Cpp.f(…)` | 契约和头文件里的原型 ABI 一致（`Spec32.2.13`） | 给头文件里的函数补安全签名，或者把它排除在信任之外 |
| `unsafe @asm func f(…)` | 本包的汇编文件定义了这个函数（`Spec33.3.3`），签名核对不了 | 包自己的汇编例程（包里的 `.s`、`.S` 文件，`Spec33.3.2`） |
| `unsafe @extern("sym") func f(…)` | 什么都核对不了 | 没有头文件：链接脚本的符号、名字由外部规定的汇编例程、手写的 C 桩、不想依赖 Clang 的构建 |
| `unsafe @extern("module", "name") func f(…)` | 什么都核对不了 | WebAssembly 宿主提供的函数（`Spec33.3.4`） |

能用前两条就不用第三条。

## 2. 语法

```
ExternDecl = "unsafe" "@" "extern" "(" string_lit [ "," string_lit ] ")" [ "unsafe" ] "func" identifier Signature .
```

两个字符串的形式只用于 WebAssembly 目标，导入宿主模块 `module` 里的函数 `name`（`Spec33.3.4`）；本篇其余规则对两种形式都适用。

第一个 `unsafe` 属于属性：声明的人担保这条绑定。第二个 `unsafe` 属于函数：调用的人要守约定（见 3.5）。

## 3. 规则

### 3.1 位置

- 只能用在包级的函数声明上。
- 这个声明没有函数体、没有接收者、没有类型参数、不是变参（含类型包）、没有 `move` 参数。
- 不带 `unsafe` 的 `@extern` 是编译错误。
- `sym` 是非空的字符串字面量，写 C 源码里的名字（不含平台自动加的下划线前缀）。
- 多个声明可以绑定同一个符号，各自担保。
- 以 `goc_` 开头的符号保留给运行时，用户代码不能绑定（见 3.8）。

### 3.2 签名里允许的类型

参数和结果只能用下表的类型，其余报错。

| goc 类型 | C 一侧 | 位置 |
|---|---|---|
| `int8`…`int64`、`uint8`…`uint64`、`byte`、`rune` | 同宽度、同符号的整数 | 参数、结果 |
| `int`、`uint`、`uintptr` | 指针宽度的整数（`intptr_t`、`uintptr_t`、`size_t`、`ssize_t`、`ptrdiff_t`）。**不是** C 的 `int`。`wasm32` 上 `int`、`uint` 比它们宽，调用时转换（`Spec33.3.4`） | 参数、结果 |
| `unsafe.CChar`、`unsafe.CInt`、`unsafe.CUInt`、`unsafe.CLong`、`unsafe.CULong` | C 的 `char`、`int`、`unsigned int`、`long`、`unsigned long`，宽度和符号随目标平台的 C ABI | 参数、结果 |
| `float32`、`float64` | `float`、`double` | 参数、结果 |
| `bool` | `bool`（`_Bool`） | 参数、结果 |
| `*T`、`*const T` | 非空的 `T*`、`const T*` | 参数、结果 |
| `?*T`、`?*const T` | 可空的 `T*`、`const T*` | 参数、结果 |
| `unsafe.Ptr[T]` | `T*`，不作任何假设 | 参数、结果 |
| `unsafe.Ptr[func(A) R]` | 函数指针 `R (*)(A)`（`Spec31.1.1`） | 参数、结果 |
| `[]T`、`[]const T` | 连续两个参数：数据指针和长度（`size_t`） | 只能作参数 |

- 五个 `unsafe.C…` 类型是各不相同的具名整数类型，和别的整数类型之间要显式转换（`Spec4.1.1`）。没有头文件核对时，`long` 这类宽度随平台变的类型（LP64 上 64 位，Windows 上 32 位）只有用它们才写得对；有头文件的路径（`import Cpp`）用导入进来的类型。
- 指针和切片的元素 `T` 必须是 **C 布局类型**：上表的标量、C 布局类型的数组 `[N]T`、所有字段都是 C 布局类型的结构体、经 `import Cpp` 导入的类型。所有字段都是 C 布局类型的结构体，其布局由语言保证和同样字段的 C 结构体相同（`Spec32.2.10`）。
- 切片参数展开成"指针在前、`size_t` 长度紧跟在后"。C 函数的长度参数是 `int`、不紧跟指针、或者在指针前面时（`SSL_write(ssl, buf, int n)`、`fwrite(ptr, size, n, f)`），不能用切片参数，要分开写成 `unsafe.Ptr[T]` 和整数。
- 结果至多一个。
- v0.1 不允许：按值传递或返回结构体、`string`、`error`、`Vec`、`Box`、`map`、enum、指向接口的指针、函数类型、指针以外的 `?T`。

### 3.3 借用的假设

声明里的借用类型按如下默认假设理解（同 `Spec32.2.2`），由声明的人担保：

- `*T`、`*const T`、切片参数只在调用期间被使用，不被存下，不交给别的线程。
- 经 `*const T`、`[]const T` 只读不写；切片不越过长度。
- 非空指针的结果确实非空。

### 3.4 结果的借用来源

结果是借用类型（`*T`、`*const T` 及其可空形式）时，必须按省略规则或 `from`（`Spec12.2.7`）有来源。没有来源的指针结果只能写 `unsafe.Ptr[T]`。

```go
unsafe @extern("ring_peek")
func ringPeek(r *const Ring) ?*const byte          // 省略规则：借自 r

unsafe @extern("__error")
unsafe func errnoLocation() unsafe.Ptr[int32]      // 没有来源，只能是裸指针
```

### 3.5 调用是否安全

- 签名里出现 `unsafe.Ptr[T]`（参数或结果）时，声明必须写成 `unsafe func`，否则报错。
- `unsafe func` 的调用要写在 `unsafe(…)` 里（`Spec28.2.2`）；它不能作函数值，不能满足接口方法。
- 其余的 `@extern` 函数调用是安全的，写法和普通函数相同，也可以作函数值。
- 没有裸指针但有别的内存安全前提的函数（比如"参数必须是 `malloc` 得到的"），也应当声明成 `unsafe func`。

`unsafe @contract` 采用同一条规则：含 `unsafe.Ptr[T]` 的契约必须显式写 `unsafe func`。

### 3.6 担保的范围

带 `unsafe` 的 `@extern` 声明等于作者断言：

1. 链接时这个符号存在，并且是按 C 调用约定、参数和结果与 3.2 的映射一致的函数。
2. 它遵守 3.3 的借用假设和 3.4 的来源。
3. 除签名表达的效果之外，它不破坏内存安全。

断言不成立时行为未定义。"不写 `unsafe` 的代码没有内存错误"这条保证，以包里所有 `unsafe @extern`、`unsafe @contract`、`unsafe @trust` 的断言成立为前提（`Spec32.2.15`）。

### 3.7 审核

`goc audit` 列出包和依赖里的全部 `@extern` 和 `@asm`（`Spec33.3.3`）声明，标出哪些调用是安全的、哪些是 `unsafe func`。

### 3.8 运行时的内部绑定不是 `@extern`

工具链自己的运行时（`libgoc_rt`，符号以 `goc_` 开头）跨边界传的是 goc 自己的类型（`string`、切片值、`error`、闭包），这不是 C 可表示的签名，也不是语言的一部分。

- 工具链自身的包（标准库 `std/` 以及工具链的 `compiler/`、`cmd/`、`tests/` 目录下的包）里这类声明改用单独的属性 `@runtime("goc_…")`。
- 其他用户代码写 `@runtime`，或用 `@extern` 绑定 `goc_` 开头的符号，都是编译错误。

## 4. 示例

```go
// 安全可调用：签名里的借用假设由声明担保
unsafe @extern("write")
func cwrite(fd int32, buf []const byte) int      // C：ssize_t write(int, const void*, size_t)

// 调用要 unsafe：返回裸指针
unsafe @extern("malloc")
unsafe func malloc(n uint) unsafe.Ptr[byte]

// 调用要 unsafe：没有裸指针，但 s 必须以 NUL 结尾，签名表达不了
unsafe @extern("strlen")
unsafe func strlen(s *const byte) uint

func use(b []const byte) {
	n := cwrite(1, b)                 // 不需要 unsafe
	p := unsafe(malloc(64))           // 需要
	_ = n
	_ = p
}
```

## 5. 被否决的方案

| 方案 | 否决理由 |
|---|---|
| `@extern` 不需要 `unsafe` | 任何包都能凭一句声明绕过 `Spec32.2.2` 的安全分级，把任意签名绑定到任意符号 |
| `@extern` 只许标准库用，用户一律走 `import Cpp` | 裸机上链接脚本的符号、汇编例程没有头文件；每一处 FFI 都要带上 Clang |
| 运行时的内部绑定共用 `@extern` | 3.2 的类型限制要为数百处传 goc 内部类型的运行时绑定开例外 |
| 含 `unsafe.Ptr` 的声明不强制写 `unsafe func`，隐式要求调用处写 `unsafe` | 签名上看不出调用要 `unsafe` |
| 每次调用 `@extern` 函数都要 `unsafe`（Rust 2021 的做法） | 和 `@contract` 的规则不一致；封装得好的声明也得在每个调用处写 `unsafe`，`unsafe` 失去区分度 |
| 只提供定宽整数，不加 `unsafe.CInt` 等五个 C 整数类型 | 没有头文件核对时，`long` 等宽度随平台变化的 C 类型写不对 |
| 允许 `string`、结构体按值传递 | 没有头文件就无从核对结构体的传参方式；`string` 要不要补 NUL、谁释放，放到有 Clang 核对的路径上做 |

## 6. 前向兼容

v0.1 禁止、以后放开不破坏已有代码：

- `@extern` 用在包级变量上（`environ`、链接脚本的符号）。v0.1 里要拿链接脚本符号的地址，得写一个汇编或 C 的桩函数返回它；这和本规范"没有头文件的场景要有出路"的初衷有距离，是放开时优先考虑的一条
- 结构体按值传递和返回
- `string` 参数（按 `Spec32.2.12` 的 NUL 结尾输入）
- C 的变参函数

发布即固定：

- `@extern` 必须带 `unsafe`
- C 调用约定和 3.2 的类型映射（`int` 是指针宽度，不是 C 的 `int`）
- 调用是否安全由签名决定（3.5）

## 7. 本项不覆盖的缺口

C 回调本语言的函数需要三样东西：C 函数指针的类型、把函数导出给 C 的属性、随回调传递的用户数据的所有权约定。它们在 `Spec31` 规定：`unsafe.Ptr[func(A) R]`、`unsafe.FuncOf`、`unsafe @export`、`unsafe.Leak`/`Adopt`/`Closure`。

## 8. 实现差距

目前无已知的实现差距。3.1–3.5 与 3.8 的检查（`unsafe @extern` 必带 `unsafe`、位置与签名类型检查、无来源指针须为 `unsafe.Ptr`、含 `unsafe.Ptr` 的 `@extern` 与 `unsafe @contract` 须声明为 `unsafe func`、`goc_` 符号与 `@runtime` 分离）、五个 C 整数类型 `unsafe.CChar`、`unsafe.CInt`、`unsafe.CUInt`、`unsafe.CLong`、`unsafe.CULong`（宽度与符号随目标：Windows 与 32 位目标上 `long` 是 32 位，Linux 的 arm64、arm、riscv64 上 `char` 无符号，3.2）均已实现；标准库不再用填充参数绑定 C 变参函数，`open`、`openat`、`fcntl` 经运行时的定参入口调用（3.1）。
