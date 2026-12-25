# Spec3. 属性、构建指令与 tag

源码里有三种标注，各管一件事：

| 标注 | 写法 | 给谁看 | 改变什么 |
|---|---|---|---|
| 属性 | `@name(参数)`，写在声明前 | 编译器 | 这个声明的语义或布局 |
| 构建指令 | `//goc:name 参数`，写在文件头 | 构建工具 | 这个包怎么编译、链接、运行，哪些文件参与 |
| tag | 字段后面的字符串 | 库（经 `meta`） | 什么都不改，编译器只存不读 |

属性不使用 Go 式的注释指令；构建配置仍然用注释指令，因为它不属于任何一个声明。凡是**担保**（影响内存安全的断言）都必须是带 `unsafe` 的属性，不能藏在注释里。

## 1. 属性

### 1.1 语法和位置

```
Attribute = [ "unsafe" ] "@" identifier [ "(" [ AttrArg { "," AttrArg } ] ")" ] .
AttrArg   = Expression | Type .
```

- 属性写在它修饰的声明之前，可以连写多个，可以各占一行。
- 能被修饰的声明：包级的函数、方法、类型、变量；结构体的字段；`import Cpp` 导入。
- 属性的集合是封闭的（`1.2`）。未知的属性名、用错了位置、参数个数或种类不对、同一个属性重复，都是编译错误。
- 每个属性带不带 `unsafe` 是固定的（`1.2` 的表）。带 `unsafe` 的属性漏写 `unsafe`，或者给不带的属性写了 `unsafe`，都是编译错误（同 `Spec28.2.2`：多余的 `unsafe` 会稀释审计）。例外：一个属性以后放宽成不带 `unsafe` 的，带 `unsafe` 的旧写法只给警告。
- 用户不能定义属性。

### 1.2 v0.1 的属性

| 属性 | 修饰 | 参数 | 含义 | 出处 |
|---|---|---|---|---|
| `unsafe @extern("sym")` | 没有函数体的包级函数 | 符号名 | 绑定到 C 链接符号 | `Spec30` |
| `unsafe @asm` | 同上 | 无 | 函数体在本包的汇编文件里；符号由包和函数名决定，链接前核对有定义 | `Spec33.3.3` |
| `@runtime("sym")` | 同上，只有标准库能用 | 符号名 | 绑定到运行时的内部入口 | `Spec30.3.8` |
| `unsafe @export("sym")` | 有函数体的包级函数 | 符号名 | 按 C 调用约定导出这个符号 | `Spec31.1.4` |
| `unsafe @contract` | `func Cpp.名字(…)` 声明 | 无 | 给头文件里的函数补安全签名 | `Spec32.2.13` |
| `unsafe @assume(P, …)` | 类型声明 | `Sendable`、`Shareable` | 断言这个类型满足这些属性约束 | `1.3`、`Spec11` |
| `@assert(P, …)` | 类型声明 | `Copy`、`Zero`、`comparable`、`Owned`、`Sendable`、`Shareable`、`CLayout` | 推导出的性质不满足时在声明处报错；不改变推导 | `1.5` |
| `unsafe @trust` | `import Cpp` 导入 | 无 | 担保经这个导入看到的函数符合按签名自动分级的假设 | `Spec32.2.3` |
| `unsafe @relocatable` | `import Cpp` 导入 | 一个或多个 C++ 类型 | 断言这些 C++ 类可以按位搬移 | `1.6` |
| `unsafe @implements(Cpp.X)` | 结构体类型 | 一个 C++ 类 | 按 `X` 的子类布局，检查覆盖了它的纯虚函数；担保见 `1.4` | `1.4`、`Spec31.1.6` |
| `@packed` | 结构体类型 | 无 | 字段之间不填充，对齐为 1；字段不能借用（`1.4`） | `1.4` |
| `@align(n)` | 结构体类型、字段、包级变量 | 常量，2 的幂 | 对齐至少为 `n`；只能调高不能调低 | 本节 |
| `unsafe @section("name")` | 包级函数、包级变量 | 段名 | 放进指定的链接段；担保见 `1.4` | `1.4` |
| `unsafe @interrupt`、`unsafe @interrupt(Name)` | 包级函数 | 可选的异常名 | 作为中断处理函数导出；担保见 `1.4` | `1.4`、`Spec0.5.5` |
| `@blocking` | 函数、方法 | 无 | 会阻塞调用它的线程；`async` 函数体里直接调用它是编译错误 | `Spec27.3.11` |
| `@noreturn` | 函数、方法 | 无 | 调用它之后的代码到不了：调用语句同 `panic` 一样结束这条路径（缺 `return` 的检查、`Spec7.1.10` 都按此处理）。它没有结果；有函数体的，函数体里不能 `return`，也不能走到末尾（以 `panic`、`@noreturn` 的调用或无限循环结束），由编译器检查；没有函数体的（`@runtime`、`unsafe @extern`、`unsafe @asm`）由绑定的符号担保 | 本节 |
| `@track_caller` | 有函数体的函数、方法；标准库的 `@runtime` 函数 | 无 | 调用者传入调用点；函数体里的 panic 和检查失败报出这个调用点；不能作为值使用 | `Spec34.7` |

