# 实战迁移模式、避坑清单与性能优化指南

> **语言**：[English](recipes.md) | 中文

本文汇总了在 goc 中移植 25+ 个真实 Go 生态库（`yaml`、`toml`、`config`、`validator`、`router`、`client`、`websocket`、`jsonrpc2`、`jwt`、`cli`、`metrics`、`fsnotify`、`cron`、`snappy`、`lz4`、`postgres`、`sqlx`、`testing` 断言等）时沉淀下来的**可直接复用模板、高频踩坑清单与纯安全性能优化法则**。

返回总入口：[README.zh.md](README.zh.md)。

---

## 1. 编译期反射 `meta` 实战手册

goc 没有运行时 `reflect`（`Spec25.2.6`），结构体映射（编解码、校验、ORM、SQL 扫描、`DeepEqual`）统一用 `meta` + `const for` / `const if` / `const switch` 在编译期展开。

### 1.1 标准结构体字段遍历模板（取自 `std/encoding/toml/codec.goc`）

```go
const for _, f := range meta.Fields[T]() {
    const if f.Tag("toml") != "-" {
        tag := parseTag(f.Name, f.Tag("toml"))
        if isExportedName(f.Name) && tag.name == name {
            return true, decodeValue(v, f.Of(dst), path)
        }
    }
}
```

### 1.2 关键规则与限制

- **`f.Tag("key")` 的 key 必须是编译期常量字符串**：不能直接传运行时变量（如 `f.Tag(vd.tagName)`）。如需支持自定义 tag 名（参考 `std/validator`），在编译期枚举一组固定候选 key（`validate`、`binding`、`json`、`yaml`、`toml`、`config` 等）再按运行期选项分发。
- **跨包私有字段不可见**：对其他包的含私有字段/变体结构体，`meta.Fields` / `meta.Variants` 看不到私有部分（用 `meta.HasHidden` 检测）。如 `testing.DeepEqual` 中遇到隐藏字段，若可比较则退化为 `==`，否则保守返回 `false`。
- **类型判定**：用 `meta.TypeID[T]() == meta.TypeID[time.Time]()` 或 `meta.Kind`（配合 `const if` / `const switch`）做精确分支特化。
- **没有运行期 `map[string]any`**：动态文档树统一声明本包 `enum Value`（或复用 `json.Value` / `json.Raw` 延迟解码）。

---

## 2. Panic 边界与资源清理模板

goc 在 host 目标（macOS / Linux）上支持带栈展开的 panic 捕获，展开时会依次执行 `drop`、`defer` 并释放持有的 `sync.Mutex` / `cell.Var` 守卫（**WASM 与裸机不支持**）。

```go
// 1. 同步边界（std/runtime）
err := runtime.Catch(func() {
    runPlugin()
})
if err != nil {
    // err 携带 panic 消息和调用栈
}

// 2. 异步边界（std/future）
err := await future.Catch(async func() {
    await handleRequest()
})

// 3. 异步且带返回值（T 须满足 Owned）
res, err := await future.CatchValue[Result](async func() Result {
    return await compute()
})
```

> 原则：可预期错误仍返回 `error`；`Catch` 仅用于隔离请求/任务/插件边界上的意外 panic。

---

## 3. 并发、取消与后台线程模板

### 3.1 `queue.Queue` + `context.AfterFunc` 替代 Go `chan` / `select`

goc 没有内置 `chan` / `select`，需要等待事件同时响应取消时，用 `std/queue` 或 futex 等待字配合 `context.AfterFunc`：

- 典型实践：`std/os/fsnotify`（`NextEvent()` / `NextEventTimeout(d)`）、`std/sync/semaphore`（`Acquire(ctx, n)`）、`std/net/jsonrpc2`（pending call 超时取消）。
- 后台线程必须使用**非阻塞投递**（如 `TrySend`）避免在 `Close()` 时死锁，并在 `Close()` 中发唤醒信号、关闭句柄且 `Join()` 线程。

### 3.2 双向 RPC 防止读线程死锁（`std/net/jsonrpc2` 模式）

像 MCP / ACP 这种允许服务端回调客户端的协议，**reader 线程只能读包、解码和投递响应**；入站请求 handler 必须派发到工作线程执行，否则 handler 内反向发起 `Call` 会立刻死锁。

同一个 handler 会并发执行，所以必须是 `Shareable`：可变状态放进 `sync.Mutex[T]`。每个请求占一个线程，需要限流时用 `sync/semaphore`。

---

## 4. 高频真实踩坑清单（来自 25+ 库移植实战）

