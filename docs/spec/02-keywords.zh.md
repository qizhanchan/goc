# Spec2. 关键字与预声明标识符

Go 的 25 个关键字全部保留，再加 `unsafe`、`move`、`async`、`await`。其中三个只保留、没有语法：`go`、`chan`、`select`（语言不提供并发的写法，理由和规则见 `Spec26`）。其余 26 个每一个都有语法；`async`、`await` 的语法见 `Spec27`。

## 1. 规则

### 1.1 保留字

共 29 个，不能用作标识符：

```
async        await     break      case    chan
const        continue  default    defer   else
fallthrough  for       func       go      goto
if           import    interface  map     move
package      range     return     select  struct
switch       type      unsafe     var
```

- `move` 引出移动，几处用法含义相同（这个值交出去，原处不再可用）：参数声明 `move x T`、接收者 `(move x T)`（`Spec15`）、表达式 `move x`（`Spec14.1.1`）、函数字面量的捕获方式 `move func(…) {…}`（`Spec19.2.4`）。
- `go`、`chan`、`select` 是保留字，但没有任何语法（`Spec26.1.1`）：不能作标识符，出现在任何位置都是编译错误，诊断专门说明"本语言没有 `go` 语句（channel 类型、`select` 语句），并发由库提供"。保留它们有两个用处：Go 的并发代码搬过来得到的是这条诊断，不是莫名的语法错误；以后要给它们语法不破坏已有代码。
- `<-` 仍是一个记号，按最长匹配切分（同 Go），同样没有语法：`x<-1` 是编译错误，不是 `x < -1`。
- `async`、`await` 是保留字，语法见 `Spec27`：`async` 修饰函数、方法、函数字面量、函数类型和约束里的方法，`await` 是前缀的一元运算符。它们是保留字而不是上下文关键字，因为 `await x` 出现在表达式开头，作上下文关键字时和"名叫 `await` 的函数、变量"分不开（同 `move`）。这两个词在 Go 里是普通标识符：拿它们当名字的 Go 代码搬过来是编译错误，不会静默地换含义（同 `move`）。

### 1.2 上下文关键字

下面的词只在指定位置有特殊含义，别处是普通标识符：

| 词 | 位置 | 含义 |
|---|---|---|
| `enum` | 类型声明里，类型名（和类型参数）之后 | enum 声明（`Spec8`） |
| `from` | 函数签名的结果之后 | 借用来源（`Spec12.2.7`） |
| `library` | `import Cpp` 之后 | C/C++ 头文件导入（`Spec32`） |
| `drop` | 包级声明的开头，后面是 `(` | 析构声明（`Spec16.2.4`） |

在这些位置上它们总是按上表解释：比如不能把一个名叫 `from` 的类型不加括号地写成结果类型。

`const` 是保留字本身，它的几种用法（常量声明、`*const T`、`[]const T`、`const if`/`for`/`switch`）都由保留字引出。

### 1.3 预声明标识符

它们在全局作用域（universe）里，不是保留字。

| 类别 | 标识符 |
|---|---|
| 类型 | `bool` `byte` `rune` `string` `error` `int` `int8` `int16` `int32` `int64` `uint` `uint8` `uint16` `uint32` `uint64` `uintptr` `float32` `float64` |
| 库类型 | `Vec` `Box`（只有这两个，见 `Spec10.1.1`） |
| 约束 | `any` `comparable` `Copy` `Zero` `Owned` `Sendable` `Shareable`（含义见 `Spec24.2.3`） |
| 常量 | `true` `false` `nil` `iota` |
| 函数 | `append` `cap` `copy` `delete` `len` `make` `max` `min` `new` `panic` |
| 包 | `meta`（编译期反射，`Spec25.2.5`），不需要导入 |

Go 有而这里没有的预声明标识符：`clear`、`close`、`complex`、`real`、`imag`、`print`、`println`、`recover`，以及类型 `complex64`、`complex128`。用到它们是"未定义的标识符"；`recover`（`Spec22`）和 `close`（没有 channel，`Spec26.1.1`）另给专门的提示。v0.1 没有复数类型和虚数字面量。

### 1.4 遮蔽

