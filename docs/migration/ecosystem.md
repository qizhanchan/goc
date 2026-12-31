# Go Ecosystem ↔ goc `std` Matrix & Migration Solutions

> **Language**: English | [中文](ecosystem.zh.md)

This document maps popular Go ecosystem libraries to their goc `std` counterparts, summarizes key design
differences and migration patterns, and tracks benchmark snapshots measured on this codebase.

- Language syntax, ownership, and compiler diagnostic rewrites live in [Migrating from Go to goc](from-go.md).
- Go standard library API coverage is tracked in [docs/STDCOV.md](../STDCOV.md).
- Selection rationale, `goc-leap/open-pkg` migration notes, and phased plan live in [docs/std/04-ecosystem-plan.md](../std/04-ecosystem-plan.md).

---

## 1. Domain-by-Domain Matrix

| Domain | Go Ecosystem Library | goc `std` Package | Status | Key Differences & Migration Notes |
|---|---|---|---|---|
| **YAML** | `gopkg.in/yaml.v3` / `goccy/go-yaml` | `encoding/yaml` | ✅ | `Node` tree + compile-time `meta` codecs (`Unmarshal`/`UnmarshalString`/`Encode`/`MarshalStruct`); `yaml` tags, anchors/aliases/merge keys, no runtime reflection |
| **TOML** | `BurntSushi/toml` / `go-toml/v2` | `encoding/toml` | ✅ | Strict TOML v1.0 + `Value` tree + compile-time `meta` `Marshal[T]`/`Unmarshal[T]` (`toml` tags, `?T`, `Vec[T]`) |
| **.env** | `joho/godotenv` | `encoding/dotenv` | ✅ | `Parse`/`Unmarshal`/`Load`/`Overload`/`Marshal`/`Write`; byte scanner without regexp dependency |
| **INI** | `gopkg.in/ini.v1` | `encoding/ini` | ✅ | Explicit `File`/`Section`/`Key`, no reflection/globals, optional lookups return `?*const` |
| **Config** | `knadh/koanf` / `spf13/viper` | `config` | ✅ | Explicit `Config` instance (no global singleton), JSON/YAML/TOML/DotEnv/INI/Env/File/Struct providers, compile-time `Unmarshal[T]` (`config` tag, falling back to `json`/`yaml`/`toml`) |
| **Character Sets** | `golang.org/x/text/encoding` | `text/charset` | ✅ | One package with every x/text encoding (GBK, GB18030, Big5, Shift JIS, EUC-JP, ISO-2022-JP, EUC-KR, UTF-16, charmaps) and `htmlindex` (`Get`/`Name`); same output byte for byte. `Decode(label, data)` is an error for malformed text. No `Reader`/`Writer` yet |
| **UUID** | `google/uuid` | `uuid` | ✅ | 13/13 `stdcov` coverage (v4/v7/v3/v5, `Parse`/`Validate`/`Marshal*`); no global RNG/node state |
| **Decimal** | `shopspring/decimal` | `math/decimal` | ✅ | Immutable value semantics on `math/big`; `DivWithPrecision` replaces mutable global `DivisionPrecision`; `?Decimal` replaces `NullDecimal` |
| **Snappy** | `golang/snappy` | `compress/snappy` | ✅ | arm64 `@asm` decode + pure-goc fallback (`wasm32-wasip1` green); ~1.50 GB/s encode, **~5.1–7.0 GB/s** decode (~1.6× faster than Go arm64 asm) |
| **LZ4** | `pierrec/lz4/v4` | `compress/lz4` | ✅ | arm64 `@asm` decode + pure-goc fallback (zero C deps); Block/HC/XXH32/Frame/streaming `Writer`/`Reader` + reusable `Compressor`; **~4.6–6.3 GB/s** decode, ~750 MB/s encode (beats Go `pierrec` and C `liblz4`) |
| **Zstd** | `klauspost/compress/zstd` | `compress/zstd` | ✅ | RFC 8878 in pure goc on every platform (zero C deps; 51 golden frames, `zstd -t`, WASM and two-way fuzzing against libzstd pass). Levels correspond to `libzstd` 1/3/7/11 with about its sizes and most of its speed, see the benchmark table |
| **HTTP Router / Web** | `gin-gonic/gin` / `go-chi/chi` | `net/http/router` | ✅ | Radix router, nested groups, middleware, `Context`, `JSON`/`YAML`/`TOML` binding + `validator` (`binding` and `validate` tags); `Handler()` returns `Box[http.HandlerFunc]` for `http.ServeMux` |
| **HTTP Client** | `go-resty/resty` | `net/http/client` | ✅ | Explicit `Client`, fluent `Request` builder, exponential-backoff retries with `context` cancel, hooks, generic `GetJSON`/`PostJSON`/`SetJSONBody`/`SetYAMLBody` (replacing `SetResult(any)`); `DecodeJSON` takes UTF-8 only (an error otherwise, not U+FFFD), other charsets through `SetCharsetDecoder(charset.Decode)` |
| **WebSocket** | `coder/websocket` / `gorilla/websocket` | `net/http/websocket` | ✅ | RFC 6455 + `context` cancellation; `await Accept(w, r, opts)` in a handler of `std/net/http`'s server takes the connection over; the `Conn` blocks, so use it on a thread of its own. Not over TLS (`ErrHijackUnsupported`): `AcceptConn(rwc, req, opts)` works on any connection |
| **JSON-RPC 2.0** | `creachadair/jrpc2` / custom (MCP/ACP/LSP) | `net/jsonrpc2` | ✅ | Separate from JSON-RPC 1.0 `net/rpc/jsonrpc`; bidirectional peer `Conn`, NDJSON `LineStream` + `Content-Length` `HeaderStream`, batching, generic `Call[P,R]`/`Notify[P]` |
| **RESP2 / RESP3 Codec** | `redis/go-redis` wire layer | `net/resp` | ✅ | Zero-I/O pure-goc codec (all RESP2/3 types, iterative depth-capped decode, streaming `Decode`) for clients, servers, and proxies |
| **Redis Client** | `redis/go-redis` (latest) | `database/redis` | ✅ | Built on `net/resp`: `ParseURL`, Hash/List/Set/ZSet/Key/Scan commands, `Pipeline`/`TxPipeline`/`Watch`, Sentinel (`NewFailoverClient`) and Cluster (`NewClusterClient`, MOVED/ASK, slot-aware pipelines), `Open` for any URL, `Hello3` RESP3, and `PubSub` (RESP2 + RESP3 push) |
| **JWT** | `golang-jwt/jwt/v5` | `crypto/jwt` | ✅ | HS/RS/ES/EdDSA reusing `std/crypto/*`; rejects `alg: "none"` by default; generic `Token[C]` + `WithValidMethods` |
| **Validation** | `go-playground/validator/v10` | `validator` | ✅ | Compile-time `meta` expansion of `validate`/`binding` tags (zero runtime reflection): `required`/`min`/`max`/`email`/`url`/`uuid`/`dive`/nested/`?T` |
| **CLI** | `spf13/cobra` + `pflag` | `flag/cli` | ✅ | Explicit `Command` tree and `FlagSet` (no global root), POSIX short/long flags, persistent flag inheritance, hook chain, positional validators |
| **Test Assertions** | `stretchr/testify` (`assert`/`require`) | `testing` (`assert.goc`) | ✅ | Folded into `std/testing`: package-level generic `Assert*`/`Require*` helpers + compile-time `meta` `DeepEqual` (`AssertNil` targets `?T`) |
| **LRU Cache** | `hashicorp/golang-lru/v2` | `container/lru` | ✅ | Single-`Vec` index-linked list (zero `unsafe`); `Cache`, TTL `ExpirableCache` (injectable clock), thread-safe `SyncCache` |
| **Concurrency** | `golang.org/x/sync` | `sync/{errgroup,singleflight,semaphore}` | ✅ | Created via `New`/`WithContext`/`NewWeighted` (no zero-value handles); built on `thread.Go` (reused threads), futex, and `context.AfterFunc` |
| **Cron** | `robfig/cron/v3` | `time/cron` | ✅ | 5/6-field specs, `@descriptors`, `@every`, TZ/DST, value `EntrySnapshot` (never leaks internal pointers) |
| **File Watching** | `fsnotify/fsnotify` | `os/fsnotify` | ✅ | macOS `kqueue` + Linux `inotify` + `ErrUnsupported` on WASM/other; `std/queue` blocking/timeout methods replace channels |
| **Collection Helpers** | `samber/lo` | `slices` / `maps` (`functional.goc`) | ✅ | Integrated directly: `Map`/`Filter`/`Reduce`/`Chunk`/`GroupBy`/`Uniq`/`Intersect`/`Keys`/`Values`/`MapValues`/`Merge`, etc. |
| **Structured Logging** | `log/slog` + `uber-go/zap` | `log/slog` (`handlers.goc`) | ✅ | 99% `slog` + `zap`-style additions: pooled `FastJSONHandler`, `ConsoleHandler`, `SamplingHandler`, `NewTeeHandler`, `AsyncWriter`, `Err`, `NewLogLogger` |
| **Metrics** | `prometheus/client_golang` | `expvar/metrics` | ✅ | Explicit `Registry` (no global default), `Counter`/`Gauge`/`Histogram` + `*Vec`, Prometheus text exposition format, `Handler()` for `http.ServeMux` |
| **PostgreSQL Driver** | `jackc/pgx` | `database/postgres` | ✅ | PG v3 wire protocol, SCRAM-SHA-256, TLS, simple/extended query, integrates with generic async `sql.DB[Conn]` |
| **Elasticsearch** | `elastic/go-elasticsearch/v9` | `database/elasticsearch` | ✅ | All 595 raw endpoints (`esapi`), all 597 typed ones (`typed`), `BulkIndexer` (`esutil`), node pool, retries, discovery, metrics, loggers. A request is one struct literal instead of functional options, builders and `esdsl`; path values are escaped; blocking and thread-safe (use `exec.Offload` in `async` code). `typed` is a package of its own: importing it adds seconds and over 1 GB to a build |
| **SQL Extensions** | `jmoiron/sqlx` | `database/sqlx` | ✅ | Compile-time `meta` scanning (`Select`/`ScanAll` reuse column plans), `Rebind`, `In`, `NamedStruct`/`NamedMap`, `DB[C]`/`Tx[C]` |
| **ORM** | `go-gorm/gorm` | `database/orm` | ✅ | Compile-time schema/tags, MySQL/Postgres/SQLite dialects, generic CRUD/QueryBuilder, soft delete, transactions, hooks, embedded structs, batch associations (**no AutoMigrate**) |