| # | 症状 / 报错 | 原因 | 正确写法 |
|---|---|---|---|
| 1 | `a boxed function must be Owned` | `Box(move func ...)` 缺少所有权约束 | 参数或字段签名补 `& Owned`（跨线程补 `& Sendable`）：`Box[func() error & Owned & Sendable]` |
| 2 | 不能返回裸 `func(...)` | 函数类型不是值类型 | 返回 `Box[func(...)]`（如 `router.Recovery() Box[HandlerFunc]`） |
| 3 | 不能构造 `Box[http.Handler]` | 含 `async` 方法的接口是约束而非动态类型 | 用 `Box[http.HandlerFunc]` 或泛型约束（如 `sql.DB[C]`） |
| 4 | `enum` 变体与方法同名冲突（`Spec8 2.1`） | 如 `ID.String(string)` 与 `ID.String()` 冲突 | 变体改名（如 `ID.Str(string)`） |
| 5 | `sync.Mutex[T]` / `errgroup.Group` / `semaphore.Weighted` 没有零值 | 内部含必须初始化的句柄 | 一律通过 `New*` / `WithContext` 构造 |
| 6 | 包级变量读写报错（`Spec17.2.3`） | 禁止可变包级全局 | 改显式实例；仅**哨兵 `error`** 可用包级 `var`（`errors.Is` 依赖指针身份） |
| 7 | 泛型返回 `(V, error, bool)` 失败路径无法构造 `V` | `error` 不在末尾时不能用 `return _, err` | 给 `V` 加 `Zero` 约束（如 `singleflight.Group[K, V Copy & Zero & Owned & Sendable]`） |
| 8 | 借用返回值无法通过检查 | 多输入切片返回视图/衍生结果来源不明 | 标明来源 `from a, b`（参考 `std/slices/functional.goc`） |
| 9 | `testing.TB` 缺少 `Errorf`/`Logf` | 接口不能含泛型或类型包方法（`Spec18.3.8`） | 断言辅助函数写成包级泛型函数 `testing.AssertEqual(&t, got, want)` |
| 10 | `unsafe` 当作变量/字段名报错 | `unsafe` 是关键字 | 改名为 `unsafeMode` 等（公开方法名 `Unsafe()` 仍合法） |
| 11 | 单次 `fmt.Errorf` 传入多个泛型值触发借用冲突 | 类型包同时借用多个泛型实参 | 分开格式化每个值再拼接（参考 `std/testing/assert.goc`） |
| 12 | `Vec[T]` 不能用 `[]T` 接收；`[]T` 不能 `append` | `Vec[T]` 拥有并可增长，`[]T` 是定长视图 | 返回拥有集合一律用 `Vec[T]`；解码器遇到 `[]T` 字段应报清晰错误 |
| 13 | 无法直接消费 `*const http.Request` 的 `Body` | `Read` 修改读位置，只读借用不能消费 | 需要读请求体的入口传 `*http.Request`（参考 `std/net/http/router.ServeHTTP`） |
| 14 | 外部测试包 `package foo_test` 找不到内部符号 / 扫描器要求 `*testing.T` | 测试函数签名与可见性规则 | 测试文件用 `package foo_test` 测公开 API，或 `package foo` 测内部函数 |
| 15 | 切片不能展开成类型包：`db.Exec(q, args...)` | 类型包的长度在编译期确定 | 用 `sql.DB`/`sql.Tx` 的 `ExecValues`、`QueryValues`（参数是 `[]const driver.Value`），行值用 `Rows.Values`；不要按个数写 `switch` 分派 |

---

## 5. 纯安全性能优化黄金法则（实测验证）

来自 `std/compress/snappy`（decode **2657 → 4258 MB/s，+60%，零 `unsafe`**）与 `std/compress/lz4`（uncompress **1601 → 3404 MB/s，+113%**，frame 解压内存 **4.26 MB → 131 KB**）：

1. **用剩余切片 `src = src[n:]` 替代 `src[pos+k]`**：单次长度检查后 `src[0]` 与定长前缀加载可以消除大量重复界限检查。
2. **guarded fast-loop + 定长 16/8 字节拷贝**：用 `si+32 <= len(src) && di+48 <= len(dst)` / `d <= len(dst)-16` 守卫热循环，内部直接做定长 16 字节拷贝或两次 8 字节拷贝；尾部回落精确慢路径。
3. **警惕 LLVM loop-idiom 反向优化**：把小定长/短重叠拷贝写成普通 `for` 循环时，LLVM 可能把它识别成大段 `memmove` 守卫前言导致变慢；短拷贝（≤64B）**手动展开 8 字节步进**往往远快于循环。
4. **复用热路径状态与缓冲**：
   - 编解码器提供可复用对象（如 `lz4.Compressor`、`zstd.Encoder`/`Decoder`），让稳态达到 **0 alloc/op**；
   - 不要按最大理论块尺寸（如 LZ4 `BlockMaxSize = 4 MiB`）盲目预分配，按 `ContentSize` 或渐进扩容；
   - 批量扫描复用列映射计划（`sqlx.Select` 100 行 22.9 µs vs 逐行 `StructScan` 42.4 µs，快近一倍）；
   - 线协议复用连接级写缓冲（`postgres` `EncodeExtendedReuse` 1 alloc vs 每次新建 6 allocs）。
5. **警惕大结构体按值移动**：goc 中 `?T`、`Vec`、enum 和嵌套结构体均内联存储，大变体应放进 `Box[...]`，避免每步压栈/移动触发大块 `memmove`。
6. **避免无意义的 `KindAny` / `string` 预格式化**：日志、校验、解码热路径尽量直接编码原始标量类型（参考 `slog.FastJSONHandler`）。
