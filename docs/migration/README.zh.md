# 从 Go 迁移到 goc：完整指南

> **语言**：[English](README.md) | 中文

本目录面向**工程师与 Coding Agent**，提供一套把 Go 代码与生态库完整、安全、高性能地迁移到 goc 的端到端指南。

## 文档导航

| 文档 | 定位 | 什么时候看 |
|---|---|---|
| **[README.zh.md](README.zh.md)**（本篇） | 总入口、**顶层执行模型（Go M:N vs goc）**、端到端移植 SOP 与验收标准（DoD） | 开始任何迁移任务前必读 |
| **[from-go.zh.md](from-go.zh.md)** | 语言核心差异、所有权/借用、工具链与编译器报错速查 | 遇到具体语法差异或编译报错时查 |
| **[ecosystem.zh.md](ecosystem.zh.md)** | Go 生态 ↔ goc `std` 一览表、四类生态套路与性能基准快照 | 选型、避免重复造轮子时查 |
| **[recipes.zh.md](recipes.zh.md)** | 编译期 `meta` 反射手册、真实高频避坑清单、可复用代码模板与纯安全性能优化法则 | 移植中等以上库、写泛型/并发/编解码热路径时查 |

延伸参考：[docs/std/00-overview.zh.md](../std/00-overview.zh.md)、[docs/std/02-concurrency-and-async.zh.md](../std/02-concurrency-and-async.zh.md)、[docs/STDCOV.md](../STDCOV.md)、[docs/spec/00-overview.zh.md](../spec/00-overview.zh.md)。

---

## 1. 顶层对比：进程、线程、并发与 Panic 模型

移植 Go 代码前，必须先理解底层执行模型的差异——**绝大多数架构性改写都源于此**。

| 维度 | Go（M:N 抢占式运行时） | goc（OS 线程 + 每核异步事件循环） |
|---|---|---|
| **进程与内存** | 单进程统一托管堆，后台并发 GC（有写屏障与回收延迟） | 无 GC；值有唯一主人，作用域结束即 `drop` 释放；多核无需全局 STW |
| **调度模型** | **M:N**：大量轻量 goroutine（M）由运行时调度器抢占式复用到 N 个 OS 线程（`GOMAXPROCS`），支持跨核工作窃取 | **双层显式模型**：① **1:1 OS 线程**（`std/thread`）用于阻塞/CPU/后台任务；② **每核单线程异步事件循环**（`std/eventloop` + `std/exec` + `std/future`）承载高并发网络 I/O |
| **I/O 与阻塞** | 看起来是同步阻塞调用，netpoller 底层自动挂起 goroutine | `async func` 运行在当前线程事件循环上，**严禁在 `async` 里做阻塞 I/O 或重计算**；阻塞/重计算必须经 `exec.Offload` 卸载到工作线程后 `await` |
| **跨核与共享** | goroutine 可自由迁移；共享内存靠习惯加锁，运行期用 `-race` 检测 | **编译期防竞争**：`Task` 固定在创建线程（当前非 `Sendable`）；跨线程传递须满足 `Sendable`，共享须满足 `Shareable` |
| **通信原语** | 内置 `go` / `chan` / `select` | 纯库原语：`thread.Spawn`、`queue.Queue[T]`、`sync.Mutex[T]`、`sync/{errgroup,singleflight,semaphore}`、`context.AfterFunc` + futex |
| **Panic 与恢复** | `defer` + `recover()`（goroutine 栈内） | **host 目标已支持边界捕获**：同步用 `runtime.Catch(f func()) error`，异步用 `future.Catch(f async func()) error` / `future.CatchValue[T Owned](f async func() T) (?T, error)`。捕获时沿调用栈展开，执行 `drop`、`defer` 并释放持有的 `sync.Mutex`/`cell.Var` 守卫，返回带消息与调用栈的 `error`。**WASM 与裸机不支持** |

```mermaid
flowchart LR
  subgraph Go["Go 进程（M:N 调度）"]
    G1["Goroutine 1..M"] --> Sched["全局调度器 + Netpoller + GC"]
    Sched --> T1["OS 线程 1..N（可窃取迁移）"]
  end
  subgraph GOC["goc 进程（无 GC）"]
    EL["每核事件循环 (std/eventloop + std/exec)"] --> Coro["async Task（固定线程, 协作 await）"]
    Coro -->|exec.Offload| Pool["工作/阻塞 OS 线程 (std/thread)"]
    Pool -->|queue / Mutex / Waker| Coro
  end
```

