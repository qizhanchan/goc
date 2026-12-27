# 标准库生态扩展计划与设计决策

> **Language**: [English](04-ecosystem-plan.md) | 中文

本文档记录 goc 标准库（`std/`）面向 Go 社区事实标准库的扩展决策、从 `goc-leap/open-pkg` 迁入的可行性评估、现有标准库（`log/slog`、`testing`、`slices`/`maps`、`sync`、`expvar`）的差异与融合方案，以及分阶段实施计划。

> **状态**：已确认，可按 Phase 0 → Phase 4 顺序推进。

## 1. 设计约束与原则

所有新增与融合均遵循 [00-overview.zh.md](00-overview.zh.md) 与语言规范（`docs/spec/`）：

1. **无运行时反射 / 无 `map[string]any`**：`yaml`、`toml`、`validator`、`sqlx`、`gorm`、`koanf`、struct-tag 绑定等一律基于编译期 `meta` 与 `const for` 展开（复用 `std/encoding/json` 模式）。
2. **无包级可变全局状态**：`koanf`、`cobra`、`gin`、`metrics`、`validator` 等统一采用显式实例（对齐 `flag.FlagSet`、`http.ServeMux`）。
3. **无 GC / 所有权与 `?T`**：返回拥有所有权的 `Vec[T]`，只读入参取 `[]const T` / `*const T`，可空字段用 `?T`，可写修改显式传 `*T`。
4. **融合优先于平行造轮子**：已有标准库包覆盖的领域优先融合增强（`testing`、`slices`/`maps`、`sync`、`log/slog`、`expvar`/Metrics），避免引入两套冲突 API。
5. **三层架构与跨平台边界**：核心层/分配层尽量保持纯 goc、零外部 C 依赖；涉及 OS 原语（如 `fsnotify` 的 `kqueue`/`inotify`）或可选系统 C 库（`liblz4`/`libzstd`）的包，在 WASI/裸机等不支持目标上需显式返回错误或受限构建。

## 2. 候选库决策总览

来源筛选自 GitHub Go 高星仓库排行与 `awesome-go` 社区共识（排除业务系统与终端应用）。