v0.1 没有的：`@bits`（位域）、内联控制（`@inline`、`@noinline`）、用户属性。

### 1.3 `@assume` 的含义

`unsafe @assume(P, …)` 写在类型声明前，`P` 是 `Sendable` 或 `Shareable`。它替换掉按字段推导的结果（`Spec11.1.2`）：

- 用在没有类型参数的类型上：断言这个类型满足 `P`。
- 用在泛型类型上：断言**类型实参都满足 `P` 时**，这个实例满足 `P`。`unsafe @assume(Sendable) type List[T any] struct{…}` 之下，`List[int]` 满足 `Sendable`，`List[shared.Ptr[X]]` 不满足。
- 要的条件不是这个形状时（比如 `sync.Mutex[T]` 是"`T` 可转移时可共享"），v0.1 写不出来；这类类型在 `Spec10.1.5` 里。
- 它不能断言 `Owned`、`Copy`、`Zero`、`comparable`：这几个性质错了，不需要多线程就是内存错误，一律按字段推导。

### 1.4 几个属性的担保和限制

- **`unsafe @section("name")`** 担保：把这个声明放进这个段，不改变程序的含义，只影响它在镜像里的位置。反例：`.init_array`（Mach-O 的 `__mod_init_func`）里的函数指针会在运行时和包初始化之前被调用，读到还没初始化、没有零值的包级变量（`Spec17.2.2`）；可写的变量放进只读段，函数放进不可执行的段，都是内存错误。
- **`unsafe @interrupt`** 担保：处理函数（连同它调用的一切）不进入被打断的代码可能正在执行的不可重入的代码：分配器、运行时、库里不可重入的部分（比如并发框架的调度器），以及不经同步就和被打断的代码共享的数据结构。它可以在任意指令处打断任何代码，编译器在 v0.1 不检查这一点。
- **`unsafe @implements(Cpp.X)`** 担保 C++ 一侧：
  1. 调用覆盖的方法时，实参满足按 `Spec32.2.2` 对应过来的类型和借用假设；
  2. 只在这个对象活着、没有被移走时调用；
  3. 并发地调用只发生在类型满足 `Shareable` 时，在别的线程上调用只发生在类型满足 `Sendable` 时；
  4. 不经虚析构函数释放这个对象，除非它就是 C++ 分配的。

  理由同 `Spec31.1.4` 的 `@export`：C++ 按虚函数调用它，等于 C 按名字调用导出的函数。C++ 保存对象地址的途径本来就有检查：写裸指针字段要 `unsafe`（`Spec28.2.1`），经 `lifetime_capture_by` 交出去时借用一直活着，对象不能被移动。
- **`@packed`**：路径经过 `@packed` 结构体的字段、而这个字段的类型对齐要求大于 1 的位置，**不能被借用**：显式的 `&`、实参位置的隐式借用（`Spec13.1.5`）、指针接收者的方法、按引用的 `range`、取视图，都是编译错误。那样得到的指针没有按类型对齐，经它访问是未定义行为（`Spec29.1.1`）。整体读写、按值传递可以；销毁这样的字段时，编译器先把它按位搬到对齐的临时位置（`Spec16.2.3`）再销毁。

### 1.5 `@assert`：核对推导出的性质

`@assert(P, …)` 写在类型声明前，`P` 取自封闭的列表：`Copy`、`Zero`、`comparable`、`Owned`、`Sendable`、`Shareable`、`CLayout`（`CLayout` 是 `Spec32.2.10` 里的"C 布局"）。

```go
@assert(Copy, Zero, CLayout)
type Header struct { magic uint32; len uint32 }
```

