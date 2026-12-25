# 从 Go 迁移到 goc

> **语言**：[English](from-go.md) | 中文

这份指引写给要把 Go 代码移到 goc 的人。它不重复规范，而是把移植时最常碰到的改写集中在一处：
Go 里这样写，goc 报什么错，改成什么样。每一节末尾链到规范里对应的章节，规则以规范为准。

内容来自真实移植：把一个约 10 万行的 Go 服务（OLAP 引擎 q-search）整体改写成 goc 时踩过的坑。
文中的报错都是当前编译器的原文，示例都编译运行过。

---

## 0. 先知道这三件事

1. **同形同义**（[Spec0 §2.3](../spec/00-overview.zh.md)）：和 Go 写法相同的代码，要么意思相同，要么编译不过，
   不会悄悄换了意思。所以迁移的过程就是：把 Go 代码拷过来，逐个改掉编译器报的错。
2. **没有 GC**：值有唯一的主人，离开作用域就销毁；别处拿到的是借用。Go 里「随手拿个指针存起来」的写法，
   在这里要么是借用（不能活得比主人久），要么是 `Box[T]`（自己拥有堆上的对象）。
3. **报错会告诉你怎么改**：大部分报错在冒号后直接给出改法（`write move b to hand it over`、
   `write x.(?T)`……）。末尾括号里的标签（如 `(12 T1)`）是规则编号，看前面的文字就够了。

---

## 1. 工具链

| Go | goc |
|---|---|
| `go.mod` | `goc.mod`（goc 不读 `go.mod`）：`module example.com/app`，`require` / `replace 路径 => 目录` 写法同 Go；`go.work` 对应 `goc.work`（[模块](../modules.zh.md)） |
| `*.go` | `*.goc` |
| `go build/run/test/vet ./...` | `goc build/run/test/vet ./...` |
| `go test ./pkg -run X` | `goc test -run X ./pkg`：标志写在包路径**前面**，写在后面会被当成文件名 |
| 一个文件 import 了，同包其他文件也能用？ | 不能，和 Go 一样按文件。漏了会报 `undefined: strings (this file does not import it)` |

标准库对 Go 的覆盖情况见 [docs/STDCOV.md](../STDCOV.md)。缺的 API 不会静默替代，而是编译不过。

---

## 2. 速查表

左边是 Go 写法，中间是 goc 的报错（节选），右边是改法。

| Go 写法 | goc 报错 | 改成 |
|---|---|---|
| `return &T{...}` | `returned value borrows the temporary …, which ends with the function` | `return Box(T{...})`，返回类型 `Box[T]`（§3.2） |
| `return nil, err`（结果是指针） | `cannot use value of type untyped nil as *T value` | `return _, err`（§3.3） |
| `p == nil`、`m == nil`、`s == nil` | `cannot compare … with nil: nil belongs only to ?T and error` | 可能为空就声明成 `?T`；map/切片用 `len(x) == 0`（§3.3） |
| `var r io.Reader = …` | `interface Reader is not a value type: own it with Box[Reader], borrow it with *Reader or *const Reader` | `Box[io.Reader]` 拥有，`*io.Reader` / `*const io.Reader` 借用（§3.6） |
| `e, ok := err.(*MyErr)` | `invalid type assertion: operand of type error is not an interface (use errors.As[T](err) …)` | `if e := errors.As[MyErr](err); e != nil { … }`（§3.6） |
| `v, ok := x.(T)` | `no comma-ok type assertion: write x.(?T)` | `if v := x.(?*T); v != nil { … }`（§3.6） |
| `b := []byte(s)` | `cannot convert value of type string to type []uint8` | `Vec[byte](s)`（§3.5） |
| `s := []int{1,2}; s = append(s, 3)` | `first argument to append must be a Vec, not []int: a view cannot grow` | `s := Vec[int]{1, 2}`（§3.5） |
| 结构体字段 `cb func()` | `function type func is not a value type: own a function with Box[func]` | `cb Box[func()]`，赋值 `Box(func() {...})`（§3.8） |
| 返回捕获了局部变量的闭包 | `returned value borrows n, which ends with the function: write move func …` | `Box(move func() …)`，可变状态放进 `shared.Var[T]`（跨线程用 `sync.Mutex[T]`）（§3.8） |
| 把值传走后接着用 | `b is moved here: write move b to hand it over, or borrow it` | 调用处写 `move b`；还要用就传借用或 `Clone()`（§3.1） |
| `go f()` | `go is a reserved word with no syntax … concurrency comes from libraries such as std/thread` | `thread.Spawn(Box(move func() {...}))`（§3.9） |
| `chan T`、`select` | 同上 | `queue.Queue[T]`（§3.9） |
| 循环里 `defer` | `defer is allowed only directly in a function body` | 把循环体包成 `func() { …; defer …; … }()`（§3.11） |
| `recover()` | `undefined identifier recover: use runtime.Catch or future.Catch …` | panic 只用于 bug，可预期的失败返回 `error`；要让进程活下来，在边界上写 `err := runtime.Catch(func() {…})`（异步用 `future.Catch`）（§3.11） |

