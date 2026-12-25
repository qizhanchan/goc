# Spec10. 预声明的库类型，语言和库的边界

预声明的库类型只有 `Vec[T]` 和 `Box[T]`：它们有专门的语法，离了语言写不出来。
其余库类型都在包里，要导入才能用。其中一小部分语言必须认识（因为它们带着"内部可变""拷贝时要执行代码"这类性质），
本规范把这份清单列全；清单之外的库类型没有任何用户类型得不到的语言行为。

## 1. 规则

### 1.1 预声明的库类型

只有两个，在全局作用域里，不需要导入（`Spec2.1.3`）：

| 类型 | 语言为它提供的语法 |
|---|---|
| `Vec[T]` | 字面量 `Vec[T]{a, b}`；`make(Vec[T], n)`、`make(Vec[T], n, cap)`；`append`；`len`、`cap`；下标 `v[i]`；切片 `v[lo:hi]`（得到视图）；`range`；在实参位置隐式转成 `[]const T`（`Spec13.1.5`）；`Vec[byte](s)` 和 `string(v)` 的转换；1.2 的方法 |
| `Box[T]` | `Box(x)`（1.1.1）；解引用 `*b`；经它选字段和调方法时自动解引用；`*Box[T]` 隐式转成 `*T`（`Spec13.1.5`）；`&b` 指向里面的值（1.9）；转成 `Box[I]`（`Spec23.2.5`）；类型开关里的 `case Box[T]`（`Spec23.2.8`） |

- `Vec[T]`：拥有、可增长、只能移动，零值是空的，不分配。
- `Box[T]`：拥有一个堆上的 `T`，只能移动，没有零值。唯一的构造方式是 `Box(x)`。
- 两者是否 `Owned`、`Sendable`、`Shareable` 都随 `T`。
- `Vec` 的弹出、删除、截短、插入是它的预声明方法（1.2、`Spec14.1.6`），不是内建语法，也不是库函数。

#### 1.1.1 `Box(x)`

`Box(x)` 把值 `x` 放到堆上，得到 `Box[T]`，`T` 是 `x` 的类型。这是堆分配单个值的唯一写法。

- 目标类型是 `Box[U]` 时按它来：`var f Box[float64] = Box(1)`；`U` 是接口时直接得到 `Box[I]`：`var s Box[Shape] = Box(Sq{4})`。
- `x` 是变量、又只能移动时写 `Box(move x)`。
- 实参是值，不是类型：要零值就写出来，`Box(T{})`、`Box(0)`。调用处不写类型实参（`Box[T](x)`），也没有字面量 `Box[T]{…}`，两者都是编译错误：类型写在接收它的地方，一件事一种写法。
- `Box[E]` 隐式转成 `error`（`Spec5.1.2`），转成 `Box[I]`（`Spec23.2.5`）。

### 1.2 `Vec` 和 `map` 的预声明方法

```go
func (v *Vec[T]) Insert(i int, move x T)   // 插到下标 i 之前；i > len(v) 时 panic
func (v *Vec[T]) Pop() ?T from *v          // 取走最后一个；空的时候是 nil
func (v *Vec[T]) Remove(i int) T from *v   // 取走下标 i 的元素，后面的前移；越界 panic
func (v *Vec[T]) Truncate(n int)           // 只留前 n 个，多出的销毁；n > len(v) 时 panic
func (v *Vec[T]) Clear()                   // 等于 Truncate(0)，容量保留

func (m *map[K]V) Take(k K) ?V from *m     // 取走键 k 的值并删掉这个键；没有时是 nil
func (m *map[K]V) Clear()                  // 删掉所有的键
```

- 只有这七个。`Vec`、`map` 没有别的方法，用户不能给它们声明方法；它们不满足任何带方法的接口。
- 为什么是方法而不是 `slices.Insert(&v, i, x)`：普通函数不能把一个参数带的借用存进另一个参数（`Spec15.2.4`），
  所以库函数版的 `Insert` 只能约束成 `T Owned`，`Vec[[]const byte]`、`Vec[*const Node]` 就只剩 `append` 能加元素。
  方法走"留在接收者里"这条去向，对任何 `T` 都成立。调用处也不用写 `&v`（`Spec13.1.8`）。
- 增加元素的常规写法仍是 `v = append(v, x)`，不加 `Push`。
- 取出元素的三个方法写 `from *v`、`from *m`（`Spec12.2.7`）：结果带着元素原来带的借用，调用之后容器归还。
  所以 `a := v.Pop(); b := v.Pop(); n := len(v)` 可以写。不写的话按省略规则，`a` 活着期间 `v` 一直被可写借用着。

