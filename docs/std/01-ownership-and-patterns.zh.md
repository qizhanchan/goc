# 所有权与借用规则下的标准库工程模式

本文记录标准库在严格遵守 goc 所有权、借用、内部可变与生命周期规则的前提下，沉淀出的可复用工程模式与典型权衡。

## 1. 内部可变与 `*const` 接收者

### 1.1 同步类型的 `*const` 接收者约定

依据 `Spec10.1.7` 与 `Spec17.2.3`，具备内部同步能力的类型其状态修改发生在内部原子单元或锁保护的 `unsafe.Cell` 中，对外部调用者不构成独占可写借用。标准库中的同步原语与并发安全状态对象统一采用 `*const` 接收者（区别于 Go 的 `*T`）：

- `sync/atomic` 的全部类型（`Bool`、`Int32`、`Int64`、`Uint32`、`Uint64`、`Uintptr`、`Pointer[T]`、`Value[T]`）的方法均声明在 `*const T` 上（Go 风格的自由函数如 `atomic.AddInt32(addr *int32, …)` 仍接收 `*int32`）。
- `sync.Mutex[T]` 的加锁方法（`With`、`Get`、`Set`）、`sync.RWMutex`、`sync.Once`、`sync.WaitGroup` 以及 `slog.LevelVar.Set` 均使用 `*const` 接收者。

这一约定同时解决了两个工程问题：
1. **包级同步对象免 `unsafe` 使用**：`Spec17.2.3` 规定初始化式之外对包级变量取可写借用或调用 `*T` 方法必须写 `unsafe`；采用 `*const` 接收者后，包级的原子计数器、锁、`Once` 和日志级别变量在任何安全代码中都可直接调用，消除了标准库内部大量将 `*const` 强转为可写指针的 `unsafe` 绕路。
2. **契合 `Shareable` 与接口只读性检查**：多线程经 `*const T` 并发调用同步方法天然成立；当同步对象满足只读接口方法（`Spec23.2.4`）时，方法只读性签名也能直接匹配。

### 1.2 `sync.Cond` 保留 `*Cond` 的原因

`sync.Cond` 是同步原语中的例外，其 `Wait` 等方法仍保留 `*Cond` 接收者（`Spec10.1.7`）。原因是 `Cond` 持有一个指向外部锁的可写借用 `L *Locker`，`Wait` 内部需要经 `L` 调用可写的 `Unlock`/`Lock`，这使得携带 `L` 的 `Cond` 本身并不满足 `Shareable`；将其接收者强行标为 `*const` 反而掩盖了底层的可写借用语义。

### 1.3 只读接口方法内的状态处理

`Spec23.2.4` 要求接口中不带 `*` 的只读方法只能由值接收者或 `*const T` 接收者实现（防止经 `*const I` 暗中修改对象引发并发数据竞争）。强制该检查后，`hash.Hash` 一族的 `Sum`/`Size`/`BlockSize`/`Sum32`/`Sum64`/`Clone`、`crypto.Signer.Public`（结果相应收紧为 `*const crypto.PublicKey`）等统一改为 `*const` 接收者。

对三处确实需要在只读方法中触碰内部状态的实现，标准库分别采用了三种清晰分层的处理策略：

| 类型 | 原问题 | 工程处理 |
|---|---|---|
| `crypto/sha3.SHA3` | 零值首次调用 `Sum`/`Size`/`BlockSize` 时就地延迟初始化 | 取消就地修改，零值直接按默认 SHA3-256 参数即时计算 |
| `hash/maphash.Hash` | `Sum64` 需为未设种子的哈希选择并持久化随机种子 | 将种子与状态放入 `cell.Cell`，合法实现单线程内部可变，同时由类型系统自动排除 `Shareable` 防止跨线程竞态 |
| `crypto/hmac` | `Sum` 复用外层哈希对象作为临时草稿缓冲 | 在内部使用一处 `unsafe` 获取可写指针并注明安全不变量（`hmacState` 不满足 `Shareable` 且 `Sum` 不可重入） |

## 2. 函数值与闭包的存储、共享与迭代

### 2.1 回调参数与装箱函数 `Box[func(...)]`

