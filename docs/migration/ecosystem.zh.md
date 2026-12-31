# Go 生态 ↔ goc `std` 一览表与迁移方案

> **语言**：[English](ecosystem.md) | 中文

本文档集中列出 Go 社区常用库与 goc `std` 的对应关系、关键设计差异、典型迁移套路以及已实测的性能基准，方便迁移 Go 项目时快速选型。

- 语言语法、所有权与编译器报错改写见 [从 Go 迁移到 goc](from-go.zh.md)。
- Go 标准库逐包 API 覆盖率见 [docs/STDCOV.md](../STDCOV.md)。
- 选型决策、从 `goc-leap/open-pkg` 迁入记录与分阶段计划见 [docs/std/04-ecosystem-plan.zh.md](../std/04-ecosystem-plan.zh.md)。

---

## 1. 领域一览表

| 领域 | Go 常用库 | goc `std` 对应包 | 状态 | 关键差异与迁移方案 |
|---|---|---|---|---|
| **YAML** | `gopkg.in/yaml.v3` / `goccy/go-yaml` | `encoding/yaml` | ✅ | `Node` 树 + 编译期 `meta` 编解码（`Unmarshal`/`UnmarshalString`/`Encode`/`MarshalStruct`）；支持 `yaml` tag、锚点/别名/合并键，无运行时反射 |
| **TOML** | `BurntSushi/toml` / `go-toml/v2` | `encoding/toml` | ✅ | 严格 TOML v1.0 + `Value` 树 + 编译期 `meta` `Marshal[T]`/`Unmarshal[T]`（`toml` tag、`?T`、`Vec[T]`） |
| **.env** | `joho/godotenv` | `encoding/dotenv` | ✅ | `Parse`/`Unmarshal`/`Load`/`Overload`/`Marshal`/`Write`，字节扫描器无正则依赖 |
| **INI** | `gopkg.in/ini.v1` | `encoding/ini` | ✅ | 显式 `File`/`Section`/`Key`，无反射/全局状态，可选查找返回 `?*const` |
| **配置管理** | `knadh/koanf` / `spf13/viper` | `config` | ✅ | 显式 `Config` 实例（无全局单例），内置 JSON/YAML/TOML/DotEnv/INI/Env/File/Struct Provider，编译期 `Unmarshal[T]`（`config` tag，回退 `json`/`yaml`/`toml`） |
| **字符编码** | `golang.org/x/text/encoding` | `text/charset` | ✅ | 一个包含 x/text 的全部编码（GBK、GB18030、Big5、Shift JIS、EUC-JP、ISO-2022-JP、EUC-KR、UTF-16、单字节码表）和 `htmlindex`（`Get`/`Name`），输出逐字节一致；`Decode(label, data)` 遇到损坏的文本会报错。暂无 `Reader`/`Writer` |
| **UUID** | `google/uuid` | `uuid` | ✅ | 覆盖 `stdcov` 13/13（v4/v7/v3/v5、`Parse`/`Validate`/`Marshal*`），无全局 RNG/节点状态 |
| **高精度小数** | `shopspring/decimal` | `math/decimal` | ✅ | 基于 `math/big` 的不可变值语义；`DivWithPrecision` 替代可变全局 `DivisionPrecision`，`?Decimal` 替代 `NullDecimal` |
| **Snappy 压缩** | `golang/snappy` | `compress/snappy` | ✅ | arm64 `@asm` decode + 纯 goc 回退（`wasm32-wasip1` 通过）；64 KiB 编码 ~1.50 GB/s、解码 **~5.1–7.0 GB/s**（快于 Go arm64 asm ~1.6×） |
| **LZ4 压缩** | `pierrec/lz4/v4` | `compress/lz4` | ✅ | arm64 `@asm` decode + 纯 goc 回退（零 C 依赖）；含 Block/HC/XXH32/Frame/流式 `Writer`/`Reader` 与可复用 `Compressor`；解压 **~4.6–6.3 GB/s**、压缩 ~750 MB/s（快于 Go `pierrec` 与 C `liblz4`） |
| **Zstd 压缩** | `klauspost/compress/zstd` | `compress/zstd` | ✅ | RFC 8878，所有平台同一套纯 goc 代码（零 C 依赖；51 份 golden 帧、`zstd -t`、WASM、与 libzstd 双向互读的模糊测试全过）。各级别对应 `libzstd` 1/3/7/11，体积和速度都接近，见基准表 |
| **HTTP 路由 / Web 框架** | `gin-gonic/gin` / `go-chi/chi` | `net/http/router` | ✅ | Radix 路由、嵌套路由组、中间件、`Context`、自动 `JSON`/`YAML`/`TOML` 绑定与 `validator` 校验（支持 `binding` 和 `validate` tag）；`Handler()` 返回 `Box[http.HandlerFunc]` 挂载 `http.ServeMux` |
| **HTTP 客户端** | `go-resty/resty` | `net/http/client` | ✅ | 显式 `Client`、流式 `Request` builder、指数退避重试+`context` 取消、钩子、泛型 `GetJSON`/`PostJSON`/`SetJSONBody`/`SetYAMLBody`（替代 `SetResult(any)`）；`DecodeJSON` 只接受 UTF-8（否则报错，不再替换为 U+FFFD），其他编码用 `SetCharsetDecoder(charset.Decode)` |
| **WebSocket** | `coder/websocket` / `gorilla/websocket` | `net/http/websocket` | ✅ | RFC 6455 + `context` 取消；在 `std/net/http` 服务端的处理函数里用 `await Accept(w, r, opts)` 接管连接；得到的 `Conn` 是阻塞的，要放在自己的线程里用。TLS 上不行（`ErrHijackUnsupported`）；`AcceptConn(rwc, req, opts)` 可用于任何连接 |
| **JSON-RPC 2.0** | `creachadair/jrpc2` / 自研（MCP/ACP/LSP） | `net/jsonrpc2` | ✅ | 与 JSON-RPC 1.0 的 `net/rpc/jsonrpc` 独立；双向对等 `Conn`、NDJSON `LineStream` + `Content-Length` `HeaderStream`、Batch、泛型 `Call[P,R]`/`Notify[P]` |
| **RESP2 / RESP3 协议** | `redis/go-redis` 协议层 | `net/resp` | ✅ | 零 I/O 纯 goc 编解码（全部 RESP2/3 类型、迭代防深嵌套、流式 `Decode`），供客户端/服务端/代理复用 |
| **Redis 客户端** | `redis/go-redis`（最新） | `database/redis` | ✅ | 复用 `net/resp`；支持 `ParseURL`、Hash/List/Set/ZSet/Key/Scan 全套高频命令、`Pipeline`/`TxPipeline`/`Watch`、Sentinel（`NewFailoverClient`）与 Cluster（`NewClusterClient`，处理 MOVED/ASK、按槽拆分管道）、按 URL 自动选择的 `Open`、`Hello3` RESP3 与 `PubSub`（RESP2 + RESP3 Push） |
| **JWT** | `golang-jwt/jwt/v5` | `crypto/jwt` | ✅ | HS/RS/ES/EdDSA（复用 `std/crypto/*`），默认拒绝 `alg: "none"`，泛型 `Token[C]` + `WithValidMethods` |
| **结构体校验** | `go-playground/validator/v10` | `validator` | ✅ | 编译期 `meta` 展开 `validate`/`binding` tag（零运行时反射），支持 `required`/`min`/`max`/`email`/`url`/`uuid`/`dive`/嵌套/`?T` |
| **CLI 子命令** | `spf13/cobra` + `pflag` | `flag/cli` | ✅ | 显式 `Command` 树与 `FlagSet`（无全局根命令），POSIX 短/长标志、持久标志继承、钩子链、位置参数校验 |
| **测试断言** | `stretchr/testify` (`assert`/`require`) | `testing`（`assert.goc`） | ✅ | 直接融入 `std/testing`：`Assert*` / `Require*` 包级泛型函数 + 编译期 `meta` `DeepEqual`（`AssertNil` 用于 `?T`） |
| **LRU 缓存** | `hashicorp/golang-lru/v2` | `container/lru` | ✅ | 单 `Vec` 下标双向链表（零 `unsafe`），提供 `Cache`、`ExpirableCache`（TTL/可注入时钟）与线程安全 `SyncCache` |
| **并发原语扩展** | `golang.org/x/sync` | `sync/{errgroup,singleflight,semaphore}` | ✅ | 无零值句柄，统一经 `New`/`WithContext`/`NewWeighted` 创建；基于 `thread.Go`（复用线程）、futex 与 `context.AfterFunc` |
| **定时任务** | `robfig/cron/v3` | `time/cron` | ✅ | 5/6 字段表达式、`@descriptors`、`@every`、时区/DST、`EntrySnapshot` 快照返回（不泄露内部指针） |
| **文件监控** | `fsnotify/fsnotify` | `os/fsnotify` | ✅ | macOS `kqueue` + Linux `inotify` + WASM/其他返回 `ErrUnsupported`；用 `std/queue` 阻塞/超时方法替代 `chan` |
| **泛型集合工具** | `samber/lo` | `slices` / `maps`（`functional.goc`） | ✅ | 直接融入标准库：`Map`/`Filter`/`Reduce`/`Chunk`/`GroupBy`/`Uniq`/`Intersect`/`Keys`/`Values`/`MapValues`/`Merge` 等 |
| **结构化日志** | `log/slog` + `uber-go/zap` | `log/slog`（含 `handlers.goc`） | ✅ | 原生 `slog` 99% + 融合 `zap` 特性：缓冲池化 `FastJSONHandler`、`ConsoleHandler`、`SamplingHandler`、`NewTeeHandler`、`AsyncWriter`、`Err`、`NewLogLogger` |
| **Metrics / 观测** | `prometheus/client_golang` | `expvar/metrics` | ✅ | 显式 `Registry`（无全局默认），`Counter`/`Gauge`/`Histogram` 及 `*Vec`、Prometheus 文本格式导出、`Handler()` 挂载 `http.ServeMux` |
| **PostgreSQL 驱动** | `jackc/pgx` | `database/postgres` | ✅ | PG v3 线协议、SCRAM-SHA-256、TLS、简单/扩展查询、对接 `std/database/sql` 的泛型 `sql.DB[Conn]` |
| **Elasticsearch** | `elastic/go-elasticsearch/v9` | `database/elasticsearch` | ✅ | 全部 595 个原始端点（`esapi`）、全部 597 个强类型端点（`typed`）、`BulkIndexer`（`esutil`）、节点池、重试、节点发现、指标、日志。请求是一个结构体字面量，取代函数式选项、builder 和 `esdsl`；路径参数自动转义；阻塞式、线程安全（`async` 代码里用 `exec.Offload`）。`typed` 单独成包：import 它会让编译多几秒、多用 1 GB 以上内存 |
| **SQL 扩展** | `jmoiron/sqlx` | `database/sqlx` | ✅ | 编译期 `meta` 扫描（`Select`/`ScanAll` 复用列映射计划）、`Rebind`、`In`、`NamedStruct`/`NamedMap`、`DB[C]`/`Tx[C]` |
| **ORM** | `go-gorm/gorm` | `database/orm` | ✅ | 编译期 Schema/Tag、MySQL/Postgres/SQLite 方言、泛型 CRUD/QueryBuilder、软删、事务、Hooks、嵌入结构体、关联批量加载（**不含 AutoMigrate**） |