### 1.3 经指针使用 `Vec`、`map`、数组

`p` 的类型是 `*C` 或 `*const C`，`C` 是 `Vec[T]`、`map[K]V` 或 `[N]T` 时，下面的写法自动解引用，等同于对 `*p` 写：

| 写法 | 等同于 |
|---|---|
| `p[i]`、`p[k]`、`p[lo:hi]` | `(*p)[i]`、`(*p)[k]`、`(*p)[lo:hi]` |
| `&p[i]`、`&p[k]` | `&(*p)[i]`、`&(*p)[k]` |
| `len(p)`、`cap(p)` | `len(*p)`、`cap(*p)` |
| `for … := range p` | `for … := range *p` |
| `delete(p, k)` | `delete(*p, k)` |
| `p.Insert(…)` 等 1.2 的方法 | 接收者就是 `p` |

`append` 不在其中：`*p = append(*p, x)` 照写，赋值的目标要看得见。`Box[C]` 同样适用（它本来就自动解引用）。
只读还是可写随 `p`：经 `*const C` 只能读。

理由：`Vec`、`map` 在这里是值，要让被调函数修改就得传指针，`*Vec[T]`、`*map[K]V` 比 Go 里常见得多；
Go 对指向数组的指针也是这样自动解引用的。

### 1.4 按用途选类型

| 要做什么 | 单线程 | 跨线程 |
|---|---|---|
| 一个拥有者 | `Box[T]` | `Box[T]` |
| 几处共享，只读 | `shared.Ptr[T]` | — |
| 几处共享，可以改 | `shared.Var[T]` | `sync.Mutex[T]` |
| 不共享，但要在只读的方法里改（计数、缓存） | `cell.Cell[T]`（可拷贝的小值）、`cell.Var[T]`（任何值） | `sync/atomic` |

- **`shared.Var[T]`、`cell.Var[T]`** 的方法相同：`Get()`（`T` 可拷贝）、`Set(v)`、`With(func(x *T))`、`WithRO(func(x *const T))`、`Borrow()`、`BorrowMut()`。
  前者是句柄，拷贝之后几处用的是同一个值；后者就地存放，不能拷贝，`T` 有零值它就有，所以能作结构体里省略的字段。
- 使用冲突在运行时检查：`With`、`BorrowMut` 要求此刻没有别处在用，`WithRO`、`Borrow`、`Get` 要求没有别处在改。不满足时 panic（`Spec34.4.6`），同 `sync.Mutex` 的重复加锁。
- `shared.NewPtr(x)`、`shared.NewVar(x)`、`cell.NewCell(x)`、`cell.NewVar(x)`、`sync.NewMutex(x)` 用值构造：`T` 取目标类型里的，没有目标类型时是 `x` 的类型（常量取默认类型）。
- 包 `cell` 不用堆，属于核心层，裸机可用；包 `shared` 要堆。

**守卫。** `With` 的回调里不能 `return` 出外层函数，需要时用 `Borrow`、`BorrowMut`，`sync.Mutex` 则用 `Lock()`。它们的结果是守卫，用起来像指向值的指针：
`g.f`、`g.M()`、`*g`、`&g` 都到达守住的值，经 `Borrow` 的只读。每一环都按借用检查（`Spec12`）：

- 守卫只读地借用它的 `Var` 或 `Mutex`：守卫活着时后者不能被赋值、移走或销毁。守卫有 `drop`，销毁也算使用（`Spec12.2.3`）：它活到所在块结束，不是活到最后一次写到它的那一行。要提前结束，写 `mem.Drop(move g)`。
- 经守卫得到的指针借用守卫，不能活得比它久。
- 作为临时值的守卫（`v.Borrow().n`）随语句结束（`Spec12.2.3`）：`return v.Borrow().n` 之后 `v` 是空闲的。后面的语句还要用经它得到的指针、视图，或要在它守住的容器上循环时，把守卫放进变量。
- 守卫不能跨 `await`（`Spec27.3.6`），临时的守卫也一样：`await f(v.Borrow().n)` 是错误，先用一条语句把值读出来。

**`m.Lock()`** 给 `sync.Mutex[T]` 加锁，得到一个可写的守卫；守卫的 `drop` 解锁，不论从哪条路离开所在的块，包括被 `runtime.Catch` 接住的 panic（`Spec22.1.5`）。