依据 `Spec19.2.1`–`Spec19.2.3`，函数类型只能以回调参数（仅在本次调用期间生效、不可存储）或装箱函数 `Box[func(...)]`（拥有且须满足 `Owned`）两种形态出现；方法值（不带调用的 `x.M`）被禁止（`Spec19.2.6`），需要传递时应显式写闭包或方法表达式。

- 仅在调用期间同步执行的高阶函数保持回调参数（如遍历、比较、锁内临界区 `m.With(func(v *T) { … })`），零堆分配且允许安全借用局部变量。
- 需要跨调用存下或移交其他线程的函数（如 `time.AfterFunc`、`context.AfterFunc`、`sync.OnceFunc`、`thread.Spawn`、`http.Server` 回调字段）签名统一采用 `move f Box[func(…) & Owned …]`，调用方显式写 `new(f)` 或 `new(move func(){ … })`，令堆分配与捕获移动清晰可见。
- 当已有 `Box[func(…)]` 需要传给回调参数时，直接借出内部函数而不移动 `Box`（`Spec19.2.2`）。

### 2.2 共享函数值的三种工程策略

v0.1 中闭包是只能移动的匿名结构体，不支持引用计数共享函数值（`Spec19.2.4`）。在移植 Go 标准库中拷贝或多线程共享函数值的场景时，按实际需求分为三种策略：

1. **丢弃不必要的钩子复制**：如果拷贝出来的副本并不需要继承原对象的回调钩子，则不复制并在文档中明示。典型案例：`http.Transport.Clone` 不再复制各回调钩子；`http.Request.Clone` 不复制 `GetBody`，HTTP 重定向时直接将 `GetBody` 从原请求移动到新请求。
2. **用 `sync.Mutex` 句柄包装共享**：需要被多处或多个线程并发调用的回调，装入 `sync.Mutex[xBox]` 句柄（拷贝句柄即共享同一把锁，调用时加锁执行）。典型案例：
   - `net/http/httptrace`：`WithClientTrace` 不再合成嵌套闭包，而是将新 trace 链接到旧 trace，并补充 `httptrace.Walk(ctx, f)` 按新到旧依次遍历调用。
   - `log/slog` 的 `ReplaceAttr`、writer 与 `LogValuer`。
   - `text/template` 的 `FuncMap` 改为 `map[string]Box[Func]`（`Func` 附加 `& Sendable`），经锁句柄共享。
   - **约束说明**：加锁调用意味着若同一个函数在执行期间重入自身，会确定触发 `sync.Mutex` 的递归锁 panic（`Spec10.1.5`）；日志钩子与模板函数在常规用法下不会重入。
3. **结构保证生命期并经 `unsafe.Closure` 借出**：当容器结构本身保证注册的函数永不删除且宿主活过全部调用时，可借出非拥有函数视图 `unsafe.Closure[F]`（`Spec31.1.5`）。典型案例：
   - `net/rpc`：已登记的 RPC 方法从不移除且 `Server` 活过所有分发调用，`lookup` 返回 `unsafe.Closure`，调用处写 `unsafe(…)` 并注明安全依据。
   - `testing` 的隔离执行（`runIsolated`）：经 `unsafe.ClosureOf` 将回调交给受等待的新线程，调用线程等待其结束再返回。

### 2.3 用迭代器替代 `func(yield)`

Go 1.23 的推送式迭代器 `func(yield func(E) bool)` 依赖闭包捕获与高阶回调组合，在借用规则下与控制流跳转交互复杂。标准库统一采用语言原生的拉取式迭代器协议——具备 `Next() ?E` 方法的类型，配合 `for x := range it` 语法（`Spec21.2.6`）：

- `strings` 与 `bytes` 的 `Lines`、`SplitSeq`、`SplitAfterSeq`、`FieldsSeq`、`FieldsFuncSeq` 均返回具名迭代器类型；其中 `FieldsFuncSeq` 的谓词参数改为 `move f Box[func(rune) bool]`。
- `encoding/json/jsontext.Pointer.Tokens` 同理返回迭代器。
- `for x := range &it` 借用迭代器，`for x := range move it` 将迭代器所有权移交循环，`break`/`continue` 与标签完全按原生循环语义工作。