| 分类 | 领域 | 参考原型 | 决策 | 目标路径 | 备注 |
|---|---|---|---|---|---|
| A | YAML | `go-yaml/yaml` (`yaml.v3`) | **迁入** | `std/encoding/yaml` | 从 `goc-leap/open-pkg/yaml` 迁入纯 goc 实现，补充编译期 `meta` 编解码 |
| A | TOML | `BurntSushi/toml` / `pelletier/go-toml/v2` | **新增** | `std/encoding/toml` | 共享 `meta` struct tag 机制 |
| A | Env / INI | `joho/godotenv` / `go-ini/ini` | **新增** | `std/encoding/dotenv`、`std/encoding/ini` | 轻量零依赖 |
| A | 配置管理 | `knadh/koanf` | **新增** | `std/config` | 选 `koanf` 风格（`Config` 类型、无全局状态、模块化） |
| A | UUID | `google/uuid` | **新增** | `std/uuid` | 补齐 [STDCOV.md](../STDCOV.md) 中 `uuid` 0/13 缺口 |
| A | 高精度小数 | `shopspring/decimal` | **新增** | `std/math/decimal` | 基于 `std/math/big` 封装 |
| A | 压缩算法 | `golang/snappy`、`pierrec/lz4`、`klauspost/compress/zstd` | **迁入 / 重写** | `std/compress/{snappy,lz4,zstd}` | `snappy` 从 `goc-leap` 直迁；`lz4`、`zstd` **纯 goc 重新实现**（零外部 C 依赖，可复用 `goc-leap` golden 测试） |
| A | MsgPack | `vmihailenco/msgpack` | **不做** | — | — |
| B | HTTP 路由框架 | `gin-gonic/gin` | **新增** | `std/net/http/router` | Radix 路由、路由组、中间件、`Context`、绑定/校验集成 |
| B | HTTP 客户端 | `go-resty/resty` | **新增** | `std/net/http/client` | 流式请求构建、重试、JSON/YAML 编解码、拦截器 |
| B | WebSocket | `coder/websocket` | **新增** | `std/net/http/websocket` | 参考 `coder/websocket`（`context` 友好） |
| B | JSON-RPC 2.0 | JSON-RPC 2.0 规范（MCP/ACP/LSP 基础） | **新增** | `std/net/jsonrpc2` | 独立于 1.0 `std/net/rpc/jsonrpc`；支持双向互调、NDJSON/`Content-Length`、批量与可插拔 `Transport` |
| B | JWT | `golang-jwt/jwt` | **新增** | `std/crypto/jwt` | 复用 `std/crypto/{hmac,rsa,ecdsa,ed25519,sha*}` |
| B | gRPC / Protobuf | `grpc/grpc-go` | **独立项目** | `goc-grpc` | 建立在 `std/net/http2` 之上 |
| C | 结构体校验 | `go-playground/validator` | **新增** | `std/validator` | 编译期 `meta` 展开 `validate:"..."` tag，无反射开销 |
| C | CLI 框架 | `spf13/cobra` | **新增** | `std/flag/cli` | 配合 `std/flag` POSIX 短/长标志增强，显式根 `Command` 与子命令树 |
| C | 测试断言 | `stretchr/testify` | **融合** | `std/testing` | 将 `assert`/`require` 能力融入标准 `std/testing`（见第 5.2 节） |
| C | TUI | `charmbracelet/bubbletea` / `lipgloss` | **暂缓** | — | — |
| D | SQL 增强 | `jmoiron/sqlx` | **新增** | `std/database/sqlx` | 编译期 `meta` 行映射（`Get`/`Select`/`StructScan`）、命名参数 |
| D | ORM | `go-gorm/gorm` | **新增** | `std/database/orm` | 编译期 schema + 泛型 QueryBuilder + 事务/Hooks/关联，**不做 AutoMigrate** |
| D | PostgreSQL 驱动 | `jackc/pgx` | **新增** | `std/database/postgres` | 对齐 `std/database/mysql` 与 `std/database/sql/driver` |
| D | LRU 缓存 | `hashicorp/golang-lru` | **新增** | `std/container/lru` | 泛型 LRU + 可选 TTL，参考 [examples/12-lrucache](../../examples/12-lrucache) |
| E | 并发原语 | `golang.org/x/sync` | **融合** | `std/sync/{errgroup,singleflight,semaphore}` | 按领域划分到 `std/sync/` 下 |
| E | 定时任务 | `robfig/cron` | **新增** | `std/time/cron` | cron 表达式解析 + 调度器 |
| E | 文件监控 | `fsnotify/fsnotify` | **新增** | `std/os/fsnotify` | macOS `kqueue` / Linux `inotify`；WASI/裸机返回不支持错误 |
| E | 泛型集合工具 | `samber/lo` | **融合** | `std/slices`、`std/maps` | 吸收高频函数式工具（见第 5.3 节） |
| E | 协程池 | `panjf2000/ants` | **暂缓** | — | — |
| E | 熔断 | `sony/gobreaker` | **不做** | — | — |
| F | 结构化日志 | `uber-go/zap` + `log/slog` | **融合** | `std/log/slog` | **吸收 `zap` 特性**，无需与 Go `log/slog` 严格一致（见第 4 节） |
| F | Metrics | `prometheus/client_golang` | **融合** | `std/expvar/metrics` | Counter/Gauge/Histogram/Registry + Prometheus 文本 exposition 格式 |
| F | Markdown | `yuin/goldmark` | **不做** | — | — |

**本轮暂不考虑的候选**：`cenkalti/backoff`、`uber-go/ratelimit`、`fatih/color`、`Masterminds/squirrel`、`goc-leap/open-pkg/xxhash`。