```go
closed := t.mu.Lock().closed   // 语句结束时解锁
t.mu.Lock().n++

g := t.mu.Lock()               // 锁到块结束
if g.closed {
	return ErrClosed           // 这里也解锁
}
g.items.push(x)
```

- 没有 `Unlock`。只写 `m.Lock()` 的语句和 `defer m.Lock()` 是编译错误：它们一加锁就解锁了。
- 守卫不满足 `Owned`、`Sendable`、`Shareable`：不能交给别的线程，所以解锁的总是加锁的线程。从它得到的指针（`&g`）和任何 `*T` 一样可以借给别的线程（`Spec26.1.3`）。
- 一条语句里对同一个 `Mutex` 取两个守卫（`m.Lock().a + m.Lock().b`）是在同一个线程上重复加锁，会 panic（1.5）：只取一个守卫。赋值的目标先求值，所以 `m.Lock().n = f()` 调用 `f` 时持着锁。
- `m.Lock` 只能直接调用，不能作方法值，也不满足接口的方法。

### 1.5 语言认识的库类型

下面这些类型在包里，但语言必须知道它们的性质。v0.1 的清单是封闭的：这里列的是"拷贝时执行代码"的句柄
和语言自带语法要用到的类型。只是内部可变的类型不必进这张表，用 `unsafe.Cell[T]` 写（1.7）。
其中共享的句柄（`sync.Mutex[T]`、`shared.Ptr[T]`、`shared.Var[T]`）的 `T` 必须满足 `Owned`（`Spec11.1.5`）；各类型的全部性质见 `Spec11.1.1`。
`sync/atomic` 的操作都是 `seq_cst`，`sync.Mutex` 的解锁先于下一次加锁返回：内存模型见 `Spec29.2.5`。

`sync.Mutex` 的加锁（`With`、`Lock`、`Get`）：

- **等锁的是线程。** 锁被别的线程持有时，当前线程阻塞到持有者释放。加锁不是让出点（让出点只有 `async` 函数里的 `await`，`Spec26.1.2`）；
  `With` 的回调是同步的，里面不能 `await`，守卫也不能跨 `await` 活着，所以持锁跨不过挂起点（`Spec27.3.6`）。
- **同一个线程重复加锁 panic**（"recursive lock"）：锁记着持有它的线程，这个检查是确定的。死锁本身不是未定义行为（`Spec29.1.1`），这里只是能查出来就查出来。
  在一个线程上交替执行几段代码的框架因此不能让一段代码持着锁切走、另一段再来加同一把锁；它需要"等的是任务"的锁时自己提供（`Spec26.1.4`）。
- 不规定公平性：等待者被唤醒的次序不作保证。

| 类型 | 语言要知道的性质 | 拷贝类别 | 零值 | `Sendable` | `Shareable` |
|---|---|---|---|---|---|
| `cell.Cell[T]`（`T` 须满足 `Copy`） | 内部可变：经 `*const` 可以 `Set` | 只能移动（`Spec13.1.1`） | `T` 有则有 | 随 `T` | 否 |
| `cell.Var[T]` | 内部可变，借用规则在运行时检查，冲突时 panic | 只能移动 | `T` 有则有 | 随 `T` | 否 |
| `sync/atomic` 的各类型 | 内部可变，操作是原子的 | 只能移动 | 有 | 是 | 是 |
| `sync.Mutex[T]` | 句柄：拷贝共享同一把锁，计数是原子的；等锁的是线程 | 带代码的拷贝 | 无，用 `sync.NewMutex` 创建 | `T` 满足 `Sendable` 时 | `T` 满足 `Sendable` 时 |
| `shared.Ptr[T]`、`shared.Var[T]`、`shared.Weak[H]`（`H` 是前两者之一） | 句柄：拷贝共享同一个对象，计数不是原子的 | 带代码的拷贝 | 无 | 否 | 否 |


语言自己的类型里同样带这些性质的，列在这里备查：`string`、`error`（带代码的拷贝，原子计数，`Spec11.1.1`）。
函数值不在其列：闭包是只能移动的匿名结构体，不是句柄（`Spec19.2.4`）。

`async`、`await` 用到的 `future` 包里的几个名字（`New`、`Task`、`Frame`、`Poll`、`Context`、`Waker`）也是语言认识的，规则和性质见 `Spec27.3.8`、`Spec11.1.1`；
它们不启动线程，也不调度：谁推进 `Frame` 是库里的执行器的事。