## 3. 动态接口 `Box[I]` 与 `Owned` 约束

### 3.1 回调字段附加 `& Owned`

依据 `Spec23.2.5`，将具体类型装箱为动态接口 `Box[I]` 时，具体类型必须满足 `Owned`（不携带任何借用）。因此，凡是需要被装箱进动态接口的结构体或函数类型，其回调字段和函数别名均显式附加 `& Owned`（如 `http.HandlerFunc`、`http.Transport` 回调、`http.Server` 的 `ConnState`/`BaseContext`/`ConnContext`/`ErrorLog`/`RegisterOnShutdown`、`slog.HandlerOptions.ReplaceAttr`、`image/color.ModelFunc`）；类似 `io/ioutil.NopCloser` 的包装器改为直接接收 `Box[io.Reader]`。

### 3.2 自引用适配器改写为"拥有数据 + 偏移"

在 Go 中，内存读取器或测试包装体常在结构体内同时保存一块缓冲以及指向该缓冲的当前切片，这类结构在 goc 中属于含借用结构体，无法满足 `Owned` 也就无法装进 `Box[io.Reader]` / `Box[io.ReadCloser]`。

标准模式是**去掉内部切片借用，改为拥有底层 `Vec`/`string` 加整数读写偏移**。`net/http/httptest` 的请求体与 `net/http` 的 `memFile` 均按此模式重构，既满足 `Owned` 又无需任何 `unsafe`。

### 3.3 `gzip` 惰性响应体的原始存储权衡

当外层读取器（如 `compress/gzip.Reader`）本身按借用引用底层源，且必须作为惰性流装入 `Box[io.ReadCloser]` 返回时，会遭遇典型难题：
- 若在收到响应时一次性解压到内存，面对高压缩比解压炸弹（如 `TestClientLazyGzip` 的 1 GB 测试）会瞬间耗尽内存；
- 若边读边解压，把借用源的 `gzip.Reader` 与源放在同一结构体里不满足 `Owned`，且 `unsafe @assume` 只能断言 `Sendable`/`Shareable` 而不能断言 `Owned`（`Spec3.1.3`）。

当前工程权衡是将 `gzip.Reader` 经 `unsafe.Ptr.Store` 存入一块 `Vec[uint64]` 原始存储中并在 `Close` 时经 `Load` 取出析构，同时在类型注释中写明安全前提（未调用 `Close` 的响应体会泄漏解压器内部缓冲）。更彻底的演进方向是在 `compress/flate`、`compress/gzip` 中提供直接拥有底层源的读取器类型（见 [03-spec-feedback.md](03-spec-feedback.zh.md) 第 1.1 节）。

### 3.4 安全类型开关与只读性保持

依据 `Spec23.2.8` 与 `Spec13.1.5`：
- 类型断言与类型开关的目标必须显式标明指针与只读性，避免像 Go 那样通过值拷贝悄悄共享底层切片指针再写入原对象。
- 只读检查统一写 `case *const T:`（标准库中百余处类型开关均遵循此写法）；在可写接口上需要原地修改目标对象时写 `case *T:`（例如 `image/draw` 中对目标图像 `dst` 的像素缓冲写入）。
- `Box[I]` 不再隐式当作 `*I` 使用：向需要可写 `*I` 的函数传参时显式写 `&b`，只读接口参数则在实参位置隐式完成 `*const I` 借用。

## 4. 无零值类型的出错路径与所有权替换

### 4.1 `return _, err` 替代假值构造

`Box[I]`、含自定义 `drop` 的资源类型、未标记 `default` 的 `enum` 等均没有零值（`Spec7.1.2`）。在早期缺乏条件结果机制时，标准库在出错路径上被迫构造"每次调用都会失败的假对象"来填充返回值。

依据 `Spec7.1.10`，出错返回路径现在一律写 `return _, err`（调用方在确认 `err == nil` 之前无法触碰结果变量）：
- `compress/flate.NewWriter`、`compress/gzip` 与 `compress/zlib` 的无效压缩级别路径、`crypto/cipher.NewGCMWithRandomNonce`、`crypto/ecdsa` 私钥构造以及 `database/sql` 的查询/执行错误路径，均已改为 `return _, err`。
- 对于内部传入固定合法压缩级别的封装（如 `archive/zip.NewWriter`、`gzip.NewWriter`、`zlib.NewWriter`），不再静默丢弃错误，而是显式检查并在意外失败时 panic。

