# Standard Library Ecosystem Expansion Plan & Design Decisions

> **Language**: English | [中文](04-ecosystem-plan.zh.md)

This document records the expansion decisions for goc's standard library (`std/`) based on de facto standard libraries in the Go ecosystem, a feasibility assessment for migrating existing packages from `goc-leap/open-pkg`, gap analysis and fusion designs for existing packages (`log/slog`, `testing`, `slices`/`maps`, `sync`, `expvar`), and a phased implementation roadmap.

> **Status**: Confirmed and ready to execute Phase 0 → Phase 4.

## 1. Design Constraints & Principles

All additions and fusions follow [00-overview.md](00-overview.md) and the language specification (`docs/spec/`):

1. **No runtime reflection / no `map[string]any`**: `yaml`, `toml`, `validator`, `sqlx`, `gorm`, `koanf`, and struct-tag bindings are expanded via compile-time `meta` and `const for` (following the `std/encoding/json` pattern).
2. **No mutable package-level globals**: `koanf`, `cobra`, `gin`, `metrics`, and `validator` use explicit instances (matching `flag.FlagSet` and `http.ServeMux`).
3. **No GC / ownership and `?T`**: APIs return owned `Vec[T]`, borrow read-only inputs as `[]const T` / `*const T`, represent nullability with `?T`, and take explicit `*T` for mutation.
4. **Fuse before duplicating**: Where an existing standard library package already covers the domain (`testing`, `slices`/`maps`, `sync`, `log/slog`, `expvar`/Metrics), extend it rather than introducing competing APIs.
5. **Three-tier architecture & platform boundaries**: Core and alloc layers stay pure goc with zero external C dependencies where practical; packages that rely on OS primitives (`fsnotify` via `kqueue`/`inotify`) or optional system C libraries (`liblz4`/`libzstd`) must report explicit errors or gate builds on unsupported targets such as WASI or bare metal.

## 2. Candidate Decision Matrix

Candidates were selected from top-starred GitHub Go repositories and `awesome-go` consensus (excluding applications and business systems).