---

## 2. 四类典型生态迁移套路

1. **有全局默认单例的库 → 显式实例**
   - Go：`viper.Get(...)`、`cobra.Execute()`、`prometheus.MustRegister(...)`、`http.HandleFunc(...)`、`flag.String(...)`、`zap.L()`
   - goc：`cfg := config.New(".")`、`root := cli.Command{...}`、`reg := metrics.NewRegistry()`、`mux := http.NewServeMux()`、`fs := flag.NewFlagSet(...)`、`c := client.New()`。
2. **依赖运行时反射 / `any` 的库 → 编译期 `meta` + 泛型 / `?T`**
   - Go：`yaml.Unmarshal(b, &v)`、`validator.Struct(v)`、`resty.SetResult(&r)`、`sqlx.Select(&rows, ...)`、`gorm.Find(&users)`、`testify.Equal(t, a, b)`
   - goc：全部通过 `meta.Fields` / `meta.Variants` / `const for` 在编译期展开；动态树统一用各包自带的 `enum Value` 或 `json.Value` / `json.Raw`；可空列与字段一律用 `?T`（替代 `sql.Null*`、`NullDecimal` 与指针可空）。
3. **依赖 Go `chan` / `select` 的库 → `std/queue` + `context.AfterFunc`**
   - Go：`watcher.Events` channel、`singleflight.DoChan`、`semaphore.Acquire` 内部 channel
   - goc：`fsnotify` 提供 `NextEvent()` / `NextEventTimeout(d)`；`jsonrpc2`、`semaphore`、`singleflight`、`websocket` 通过 `queue.Queue`、futex 等待字与 `context.AfterFunc` 协作取消。
