# 并发与异步标准库设计

依据 `Spec26` 与 `Spec27`，goc 语言本身不内置 goroutine、channel、`select` 或运行时调度器：语言认识的执行单位只有 OS 线程（`Spec26.1.2`），异步能力仅由编译器负责将 `async`/`await` 变换为无栈状态机帧并提供最小协议（`Spec27.3.8`）。线程管理、阻塞队列、事件循环、执行器以及异步网络/数据库生态全部作为标准库设计与演进。

## 1. OS 线程与同步原语

### 1.1 `std/thread`：纯库线程入口

`std/thread` 完全用 goc 编写，仅经运行时封装的平台线程原语（`goc_os_thread_spawn`/`join`/`detach`/`num_cpu`）工作，编译器对其没有任何特例；所有跨线程安全边界均通过函数签名上的 `Owned`、`Sendable`、`Shareable` 约束表达（`Spec26.1.3`）。

| 接口 | 签名要点 | 语义与工程考量 |
|---|---|---|
| `Spawn` / `SpawnStack` | `move f Box[func() & Sendable]`，返回 `Handle` | 内部将闭包封装后经 `unsafe.Leak` 与 `unsafe.FuncOf` 交给 OS 线程，新线程经 `unsafe.Adopt` 取回执行并销毁。`SpawnStack` 允许显式指定栈大小以应对深递归或 C 栈开销。`Handle` 内部持 `atomic.Uintptr`（只能移动），`Join`/`Detach` 经 `Swap(0)` 保证幂等。 |
| `SpawnWith` | `SpawnWith[S Owned & Sendable](move state S, move f func(move s S) & Owned & Sendable)`，返回 `Handle` | 线程要拥有可变状态时的 `Spawn`：`thread.SpawnWith(move lp, func(move l loop) { l.run() })`。`move func` 的捕获只读（`Spec19.2.4`），因为装箱的函数可以再次调用；这里 `state` 被移进 `f` 的参数，由 `f` 拥有、修改，并在新线程上销毁。`f` 是具名函数、没有捕获的字面量，或捕获也一起移走的 `move func`。它用安全代码写在 `Spawn` 之上：状态放在 `cell.Var[?S]` 里带过去，只取出一次。不必再用容量为 1 的队列交接。 |
| `Parallel` | `Parallel(n int, body func(i int) & Shareable)` | fork-join 入口：第 1..n-1 份各在一个其他线程上执行，恰好 `n-1` 个（不按 CPU 核数封顶，方便按角色分工），调用线程执行第 0 份，并在返回前等待全部结束。其他线程取自运行时保留的空闲线程（`goc_os_pool_run`），没有空闲的就新建：不设上限，所以互相等待的回调不会因线程池死锁；把活交给空闲线程只要几微秒，新建要几十微秒（M 系列 Mac 上 `Parallel(8)` 57 → 33 µs）。保留的线程空闲 10 秒后结束，最多 64 个在等。因为回调不会活过本次调用，允许安全借用调用者局部变量。 |
| `ParallelChunks` | `ParallelChunks[T Sendable](s []T, chunk int, body func(i int, part []T) & Shareable)` | 在一个切片的连续分段上做 `Parallel`：第 `i` 次调用只拿到第 `i` 段的可写视图（每段 `chunk` 个元素，最后一段可能更短）。按行带填充图像、逐行写输出这类工作靠它分到多个线程；单用 `Parallel` 做不到，因为 `& Shareable` 的回调不能捕获可写切片。 |
| `Both` | `Both(side func() & Sendable, body func())` | 两路 fork-join：`side` 放另一个线程（和 `Parallel` 一样取保留的空闲线程）、`body` 留本线程，返回前汇合。两条回调对同一变量的冲突修改由借用检查器按同次调用别名规则（`Spec12.2.6`）拒绝。 |
| `Go` | `Go(move f Box[func() & Sendable])` | 相当于 `Spawn` + `Detach`，但用保留的空闲线程（没有空闲的就新建），`f` 返回后线程回去等下一件活：用于频繁启动的短任务，比如 `exec.Offload` 的阻塞调用。长期运行的线程仍用 `Spawn`。 |
| `Scope` | `Scope(body func(g *const Group))`，`g.Spawn(move f Box[func() & Sendable])` | 面向 accept 循环等动态派发场景：无需逐个保存 `Handle`，`Scope` 在 `body` 返回且组内全部线程结束后才返回（计数放在 `Scope` 栈帧上）。**与 Rust `std::thread::scope` 的关键区别**：组内线程不借用外部局部变量，要求 `Owned`；需借用局部变量时请使用 `Parallel` 或 `Both`。 |
| `OnStack` | `OnStack(stackBytes int, f func() & Sendable)` | 在指定栈大小的新线程上同步执行 `f` 并等待返回，用于深递归隔离或小栈深度上限测试。在 ASan（4 倍）和 `-O0`（2 倍）构建下，运行时会按倍率自动放大请求的栈空间，防止插桩或未优化帧导致误判溢出。 |
| `NumCPU` | `NumCPU() int` | 返回宿主机逻辑核数。 |

