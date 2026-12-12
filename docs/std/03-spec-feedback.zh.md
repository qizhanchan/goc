# 标准库实践给 Spec 的反馈与工程痛点

标准库的核心职责之一是在真实系统与业务库规模下验证语言规范的完备性与工程可用性。本文按关联的 `SpecN` 整理标准库实践中暴露出的规则摩擦、当前工程绕路以及值得语言规范或编译器后续演进关注的议题。

## 1. 动态接口 `Box[I]` 与 `Owned` 约束（关联 `Spec23`、`Spec11`、`Spec3`）

### 1.1 自引用流式包装器：`http` 的 `gzipBody`

- **暴露场景**：`net/http` 客户端收到 gzip 压缩响应时，为了防范高压缩比解压炸弹（如 1 GB 惰性解压测试）不能一次解压完，必须将底层响应流和借用它的 `compress/gzip.Reader` 一起装入 `Box[io.ReadCloser]` 作为惰性 `Response.Body` 返回。
- **规则摩擦**：`Spec23.2.5` 要求装箱为 `Box[I]` 的具体类型必须满足 `Owned`（不含借用），而 `gzip.Reader` 借用了同一结构体内的源；同时 `unsafe @assume` 按 `Spec3.1.3` 只能断言 `Sendable` 和 `Shareable`，不能断言 `Owned`。
- **当前绕路**：`net/http` 将 `gzip.Reader` 经 `unsafe.Ptr.Store` 存入一块 `Vec[uint64]` 原始存储中以对类型系统隐藏自引用，并在 `Close` 时经 `Load` 取出析构。如果调用方未调用 `Close`，会泄漏解压器内部缓冲。
- **演进反馈**：
  1. 短期在库层为 `compress/flate`、`compress/gzip` 提供拥有底层源（而非借用底层源）的读取器类型或泛型包装，消除 `net/http` 的原始存储绕路；
  2. 长期评估规范是否需要受限的自引用所有权抽象，以覆盖"拥有源 + 持有该源的解析器"这一常见系统编程形态。

### 1.2 反向引用宿主对象的动态处理器：4 处裸指针生命周期绕路

- **暴露场景**：Go 标准库常利用垃圾回收让返回的接口对象持有指向宿主（如服务器或配置结构体）的指针。在 `Spec23.2.5` 强制 `Owned` 之后，以下四处标准库实现无法安全表达"返回的动态处理器生命周期短于宿主"：
  1. `net/http/httptest.Server.Client` 的传输回调；
  2. `net/http.ServeMux.Handler` 返回的匹配处理器；
  3. `net/http.CrossOriginProtection.Handler`；
  4. `log/slog.HandlerOptions.Level`（新增 `slog.LevelerRef` 与 `slog.RefLeveler(&lv)`）。
- **当前绕路**：这四处改用裸指针或地址位模式反向引用宿主，并在注释中以安全契约要求调用方保证宿主活得比返回的处理器更长。这使生命周期检查退回人工担保，不再受借用检查器保护。
- **演进反馈**：评估后续版本是否允许受限的带借用动态接口（或显式返回借用型接口视图 `*const I from s`）来替代 `Box[I]`，从而在不破坏 `Spec11.1.5` 的前提下让此类工厂方法重新纳入静态借用检查。

## 2. 闭包、回调与并发边界约束（关联 `Spec19`、`Spec24`、`Spec26`）

### 2.1 `thread.OnStack` 的只读捕获约束过严

- **暴露场景**：`thread.OnStack(stackBytes, f func() & Sendable)` 在指定栈大小的新线程上同步执行 `f`，调用线程在 `f` 运行期间完全阻塞等待其返回。
- **规则摩擦**：调用线程停等期间，新线程上通过只读引用捕获的局部数据并不会被两个线程同时访问，理论上无需目标类型满足 `Shareable`。但当前函数类型的并发约束后缀（`Spec24.2.8`、`Spec26.1.3`）只有 `Sendable` 与 `Shareable` 两种表达，且 `& Sendable` 对只读捕获统一要求被捕获类型满足 `Shareable`。
- **当前绕路**：标准库模板测试中有两处因此引入带 `unsafe @assume` 的小型包装结构体来借出非 `Shareable` 数据，并手写安全说明。
- **演进反馈**：未来如扩展并发签名表达力，可考虑区分"跨线程独占执行且调用者阻塞等待"的边界语义，或允许在调用者不并发访问的前提下放宽对只读捕获的 `Shareable` 要求。