## 3. `goc-leap/open-pkg` 迁入评估

检查 `/opt/go_work/src/github.com/qizhanchan/goc-leap/open-pkg/` 后，与本计划直接相关的 4 个包状态如下：

| 包 | 实现方式 | 外部依赖 | 许可 | 测试/性能基准 | 迁入建议 |
|---|---|---|---|---|---|
| `snappy` | **纯 goc**（移植自 `golang/snappy` v0.0.4） | 无 | BSD（含 `LICENSE`） | 与 Go 字节级一致（golden tests）；编码 ~1.05 GB/s、解码 ~2.57 GB/s | **直接迁入 `std/compress/snappy`**；按需补齐 framing (`NewReader`/`NewWriter`) |
| `yaml` | **纯 goc**（移植自 `gopkg.in/yaml.v3`） | 无 | MIT + Apache-2.0（含 `LICENSE`/`NOTICE`） | 完整 Node 树、解析/输出与 golden tests；支持锚点/别名/合并键/标签/流式与块式语法 | **直接迁入 `std/encoding/yaml`**；在既有 `Node` API 之上补齐基于 `meta` 的泛型 `Marshal[T]`/`Unmarshal[T]`，并同步更新仓库根 `NOTICE` |
| `lz4` | **C 绑定**（`lz4_shim.h` + `unsafe @contract`） | 系统 `liblz4`（`pkg-config liblz4`） | 跟随 `goc-leap` / `liblz4` | 仅 raw block（无 frame 格式）；与 `pierrec/lz4/v4` 互解；压缩 ~988 MB/s、解压 ~3.5 GB/s | **不直接迁入 C 绑定**；在 `std/compress/lz4` 中用**纯 goc 重新实现**（block + frame，保持零外部 C 依赖），可复用 `goc-leap/open-pkg/lz4` 的 API 约定与 golden 测试向量 |
| `zstd` | **C 绑定**（`zstd_shim.h` + `unsafe @contract`） | 系统 `libzstd`（`pkg-config libzstd`） | 跟随 `goc-leap` / `libzstd` | 标准 Zstd frame（含 `Encoder`/`Decoder`/`Writer`/`Reader`）；与 `klauspost/compress/zstd` 互解；编码 ~616–704 MB/s、解码 ~1.68 GB/s | **不直接迁入 C 绑定**；在 `std/compress/zstd` 中用**纯 goc 重新实现**（标准 Zstd frame、FSE/Huffman/序列编解码），可复用 `goc-leap/open-pkg/zstd` 的 API 形态与 golden 测试向量 |

> 另注：`goc-leap/open-pkg` 中还有 **`xxhash`**（纯 goc XXH64，`hash.Hash64`，MIT，~27 GB/s，903 组 golden 向量）和 **`pathrouter`**（纯 goc 泛型 HTTP 路由，但规则与 `gin` Radix 树不同），迁入时可分别参考或另议。

## 4. `std/log/slog` 差异盘点与 `zap` 特性融合方向

根据 `tools/stdcov` 统计与源码核查（[std/log/slog/](../../std/log/slog)）：