| Group | Domain | Reference | Decision | Target Path | Notes |
|---|---|---|---|---|---|
| A | YAML | `go-yaml/yaml` (`yaml.v3`) | **Migrate** | `std/encoding/yaml` | Migrate pure-goc implementation from `goc-leap/open-pkg/yaml`, then add compile-time `meta` codecs |
| A | TOML | `BurntSushi/toml` / `pelletier/go-toml/v2` | **Add** | `std/encoding/toml` | Shares `meta` struct-tag conventions |
| A | Env / INI | `joho/godotenv` / `go-ini/ini` | **Add** | `std/encoding/dotenv`, `std/encoding/ini` | Lightweight, zero dependencies |
| A | Config management | `knadh/koanf` | **Add** | `std/config` | `koanf`-inspired (`Config` type, modular, no global state) |
| A | UUID | `google/uuid` | **Add** | `std/uuid` | Closes the 0/13 `uuid` gap in [STDCOV.md](../STDCOV.md) |
| A | Decimal arithmetic | `shopspring/decimal` | **Add** | `std/math/decimal` | Built on `std/math/big` |
| A | Compression | `golang/snappy`, `pierrec/lz4`, `klauspost/compress/zstd` | **Migrate / Rewrite** | `std/compress/{snappy,lz4,zstd}` | Migrate pure-goc `snappy`; **reimplement `lz4` and `zstd` in pure goc** (zero external C deps; reuse `goc-leap` golden vectors) |
| A | MsgPack | `vmihailenco/msgpack` | **Exclude** | — | — |
| B | HTTP router / framework | `gin-gonic/gin` | **Add** | `std/net/http/router` | Radix router, route groups, middleware, `Context`, binding/validator integration |
| B | HTTP client | `go-resty/resty` | **Add** | `std/net/http/client` | Fluent builder, retries, JSON/YAML codecs, interceptors |
| B | WebSocket | `coder/websocket` | **Add** | `std/net/http/websocket` | Modeled after `coder/websocket` (`context`-friendly) |
| B | JSON-RPC 2.0 | JSON-RPC 2.0 spec (MCP/ACP/LSP foundation) | **Add** | `std/net/jsonrpc2` | Separate from JSON-RPC 1.0 `std/net/rpc/jsonrpc`; bidirectional peer `Conn`, NDJSON/`Content-Length`, batching, pluggable `Transport` |
| B | JWT | `golang-jwt/jwt` | **Add** | `std/crypto/jwt` | Reuses `std/crypto/{hmac,rsa,ecdsa,ed25519,sha*}` |
| B | gRPC / Protobuf | `grpc/grpc-go` | **Separate project** | `goc-grpc` | On `std/net/http2` |
| C | Struct validation | `go-playground/validator` | **Add** | `std/validator` | Compile-time `meta` expansion of `validate:"..."` tags |
| C | CLI framework | `spf13/cobra` | **Add** | `std/flag/cli` | Paired with POSIX short/long flags in `std/flag`; explicit root `Command` tree |
| C | Test assertions | `stretchr/testify` | **Fuse** | `std/testing` | Fold `assert`/`require` helpers into `std/testing` (Section 5.2) |
| C | TUI | `charmbracelet/bubbletea` / `lipgloss` | **Defer** | — | — |
| D | SQL extensions | `jmoiron/sqlx` | **Add** | `std/database/sqlx` | Compile-time `meta` row mapping (`Get`/`Select`/`StructScan`) and named parameters |
| D | ORM | `go-gorm/gorm` | **Add** | `std/database/orm` | Compile-time schema + generic query builder + transactions/hooks/associations; **no AutoMigrate** |
| D | PostgreSQL driver | `jackc/pgx` | **Add** | `std/database/postgres` | Aligned with `std/database/mysql` and `std/database/sql/driver` |
| D | LRU cache | `hashicorp/golang-lru` | **Add** | `std/container/lru` | Generic LRU with optional TTL; informed by [examples/12-lrucache](../../examples/12-lrucache) |
| E | Concurrency primitives | `golang.org/x/sync` | **Fuse** | `std/sync/{errgroup,singleflight,semaphore}` | Grouped under `std/sync/` |
| E | Cron scheduling | `robfig/cron` | **Add** | `std/time/cron` | Cron expression parser and scheduler |
| E | File watching | `fsnotify/fsnotify` | **Add** | `std/os/fsnotify` | macOS `kqueue` / Linux `inotify`; unsupported error on WASI/bare metal |
| E | Generic collection helpers | `samber/lo` | **Fuse** | `std/slices`, `std/maps` | Absorb high-value eager helpers (Section 5.3) |
| E | Goroutine pool | `panjf2000/ants` | **Defer** | — | — |
| E | Circuit breaker | `sony/gobreaker` | **Exclude** | — | — |
| F | Structured logging | `uber-go/zap` + `log/slog` | **Fuse** | `std/log/slog` | **Adopt `zap` features**; strict parity with Go `log/slog` not required (Section 4) |
| F | Metrics | `prometheus/client_golang` | **Fuse** | `std/expvar/metrics` | Counter/Gauge/Histogram/Registry + Prometheus text exposition format |
| F | Markdown | `yuin/goldmark` | **Exclude** | — | — |

**Deferred / out of scope for this round**: `cenkalti/backoff`, `uber-go/ratelimit`, `fatih/color`, `Masterminds/squirrel`, `goc-leap/open-pkg/xxhash`.

## 3. `goc-leap/open-pkg` Migration Assessment

Four packages in `/opt/go_work/src/github.com/qizhanchan/goc-leap/open-pkg/` directly relate to this plan:

| Package | Implementation | External Deps | License | Tests / Throughput | Recommendation |
|---|---|---|---|---|---|
| `snappy` | **Pure goc** (ported from `golang/snappy` v0.0.4) | None | BSD (`LICENSE`) | Byte-identical golden tests vs Go; ~1.05 GB/s encode, ~2.57 GB/s decode | **Migrate directly to `std/compress/snappy`**; optionally add framing (`NewReader`/`NewWriter`) |
| `yaml` | **Pure goc** (ported from `gopkg.in/yaml.v3`) | None | MIT + Apache-2.0 (`LICENSE`/`NOTICE`) | Full `Node` tree, parser/emitter, golden tests; anchors, aliases, merge keys, tags, block/flow styles | **Migrate directly to `std/encoding/yaml`**; layer compile-time `meta` `Marshal[T]`/`Unmarshal[T]` on top and update root `NOTICE` |
| `lz4` | **C binding** (`lz4_shim.h` + `unsafe @contract`) | System `liblz4` (`pkg-config liblz4`) | `goc-leap` / `liblz4` | Raw block API only (no frame format); interops with `pierrec/lz4/v4`; ~988 MB/s compress, ~3.5 GB/s decompress | **Do not migrate C binding**; reimplement **in pure goc** under `std/compress/lz4` (block + frame, zero external C deps), reusing `goc-leap/open-pkg/lz4` API conventions and golden vectors |
| `zstd` | **C binding** (`zstd_shim.h` + `unsafe @contract`) | System `libzstd` (`pkg-config libzstd`) | `goc-leap` / `libzstd` | Standard Zstd frames (`Encoder`/`Decoder`/`Writer`/`Reader`); interops with `klauspost/compress/zstd`; ~616–704 MB/s encode, ~1.68 GB/s decode | **Do not migrate C binding**; reimplement **in pure goc** under `std/compress/zstd` (standard Zstd frame, FSE/Huffman/sequence codecs), reusing `goc-leap/open-pkg/zstd` API shape and golden vectors |