### 1.2 `std/queue`：线程间阻塞队列

`std/queue` 提供 `Queue[T Sendable & Owned]` 句柄类型（可拷贝、满足 `Sendable` 与 `Shareable`），取代 Go 的跨线程 channel：

- **数据结构**：底层由 `sync.Mutex[state[T]]`（内部为 `Vec[?T]` 环形缓冲区，元素进出用 `mem.Swap`）加两个指向 `state` 内等待字的裸指针构成，结构体标注 `unsafe @assume(Sendable, Shareable)`（`Mutex` 内部数据位于堆上且活到最后一个句柄销毁，地址稳定）。
- **无丢唤醒等待协议**：运行时提供基于 256 个地址散列桶（parking lot）的 `goc_futex_wait(addr, expected, timeout_ns)` 与 `goc_futex_wake(addr)`，无需为每个等待字单独分配系统对象。队列维护 `recvSeq`/`sendSeq` 序号与 `recvWaiters`/`sendWaiters` 计数：等待方先读序号，加锁确认队列为空/满后再按原序号调用 `goc_futex_wait`；唤醒方先更新序号再检查等待者计数，无人等待时跳过系统调用。
- **语义约定**：向已关闭队列 `Send` 触发 panic；`Close` 幂等；`TrySend` 在满或已关闭时将值原样退还；`RecvTimeout` 返回 `(item ?T, ok bool)`（`ok == false` 表示超时）；提供 `Iter()` 返回满足 `Next() ?T` 的迭代器（`Spec21.2.6`），因为 `Queue` 自身方法在 `*const` 上而 `range` 迭代器要求指针接收者的 `Next`。

### 1.3 `sync`、`io.Pipe`、`time` 与 `context`

- **`sync` 原语**：`sync.Mutex[T]` 直接封装平台互斥锁并记录持锁线程，同线程重入加锁确定 panic（`Spec10.1.5`）。`m.Lock()` 得到用起来像指向值的指针的守卫，守卫结束时解锁（`Spec10.1.4`）：`closed := t.mu.Lock().closed`。Go 的 `RWMutex` 不守着值，它的 `Lock`、`RLock` 没有结果，和 `Unlock`、`RUnlock` 成对使用。`RWMutex`、`Once`、`WaitGroup.Wait`、`Cond.Wait`、`Map`/`Pool` 内部锁以及 `sync/atomic.Value`/`Pointer` 的锁字，统一采用"短自旋 64 轮后转入 `goc_futex_wait` 阻塞线程"的机制（`WaitGroup` 另配 32 位代号字、`Cond` 配序号字，计数与序号读写均用 `seq_cst` 防止丢失唤醒）。`WaitGroup.Go` 因新线程借用 `WaitGroup` 地址，按 `Spec26.1.3` 保持 `unsafe func`。
- **`io.Pipe`**：重构为跨线程安全句柄（`PipeReader`/`PipeWriter` 满足 `Sendable` 与 `Shareable`），底层同样采用 `sync.Mutex[pipeState]` 加等待字。语义对齐 Go（`Write` 阻塞直至读端取走或管道关闭，多写者排队），唯一差异是 `Write` 将数据拷贝一份至共享状态中，避免借用切片跨线程传递。
- **`time`**：删除依赖 channel 的 `Timer.C`、`Ticker.C`、`After`、`Tick`，改为 `Timer.Wait() bool`（触发返回 `true`，被 `Stop` 或已消费返回 `false`）与 `Ticker.Next() ?Time`（`Stop` 后返回 `nil`，可直接用于 `for t := range &ticker`）。后台通过两个分离的 OS 线程（定时器服务线程与回调线程）驱动，`AfterFunc` 回调在回调线程顺序执行。
- **`context`**：删除 `Done()`，不再为取消提供 channel 替身。轮询代码检查 `Err()`；阻塞调用时限取自 `Deadline()`；打断阻塞操作统一使用 `context.AfterFunc`（例如触发 `Stopper.Stop()` 或设置过期 deadline）；需要阻塞等待取消事件时，由 `AfterFunc` 向一个 `queue.Queue` 发送信号。`AfterFunc` 回调与定时取消共享 `time` 的回调线程，文档明确要求回调不得长时间阻塞。