4. **明确不放入 `std` 的边界**
   - 本轮未纳入：`msgpack`、`grpc-go`、`bubbletea`/`lipgloss`（TUI）、`ants`（协程池）、`gobreaker`（熔断）、`goldmark`（Markdown）、`backoff`、`ratelimit`、`fatih/color`、`squirrel`、`xxhash`，以及 `orm` 的 AutoMigrate。
   - **MCP / ACP 协议**：规范演进快，建议放在业务/独立仓库，直接构建在 `std/net/jsonrpc2`（`LineStream` / `HeaderStream` / `Transport`）之上。

---

## 3. 性能基准快照（Apple M5，本机实测）

| 包 | 基准项 | 延迟 / 吞吐 | 内存 / 分配 | 对照 / 备注 |
|---|---|---:|---:|---|
| `compress/snappy` | `Encode64K` / `Decode64K` | 43.7 µs (**1498 MB/s**) / 12.4 µs (**5124–7000 MB/s**) | 0 B (0) | arm64 `@asm` 较纯 goc (4258 MB/s) 再提 1.64×，全面快于 Go arm64 asm |
| `compress/lz4` | `CompressBlock64K` / `UncompressBlock64K` | 87.4 µs (**750 MB/s**) / 10.4 µs (**6293 MB/s**) | 0 B (复用) / 0 B (0) | arm64 `@asm` 快于 Go `pierrec/lz4` (3118 MB/s) 2.0×、快于 C `liblz4` (3525 MB/s) 1.8× |
| `compress/lz4` | `CompressFrame64K` / `DecompressFrame64K` | 117.8 µs (**557 MB/s**) / 37.9 µs (**1727 MB/s**) | 98 KB (2 allocs) / 131 KB (2 allocs) | `XXH32_64K`: **4630 MB/s** / 0 alloc |
| `compress/zstd` | `Fastest` / `Default` / `DecodeAll`，源码文本 | `libzstd` 1.5.7 的 0.93× / 0.92× / 1.19× | 0 B (0) | 64 KiB 页，arm64，同机交替测。十类数据上压缩 0.8–1.1×、解压 0.8–1.3×；x86-64 上 `libzstd` 的 Huffman 解码是汇编，解压为 0.5–1.3×。这两级体积相同；更高的两级在个别数据上最多大 9% |
| `compress/gzip` (`flate`) | `L1` / `L6` / `L9` / `Decompress` | **576** / **382** / **8.4** / **761 MB/s** | — | 全面超越 Go stdlib (475/306/3.9/432 MB/s)，L1/解压超越 `klauspost` (493/682 MB/s)，输出与 Go 逐字节一致 |
| `net/http/router` | `Static` / `Param` / `MiddlewareJSON` | **65–82 ns** / 187–474 ns / 291–745 ns | 96 B (1) / 531 B (7) / 787 B (7) | 共享负载有波动；`:param` 回溯克隆有优化空间 |
| `net/http/client` | `RequestBuild` / `LoopbackGETJSON` | ~423 ns / ~119 µs | 1.9 KB (14) / 130 KB (317) | 回环含服务端记录开销 |
| `net/http/websocket` | `WriteMaskedFrame4K` / `ReadFrame64K` | 2.3 µs (**1791 MB/s**) / 21.5 µs (**3053 MB/s**) | 0 B (0) / 64 KB (1) | 读取仅分配返回 `Vec[byte]` |
| `database/postgres` | `EncodeExtendedReuse` / `DecodeDataRows(64×4)` | 246 ns / 7.7 µs | 19 B (1) / 5.1 KB (192) | `ParseDSNKeywordValue`: 458 ns / 0 alloc |
| `database/sqlx` | `Rebind` / `NamedStruct` / `Select100Rows` | 107 ns / 390 ns / **22.9 µs** | 239 B (4) / 476 B (9) / 72 KB (736) | 复用列映射计划，比逐行 `StructScan` (42.4 µs) 快近一倍 |
| `database/orm` | `BuildSelect` / `Find100Rows` | 2.3 µs / **53 µs** | 4.6 KB (59) / 120 KB (**380**) | 每次查询只算一次列计划，行值直接从驱动借用 |
| `net/resp` | `EncodeCommand` / `DecodeSimple` / `DecodeArray` | **60.4 ns** / **50.9 ns** / 353 ns | 0 B (0) / 19 B (1) / 753 B (5) | 零分配内联整数格式化 |
| `database/redis` | `PipelineEncode100` / `Pipeline100` vs `Do100` | **4.1 µs** / **1.24 ms** vs 5.32 ms | 0 B (0) / 56 KB (908) vs 40 KB (1400) | Pipeline 较串行快 ~4.3× |

压缩各行只测了一份 64 KiB 的合成数据（16 个单词随机拼接，加递增整数）（Zstandard 见该行说明），正好适合 LZ4 的汇编。换成别的数据，先后可能不同：在源码文本上，`liblz4` 的解压比 `compress/lz4` 快。请用自己的数据实测。