---

## 3. 分主题说明

### 3.1 参数默认是只读借用；要改用 `*T`，要拿走用 `move`

| 参数写法 | 可复制的类型（int、小结构体……） | 只能移动的类型（含 `Vec`、`map`、`Box` 的结构体……） |
|---|---|---|
| `x T` | 拷贝一份，随便改，不影响调用方 | **只读借用**：不能赋值、修改、移出 |
| `x *T` | 可写借用 | 可写借用 |
| `move x T` | 无意义 | 拿走所有权，调用方变量失效；调用处写 `move x` |

```go
type Buf struct{ data Vec[byte] }

func size(b Buf) int            { return len(b.data) }   // 只读借用
func grow(b *Buf)               { b.data = append(b.data, 'x') }
func keep(move b Buf) Vec[byte] { return move b.data }   // 拿走

grow(&b)
n := size(b)
kept := keep(move b) // 此后不能再用 b
```

Go 里没有 `move`，所以移植时编译器会在三种地方要你补：函数体移走或修改了只能移动的参数（声明处加 `move`）、
把只能移动的变量交出去（使用处加 `move`）、方法把参数里的借用存进接收者（声明处加 `move`）。
`return` 语句里不用写 `move`：`return b`、`return keep(b)`、`return S{f: b}` 都移走 `b`，因为函数到此结束。

→ [Spec13](../spec/13-params-and-borrows.zh.md)、[Spec14](../spec/14-moving-out.zh.md)、[Spec15](../spec/15-move-params.zh.md)

### 3.2 指针：`*T` 是借用，Go 的堆指针是 `Box[T]`

goc 的 `*T` 只是借用，不能活得比它指向的东西久。Go 里「`&T{}` 放到堆上、到处传」的指针，对应的是 `Box[T]`：

```go
func mk() Box[T] { return Box(T{n: 1}) } // Go: return &T{n: 1}
```

`Box[T]` 只能移动，不能复制；两个 `Box` 不能用 `==` 比地址，要比内容写 `*a == *b`。
几处共用同一个值时，只读用 `shared.Ptr[T]`，要改用 `shared.Var[T]`（`Get`、`Set`、`With(func(x *T) {…})`）；跨线程用 `sync.Mutex[T]`。选哪个见 `Spec10.1.4`。

Go 里被闭包捕获、逃逸到堆上的变量，这里写成 `n := shared.NewVar(0)`。

→ [Spec10](../spec/10-library-types.zh.md)、[Spec11](../spec/11-type-properties.zh.md)

### 3.3 nil 只属于 `?T` 和 `error`

可能为空的值要明确写成可选类型 `?T`：`?Box[Node]`、`?*const T`、`?Vec[int]`。

- **收窄**：`if x != nil { … }` 之后，`x` 在块里就是 `T`。局部变量、局部变量的字段（`n.next`）、
  局部的指针所指的位置（`*p`、`p.next`）都能收窄；包级变量和容器的元素不能。
- **位置可能被改了，收窄就结束**：给它赋值，或者把到达它的指针交给可能写它的代码（`reset(h)`、`h.Close()`），
  同一个循环里后面的也算。再测试一次，或者用 `mem.Take` 拿出来，用完再放回：

  ```go
  func (h *Holder) drain() int {
      v := mem.Take(&h.cur) // h.cur 现在是 nil
      if v == nil {
          return 0
      }
      n := len(v)
      h.cur = move v // 需要的话放回去
      return n
  }
  ```