## 2. 跨线程停止模式（`Stopper`）

### 2.1 统一契约

在独占借用模型下，监听套接字（`*net.Listener`）或运行中的服务（`*http.Server`）在同一时刻只能归单个线程独占使用，外部控制线程无法在阻塞期间直接调用其 `Close()`。标准库为此确立了统一的 **`Stopper` 跨线程停止模式**：

1. 资源持有者在进入服务循环前调用 `Stopper()` 取得一个可拷贝、满足 `Sendable` 与 `Shareable` 的控制句柄。
2. 任意线程调用 `Stop()` 均幂等且立即返回，用于安全唤醒并终止阻塞在接收或事件循环中的一方。
3. 底层资源（套接字、监听器、服务状态）仍归原持有者负责关闭与析构，`Stopper` 不抢夺所有权。

### 2.2 两种实现路径

- **`net.Listener.Stopper()`**（含 `TCPListener`、`UnixListener`）：惰性创建一对唤醒管道，有 `Stopper` 的监听器在 `Accept` 中通过 `poll` 同时等待监听套接字与管道读端；`Stop()` 写入管道后，进行中及后续 `Accept` 均立即返回 `ErrClosed`。该机制不依赖"关闭或 `shutdown` 监听套接字能否唤醒 `accept`"这类跨平台行为差异（例如 macOS 上 `shutdown` 不唤醒监听 `accept`），且未调用 `Stopper()` 的监听器不额外占用文件描述符。同时配套提供 `Listener.SetDeadline` 支持非阻塞探测。
- **`http.Server.Stopper()`**：底层经 `exec.Signal` 通知服务器所在执行器的看守任务发起优雅停止（与 `Shutdown` 触发停止的部分一致），`ServeOn` 随后返回 `ErrServerClosed`。在多核 `ServePerCore` 场景下，调用方可在每核构造回调 `mk` 中收集各核的 `Stopper` 句柄实现统一停服。

### 2.3 `net.Conn` 的边界

同步 `net.Conn` 的方法接收 `*Conn`，同一时刻只归一个线程持有，超时中止依靠预先设置的 deadline。`net.Conn.Stopper()` 返回一个句柄，任意线程调用其 `Stop()` 都会断开连接，从而结束正在进行的 `Read` 或 `Write`；`tls.Conn.HandshakeContext` 就用它。当前尚未提供跨线程全双工（一线程读、另一线程写同一连接）接口，待实际需求明确时连同连接读写拆分一并设计（见 [03-spec-feedback.md](03-spec-feedback.zh.md) 第 6.1 节）。

## 3. 每核事件循环与异步运行时

面对高并发网络与数据库服务，goc 的主推模型是**每核一个独立事件循环（shared-nothing / per-core）**，运行基于 `Spec27` 的无栈协程。

### 3.1 `std/future`：编译器与执行器的协议层

`std/future` 定义语言认识的最小异步协议（`Spec27.3.8`）：
- `future.New(f(args)) Task[R]`：求值全部 `Owned` 实参并分配帧，得到未启动的 `Task[R]`；`Start()` 将其绑定到当前线程转为 `Frame[R]`（不可转移，不满足 `Sendable`/`Shareable`）。
- `Poll[R]`（`Ready(R)` / `Pending`）、`Context` 与 `Waker`：执行器驱动 `Frame.Poll(cx)` 推进状态机，底层叶子在 `Pending` 前保存 `Waker` 拷贝并在就绪时唤醒。
- `future.Catch(f)`、`future.CatchValue(f)`：接住 `f`（含它 `await` 的子任务）里的 panic，变成 `error`；同一执行器上的其他任务不受影响（`Spec22.1.5`）。同步代码用 `runtime.Catch`。`net/http`、`exec/web` 的服务端给每个请求包了一层：处理函数 panic 时记日志、回 500，连接关闭，进程继续。
- 组合函数 `future.Join` 与 `future.Race`（`Spec27.3.13`）：标准库内部使用 `unsafe(future.New(…))` 将两个 `async` 回调构造为内嵌于组合函数帧内的子帧，对外提供完全安全的签名；两支回调对同一变量的并发写冲突在编译期由 `Spec12.2.6` 拦截，`Race` 在任一支完成后立即销毁（取消）另一支。