- **API 覆盖率**：Go `log/slog` 共 154 个导出 API，goc 已实现 **153 个（99%）**，已测试 **151 个（98%）**，0 个 stub；唯一缺失导出函数为 `NewLogLogger`。
- **受语言/运行时约束的 7 项既定语义差异**：
  1. **无 `...any` 交替参数**：日志方法仅接受 `Attr`（如 `slog.String("k", "v")`），不支持 Go 的交替 `key, val` 写法；`Group` 对应 `GroupAttrs`。
  2. **所有权与移动语义**：`Value`、`Attr`、`Record` 拥有组属性，需 `move`；`Record.Clone` 执行深拷贝；`Handler.WithAttrs`/`WithGroup` 返回 `Box[Handler]`，`Logger` 不可复制。
  3. **泛型 `AnyValue`/`Any`**：基本类型映射对应 `Kind`，其余类型转为 `KindAny` 并预存 `%v`/`%+v`/JSON 文本；`Value.Any()` 返回 `%+v` 文本；`LogValuer` 需显式使用 `LogValuerValue` 包装。
  4. **默认日志桥接**：`SetDefault` 不重定向标准库 `log` 包的输出；`Default()` 返回共享默认 handler 的新 `Logger`。
  5. **Writer 所有权**：`NewTextHandler`/`NewJSONHandler` 接管 `Sendable` writer 所有权（如 `os.Stdout()`），派生 handler 通过 `sync.Mutex` 共享输出器与 `ReplaceAttr`。
  6. **动态级别**：`HandlerOptions.Level` 为 `?LevelerRef`（由 `RefLeveler` 构造），而非 Go 的接口值 `Leveler`。
  7. **无 `runtime.Callers`**：`Record.PC` 恒为 0，`Source` 返回 `nil`，`AddSource` 输出空/省略。
- **确定方向：吸收 `zap` 特性，不必与 Go `log/slog` 保持严格一致**：
  - **强类型低分配 Encoder / 缓冲池**：复用 `Vec[byte]` 缓冲，直接编码基础字段避免 `KindAny` 预格式化开销；
  - **采样（Sampling）**：按 `(level, message)` 时间窗限制高频重复日志（`initial`/`thereafter`）；
  - **异步批量写入（Buffered / Async Sink）**：后台线程/定长队列缓冲，支持 `Sync()` 显式刷盘；
  - **多路扇出与开发模式**：内置 `MultiHandler`（Tee）与易读控制台格式（`ConsoleEncoder`）；
  - **按需扩展 `DPanic` / `Fatal` 风格或结构化错误字段（`slog.Err(err)`）**，并视需要补齐 `NewLogLogger`。

## 5. 现有标准库融合方案

### 5.1 `std/sync` 融合 `golang.org/x/sync`

当前 `std/sync` 覆盖 43/46（缺失的 3 项为 `Mutex.Lock`/`TryLock`/`Unlock`，系 goc 所有权泛型 `Mutex[T]` 既定设计）。建议新增三个子包（或文件）：

- `errgroup`：基于 `thread` / `future` 与 `context.Context`，收集首个错误、支持 `SetLimit(n)` 并发上限。
- `singleflight`：泛型 `Group[K comparable & Copy, V Clone]`，按 key 合并并发重复调用并返回 `(V, error, shared bool)`。
- `semaphore`：带权信号量 `Weighted`，支持 `Acquire(ctx, n)`、`TryAcquire(n)`、`Release(n)`。

### 5.2 `std/testing` 融合 `testify`（`assert` / `require`）

当前 `std/testing` 覆盖 147/168（缺失集中在 `Main*`/`Run*`、`TB` 中因带类型包或泛型无法进接口的方法、以及 `Chdir`/`ArtifactDir`/`Attr`/`Output`）。

融合策略：
- **不另建 `std/testify`**，直接在 `std/testing` 中提供两组对称 API（或 `Assert`/`Require` 语义）：
  - **非终止断言**（等价 `assert`，调用 `t.Fail()` + 输出 diff，测试继续）：`AssertEqual`、`AssertNotEqual`、`AssertTrue`、`AssertFalse`、`AssertNil`、`AssertNotNil`、`AssertNoError`、`AssertError`、`AssertErrorIs`、`AssertContains`、`AssertLen`、`AssertEmpty`、`AssertNotEmpty`、`AssertZero`、`AssertPanics`。
  - **终止断言**（等价 `require`，失败后调用 `t.FailNow()`）：对应的 `Require*` 系列。