- **默认值**：`x ?? def`。编译器知道左边不可能为 nil 时会报错（`the left operand of ?? cannot be nil: it is known not to be nil here`），删掉 `??` 即可。
- **没有零值的结果**：出错路径写 `return _, err`，不要编造一个占位值。
- **map 和切片**没有 nil，零值就是空的：`len(m) == 0`，向「nil map」写入是合法的。

→ [Spec6](../spec/06-optional.zh.md)、[Spec7](../spec/07-absence-and-maps.zh.md)

### 3.4 map

| 写法 | 含义 |
|---|---|
| `v := m[k]`、`m[k] += 1`、`m[k] = append(m[k], x)` | 同 Go（值类型要有零值） |
| `v, ok := m[k]` | 值可复制且有零值时同 Go，否则编译错误 |
| `if p := &m[k]; p != nil { … }` | 查找：得到 `?*V`，不存在为 nil。值不能复制时用它 |
| `m[k].f = x` | 合法（Go 里不合法）：不存在就先插入零值 |
| `for k, v := range m` | `v` 可复制时是拷贝，只能移动时是只读借用；要改元素写 `for k := range m { … m[k] … }` |

遍历时不能增删元素（Go 允许）；没有 GC，旧的存储在扩容时就释放了。

→ [Spec7 §1.3–1.8](../spec/07-absence-and-maps.zh.md)、[Spec21](../spec/21-range.zh.md)

### 3.5 切片：`Vec[T]`、`[]T`、`[]const T`

| goc | 是什么 | 对应 Go |
|---|---|---|
| `Vec[T]` | 拥有、可增长 | 你 `append` 的那种切片 |
| `[]T` | 可写视图，不能增长，没有 cap | 函数参数里只读写不扩容的切片 |
| `[]const T` | 只读视图 | 只读参数 |

- `append` 只能用在 `Vec` 上；`v[a:b]` 得到视图。
- `[]byte(s)` → `Vec[byte](s)`；`make([]T, n)` → `make(Vec[T], n)`。
- `return []int{1, 2, 3}` 不行（视图借用的是块内的数组），返回 `Vec[int]{1, 2, 3}`。
- 元素不能复制时，`append(dst, src...)` 会报 `Index cannot be copied; append them one by one, moving each`：
  逐个 `move` 进去，或给类型写 `Clone()`。

→ [Spec5](../spec/05-error-string-slices.zh.md)、[Spec10](../spec/10-library-types.zh.md)

### 3.6 接口不是值；sum type 用 enum

裸接口类型不能当字段、局部变量、结果、容器元素。三种持有方式：

| 写法 | 含义 |
|---|---|
| `Box[I]` | 拥有（堆上的对象） |
| `*I` | 可写借用，所有方法都能调 |
| `*const I` | 只读借用，只能调只读方法 |

参数里直接写 `I` 是 `*const I` 的简写。**改状态的方法要 `*I`**：`io.Reader` 的 `Read` 会推进读位置，
所以 `func readAll(r io.Reader)` 会报 `cannot call mutating method Read on read-only *const Reader`，改成：

```go
func readAll(r *io.Reader) string { … }

sr := strings.NewReader("hello")
readAll(&sr)
var rb Box[io.Reader] = Box(strings.NewReader("boxed"))
readAll(&rb)
```

类型断言只有指针形式：`x.(*T)`（失败 panic）、`x.(?*T)`（失败为 nil）。没有 comma-ok。

错误按具体类型取：

```go
type MyErr struct{ code int }
func (e *const MyErr) Error() string { … }

return Box(MyErr{code: 7})           // Go: return &MyErr{...}
if e := errors.As[MyErr](err); e != nil { use(e.code) }
errors.Is(err, io.EOF)                // 同 Go
```

`fmt.Errorf` 可以有多个 `%w`，`errors.Join` 也能被 `errors.Is` / `errors.As` 看穿。

Go 里「一个接口 + 若干实现类型 + type switch」表达「几选一」的写法，在 goc 里用 enum 更直接：

```go
type Shape enum {
    Circle float64
    Rect   struct{ W, H float64 }
    Empty
}

func area(s *const Shape) float64 {
    switch x := s.(type) {
    case Shape.Circle:
        return 3 * *x * *x
    case Shape.Rect:
        return x.W * x.H
    default: // 不写 default 就要列全所有变体
        return 0
    }
}

shapes = append(shapes, Shape.Circle(1), Shape.Empty)
```