### 2.2 留存方法回调与 `Spec19.2.2` 的边界对齐

- **暴露场景**：`Spec19.2.2` 规定回调参数仅在调用期间借用、不得装入 `Box`。但标准库中仍有若干沿用 Go 习惯写法的方法与函数以 `move f func(…)` 接收回调并在内部直接装箱留存，包括：
  - `testing.T.Cleanup`
  - `net/http.ServeMux.HandleFunc`、`net/http.Server.RegisterOnShutdown`
  - `image/color.ModelFunc`、`image.RegisterFormat`
  - `expvar.FuncOf`、`text/template.FuncOf`
- **问题现状**：编译器尚未补全"禁止将回调参数装入 `Box`"的检查，导致上述接口目前仍能通过编译，但与 `Spec19.2.2` 的规范条文存在偏差。
- **演进反馈**：编译器补全 `Spec19.2.2` 检查时，须同步推动上述接口收敛——要么将公开签名统一调整为 `move f Box[func(…)]`（与 `time.AfterFunc`、`context.AfterFunc`、`sync.OnceFunc` 一致），要么在明确生命期担保的前提下于内部使用 `unsafe.Closure`（`Spec31.1.5`），不再依赖未检查的漏洞。

### 2.3 `thread.Both` 与 `thread.Parallel(2, …)` 的接口复查

- **暴露场景**：`std/thread` 同时提供了两路 fork-join 入口 `Both(side, body)` 与通用 `n` 路入口 `Parallel(n, body)`。
- **演进反馈**：两者在能力上存在部分重叠（差异主要在 `Both` 支持两路异构闭包且单侧仅需 `Sendable` 而非 `Shareable`）。需在 1.0 稳定前结合真实业务与标准库使用频次复查 `Both` 是否有足够独立价值，避免并发原语冗余。

## 3. 语言与库边界的收敛（关联 `Spec10.1.5`、`Spec10.1.8`、`Spec25.2.5`）

- **规范要求**：`Spec10.1.8` 明确清单之外的标准库类型不得享有任何专属编译器行为；`Spec10.1.5` 规定语言仅需认识清单内类型的内存与并发性质，其方法本身应是普通库代码。
- **当前差距**：
  1. `container/list.List`、`arena.Arena`、`arena.Handle` 仍是编译器内建的类型种类与硬编码方法；
  2. `rc.Rc`、`rc.Weak`、`sync.Mutex` 的方法仍由编译器硬编码而非纯库定义；
  3. 受此连带影响，这些类型在编译期反射 `meta.Kind[T]()`（`Spec25.2.5`）中目前暂被归类为 `meta.Foreign` 而非 `meta.Struct`，否则 `meta.Fields` 无法一致工作。
- **演进反馈**：随着结构体 `drop`（`Spec16.2.4`）和拉取式迭代器 `for range`（`Spec21.2.6`）已经就绪，应分批将 `list.List`、`arena` 以及 `Rc`/`Mutex` 的方法迁回纯库实现，使编译器真正收敛到 `Spec10.1.5` 的最小性质表。

## 4. 结构体嵌入与编译期反射补齐（关联 `Spec9`、`Spec25`）

- **规范与实现现状**：结构体嵌入（`Spec9`）与字段反射标记 `f.Embedded`（`Spec9.2.5`）已在规范定稿并完成主体实现，但标准库与编译器层面尚有三项遗留未对齐：
  1. **标准库类型回迁**：早期在嵌入机制完备前改写为显式命名字段的 `bufio.ReadWriter`、`crypto/ecdsa.PrivateKey`、`compress/gzip.Header`、`net/textproto.Conn` 尚未迁回更贴合 Go 习惯的嵌入写法；
  2. **泛型嵌入转发方法**：泛型结构体实例嵌入基类型时（如 `Outer[T]` 嵌入 `Base`）尚未生成转发方法，导致其字段提升可用但接口满足不成立；
  3. **JSON 嵌入摊平**：`encoding/json` 尚未消费 `f.Embedded` 来执行与 Go 一致的嵌入结构体字段摊平编解码。