这张表里没有任何启动线程的类型，也没有 channel：并发的设施是普通的库类型（1.8、`Spec26.1.5`），
线程边界靠签名上的约束表达（`Spec26.1.3`）。

### 1.6 `shared.Ptr[T]`

`p` 的类型是 `shared.Ptr[T]` 时，`*p` 是共享的值，是一个**只读的位置**：

- `p.f`、`p.M()` 就是 `(*p).f`、`(*p).M()`（`M` 是只读方法；经指向句柄的指针也一样）。**句柄自己没有方法**，所以 `T` 加什么成员都不会和句柄的重名。
  句柄的操作是包函数：`shared.Same(a, b)`（是不是同一个值）、`shared.ID(p)`（标识，可作 map 的键）、`shared.Count(p)`、`shared.WeakOf(p)`。它们对 `shared.Var` 同样可用。
- `&p` 是 `*const T`（1.9）；实参要 `*const T` 时直接写 `p`。要换掉句柄本身，由目标类型 `*shared.Ptr[T]` 要出来。
- 读出一个可拷贝的值（`x := *p`）照常拷贝。不能写，不能移出。要改共享的值，用 `shared.Var[T]`。
- `p` 必须是一个位置（变量、字段、`*q`）：`*f()` 是编译错误，临时的句柄在语句结束时就释放了。
- **借用 `*p` 就是借用 `p`**（`Spec12.2.1`）：借用活着时 `p` 不能被赋值、被移走，所以值不会被销毁。值在堆上不移动，借用可以跨过 `await`。
- 循环引用用 `shared.Weak[H]` 打破：它不让值活着，`w.Upgrade()` 得到 `?H`。

```go
type Node struct {
	Kids   Vec[shared.Var[Node]]
	Parent ?shared.Weak[shared.Var[Node]]
}
```

### 1.7 这些性质怎么传给用户类型

- 结构体、数组、enum 含有内部可变的类型时，它自己也是内部可变的：只能移动（`Spec13.1.1`），不满足 `Shareable`
  （除非那个成员本身满足，如原子类型），编译器不对指向它的 `*const` 做"不会被改"的假设。
- 结构体含有句柄时，拷贝它就是逐字段拷贝，句柄字段的计数加一。
- **内部可变的根是 `unsafe.Cell[T]`。** 它是一个装着 `T` 的盒子，语言只知道一件事：`*const unsafe.Cell[T]` 后面的 `T`
  可能被改。它有一个安全的方法 `func (c *const unsafe.Cell[T]) Ptr() unsafe.Ptr[T]`，读写经这个裸指针，是不安全操作（`Spec28.2.2`）。
  v0.1 中 `unsafe.Cell[T]` 通过零值构造（`var c unsafe.Cell[T]` 或 `unsafe.Cell[T]{}`），再经 `Ptr()` 写入。
  它只能移动，不满足 `Shareable`，其余性质随 `T`（`Spec11.1.1`）。`cell.Cell`、`cell.Var`、原子类型、`sync.Mutex`
  在概念上都是它加一层安全的接口；用户和标准库要写新的内部可变的类型（读写锁、`Once`、对象池、无锁队列），
  用它来写，要跨线程共享时加 `unsafe @assume(Shareable)`。
- 不经过 `unsafe.Cell[T]`（或 1.5 里本身内部可变的类型）而用 `unsafe` 修改 `*const` 指向的字节，是未定义行为（`Spec29.1.2`）。
- **内部可变的同步类型的方法用只读接收者。** `sync/atomic` 的各类型、`sync.Mutex[T]` 的加锁、`sync.RWMutex`、`sync.Once`、`sync.WaitGroup`
  的方法都是 `*const T` 接收者（Go 里是 `*T`）：改动发生在内部的原子单元里，对调用者不算写。这样包级的锁和原子量不用
  `unsafe`（`Spec17.2.3`：取包级变量的可写借用要 `unsafe`），并且一个值能经 `*const T` 被多个线程同时使用（`Shareable` 的含义）。
  方法的只读性是签名的一部分（`Spec23.2.4`），满足接口时要一致。用户用 `unsafe.Cell` 写的同类类型应当照此办理。
  `sync.Cond` 例外，仍是 `*Cond`：它存着一个可写借用 `L *Locker`，`Wait` 要经它解锁，带着它的 `Cond` 本来也不满足 `Shareable`。