### 迁移时的并发选型规则

1. **普通计算/数据结构/编解码库**：保持纯同步、无线程、无全局可变状态（`Spec17.2.1`）。
2. **需要后台工作线程的库**（如 `os/fsnotify`、`time/cron`、`log/slog.AsyncWriter`、`net/jsonrpc2`）：使用 `thread.Spawn` + `queue.Queue` / `sync.Mutex[T]`，提供**幂等且会 join 线程的 `Close()`**。
3. **高并发网络/数据库服务**（如 `net/http`、`database/sql`、`database/postgres`）：遵循 `async`/`await` + `exec` 执行器契约；若要提供同步中间件/路由体验（如 `net/http/router`），在入口层由 `Engine.Handler()` 桥接到 `http.HandlerFunc`。
4. **边界容错**：可预期错误一律返回 `error`；仅在请求、任务或插件边界用 `runtime.Catch` / `future.Catch` 隔离 bug 型 panic。

---

## 2. 端到端移植 SOP（适用于工程师与 Agent）

把一个 Go 包或模块迁入 goc 时，按以下 6 步推进：

1. **先查生态，不重造轮子**
   - 查 [ecosystem.zh.md](ecosystem.zh.md) 和 [docs/STDCOV.md](../STDCOV.md)，确认该领域是否已有 `std/` 实现或融合位置。
   - **包路径按领域划分并采用中性命名**（例如 `database/orm`、`net/http/router`、`net/http/client`、`flag/cli`、`expvar/metrics`），避免绑死第三方品牌名。
2. **核对本地 `std/` 真实签名**
   - 不要凭 Go 记忆猜签名。先读目标依赖的 `std/<pkg>/*.goc`（重点检查参数是 `[]const T`、`Vec[T]`、`*T` 还是 `move T`，返回值是否 `Box[I]` / `?T`，以及是否存在 `async` 约束）。
3. **设计无全局、无运行时反射、符合所有权的 API**
   - 全局单例 → 显式实例（`New(...)` / `Config` / `Registry` / `Command`）；
   - 运行时反射 / `any` → 编译期 `meta.Fields` / `meta.Variants` + `const for`（见 [recipes.zh.md](recipes.zh.md)）；
   - `sql.Null*` / 指针可空 → `?T`；
   - `chan` / `select` → `queue.Queue[T]` + `context.AfterFunc`；
   - 明确依赖边界：核心层/编解码/压缩尽量保持**纯 goc、零外部 C 依赖**。
4. **实现并编写测试**
   - 按 [from-go.zh.md](from-go.zh.md) 与 [recipes.zh.md](recipes.zh.md) 编写 `.goc` 文件；
   - 对算法/协议类包（压缩、解析、加密、线协议），优先使用 **Go 参考实现的 golden 测试向量**做逐字节互解校验；
   - 涉及多平台后端（如 `kqueue`/`inotify`）用 `const if meta.OS == ...` / `meta.Arch == "wasm"`（`Spec33.2`），避免编译期文件裁剪。
5. **跑通完整验证闭环**（在仓库根目录执行，标志写在包路径**前面**）
   ```bash
   bin/goc fmt std/<pkg>
   bin/goc test -v std/<pkg>
   bin/goc vet std/<pkg>
   bin/goc bench -benchmem std/<pkg>
   ```
   - 含平台分支时加跑 `bin/goc test -target wasm32-wasip1 std/<pkg>`（或验证 Linux `const if` 分支）。
6. **性能与风险自检（DoD）**
   - 报告 `ns/op`、`MB/s`、`B/op`、`allocs/op`（有 Go 同机参考时尽量给对比）；
   - 主动排查并注明热点风险：每次调用是否重复分配大表/大缓冲、是否可提供可复用对象/计划、是否因小定长拷贝触发 LLVM loop-idiom 退化；
   - 保留上游开源许可声明（`LICENSE` / `NOTICE`）。

---

## 3. 完成定义（Definition of Done）

一个迁移任务仅在同时满足以下条件时视为完成：

- [ ] `bin/goc fmt` 输出干净，`bin/goc vet` 零告警；
- [ ] `bin/goc test -v` 全绿（并发包建议连续多轮压测，网络测试覆盖真实 loopback 或进程内 mock）；
- [ ] 无未说明的 `unsafe`、无可变包级全局状态、无静默桩函数（stub）；
- [ ] 附带 `bench -benchmem` 数据与明确的性能/内存风险说明；
- [ ] 许可文件与与 Go 原版的差异说明齐全。