- 预声明标识符可以在内层作用域重新声明，规则同 Go：`func clamp(x, min, max int)`、`len := 3` 都合法，之后这个作用域里那个名字指新声明的东西。
- 例外：`nil`、`true`、`false`、`iota` 在任何位置都不能被重新声明，`nil := 3`、`true := false` 是编译错误。
- 例外：大写开头的预声明库类型 `Vec`、`Box` 在任何作用域都不能被重新声明（`type Vec struct{ X, Y float64 }` 是编译错误）。它们没有带限定的写法：一个包声明了自己的 `Vec`，包里就再也写不出预声明的那个 `Vec[T]`，`append`、`make` 的结果类型也没法写了。别的包导出的同名标识符不受影响（`geom.Vec`）。
- 例外：大写开头的五个预声明约束 `Copy`、`Zero`、`Owned`、`Sendable`、`Shareable` 允许用作**包级函数声明**的名字（如 `io.Copy`、`maps.Copy`、`field.Zero`——它们在包外只能经包名限定访问，且函数名不会遮蔽类型参数的约束位置）；其余任何声明位置（类型、变量、常量、参数、局部变量、类型参数）均不能重新声明这五个名字。

### 1.5 `unsafe`

`unsafe` 是保留字，有三种用法，都不需要导入：

- `unsafe(表达式)`（`Spec28`）；
- `unsafe func`、`unsafe @属性` 里的修饰；
- `unsafe.名字`：`unsafe.Ptr[T]`、`unsafe.Cell[T]`、`unsafe.Closure[F]`、`unsafe.Of`、`unsafe.Cast`、`unsafe.Sizeof`、C 的整数类型 `unsafe.CInt` 等（`Spec30.3.2`）。`unsafe.Ptr[T]` 的全部操作见 `Spec29.2.1`，哪些是不安全操作见 `Spec28.2.2`。

`import "unsafe"` 是编译错误（`unsafe` 不是包）。Go 的 `unsafe.Pointer` 在这里不存在。

### 1.6 空白标识符

`_` 同 Go：可以出现在声明、赋值的左边、参数名、导入名的位置，不引入绑定，不能被读取（另见 `Spec7.1.10` 中带错误结果的 `return`）。

## 2. 被否决的方案

| 方案 | 否决理由 |
|---|---|
| `go`、`chan`、`select`、`<-` 作为并发语法 | 给不出和 Go 对等的含义，见 `Spec26.4` |
| `go` 是库函数、`chan` 是库类型，`select`、`<-` 是语法 | 语法的含义由库决定；`go`、`chan` 成了普通的名字，Go 的 `go f(x)`、`chan int` 搬过来得到的是看不懂的语法错误 |
| `go`、`chan`、`select` 放回普通标识符 | 以后要加回语法会破坏已有代码（`Spec0.2.2`） |
| `move` 作为上下文关键字 | 它要出现在表达式开头（`move x`）和不带名字的参数前（`func(move Vec[int])`），作上下文关键字时后一种写法和"名叫 `move` 的参数"分不开 |
| `async`、`await` 不保留，以后作上下文关键字 | `await x` 出现在表达式开头，作上下文关键字时和"名叫 `await` 的函数、变量"分不开（同 `move`）；先保留，以后放开不破坏已有代码 |
| `async`、`await` 只保留、语法留到后续版本 | v0.1 的 `net`、`net/http`、`database/sql` 会按阻塞写法定型，以后再出一套异步 API。规则见 `Spec27` |
| 预声明约束全部改成小写 | `copy` 已是内建函数名，要换成 `copyable`、`zeroable` 等，与 Go 习惯及现有术语不一致 |
| 预声明标识符一律不许遮蔽 | Go 代码里 `min`、`max`、`len`、`new`、`copy` 作参数名和变量名很常见 |
| `nil`、`true`、`false`、`iota` 也允许遮蔽（同 Go） | 遮蔽它们从来不是有意的；禁止是更严的子集，以后还能放开 |
| `Vec`、`Box` 和五个大写的约束名也照 Go 可以遮蔽 | 它们是常见的用户类型名（几何里的 `Vec`、`Box`），遮蔽之后没有别的写法够得着预声明的那个。先禁止：以后要么放开遮蔽，要么加带限定的写法，都不破坏已有代码 |

## 3. 前向兼容

v0.1 禁止、以后放开不破坏已有代码：

- 复数类型
- `clear`、`print`、`println` 等内建函数
- 给 `go`、`chan`、`select`、`<-` 语法（`Spec26.5`）
- 重新声明 `Vec`、`Box` 和大写的约束名；给预声明标识符加带限定的写法

发布即固定：

- 29 个保留字都不能作标识符（没有语法的三个以后可以有语法）
- 四个上下文关键字的位置
- `nil`、`true`、`false`、`iota` 不可重新声明
- 预声明标识符的拼写，包括五个大写的约束名

## 4. 实现差距

目前无已知的实现差距。`unsafe.CChar`、`unsafe.CInt`、`unsafe.CUInt`、`unsafe.CLong`、`unsafe.CULong`（1.5）已按目标平台的 C ABI 实现（见 `Spec30.3.2`）。