- 用户代码在 v0.1 里不能定义"拷贝时执行代码"的类型（`Spec16.2.7`）。"销毁时执行代码"用 `drop` 声明（`Spec16.2.4`）。

### 1.8 清单之外

1.1、1.5 之外的标准库类型（`arena.Arena`、`arena.Handle`、`list.List`、`os.File`、`net.Conn`，以及线程、队列、作用域这些并发设施）是普通的库类型：

- 它们的方法是普通方法，遍历靠迭代器（`Spec21.2.6`），没有专属语法。
- 语言规范不提它们；它们内部怎么实现（`unsafe`、运行时支持）是库的事。

### 1.9 `&x` 指向里面的值

`x` 的类型是 `Box[T]`、`shared.Ptr[T]`、守卫，或者 `x` 是已收窄为非空的 `?T` 时，`&x` 是指向**里面的值**的指针，借用 `x`：

| `x` | `p := &x` |
|---|---|
| `Box[T]` | `*T`（`x` 在只读的位置时是 `*const T`） |
| `shared.Ptr[T]`、`Borrow()` 的守卫 | `*const T` |
| `BorrowMut()` 的守卫 | `*T` |
| 已收窄的 `?T` | `*T`；`T` 是 `Box[U]`、`shared.Ptr[U]` 时再进一层，得到 `*U`、`*const U` |

- 要外层的指针，由目标类型要出来：`var p *Box[T] = &b`，或者传给参数类型写明是 `*Box[T]`、`*?T` 的函数。
- 推断类型实参时，这样的 `&x` 最后看：`mem.Replace(&b, move v)` 由 `v` 定出 `T = Box[N]`，于是 `&b` 是 `*Box[N]`。
- 某个类型参数只能由一个这样的 `&x` 推断时，两种读法都试：指向里面的值的指针，和指向 `x` 本身的指针。只有一种能通过这个调用的类型检查（含约束）时就是它：`mem.Take(&b)` 取走盒子里的值，因为 `Box` 没有零值。**两种都能通过时是编译错误**，要把类型实参写出来：
  ```go
  if h.a != nil {                  // h.a 是 ?A
  	x := mem.Take(&h.a)      // 错误：有两种读法
  	x := mem.Take[?A](&h.a)  // 留下 nil
  	x := mem.Take[A](&h.a)   // 留下零值 A：h.a 仍然不是 nil
  }
  ```
  只读形参（`*const T`）不问：它什么也不写、什么也不会留下，取里面的值。
  守卫只有一种读法：它守住的值。几个这样的 `&x` 一起定出一个类型参数时（`mem.Swap(&b1, &b2)`），取里面的值。
- 泛型函数里按**定义处**写的类型算，不随实例化改变：`x` 是 `T` 时 `&x` 就是 `*T`，哪怕 `T` 实例化成 `Box[N]`；`x` 是 `Box[T]` 时才指向里面的 `T`。
  依赖类型参数的 `const if`、`const for` 的体在定义处不检查（`Spec24.2.6`），里面没有目标类型的 `&x` 一律指向 `x` 本身。
- `&*x` 不是合法的写法：对 `Box`、`shared.Ptr` 写 `&x`；指针不写 `move` 就是转借，写 `p`（`Spec14.1.1`）；`*p` 是已收窄的 `?T` 时，要指向 `T` 的指针的地方 `p` 就是它（`Spec6.2.5`）。
- 选择、断言本来就穿过句柄和指针：`b.M()`、`b.(T)`；路上有 `shared.Ptr` 或 `*const` 时是只读的。

## 2. 被否决的方案

见 [Spec35](35-rationale.zh.md) 的 Spec10 一节。

## 3. 前向兼容

v0.1 禁止、以后放开不破坏已有代码：

- 用户定义句柄类型（`Spec16.2.7`）
- 给 1.5 的清单加新类型
- 参数上的标记"这个指针参数所指的对象在调用返回前结束"（`Spec15.6`），让作用域式的并发入口不必 `unsafe`
- `Vec`、`map` 更多的预声明方法；`*p` 上的 `append` 简写；`unsafe.Cell[T]` 的构造函数（如 `unsafe.NewCell`）

发布即固定：预声明的库类型只有 `Vec`、`Box`；1.2 七个方法的名字和含义；1.5 表里各类型的性质；`&x` 指向里面的值（1.9）；`unsafe.Cell[T]` 是内部可变的根。