- 它**不参与推导**，只核对：按 `Spec11.1.2`（以及 `Spec32.2.10`）推导出的结果不满足 `P` 时，在这个声明处报错，指出是哪个字段（载荷、元素）破坏了它。给类型加字段改变了性质，错误出现在类型的作者这里，不在远处的下游。
- 它不担保任何东西，所以不带 `unsafe`（`1.1`）。
- 泛型类型：在类型参数的约束之下核对，约束允许的每一个实例都必须满足。`@assert(Copy) type Pair[T Copy] struct{ a, b T }` 成立；`@assert(Copy) type Box2[T any] struct{ v T }` 是编译错误。
- 和 `unsafe @assume` 同时写时，`@assume` 先替换推导的结果（`1.3`），`@assert` 核对替换之后的结果。
- enum 写 `@assert(Zero)` 而没有标 `default` 的变体（`Spec8.2.2`），是编译错误。

### 1.6 `@relocatable` 取代 `//goc:relocatable`

断言"某个 C++ 类可以用 `memcpy` 移动"若出错会导致内存错误，因此不作注释指令，写成导入上的 `unsafe` 属性：

```go
unsafe @relocatable(Cpp.ns.T, Cpp.ns.U)
import Cpp library "x.h"
```

`goc audit` 把它和其他 `unsafe` 属性一起列出。

## 2. 构建指令

### 2.1 语法和位置

- 一行注释，以 `//goc:` 开头（`//` 和 `goc:` 之间没有空格），从行首写起。
- 只能出现在文件头：`package` 子句之前。别处出现的 `//goc:` 注释是编译错误，`//goc:nolint` 除外（`2.4`）。
- 指令的集合是封闭的（`2.2`、`2.4`）。未知的指令名是编译错误。
- 除 `build` 外，指令作用于整个包：包里各文件的指令合并。

### 2.2 v0.1 的指令

| 指令 | 含义 |
|---|---|
| `//goc:build 表达式` | 这个文件只在表达式为真时参与编译（`2.3`） |
| `//goc:cflags [OS] 选项…` | C/C++ 导入的选项：`-I` 只用于这个包的头文件查找；`-D`、`-U`、`-std=` 合并到整个构建（`Spec32.2.16`） |
| `//goc:ldflags [OS] 选项…` | 链接选项 |
| `//goc:libpath 文件` | 要链接的库或目标文件 |
| `//goc:pkg-config 名字…` | 用 pkg-config 查到的编译和链接选项 |
| `//goc:cxxstdlib system` | 用平台自己的 C++ 标准库（`Spec0.5.3`）；作用于整个构建（`Spec32.2.16`） |
| `//goc:target 三元组` | 目标平台，只在主包里有效；和命令行的 `-target` 必须一致（`Spec33.1.2`） |
| `//goc:runner 命令` | `goc run`、`goc test` 用来运行程序的命令，只在主包里有效（`Spec33.4`） |

- `[OS]` 是可选的操作系统名，多个用 `|` 连接：`//goc:ldflags darwin -framework Accelerate`。
- **依赖包的限制**：主模块和标准库以外的包，`ldflags`、`libpath`、`pkg-config` 只能指名要链接的库（`-lname`、`-Ldir`、`-framework Name`、`-Wl,-rpath,dir`、库文件）；`cflags` 只能是 `-D`、`-I`、`-U`、`-std=`。其余选项可以在构建机器上执行代码，是编译错误。
- **所有包的限制**：`-D`、`-U` 不能指名 `_LIBCPP_`、`_GLIBCXX_`、`__` 开头的宏；各包的 `-D`、`-U`、`-std=`、`cxxstdlib` 冲突是编译错误（`Spec32.2.16`）。

### 2.3 条件编译

`//goc:build` 的表达式由标记和 `&&`、`||`、`!`、括号组成（同 Go 的 `//go:build`）。

- 预定义的标记：操作系统（`darwin`、`linux`、`windows`、`none`、`wasip1`、`wasip2`）、处理器架构（`arm64`、`amd64`、`arm`、`riscv64`、`wasm` 等）、`unix`（`darwin || linux`）、`wasi`（`wasip1 || wasip2`）。标记按目标取（`Spec33.1.3`）。
- 构建时可以用 `-tags` 加自定义标记。
- 一个文件至多一条 `//goc:build`。
- **文件名后缀**也是约束，规则同 Go：去掉 `.goc` 和可能有的 `_test` 之后，文件名以 `_OS`、`_ARCH` 或 `_OS_ARCH` 结尾时（`OS`、`ARCH` 是上面预定义的操作系统名和架构名），这个文件只在对应的平台上参与编译。`net_linux.goc` 只用于 Linux，`asm_arm64.goc` 只用于 arm64，`sys_darwin_arm64.goc` 两者都要满足。
  - 后缀前面必须还有名字和下划线：`linux.goc` 不算。
  - `unix`、`wasi` 不是后缀，要用 `//goc:build unix`、`//goc:build wasi`。
  - 包里的汇编文件（`.s`、`.S`）也按文件名后缀选择（`Spec33.3.2`）。
  - 同时有后缀和 `//goc:build` 时，两者都要成立。