- 构造：`Shape.Circle(1)`；没有载荷的变体直接写 `Shape.Empty`。
- 借用 switch（`s.(type)`，`s` 是指针或变量）里 `x` 借用载荷；要拿走载荷写 `switch x := (move s).(type)`。
- 只比变体不取载荷：`switch *e { case Empty: … }`，变体名不带类型前缀。

→ [Spec5 §1](../spec/05-error-string-slices.zh.md)、[Spec8](../spec/08-enum.zh.md)、[Spec23](../spec/23-interface-types.zh.md)

### 3.7 泛型

基本同 Go。差别：函数体里类型参数 `T` 的值按「只能移动」检查（不能复制、赋值出去），除非约束保证可复制。
跨线程、存放用的约束写在类型参数上：`[T Sendable & Owned]`。

→ [Spec24](../spec/24-generics.zh.md)、[Spec11](../spec/11-type-properties.zh.md)

### 3.8 函数值与闭包

| 场景 | 写法 |
|---|---|
| 参数里的回调 `f func(int)` | 同 Go，传字面量或函数名；闭包可以改外层变量 |
| 存起来（字段、变量、容器、结果） | `Box[func(…)]`，值用 `Box(func(…) {…})` |
| 返回捕获局部变量的闭包 | `Box(move func(…) {…})`：把捕获的值移进闭包 |
| 闭包需要改它捕获的东西 | `move func` 只读它捕获的值；把可变状态放进 `shared.Var[T]`（单线程）或 `sync.Mutex[T]`（跨线程） |

```go
func counter() Box[func() int] {
    n := shared.NewVar(0)
    return Box(move func() int { n.Set(n.Get() + 1); return n.Get() })
}
```

报错 `a move func only reads what it captures, but it changes req` 时，通常最省事的改法是把闭包体抽成
一个普通函数，参数里传指针，闭包里只调用它。递归闭包、方法值 `x.M`、`f == nil` 都不支持。

→ [Spec19](../spec/19-function-values.zh.md)

### 3.9 并发：没有 `go` / `chan` / `select`

语言只认识线程，并发由库提供：

| Go | goc |
|---|---|
| `go f()` | `th := thread.Spawn(Box(move func() { … }))`，`th.Join()` |
| `chan T` | `queue.New[T](n)`：`Send`、`TrySend`、`Recv`（返回 `?T`，关闭且取完后为 nil）、`Close` |
| `sync.Mutex` + 它保护的字段 | `sync.Mutex[T]` 直接包住数据：`m.With(func(s *T) { … })`。它是句柄，复制后指向同一份数据 |
| 包级变量随意读写 | 只有 `Shareable` 的类型能读；写要用 `sync.Mutex[T]`、原子类型或 `unsafe` |

```go
q := sync.NewMutex[int](0)
th := thread.Spawn(Box(move func() { q.With(func(x *int) { *x = 42 }) }))
th.Join()
```

数据竞争在编译期拦住：能跨线程传的类型是 `Sendable`，能共享的是 `Shareable`，编译器自动推导。

→ [Spec26](../spec/26-concurrency.zh.md)、[std 并发设计](../std/02-concurrency-and-async.zh.md)

### 3.10 网络服务：async/await 加每核事件循环

Go 靠「goroutine + 阻塞调用」写服务；goc 用每核一个事件循环上的 `async` 函数。`net/http` 的 handler 是
`async` 的，里面不要做阻塞的事（读写文件、大计算、阻塞锁）：交给 `exec.Offload` 放到工作线程，`await` 它的结果。

```go
async func handle(rt *const exec.Rt, …) error {
    res := await exec.Offload[Result](rt, Box(move func() Result { return compute(…) }))
    …
}
```

`async` 和 `await` 在 goc 里是关键字。

→ [Spec27](../spec/27-async.zh.md)、[std 并发设计 §3–4](../std/02-concurrency-and-async.zh.md)

### 3.11 defer、panic、资源释放