### 3.2 `std/eventloop`：平台事件循环层

`std/eventloop` 封装平台的 `kqueue`（macOS/BSD）与 `epoll`（Linux），提供非阻塞 TCP 监听与连接、定时器管理、`Group`（多核端口共享监听组）、`Single`、`ListenerFromFd`、`ShutdownFd`、`Listener.Addr` 及跨线程唤醒器，供执行器与上层网络库构建异步叶子。

### 3.3 `std/exec`：每核执行器与阻塞卸载

`std/exec` 构建在 `std/future` 与 `std/eventloop` 之上，承担单线程任务调度、I/O 与定时器叶子、取消回收及跨线程桥接：

- **执行器与任务生命周期**：`Rt` 封装单核事件循环与就绪队列；`Rt.Run` 带重入检查；`Rt.Block(f async func())` 为同步代码提供阻塞跑完单个异步入口的薄封装。`exec.Spawn[R](rt, task)` 返回 `JoinHandle[R]`，借助 `drop`（`Spec16.2.4`），若调用方丢弃句柄则自动取消对应任务，显式调用 `Detach()` 则允许任务继续运行。
- **多核启动**：`exec.PerCore(n, start)` 按指定核数启动独立线程与每核 `Rt`。当前 0 号执行器（调用线程）的错误原样返回，其余执行器的错误暂仅保留错误消息（原因见 [03-spec-feedback.md](03-spec-feedback.zh.md) 第 5 节）。
- **执行器上下文与跨线程协作**：
  - `await exec.Current()`：经 `future.Context` 传递的执行器句柄取得当前任务所属的 `Rt`，使零值初始化的上层组件（如零值 `http.Client`）无需显式传入 `Rt`。
  - `exec.Signal`：允许任意 OS 线程调用 `Fire()`，在目标执行器内经 `await sig.Wait()` 唤醒任务。
  - `exec.Offload[R](rt, f)`：基于 `exec.Signal` 构建的通用阻塞卸载设施，将无法异步化的阻塞系统调用（如 `getaddrinfo` 域名解析）放到辅助线程（`thread.Go`：保留的空闲线程）执行，避免卡住当前事件循环上的其他任务（配合 `Spec27.3.11` 的 `@blocking` 检查）。
- **叶子的严格就绪与 `drop` 取消**：`exec.Listener`、`exec.Conn` 与定时器叶子均实现 `drop`（`Spec27.3.9`），任务被取消或完成时自动撤回事件循环中已登记的唤醒者，杜绝悬垂唤醒。所有 I/O 叶子在 `Poll` 时显式校验自身的唤醒者是否已被事件循环消费，避免在 `future.Join`/`future.Race` 中因另一分支唤醒导致提前误判就绪（例如 `Dial` 尚未建连即返回）。

## 4. 异步 `net/http` 架构设计

`net/http` 早期曾探索过"单 kqueue/epoll 轮询线程 + 多工作线程"的同步多线程方案，但在 `Spec27` 落地后，为避免同步/异步两套 HTTP 生态并存，整体重构于 `std/exec` 每核事件循环之上。架构围绕四项核心裁决展开：

### 4.1 处理器抽象：带 `async` 方法的约束 + `Box[HandlerFunc]`

- `Handler` 的 `ServeHTTP` 与 `RoundTripper` 的 `RoundTrip` 均为 `async` 方法。依据 `Spec27.3.1`，带 `async` 方法的接口只能作泛型约束、不能作动态接口。
- 需要动态持有的位置（`Server.Handler`、`ServeMux` 路由表、中间件链、`Client.Transport`）统一存储 `Box[HandlerFunc]` 与 `Box[RoundTripFunc]`（`HandlerFunc` 为 `async func(w *ResponseWriter, r *Request) & Owned`），并提供 `HandlerOf[H Handler](move h H)` 与 `RoundTripperOf` 辅助装箱（经装箱函数调用会在堆上分配被调用者帧，见 `Spec27.3.4`）。
- **不再要求处理器 `Sendable`/`Shareable`**：每个 `Server` 归属其运行所在的单个执行器线程（`ServeOn`），处理器在同一线程上并发交错执行，可直接持有本核的 `sql.DB`、`http.Client` 或 `shared.Ptr`/`cell.Var` 状态，无需加锁。