### 4.2 内部可变构造与安全置换

对于无零值或只能移动的成员字段，标准库遵循以下所有权操作组合：
- **内部可变构造**：当 `T` 无零值（例如带有 `drop`）时，不再尝试先声明零值再赋值，而是使用 `cell.NewCell[T](v)` 与 `cell.NewRefCell[T](v)` 直接带初始值构造（`Spec10.1.5`）。
- **字段取出与替换**：有零值且满足 `Owned` 的位置用 `mem.Take`（`Spec14.1.5`）；无零值位置用 `mem.Replace` 或置换赋值（`Spec14.1.3`）。
- **防回调重入释放**：当结构体方法需要调用自身字段中保存的 `Box[func(…)]` 回调，且回调同时拿到了该结构体的可写指针（如 `net/http.ClientConn.maybeRunStateHook`、`text/scanner.Scanner.error`），先用置换赋值将回调换出到局部变量，执行完毕后再换回，防止回调内部替换该字段导致正在执行的闭包被提前释放。

## 5. 数值与切片算法中的别名处理

### 5.1 `math/big` 的 `Clone` 与 `xxxAlias` 约定

`math/big` 中的 `Int`、`Float` 含有 `Vec` 字段因而只能移动，Go 风格的原地别名写法 `z.Mod(z, m)` 在一次调用中同时可写借用并只读借用 `z`，按 `Spec12.2.6` 属于编译错误。同时，`Spec28.2.3` 明确规定 `unsafe(…)` 不关闭别名检查，绕开借用检查的唯一出口是裸指针（`Spec28.2.4`）。

标准库对此确立了双层约定：
- **公开 API 层**：提供 `Int.Clone`、`Float.Clone`，外部调用方显式消除别名（如 `z.Mod(z.Clone(), m)`），不以破坏内存安全换取隐式别名。
- **内部核心算法层**：对 13 个确实容忍目标与源内存重叠的 `nat`/`Int` 运算以及 `Float` 的 `mulView`/`quoView`，在普通安全函数旁配套提供 `unsafe func xxxAlias(z unsafe.Ptr[…], …)`，调用处写成 `unsafe(natAddAlias(unsafe.Of(&z.abs), z.abs, y))`，并在函数注释中明确写出内存安全义务（必须先读完源操作数的当前字，再写入 `*z` 的同一字）。普通非别名路径继续走安全版本，零额外成本。

### 5.2 切片分段与 `slices.SplitAt`

当算法需要在同一底层缓冲区的两个不相交区间上同时传递可写视图（如 `index/suffixarray` 的分桶排序与 `math/big` 的 `karatsuba` 乘法），不再尝试通过 `unsafe` 规避调用期别名检查，而是统一使用 `slices.SplitAt` 将切片切分为互不重叠的两段独立视图，直接满足借用检查器。

## 6. 包级只读表与编译期静态数据

依据 `Spec17.2.1`，包级变量的类型若不满足 `Owned`，其初始化式中的借用只能来自静态视图字面量（允许嵌套在复合字面量中）或复制另一个同类的包级变量。

`unicode` 的全部字符属性表（`RangeTable` 及其 `R16`/`R32` 字段、`CaseRanges`）最初为了规避两万余次运行期逐元素初始化开销，采用过"单字符串 + 启动期解码"的绕法，但这违反了 `Spec17.2.1`。重构为每张表直接声明只读视图字面量后，编译器将由常量结构体和常量数组构成的只读视图直接生成到静态只读段中，既完全符合规范又消除了启动期解码逻辑。

在引入 `strings` 和 `unicode` 的典型程序上，改为静态视图字面量带来显著的工程收益：

| 指标 | 启动期字符串解码方案 | 编译期静态视图字面量方案 |
|---|---|---|
| 编译耗时 | 1.43 s | 0.79 s |
| 二进制体积 | 393 KB | 309 KB |
| 运行时常驻内存（RSS） | 2.11 MB | 1.93 MB |