- **演进反馈**：补齐泛型嵌入的接口转发后，将上述标准库类型迁回嵌入写法，并在 `encoding/json` 中落地 `f.Embedded` 摊平逻辑，完整闭环 `Spec9` 与 `Spec25` 的协同验证。

## 5. `error` 的并发约束检查（关联 `Spec11.1.5`、`Spec5.1`）

- **暴露场景**：`exec.PerCore(n, start)` 在多个核的线程上并行运行执行器，需要将任意执行器返回的 `error` 汇总交还给调用线程。
- **规则与实现差距**：`Spec11.1.5` 规定具体类型转成 `error` 时必须同时满足 `Owned`、`Sendable` 与 `Shareable`，但当前编译器尚未对后两项强制检查。为避免在检查缺口期间把非线程安全的错误对象直接跨线程传回造成数据竞争，`exec.PerCore` 目前仅将 0 号执行器（调用线程）的错误原样返回，而将其余核的错误降级为提取消息字符串构造的新错误（损失了原始具体类型，`errors.As` 失效）。
- **演进反馈**：一旦编译器补齐 `Spec11.1.5` 对 `error` 的 `Sendable`/`Shareable` 强制检查，`exec.PerCore` 即可在保持签名完全不变的前提下恢复原样返回任意核的错误对象。

## 6. 网络全双工与流式异步演进（关联 `Spec26`、`Spec27`）

### 6.1 `net.Conn` 的全双工读写拆分

- **暴露场景**：同步 `net.Conn` 的读写方法均以 `*Conn` 为接收者，在独占借用模型下无法由一个线程持续 `Read`、同时由另一个线程并发 `Write`。
- **演进反馈**：需要全双工通信（如双工 RPC、长连接代理、聊天协议）时，应在标准库中提供将连接拆分为独立读写两半（如 `Split()` 得到成对读端/写端句柄）的安全抽象，并统筹考虑拆分后 `Close`、`SetDeadline` 及 `Stopper` 的协作语义。

### 6.2 `net/http` 流式 `async` 请求体与响应体

- **暴露场景**：当前异步 `net/http` 采用带容量上限（`MaxBodyBytes` 10 MiB / `MaxResponseBodyBytes` 64 MiB）的预读缓冲模型，兼顾了与同步 `io.Reader` 生态的互操作与内存安全，但尚不适合大文件流式上传/下载、SSE 或长连接双向流。
- **规则关联**：`Spec27.3.1` 暂不支持动态接口里的 `async` 方法，导致流式 `async` 读写接口在中间件与通用请求体字段中难以直接表达为动态多态，只能依托泛型约束或装箱 `async func`。
- **演进反馈**：未来扩展流式 `async` HTTP 体时，需与 `Spec27` 对"动态接口中的 `async` 方法"及"`async` 迭代"的前向兼容演进协同设计。

## 7. Go 习惯写法的借用冲突与诊断引导（关联 `Spec12.2.6`、`Spec19`）

- **暴露场景**：Go 开发者最常自然写出的 `sort.Slice(x, func(i, j int) bool { return x[i] < x[j] })` 在 goc 中必然失败——`x` 同时作为可写实参传入排序函数并被比较闭包捕获，违反 `Spec12.2.6` 的调用期别名规则。
- **经验结论与反馈**：标准库实践证明，**不必也不应为此类 Go 习惯写法放宽独占借用规则或开语言特例**。正确的工程解法是"规范保持严格 + 标准库提供契合借用模型的正道 API + 编译器提供精准迁移诊断"：
  - `sort.Slice` / `sort.SliceStable` 保留签名但不再示范任何 `unsafe` 绕法；
  - 标准库推荐并示范以 `slices.SortFunc` 作为排序首选；
  - 编译器在检测到 `sort.Slice` / `sort.SliceStable` 的借用冲突时，直接输出提示引导改用 `slices.SortFunc`。
- 这一"严格规范 + 契合所有权的库 API + 定向诊断"的三段式模式，也适用于未来标准库中其他与 Go 习惯存在借用冲突的迁移场景。