### 4.2 同步 `ResponseWriter` 与异步 `Flush`

- `ResponseWriter` 保持普通动态接口，`Header()`、`Write([]const byte)`、`WriteHeader(int)` 均为同步方法，从而直接兼容 `fmt.Fprintf`、`io.Copy`、`ServeContent`、`httptest.ResponseRecorder` 及各类同步中间件包装。
- 服务端将写入数据缓存在内存中，超过 64 KiB 时先尝试非阻塞直写套接字；处理器返回后由连接任务异步刷完剩余字节。需要显式背压或流式推送时，调用 `await http.NewResponseController(w).Flush()`（内部经 `Spec23.2.8` 的 `rw.(?*response)` 识别服务端写入器并挂起等待发送完成）。

### 4.3 有上限预读缓冲的请求体与响应体

- **服务端请求体**：连接任务在调用处理器前先读完请求头（受 `MaxHeaderBytes` 限制）并按分帧（`Content-Length` 或 chunked 扫描解包及 trailer）读完请求体。若超过 `Server.MaxBodyBytes`（默认 `DefaultMaxBodyBytes` 为 10 MiB），直接回复 `413` 并关闭连接，不调用处理器；带 `Expect: 100-continue` 的请求在读体前先回 `100 Continue`。设了 `Server.BeforeBody` 时，它在读完请求头、还没读请求体时运行：写出响应就是拒绝（例如缺少令牌），陌生人的请求体因此不占内存。这样 `r.Body` 保持同步 `io.Reader`，`io.ReadAll`、`json.NewDecoder(r.Body)` 等生态代码可原样工作。
- **客户端响应体**：`Transport.RoundTrip` 在返回前读完响应体（上限 `Transport.MaxResponseBodyBytes`，默认 64 MiB）并立刻将空闲连接放回本核无锁连接池（`cell.Var`），从根源消除了 Go 中"忘记 `Close` 响应体导致连接池耗尽"的常见缺陷。
- **流式响应体**：设置 `Request.Stream` 后，`RoundTrip` 与 `Client.Do` 读完响应头就返回，响应体由 `Response.Stream`（`BodyStream`，其 `Read` 为 `async`）从连接上随到随读。读到末尾时连接放回连接池；提前关闭或丢弃该流则关闭连接。收到 `101 Switching Protocols` 后，这个流就是连接本身：可以一个任务读、另一个任务写。流式请求体仍留作扩展（见 [03-spec-feedback.md](03-spec-feedback.zh.md) 第 6.2 节）。

### 4.4 异步客户端、零值解析与阻塞薄封装

- `http.NewClient(rt)` / `http.NewTransport(rt)` 创建绑定到执行器的异步客户端，`Do`/`Get`/`Post`/`PostForm`/`Head` 均为 `async` 方法；未显式绑定执行器的零值 `Client`/`Transport`/`NewClientConn` 在调用时自动经 `await exec.Current()` 获取当前执行器。
- 包级阻塞函数（`http.Get`/`Post`/`PostForm`/`Head`）与阻塞服务入口（`Server.Serve`/`ListenAndServe`）不再维护第二套实现，全部作为 `exec.Rt.Block` 上的薄封装（包级客户端函数每次在临时执行器上完成单次请求，不复用连接）。
- 多核 HTTP 服务入口为 `http.ServePerCore(addr, n, mk)`：基于 `exec.PerCore` 与 `eventloop.Group`，在每个核心的线程上调用 `mk(rt, i)` 独立构造该核专属的 `Server`。
- 彻底删除全局 `DefaultServeMux` 与包级路由注册（见 [00-overview.md](00-overview.zh.md) 第 3.1 节）。

### 4.5 连接任务、超时、域名解析与关闭语义