- `_test.goc` 结尾的文件只在测试时参与。
- 函数体里的平台分支用 `const if`，条件是 `meta.OS`、`meta.Arch` 这两个字符串常量：

  ```go
  const if meta.OS == "linux" {
  	return epollWait(fd)
  }
  ```

### 2.4 `//goc:nolint`：工具指令

`//goc:nolint 检查名 理由…` 压掉 `goc vet`（`Spec0.5.4`）的一条提示。它不是构建指令：编译器允许它出现在文件的任何位置，并且忽略它，所以它既不影响编译，也不影响 `goc build` 自己打印的警告。

- 写在代码后面时，作用于本行；单独占一行时，作用于下一个不只是注释的行（因此可以连写几条）。
- 只能指名一项检查，理由必须写。检查名不存在、缺理由、什么都没压掉，这三种情况本身就是 `goc vet` 的提示。

```go
k := move name //goc:nolint redundantmove 下面不许再用 name
```

## 3. tag

### 3.1 tag

- 结构体字段声明和 enum 变体声明后面可以跟一个字符串字面量（普通的或原始的）。
- 编译器不解释它，只把它交给 `meta`（`f.Tag(key)`，`Spec25.2.5`）。它不影响类型的相同性。
- 约定的格式同 Go：`` `key:"value" key2:"value2"` ``。`meta` 的 `Tag(key)` 按这个约定取值。
- 格式不合约定时 `goc vet` 报告。v0.1 不能在编译期调用函数（`Spec25.2.3`），所以库是在运行时解析 tag 的，"tag 写错是编译错误"要等编译期调用进了语言才成立。

## 4. 不属于这三类的注释

- `//line 文件:行`：编译器用它换算诊断和调试信息里的位置（`Spec0.5.4`）。由工具生成，不手写。
- `//go:embed 模式…`：和 Go 一样，紧挨在一个写了类型、没有初始化式的包级变量声明前面（中间可以有空行和 `//` 注释）。变量类型是 `string`、`[]const byte`（Go 的 `[]byte`：包级变量只读，字节是静态视图，`Spec17.2.1`）或 `embed.FS`，编译器给它生成装着文件内容的初始化式。模式规则同 Go 的 `cmd/go`：相对源文件所在目录，`path.Match` 通配，目录嵌入整棵树但跳过以 `.` 或 `_` 开头的名字（模式以 `all:` 开头时不跳过）；匹配不到文件、含 `.`/`..` 元素、`string`/`[]const byte` 对应的不是恰好一个文件，都是编译错误。`embed.FS` 有一个由编译器填写的导出字段 `Files`（Go 的是未导出字段）。
- 文档注释、测试里的 `// Output:`：是工具的约定，不是语言的一部分。

## 5. 被否决的方案

见 [Spec35](35-rationale.zh.md) 的 Spec3 一节。

## 6. 前向兼容

v0.1 没有、以后可以加而不破坏已有代码：`@bits`、内联控制、用户定义的属性、更多的预定义标记和指令、`@assume` 的条件形式（`Shareable if T Sendable` 一类）；编译器检查的、不带 `unsafe` 的 `@interrupt`（处理函数只用核心层，不分配，不碰 `rc`、`cell.Var`），和 `unsafe @interrupt` 并存；读写 `@packed` 字段的裸指针写法（同 Rust 的 `&raw`）。

发布即固定：三类标注的分工；担保必须是 `unsafe` 属性；`@packed` 的字段不能借用；未知的属性和指令报错；文件名后缀 `_OS`、`_ARCH`、`_OS_ARCH`、`_test` 的含义。

## 7. 实现差距

- **错误类型上的 `unsafe @assume(Sendable, Shareable)`**（1.3）在转成 `error` 时不起作用：含裸指针的类型仍被拒绝（"error type E holds a raw pointer"）。`tests/goc/open/assume_error.goc`。