---

## 2. Four Recurring Ecosystem Migration Patterns

1. **Global singletons → explicit instances**
   - Go: `viper.Get(...)`, `cobra.Execute()`, `prometheus.MustRegister(...)`, `http.HandleFunc(...)`, `flag.String(...)`, `zap.L()`
   - goc: `cfg := config.New(".")`, `root := cli.Command{...}`, `reg := metrics.NewRegistry()`, `mux := http.NewServeMux()`, `fs := flag.NewFlagSet(...)`, `c := client.New()`.
2. **Runtime reflection / `any` → compile-time `meta` + generics / `?T`**
   - Go: `yaml.Unmarshal(b, &v)`, `validator.Struct(v)`, `resty.SetResult(&r)`, `sqlx.Select(&rows, ...)`, `gorm.Find(&users)`, `testify.Equal(t, a, b)`
   - goc: expanded at compile time via `meta.Fields` / `meta.Variants` / `const for`; dynamic trees use typed `Value` enums or `json.Value` / `json.Raw`; nullable columns and fields use `?T` (replacing `sql.Null*`, `NullDecimal`, and nullable pointers).
3. **Go `chan` / `select` → `std/queue` + `context.AfterFunc`**
   - Go: `watcher.Events`, `singleflight.DoChan`, channel-based semaphore waits
   - goc: `fsnotify` exposes `NextEvent()` / `NextEventTimeout(d)`; `jsonrpc2`, `semaphore`, `singleflight`, and `websocket` coordinate cancellation via `queue.Queue`, futex wait words, and `context.AfterFunc`.