- `defer` 只能写在函数体最外层；循环里要每轮执行，就把循环体包成立即调用的函数。
- 没有 `recover`。没人接的 panic 直接结束进程，不执行 `defer`。要隔离一段代码（一次请求、一个插件），用 `runtime.Catch(f)`、`future.Catch(f)`：panic 展开到这里，沿途执行 `defer` 和析构，变成一个 `error`（带消息和调用栈）。`net/http` 的服务端已经给每个请求包了一层。WebAssembly 和裸机上不支持。可预期的失败一律返回 `error`。
- 文件、连接等在离开作用域时自动关闭；`defer f.Close()` 仍然可写，意思相同。`g := f` 复制文件是编译错误。

→ [Spec20](../spec/20-defer.zh.md)、[Spec22](../spec/22-panic.zh.md)、[Spec16](../spec/16-destruction.zh.md)

### 3.12 性能：大的值与字符串

- **`?T`、`Vec`、enum 和嵌套结构体都直接存在里面**，而 Go 往往只放一个指针。移动一个值要拷贝它的全部字节，从某处移走（`mem.Take`、`move x.f`）还要把原处清零。几十个这样的字段就可能有几 KB；如果每个 token 都要压栈、出栈、取走一次，时间就全花在 `memmove` 上。最常见的是语法分析器的值栈：Go 里每种值一个字段的 `%union`，应改成 `enum`，大的载荷放进 `Box`；或者让值留在栈上原处不动。
- **保存一个字符串要做一次原子加，销毁时再做一次原子减。** 把 `s` 或 `s[i:]` 传给只读它的函数，两样都不用。
- 释放内存算在自己的工作里，没有另一个核上的回收器代劳：热循环里复用 `Vec`（`Clear`）。

→ [Spec14](../spec/14-moving-out.zh.md)、[Spec5](../spec/05-error-string-slices.zh.md)

### 3.13 和 Go 一样的部分

结构体嵌入（字段/方法提升，规则同 Go；不能把外层结构体当成嵌入类型传）、字符串操作和 `range` 字符串、
`switch`/`for`/`if`、方法、可变参数、常量与 iota、struct tag（`encoding/json` 认 `json:"…,omitempty"`，
`?T` 字段为 nil 时省略）。数值上只有两处不同：没有复数；浮点转整数溢出时取饱和值、NaN 得 0。

→ [Spec9](../spec/09-embedding.zh.md)、[Spec4](../spec/04-numerics.zh.md)

---

## 4. 迁移一个 Go 项目的做法

这是把 q-search 移过来时用下来有效的流程。

1. **从叶子包开始**，一个包一个包移。被依赖的先移，每移完一个就 `goc vet` 到干净。
2. **文件一一对应**，在文件头写上 `Ported from <原文件>`；出于所有权不得不改结构的地方，用注释说明 Go 原来怎么写、
   这里为什么不同。以后对照 Go 版本排查问题时省很多事。
3. **用 Go 版本当判据**：同样的输入，比较两边的输出（最好逐字节）。Go 那边的测试工具、语料、压测脚本可以
   原样拿来，只把被测对象换成 goc 版本。
4. **最常见的结构调整**：
   - 多个 goroutine 共享并修改的状态 → `sync.Mutex[T]` 句柄，克隆句柄给各线程；
   - 闭包里改外层状态 → 抽成普通函数，传指针；
   - 从可写指针后面的可选字段取值 → `mem.Take`，用完放回；
   - 存下来的回调 → `Box[func(…)]`；
   - `&T{}` 到处传 → 拿所有权的地方用 `Box[T]`，只看一眼的地方用借用；
   - 「接口 + type switch」的几选一 → enum。
5. **遇到像编译器 bug 的情况**（同一个写法在这里能编过、换个位置就报很远处的类型不匹配；或者报错明显不对），
   先缩成十几行的最小复现。goc 的回归测试就是这种形式：`tests/goc/` 放单文件程序和期望输出，
   `tests/modules/` 放多包用例。

---

## 5. Go 生态 ↔ goc `std` 选型

Go 社区常用库（`yaml`、`toml`、`config`、`router`、`client`、`websocket`、`jsonrpc2`、`jwt`、`validator`、`cli`、`postgres`、`sqlx`、`orm`、`cron`、`fsnotify`、`metrics`、`lz4`/`zstd`/`snappy` 等）与 goc `std` 的对照一览表、四类迁移套路和实测性能基准已拆出至独立文档：

→ [Go 生态 ↔ goc `std` 一览表与迁移方案](ecosystem.zh.md)