- **签名适配**：因 `testing.TB` 不能包含泛型/类型包方法（见 `std/testing/api.goc` 注释），统一定义为包级泛型函数（如 `testing.AssertEqual[T comparable](t *testing.T, got, want T)`），避免与现有 `TB` 接口约束冲突。
- **无反射深比较**：结构体/切片/map 的深度对比（`DeepEqual`）通过编译期 `meta` + `const for` 展开，或基于 `==` / `slices.Equal` / `maps.Equal` 特化。

### 5.3 `std/slices` 与 `std/maps` 吸收 `samber/lo`

当前 `std/slices`（31/40, 78%）与 `std/maps`（5/10, 50%）缺失的 Go 标准 API 均为 **range-over-func 迭代器函数**（`All`、`Values`、`Backward`、`Collect`、`Insert`、`Keys`、`Chunk`、`Sorted*`）。

在 goc 尚无 range-over-func 期间，直接吸收 `samber/lo` 的**eager（切片/Vec）高频工具**：
- **`std/slices` 新增**：
  - 变换与过滤：`Map`、`Filter`、`FilterMap`、`FlatMap`、`Flatten`、`Reduce`、`ForEach`
  - 分组与切分：`Chunk`（返回 `Vec[Vec[E]]`）、`Partition`、`GroupBy`、`KeyBy`
  - 去重与集合运算：`Uniq`、`UniqBy`、`Intersect`、`Difference`、`Union`
  - 查找：`Find`（返回 `?E`）、`FindIndexOf`、`Every`、`Some`、`None`
- **`std/maps` 新增**：
  - 提取：`Keys`、`Values`、`Entries`、`FromEntries`（返回 `Vec`）
  - 变换与筛选：`MapKeys`、`MapValues`、`Filter`（返回新 `map`）、`PickByKeys`、`OmitByKeys`、`Merge`
- 所有权规则与现有包保持一致：只读输入 `[]const E`，新集合返回 `Vec[...]` / `map[...]`。

### 5.4 `std/expvar` / `std/metrics` 融合 `prometheus/client_golang`

当前 `std/expvar` 覆盖 38/39（仅缺 `expvar.Handler`）。融合设计：
- 显式 `Registry`（无全局默认 registry），避免违反 `Spec17.2.1`。
- 核心指标类型：`Counter`、`Gauge`、`Histogram`（预定义桶）、带标签向量 `CounterVec`/`GaugeVec`/`HistogramVec`（使用 `sync/atomic` 与无锁/分片读快照）。
- 导出 Prometheus 文本 exposition 格式（`text/plain; version=0.0.4`），并提供 `http.Handler` 实现供 `std/net/http` 或 `gin` 直接挂载；同时补齐 `expvar.Handler`。

## 6. 分阶段实施计划

按“零依赖迁入与基础设施 → 核心工具与融合 → 服务套件 → 数据库套件”顺序推进，每阶段完成后同步运行 `scripts/stdlib_check.sh`、`goc test` 及 `tools/stdcov` 更新。

### Phase 0：迁入与规范对齐
- 从 `goc-leap/open-pkg` 迁入 `snappy` → `std/compress/snappy`，`yaml` → `std/encoding/yaml`（含 `LICENSE`/`NOTICE` 与 golden tests）。
- 补齐 `std/uuid`（v4/v7/解析/序列化，更新 `STDCOV.md`）。

### Phase 1：基础库与现有标准库融合
- `std/testing` 融合 `Assert*` / `Require*` 与编译期 `DeepEqual`。
- `std/slices` & `std/maps` 吸收 `lo` 高频函数。
- `std/sync/{errgroup,singleflight,semaphore}` 融合 `golang.org/x/sync` 并发原语。
- `std/container/lru`（泛型 LRU + 可选 TTL）。
- `std/time/cron`（参考 `robfig/cron`：表达式解析 + 调度器）。
- `std/math/decimal`（基于 `math/big`）。
- `std/encoding/yaml` 补充编译期 `meta` `Marshal[T]` / `Unmarshal[T]`。
- `std/encoding/toml`、`std/encoding/dotenv`、`std/encoding/ini`。
- `std/config`（`Config`，参考 `koanf`，对接 `json`/`yaml`/`toml`/`dotenv`/env provider）。