> Note: `goc-leap/open-pkg` also contains **`xxhash`** (pure goc XXH64 implementing `hash.Hash64`, MIT, ~27 GB/s, 903 golden vectors) and **`pathrouter`** (pure goc generic HTTP router with segment priority rules distinct from `gin`'s radix tree).

## 4. `std/log/slog` Gap Analysis & `zap` Feature Adoption

From `tools/stdcov` and source inspection ([std/log/slog/](../../std/log/slog)):

- **API coverage**: 153 of 154 Go `log/slog` exported APIs implemented (**99%**), 151 tested (**98%**), 0 stubs; the only missing symbol is `NewLogLogger`.
- **Seven intentional design differences**:
  1. **Typed `Attr` arguments only**: No Go-style alternating `key, val` (`...any`); `Group` is exposed as `GroupAttrs`.
  2. **Ownership & move semantics**: `Value`, `Attr`, and `Record` own their group slices and move; `Record.Clone` deep-copies; `Handler.WithAttrs`/`WithGroup` return `Box[Handler]`; `Logger` is non-copyable.
  3. **Generic `AnyValue`/`Any`**: Primitives map to their `Kind`; other types become `KindAny` storing preformatted `%v`/`%+v`/JSON text; `Value.Any()` returns `%+v`; `LogValuer` is wrapped with `LogValuerValue`.
  4. **Default logger bridging**: `SetDefault` does not redirect package `log`; `Default()` returns a new `Logger` sharing the default handler.
  5. **Writer ownership**: `NewTextHandler`/`NewJSONHandler` take ownership of a `Sendable` writer (e.g., `os.Stdout()`); derived handlers share it and `ReplaceAttr` through `sync.Mutex`.
  6. **Dynamic levels**: `HandlerOptions.Level` is `?LevelerRef` (created via `RefLeveler`) rather than a `Leveler` interface value.
  7. **No `runtime.Callers`**: `Record.PC` is always 0, `Source` returns `nil`, and `AddSource` emits an empty/omitted source.
- **Confirmed direction — adopt `zap` features (strict Go `log/slog` parity is not required)**:
  - **Low-allocation typed encoder / pooled buffers**: reuse `Vec[byte]` buffers and encode primitives directly without `KindAny` string preformatting;
  - **Sampling**: per `(level, message)` time-window throttling (`initial`/`thereafter`);
  - **Async batched writes**: bounded queue + background flush with explicit `Sync()`;
  - **Fan-out & dev ergonomics**: built-in `MultiHandler` (tee) and readable `ConsoleEncoder`;
  - **Optional `DPanic`/`Fatal` helpers, `slog.Err(err)` field constructor**, and `NewLogLogger` as needed.

## 5. Fusion Plans for Existing Standard Library Packages

### 5.1 `std/sync` + `golang.org/x/sync`

`std/sync` currently covers 43/46 APIs (the 3 missing names are `Mutex.Lock`/`TryLock`/`Unlock`, reflecting goc's generic ownership-based `Mutex[T]`). Planned additions:

- `errgroup`: Built on `thread` / `future` and `context.Context`; captures first error and supports `SetLimit(n)`.
- `singleflight`: Generic `Group[K comparable & Copy, V Clone]` coalescing concurrent calls by key, returning `(V, error, shared bool)`.
- `semaphore`: Weighted semaphore with `Acquire(ctx, n)`, `TryAcquire(n)`, and `Release(n)`.

### 5.2 `std/testing` + `testify` (`assert` / `require`)

`std/testing` currently covers 147/168 APIs (gaps are `Main*`/`Run*`, `TB` methods excluded due to type-pack/generic interface rules, and `Chdir`/`ArtifactDir`/`Attr`/`Output`).

Fusion strategy:
- **No separate `std/testify` package**; add two symmetric sets of package-level generic helpers in `std/testing`:
  - **Non-fatal (`Assert*`, like `assert`)**: calls `t.Fail()` and reports diffs while continuing: `AssertEqual`, `AssertNotEqual`, `AssertTrue`, `AssertFalse`, `AssertNil`, `AssertNotNil`, `AssertNoError`, `AssertError`, `AssertErrorIs`, `AssertContains`, `AssertLen`, `AssertEmpty`, `AssertNotEmpty`, `AssertZero`, `AssertPanics`.
  - **Fatal (`Require*`, like `require`)**: same API, calling `t.FailNow()` on failure.
- **Signature fit**: Because `testing.TB` cannot contain generic or type-pack methods (see `std/testing/api.goc`), define these as package-level generic functions taking `t *testing.T`.
- **No-reflection deep equality**: Implement `DeepEqual` using compile-time `meta` + `const for`, alongside specializations for `==`, `slices.Equal`, and `maps.Equal`.

### 5.3 `std/slices` & `std/maps` + `samber/lo`

The missing Go stdlib APIs in `std/slices` (31/40, 78%) and `std/maps` (5/10, 50%) are all **range-over-func iterator functions** (`All`, `Values`, `Backward`, `Collect`, `Insert`, `Keys`, `Chunk`, `Sorted*`).

While goc lacks range-over-func, absorb high-frequency eager helpers from `samber/lo`:
- **`std/slices`**: `Map`, `Filter`, `FilterMap`, `FlatMap`, `Flatten`, `Reduce`, `ForEach`, `Chunk` (`Vec[Vec[E]]`), `Partition`, `GroupBy`, `KeyBy`, `Uniq`, `UniqBy`, `Intersect`, `Difference`, `Union`, `Find` (`?E`), `FindIndexOf`, `Every`, `Some`, `None`.
- **`std/maps`**: `Keys`, `Values`, `Entries`, `FromEntries`, `MapKeys`, `MapValues`, `Filter`, `PickByKeys`, `OmitByKeys`, `Merge`.
- Ownership matches existing package conventions: read-only slices are `[]const E`; newly allocated results are returned as `Vec[...]` / `map[...]`.

### 5.4 `std/expvar` / `std/metrics` + `prometheus/client_golang`

`std/expvar` currently covers 38/39 APIs (only `expvar.Handler` is missing). Fusion design:
- Explicit `Registry` (no mutable global default registry, honoring `Spec17.2.1`).
- Core instruments: `Counter`, `Gauge`, `Histogram`, plus labeled `CounterVec`/`GaugeVec`/`HistogramVec` backed by `sync/atomic` and snapshot reads.
- Prometheus text exposition formatter (`text/plain; version=0.0.4`) and `http.Handler` integration, alongside implementing `expvar.Handler`.

## 6. Phased Implementation Plan

Progress in order from zero-dependency migrations and core foundations to networking and database suites. Each phase concludes with `scripts/stdlib_check.sh`, `goc test`, and a `tools/stdcov` refresh.

### Phase 0: Migrations & Alignment
- Migrate `snappy` → `std/compress/snappy` and `yaml` → `std/encoding/yaml` from `goc-leap/open-pkg` (preserving `LICENSE`/`NOTICE` and golden tests).
- Implement `std/uuid` (v4/v7/parse/marshal) and refresh `STDCOV.md`.

### Phase 1: Core Libraries & Existing-Package Fusions
- `std/testing`: add `Assert*` / `Require*` and compile-time `DeepEqual`.
- `std/slices` & `std/maps`: absorb high-frequency `lo` helpers.
- `std/sync/{errgroup,singleflight,semaphore}`: fuse `golang.org/x/sync` primitives.
- `std/container/lru`: generic LRU with optional TTL.
- `std/time/cron`: cron expression parser and scheduler (`robfig/cron`-style).
- `std/math/decimal`: decimal arithmetic on top of `math/big`.
- `std/encoding/yaml`: add compile-time `meta` `Marshal[T]` / `Unmarshal[T]`.
- `std/encoding/toml`, `std/encoding/dotenv`, `std/encoding/ini`.
- `std/config` (`Config`, `koanf`-style layered configuration with `json`/`yaml`/`toml`/`dotenv`/env providers).

### Phase 2: Validation, CLI, Logging/Observability, Compression & File Watching
- `std/validator` (compile-time `meta` tags: `required`, `min`, `max`, `len`, `email`, `url`, `oneof`, `dive`, etc.).
- `std/flag` POSIX short/long flag upgrades + `std/flag/cli` (explicit `Command` tree, subcommands, help generation).
- `std/log/slog`: adopt `zap` features (pooled buffers, sampling, async batching + `Sync()`, `MultiHandler`, console encoder, optional `NewLogLogger`).
- `std/expvar/metrics` with Prometheus instruments and exposition handler.
- `std/os/fsnotify` (macOS `kqueue`, Linux `inotify`, explicit error elsewhere).
- Pure-goc reimplementations of `std/compress/lz4` (block + frame) and `std/compress/zstd` (standard frames), cross-checked against `goc-leap` golden vectors.

### Phase 3: Web & Auth Suite
- `std/crypto/jwt` (HS/RS/ES/EdDSA reusing `std/crypto/*`).
- `std/net/http/router` (radix tree, groups, middleware, `Context`, binding + `validator` integration, built on `std/net/http`).
- `std/net/http/client` (fluent builder, timeouts/cancel, retries, interceptors, codecs).
- `std/net/http/websocket` (modeled on `coder/websocket`: async I/O, ping/pong, close frames, `context` cancellation).
- `std/net/jsonrpc2` (JSON-RPC 2.0: `ID` enum, standard error codes, lazy `json.Raw` codecs, batching, bidirectional peer `Conn`, `LineStream`/`HeaderStream`, pluggable `Transport` for MCP/ACP/LSP).

### Phase 4: Database Suite
- `std/database/postgres` (`pgx`-style PG v3 wire protocol, SCRAM-SHA-256, `std/database/sql/driver` integration).
- `std/database/sqlx` (compile-time `meta` `StructScan`/`Get`/`Select`, named parameters).
- `std/database/orm` (compile-time schema/tags + generic `DB.Model[T]()` CRUD/QueryBuilder + transactions + hooks + associations; **no AutoMigrate**).

## 7. Confirmed Decisions

1. **`lz4` / `zstd` dependency policy**: Both are **reimplemented in pure goc** so `std/compress/*` stays free of external C dependencies, reusing `goc-leap/open-pkg` golden vectors for interoperability checks.
2. **Package layout**: **Grouped by domain with neutral names** (`std/net/http/{router,client,websocket}`, `std/crypto/jwt`, `std/flag/cli`, `std/sync/{errgroup,singleflight,semaphore}`, `std/os/fsnotify`, `std/time/cron`, `std/expvar/metrics`, `std/database/{postgres,sqlx,orm}`, `std/config`).
3. **Optional libraries**: **Include `cron`** (`std/time/cron`); defer `backoff`, `ratelimit`, `fatih/color`, `squirrel`, and `xxhash`.
4. **`orm` scope**: **Skip Migrate / AutoMigrate**; focus on compile-time schema, generic CRUD/QueryBuilder, transactions, hooks, and associations.
5. **`slog` design**: **Adopt `zap` features** (buffer reuse, sampling, async batching, fan-out, etc.); strict parity with Go's `log/slog` is not required.
