# `goc vet`

[English](vet.md)

`goc vet` 报告能编译的代码里可能的错误，不修改任何文件。

```bash
goc vet                       # 当前目录的包
goc vet ./...                 # 下面的每个包
goc vet std/strings a.goc     # 一个包和一个文件
goc vet -json ./... | jq .    # 给工具用
```

用目录指名的包，先做类型检查和借用检查，包括它的 `_test.goc` 文件；编译错误作为提示报告（`typecheck`），没有编译错误时才运行需要类型的检查。外部测试包（`package x_test`）的文件按它们本来的样子，作为另一个包检查。单独指名的文件、被本平台的构建标记排除的文件，只做基于 token 的检查。

## 选项

| 选项 | 含义 |
|---|---|
| `-checks=a,b` | 只运行这些检查 |
| `-disable=a,b` | 不运行这些检查 |
| `-list` | 列出全部检查：名字、默认开或关、需要 token 还是类型、一行说明 |
| `-json` | 以 JSON 输出到标准输出，代替标准错误上的文本 |
| `-tags=a,b` | 构建标记，同 `goc build` |

没有发现时退出码为 0；有发现时为 1（包括编译错误和读不到的路径）；选项或检查名写错时为 2。

## 输出

文本输出在标准错误上：`文件:行:列: 说明 (检查名)`。

加 `-json` 时每行一个对象（JSON Lines），没有发现就什么都不输出：

```json
{"file":"a.goc","line":3,"column":7,"check":"assign","message":"self-assignment of x"}
```

| 字段 | 类型 | |
|---|---|---|
| `file` | 字符串 | 和参数里的写法一致；参数没有覆盖到的文件用绝对路径；没有位置的错误为 `""` |
| `line` | 数字 | 从 1 起；没有位置时为 0 |
| `column` | 数字 | 按字节，从 1 起；没有位置时为 0 |
| `check` | 字符串 | 检查名，或 `typecheck`、`nolint` |
| `message` | 字符串 | |

`goc lsp` 对打开的文件发布同样的提示（默认开启的检查），来源是 `goc vet`，诊断的 `code` 是检查名。

## 压掉一条提示

```go
k := move name //goc:nolint redundantmove 下面不许再用 name

//goc:nolint doubleoptional 协议里 nil 和"有值但为 nil"不同
var next ??int
```

`//goc:nolint <检查名> <理由>` 压掉一项检查：写在代码后面时作用于本行，单独占一行时作用于下一个不只是注释的行。理由必须写。检查名不存在、缺理由、什么都没压掉，本身都是提示（`nolint`）；这些提示和 `typecheck` 不能被压掉。对应的检查没有运行（被关掉，或包编译不过）时，不报"什么都没压掉"。

## 检查

### 基于 token

| 检查 | 例子 | 提示 |
|---|---|---|
| `printf` | `fmt.Printf("%d %d\n", x)` | 格式要第 2 个参数，调用只给了 1 个 |
| `assign` | `x = x` | 自赋值 |
| `bools` | `a \|\| a` | 重复的条件 |
| `unreachable` | `return 1; f()` | 不可达代码 |
| `structtag` | `` x int `json:x` `` | 值没有加引号 |

### 基于类型

**`compiler`**：`goc build` 打印的警告，只报被检查的包，不报它们的依赖。

**`redundantmove`**（`Spec14.1.1`、`Spec15.2.2`）：表达式、参数或接收者上的 `move`，而类型满足 `Copy` 和 `Owned`，写不写都是复制。

```go
func scale(move n int) int { return n * 2 }   // 写 n int
t := move s                                   // s 是 string：写 t := s
```

泛型函数里，只有约束同时保证两者时才报。不报的情况：函数值和共享句柄（`shared.Ptr`、`sync.Mutex`），它们的移动不只是复制；类型 switch 的操作数；某个已加载的接口也写了 `move` 的方法参数（两边必须一致，这时报接口的声明）；当作值使用的函数，它的类型可能必须带 `move`；函数字面量和函数类型的参数。

**`doubleoptional`**：签名、字段、变量声明里写出的 `?error` 或 `??T`。`error` 本来就可以是 nil；嵌套的可空类型有两种 nil，容易弄混。

```go
func run() ?error      // 写 error
type Job struct{ next ??int }
```

不报的情况：方法 `Next()` 的结果，`for range` 要求在元素类型外再加一层 `?`；表达式里的类型实参（`future.Ready[?error](nil)`）。

**`takenarrowed`**：`mem.Take(&x)` 或 `mem.Replace(&x, …)` 的类型实参靠推断，而 `x` 是此处已知非 nil 的可空值。这时 `&x` 指向里面的值，`x` 里留下的是零值，不会变成 nil。紧接着的下一条语句就给 `x` 重新赋值时不报。

```go
if s.v != nil {
	n := mem.Take(&s.v)         // s.v 现在是 0，不是 nil
	n := mem.Take[?int](&s.v)   // s.v 现在是 nil
}
```

**`asyncblocking`**（`Spec27.3.11`）：`async` 函数调用了同包的函数，后者直接或经同包的其他函数调用了 `@blocking` 的函数。编译器只报直接的调用。不跟踪：经其他包、接口、函数值的调用，以及不是当场调用的函数字面量。

```go
func nap() { time.Sleep(time.Second) }
async func work() { nap() }     // 卡住这个线程上的全部任务
```

**`unassertedprops`**（默认关闭；`Spec3.1.5`、`Spec11.1.2`）：导出的结构体或 enum，没有用 `@assert` 写明 `Copy`、`Zero`、`comparable`、`Owned`、`Sendable`、`Shareable` 中的任何一个。给这样的类型加一个字段，就可能把它从可拷贝变成只能移动，而声明处不报错。提示里列出它现在满足的性质和对应的 `@assert`，保留调用者依赖的那些即可。

```go
type Point struct{ X, Y int }   // 加 @assert(Copy, Zero, comparable, …)
```

## 增加检查

基于 token 的检查写在 `compiler/goc_vet.goc`，它必须同时是合法的 Go：`scripts/vet_check.sh` 拿它和 `go vet` 对比。需要类型的写在 `compiler/goc_vet_typed.goc`。两者都登记在 `vetRegistry`（`compiler/goc_vet_driver.goc`），并在 `tests/vet` 里加用例。默认开启的检查，在 `std/`、`compiler/`、`examples/` 上必须几乎没有误报。