### Phase 2：校验、CLI、日志/可观测、压缩与文件监控
- `std/validator`（编译期 `meta` 展开常用规则：`required`、`min`、`max`、`len`、`email`、`url`、`oneof`、`dive` 等）。
- `std/flag` 补齐 POSIX 短/长标志支持，并新增 `std/flag/cli`（显式 `Command` 树、子命令、自动 help、flag 绑定）。
- `std/log/slog` 融合 `zap` 特性（缓冲复用、采样、异步批量写入与 `Sync()`、`MultiHandler`、开发期控制台格式、可选 `NewLogLogger`）。
- `std/expvar/metrics` 融合 Prometheus 核心指标与 exposition handler。
- `std/os/fsnotify`（macOS `kqueue`、Linux `inotify`、其他平台返回明确错误）。
- 纯 goc 重写 `std/compress/lz4`（block + frame）与 `std/compress/zstd`（标准 frame；复用 `goc-leap` 测试向量与 golden files 验证互操作性）。

### Phase 3：Web 与认证套件
- `std/crypto/jwt`（HS256/384/512、RS256/384/512、ES256/384/512、EdDSA，复用 `std/crypto/*`）。
- `std/net/http/router`（Radix 树、路由组、中间件链、`Context`、自动集成 `encoding/json`/`yaml` 与 `validator`；建在 `std/net/http` 之上）。
- `std/net/http/client`（流式 builder、超时/取消、自动重试、拦截器、编解码复用）。
- `std/net/http/websocket`（参考 `coder/websocket`，支持异步读写、ping/pong、close 帧与 `context` 取消）。
- `std/net/jsonrpc2`（JSON-RPC 2.0：`ID` 枚举、标准错误码、`json.Raw` 延迟编解码、批量、双向对等 `Conn`、`LineStream`/`HeaderStream`、可插拔 `Transport`，面向 MCP/ACP/LSP）。

### Phase 4：数据库套件
- `std/database/postgres`（参考 `jackc/pgx`：PG v3 线协议、SCRAM-SHA-256、连接池集成 `std/database/sql/driver`）。
- `std/database/sqlx`（基于编译期 `meta` 的 `StructScan`/`Get`/`Select`、命名参数）。
- `std/database/orm`（编译期 Schema/Tag + 泛型 `DB.Model[T]()` CRUD/QueryBuilder + 事务 + Hooks + 关联查询；**不做 AutoMigrate**）。

## 7. 已确认决策记录

1. **`lz4` / `zstd` 依赖策略**：均用**纯 goc 重新实现**，保持 `std/compress/*` 零外部 C 依赖，可复用 `goc-leap/open-pkg` 的测试向量验证与 Go/标准库互解。
2. **包路径规范**：统一**按领域划分并采用中性命名**（`std/net/http/{router,client,websocket}`、`std/crypto/jwt`、`std/flag/cli`、`std/sync/{errgroup,singleflight,semaphore}`、`std/os/fsnotify`、`std/time/cron`、`std/expvar/metrics`、`std/database/{postgres,sqlx,orm}`、`std/config`）。
3. **可选项取舍**：**引入 `cron`**（`std/time/cron`）；`backoff`、`ratelimit`、`fatih/color`、`squirrel`、`xxhash` 本轮暂不考虑。
4. **`orm` 范围**：**暂时不做 Migrate / AutoMigrate**，聚焦编译期 Schema、泛型 CRUD/QueryBuilder、事务、Hooks 与关联查询。
5. **`slog` 形态**：**吸收 `zap` 特性**（缓冲复用、采样、异步批量、多路扇出等），不要求与 Go `log/slog` 严格一致。