4. **Deliberately out of `std` scope**
   - Deferred/excluded for now: `msgpack`, `grpc-go`, `bubbletea`/`lipgloss` (TUI), `ants`, `gobreaker`, `goldmark`, `backoff`, `ratelimit`, `fatih/color`, `squirrel`, `xxhash`, and `orm` AutoMigrate.
   - **MCP / ACP**: protocol specs evolve rapidly, so build them outside `std` on top of `std/net/jsonrpc2` (`LineStream` / `HeaderStream` / `Transport`).

---

## 3. Benchmark Snapshots (Apple M5)

| Package | Benchmark | Latency / Throughput | Memory / Allocs | Notes / Comparison |
|---|---|---:|---:|---|
| `compress/snappy` | `Encode64K` / `Decode64K` | 43.7 µs (**1498 MB/s**) / 12.4 µs (**5124–7000 MB/s**) | 0 B (0) | arm64 `@asm` adds ~1.64× over pure goc (4258 MB/s); beats Go arm64 asm |
| `compress/lz4` | `CompressBlock64K` / `UncompressBlock64K` | 87.4 µs (**750 MB/s**) / 10.4 µs (**6293 MB/s**) | 0 B (reused) / 0 B (0) | arm64 `@asm` beats Go `pierrec/lz4` (3118 MB/s) by 2.0× and C `liblz4` (3525 MB/s) by 1.8× |
| `compress/lz4` | `CompressFrame64K` / `DecompressFrame64K` | 117.8 µs (**557 MB/s**) / 37.9 µs (**1727 MB/s**) | 98 KB (2 allocs) / 131 KB (2 allocs) | `XXH32_64K`: **4630 MB/s** / 0 alloc |
| `compress/zstd` | `Fastest` / `Default` / `DecodeAll` on source text | 0.93× / 0.92× / 1.19× the speed of `libzstd` 1.5.7 | 0 B (0) | 64 KiB pages, arm64, same machine, by turns. Over ten kinds of data: compression 0.8–1.1×, decoding 0.8–1.3×; on x86-64, where `libzstd` decodes Huffman codes in assembly, decoding 0.5–1.3×; sizes at these two levels are the same; the two higher levels come out up to 9% larger on some data |
| `compress/gzip` (`flate`) | `L1` / `L6` / `L9` / `Decompress` | **576** / **382** / **8.4** / **761 MB/s** | — | Beats Go stdlib (475/306/3.9/432 MB/s) and beats `klauspost` on L1/decompress (493/682 MB/s); byte-identical to Go |
| `net/http/router` | `Static` / `Param` / `MiddlewareJSON` | **65–82 ns** / 187–474 ns / 291–745 ns | 96 B (1) / 531 B (7) / 787 B (7) | `:param` backtracking clones are a future target |
| `net/http/client` | `RequestBuild` / `LoopbackGETJSON` | ~423 ns / ~119 µs | 1.9 KB (14) / 130 KB (317) | Loopback includes server-side recording overhead |
| `net/http/websocket` | `WriteMaskedFrame4K` / `ReadFrame64K` | 2.3 µs (**1791 MB/s**) / 21.5 µs (**3053 MB/s**) | 0 B (0) / 64 KB (1) | Read allocates only the returned `Vec[byte]` |
| `database/postgres` | `EncodeExtendedReuse` / `DecodeDataRows(64×4)` | 246 ns / 7.7 µs | 19 B (1) / 5.1 KB (192) | `ParseDSNKeywordValue`: 458 ns / 0 alloc |
| `database/sqlx` | `Rebind` / `NamedStruct` / `Select100Rows` | 107 ns / 390 ns / **22.9 µs** | 239 B (4) / 476 B (9) / 72 KB (736) | Reuses column plan; ~1.85× faster than per-row `StructScan` (42.4 µs) |
| `database/orm` | `BuildSelect` / `Find100Rows` | 2.3 µs / **53 µs** | 4.6 KB (59) / 120 KB (**380**) | One scan plan per query; row values borrowed from the driver |
| `net/resp` | `EncodeCommand` / `DecodeSimple` / `DecodeArray` | **60.4 ns** / **50.9 ns** / 353 ns | 0 B (0) / 19 B (1) / 753 B (5) | Zero-alloc inline integer formatting |
| `database/redis` | `PipelineEncode100` / `Pipeline100` vs `Do100` | **4.1 µs** / **1.24 ms** vs 5.32 ms | 0 B (0) / 56 KB (908) vs 40 KB (1400) | Pipeline is ~4.3× faster than sequential `Do` |

The compression rows are for one synthetic 64 KiB page (16 words at random, then increasing integers) (Zstandard: see its row), which suits the LZ4 assembly. On other data the order can change: on source text `liblz4` decodes faster than `compress/lz4`. Measure with your own data.