- **子任务集与借用**：连接任务作为 `ServeOn` 帧内的子任务集运行，因此可安全借用 `Server`；当 `ServeOn` 被取消时，子任务按后进先出顺序优先销毁。
- **超时与真取消**：服务端的 `ReadTimeout`、`ReadHeaderTimeout`、`WriteTimeout`、`IdleTimeout` 由按四分之一超时周期巡检的子任务触发 `eventloop.ShutdownFd` 执行；客户端的 `Client.Timeout`、请求 context 期限、`ResponseHeaderTimeout`、`ExpectContinueTimeout`（等待 `100 Continue` 或超时后再发请求体）以及服务端的 `TimeoutHandler` 均以 `future.Race` 加定时器实现，在超时挂起点立即取消处理器或请求（`Spec27.3.7`），完整恢复 Go 语义。
- **其他线程发起的取消**：context 可取消的请求与 `rt.Done(ctx)` 竞速，后者由 `exec.Signal` 从任意线程唤醒；等待空闲连接（`MaxConnsPerHost`）、域名解析、建连、TLS 握手、等响应头以及读取流式响应体都会因此结束。
- **异步域名解析**：`Transport.DialContext`/`Dial` 为 `async`；默认拨号对 IP 地址直连，对域名通过 `exec.Offload` 在辅助线程解析，不阻塞事件循环。它会依次尝试每个地址，300 ms 后同时尝试另一个地址族（RFC 8305）。
- **`Close` 与 `Shutdown` 的差异**：`Shutdown` 关闭监听、对空闲连接调用 `shutdown(2)` 并等待每个 `ServeOn` 返回，保证返回时端口已释放；`Close` 立即对所有连接调用 `shutdown(2)` 但不等待监听循环退出，若需确保端口立即可重新绑定应等待 `Shutdown`。

### 4.6 HTTPS 与 `crypto/tls`

- **一套协议，两种连接**：`crypto/tls` 是一个不做 I/O 的引擎（记录进、记录出；握手是等待输入的 `async` 函数）。`tls.Conn` 把它架在 `net.Conn` 上供线程使用，`tls.AsyncConn` 架在 `exec.Conn` 上供异步函数使用。`AsyncConn` 可以一个任务读、另一个任务写。
- **算法**按 NIST 的[过渡时间表](https://csrc.nist.gov/projects/crypto-transitions/timelines)排序：先是 ML-KEM 混合与 ML-DSA（ML-DSA-65 先于 -87、-44），再是 P-384、P-521，最后才是 X25519、P-256、Ed25519（Go 优先用它们）。小曲线仍然开着，因为公网证书大多还是 P-256；NIST 从 2028 年起禁用它们，只允许作为混合方案的一部分。TLS 1.2 服务端按自己的顺序选，不听客户端的。单独使用 `MLKEM768`、`MLKEM1024` 要写进 `Config.CurvePreferences`。没有拒收对端 P-256 或 RSA 证书的开关，需要时用 `VerifyConnection`。
- **共享的配置**：Go 共享 `*tls.Config` 并约定不得修改；这里是 `sync.Ref[tls.Config]`，本来就改不了。要变体用 `tls.CloneConfig`，没有替换的回调沿用原配置的。
- **证书验证**默认开启，按系统信任的根证书进行（`crypto/x509`；macOS 上用 Security 框架）。验证可能阻塞，所以 `AsyncConn` 把它放到辅助线程上。错误类型同 Go：带证书链的 `tls.CertificateVerificationError`，里面是 `x509.UnknownAuthorityError`、`x509.HostnameError` 或 `x509.CertificateInvalidError`（用 `errors.As` 取）。
- **服务端**：`Server.ServeTLS` 与 `ListenAndServeTLS` 同 `Serve` 一样阻塞；异步形式是 `Server.ServeTLSOn(rt, ln, config)`。`Request.TLS` 与 `Response.TLS` 是连接的状态。
- **尚未提供**：Encrypted Client Hello、QUIC，以及用 `https://` 代理访问 `https://` 地址。

### 4.7 `http.SharedClient`：多线程共用的客户端

- **用途**：`Client` 属于一个执行器，包级的 `http.Get` 每次调用都新建连接。许多线程都要发请求的程序，用一个 `http.SharedClient`：它是可复制、`Sendable` 的句柄，`Do`、`Get`、`Post`、`RoundTrip` 都阻塞，底下是同一个连接池。请求与响应就是 `Client` 用的类型。
- **实现**：客户端有一个自己的线程，上面跑一个执行器和一个普通的 `Client`。线程随第一个请求启动；调用 `Close`，或者最后一个句柄消失且仍在读取的响应都已结束时，线程退出。`Close` 之后，进行中的一切都以 `http.ErrClientClosed` 失败。
- **设置**：`NewSharedClient(mk)` 在该线程上运行 `mk` 来创建 `Client`，所以 `Transport` 的回调、`Jar`、`CheckRedirect` 都不必是 `Sendable`；`NewTransportClient(rt, transport)` 由一个 `Transport` 创建 `Client`。这些回调里不能再使用这个 `SharedClient`。
- **响应体**：收到响应头就返回响应。读取是阻塞的；每个响应最多缓存 `http.SharedBodyBuffer`（256 KiB），之后发送方必须等待。`Response.SharedBody()` 是一个句柄，可以在别的线程上读取（客户端的句柄都消失后也可以），`101` 之后还可以写。没读完就丢弃的响应会关闭其连接；取消请求的 context 也会，不论有没有人在读。

### 4.8 HTTP/2

- **分三层。** `net/http2/hpack` 压缩头部。`http2.Session` 是连接的一端，不做 I/O，和 `tls.Session` 之于 TLS 一样：把收到的字节交给它（`Feed`），再从它取要发送的字节（`Take`），任何事件循环都能驱动它，代理也可以。`http2.Conn` 在执行器上运行一个 session，用 `async` 方法打开、接受、读写 `Stream`；gRPC 这类建在 HTTP/2 上的协议直接用它。`net/http` 把请求和响应映射上去，`Handler`、`Request`、`Response` 都不变。
- **何时启用。** 服务端每次 `ServeTLS` 都通过 ALPN 提供；客户端访问 `https://` 时会请求它，但设置了自定义拨号函数或 `TLSClientConfig`、又没有设 `ForceAttemptHTTP2` 时除外。规则与 Go 相同。可以用 `Protocols` 更改；`SetUnencryptedHTTP2` 打开不带 TLS 的 HTTP/2，服务端可以与 HTTP/1.1 共用一个端口。
- **流量控制。** 连接的窗口在数据到达时就归还，流的窗口在数据被读取时才归还。所以没人读的流最多占用自己的窗口（`MaxReceiveBufferPerStream`），也不会挡住其他流。要减少每个连接的内存，就调低它和 `MaxConcurrentStreams`。
- **消息体**遵循 4.3：服务端为每个流读完整个请求体，以 `MaxBodyBytes` 为限。客户端用 `Request.Stream` 可以边到边读响应。
- **取消。** 客户端放弃请求时会重置它的流；处理函数的 context 随之取消，处理函数继续运行，直到它自己去检查，与 Go 相同。丢弃一个 `Stream` 就是告诉对端不再需要剩下的内容。
- **对恶意对端的限制**：过于频繁地重置流（“rapid reset”，一次最多 1000 个，每秒 33 个）、没有结尾或解码后膨胀的头部块、只为索取应答的帧，以及不接收自己所要数据的对端（`Server.WriteTimeout`，按请求计）。
- **客户端连接背后的任务**是后台任务（`exec.Rt.SpawnBackground`）：它不会阻止 `Run` 或 `Block` 返回，返回时它随之结束；连接上的下一个请求会再启动一个。
- **没有实现**：服务端推送（RFC 9113 中为可选，浏览器已放弃）、优先级（有数据的流轮流发送）和扩展 CONNECT（HTTP/2 上的 WebSocket）。
- **验证方式**：h2spec（146 项全过；严格模式下只有一项例外，它向同时支持 HTTP/1.1 的端口发送错误前言，得到的是 HTTP/1.1 应答），并与 Go 的客户端和服务端、curl 及公网服务器互通。

## 5. 异步泛型 `database/sql` 与驱动体系

`database/sql` 同样面向每核异步执行器模型重构，成为验证泛型 `async` 约束（`Spec27.3.1`）、类型包（`Spec18.3`）与 `drop` 清理（`Spec16.2.4`）的核心实践样本。

### 5.1 单核单线程的 `sql.DB[C driver.Conn]`

- `sql.DB[C driver.Conn]` 按驱动连接类型 `C` 参数化，连接池存放在本核的 `cell.Var` 中，完全无锁且不跨线程共享。**这是与每核事件循环对齐的刻意设计**，而非功能缺口：多核服务在每个核的启动回调中各开一个 `DB`，部署容量规划时总连接数按 `单核 MaxOpenConns × 核数` 估算。
- 驱动执行异步 I/O 期间，连接对象已从 `Var` 池中移出归当前任务所有，严格满足 `Spec27.3.6`（`Var` 借用守卫绝不跨挂起点存活）；当活跃连接数达到 `SetMaxOpenConns` 上限时，任务挂起等待连接归还。

### 5.2 去除全局驱动注册表

- `driver.Conn` 是声明了 `async` 方法的泛型约束（以连接为中心：prepare、按句柄执行、读行），不再使用动态接口组合。
- 删除 Go 的全局驱动注册表（`sql.Register` 与按字符串名查找的 `sql.Open(name, dsn)`），改由各驱动包直接提供强类型的 `Open` 函数构造 `sql.DB[C]`，既消除了包级可变状态与隐式 `init` 副作用，也让热路径上的驱动调用全部静态单态化、帧内联零分配（`Spec27.3.5`）。
- `CloseStmt` 与 `CloseRows` 保持为同步方法，驱动可将清理命令延迟排入下一次操作前执行，使业务代码中常见的 `defer rows.Close()` 照常成立（`Spec27.3.3` 禁止 `defer` 内 `await`）。

### 5.3 `Scan`、`ScanDests` 与热路径优化

- `Exec*`、`Query*`、`QueryRow*`（覆盖 `DB`、`Tx`、`Conn`、`Stmt`）恢复 Go 风格的 `args ...any` 变参（`Spec18.3`），公开方法作为薄壳在编译期将异构实参收束为同质参数切片交给内部核心；`QueryRow` 在返回前读出第一行，使 `Row.Scan` 保持同步。
- `Rows.Scan` 与 `Row.Scan` 同样以 `dest ...any` 提供与 Go 相同的调用体验；由于 `Spec18.3.9` 不允许将切片展开进类型包、`Spec18.3.5` 不允许辅助函数返回借自类型包的视图，标准库额外公开 `Rows.ScanDests` 与 `Row.ScanDests` 专门处理列数在运行时才确定的动态扫描场景。
- 热路径优化：`Rows` 在打开期间直接持有连接避免逐行归还再取出；参数换算合并为单次 `Vec` 分配；`Scan` 对整数、浮点目标直接按数值读取而不经临时目的地容器与文本转换，在无 I/O 基准下将 20 行 6 列查询耗时从 5.0 µs 降至 1.3 µs，在真实电商压测中与手写专用客户端吞吐持平。

### 5.4 `drop` 驱动的自动归还与即时回滚

`Rows`、`Tx`、`Conn` 与 `DB` 均实现了 `drop`（`Spec16.2.4`）：
- 任务在查询或事务中途被取消（`Spec27.3.7`）或函数提前返回时，对象析构自动将连接还回池中，避免连接泄漏，也省去了 Go 中反复手写的 `defer tx.Rollback()`。
- 为了防止未提交事务仅把 `ROLLBACK` 排到下一次复用连接前才发送、导致数据库行锁长时间滞留（并发下单场景下其余请求等锁直至超时），`driver.Conn` 特别定义了同步方法 `AbortTx`：未提交的 `Tx` 在 `drop` 时立即经非阻塞套接字发出 `ROLLBACK` 指令，而将其回复留待该连接下一次命令执行前消费，从而在同步析构约束下即时释放服务端行锁。

### 5.5 驱动与客户端实践：`mysql` 与 `redis`

- **`std/database/mysql`**：完整实现 `driver.Conn` 约束，支持 DSN 解析、TLS（`tls=true|skip-verify|preferred`）、域名、超时、`parseTime`、`driver.Value` 二进制协议编解码、按 SQL 缓存最多 256 条服务端预编译语句，以及上述 `AbortTx` 即时回滚机制。用 `Connect` 得到的 `Conn` 还能走文本协议（`ExecText`、`QueryText`），能读 `CALL` 的第一个结果集，并给出连接 ID（供 `KILL QUERY` 用）和列类型。
- **`std/database/redis`**：提供每核单线程连接池、通用 `Do` 与类型化命令。由于 `Spec27.3.5` 禁止 `async` 函数直接或间接递归（避免内联协程帧无限大），RESP 协议中任意深度的嵌套数组回复不使用递归解析，而是改用显式栈配合循环迭代完成解析。
